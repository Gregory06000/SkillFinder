package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// protect applique les protections communes à toutes les requêtes. L'interface
// n'est destinée qu'à cette machine, mais n'importe quel site ouvert dans le
// navigateur peut tenter de l'appeler : ces contrôles l'en empêchent.
func (s *Server) protect(next http.Handler) http.Handler {
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusForbidden, "requête refusée : elle provient d'un autre site")
	}))
	checked := cross.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil && v != http.ErrAbortHandler {
				slog.Error("erreur interne", "chemin", r.URL.Path, "cause", v)
				fail(w, http.StatusInternalServerError, "erreur interne : consultez le journal de VigiFuite")
			}
		}()
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")

		// Le nom demandé doit être celui de cette machine. Sans ce contrôle, un
		// site malveillant pourrait faire pointer son propre nom vers elle (« DNS
		// rebinding ») et lire les données comme s'il était l'interface.
		if !s.allowedHost(r.Host) {
			http.Error(w, "Accès refusé : ce nom d'hôte n'est pas autorisé. Pour ouvrir VigiFuite depuis un autre appareil, définissez VIGIFUITE_ALLOWED_HOSTS et VIGIFUITE_PASSWORD.", http.StatusForbidden)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); strings.HasPrefix(r.URL.Path, "/api/") && site != "" && site != "same-origin" && site != "none" {
			fail(w, http.StatusForbidden, "requête refusée : elle provient d'un autre site")
			return
		}
		checked.ServeHTTP(w, r)
	})
}

func (s *Server) allowedHost(host string) bool {
	name := strings.ToLower(host)
	if h, _, err := net.SplitHostPort(name); err == nil {
		name = h
	}
	name = strings.TrimSuffix(strings.Trim(name, "[]"), ".")
	if name == "localhost" {
		return true
	}
	if ip, err := netip.ParseAddr(name); err == nil && ip.IsLoopback() {
		return true
	}
	for _, h := range s.Hosts {
		if name == h || strings.EqualFold(host, h) {
			return true
		}
	}
	return false
}

const (
	cookieName = "vigifuite"
	sessionTTL = 30 * 24 * time.Hour
)

// sessions gère l'accès par mot de passe, facultatif.
type sessions struct {
	password string

	mu     sync.Mutex
	open   map[string]time.Time // jeton → expiration
	failed int
	wait   time.Time // pas de nouvel essai avant
}

func (a *sessions) required() bool { return a.password != "" }

func (a *sessions) valid(r *http.Request) bool {
	if !a.required() {
		return true
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	until, ok := a.open[c.Value]
	return ok && time.Now().Before(until)
}

// login ouvre une session. Après cinq erreurs, chaque nouvel essai doit attendre
// de plus en plus longtemps.
func (a *sessions) login(password string) (token string, retry time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if now.Before(a.wait) {
		return "", a.wait.Sub(now)
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(a.password)) != 1 {
		if a.failed++; a.failed >= 5 {
			a.wait = now.Add(min(time.Duration(1<<min(a.failed-5, 10))*5*time.Second, 15*time.Minute))
		}
		return "", 0
	}
	a.failed = 0
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token = base64.RawURLEncoding.EncodeToString(raw)
	if a.open == nil {
		a.open = map[string]time.Time{}
	}
	for t, until := range a.open {
		if now.After(until) {
			delete(a.open, t)
		}
	}
	a.open[token] = now.Add(sessionTTL)
	return token, 0
}

func (a *sessions) logout(r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		a.mu.Lock()
		delete(a.open, c.Value)
		a.mu.Unlock()
	}
}

func sessionCookie(r *http.Request, token string) *http.Cookie {
	c := &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())}
	// Derrière un proxy HTTPS, le cookie ne doit pas circuler en clair.
	c.Secure = r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	if token == "" {
		c.MaxAge = -1
	}
	return c
}
