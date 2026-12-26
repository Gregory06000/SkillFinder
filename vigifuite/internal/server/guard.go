package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/store"
)

// door est une entrée de l'application : l'interface habituelle, ou l'accès depuis
// un téléphone, qui a son propre port.
type door struct {
	phone    bool
	host     func(*http.Request) bool // le nom demandé désigne-t-il cet appareil ?
	refusal  string                   // sinon, ce qu'il faut faire
	sessions *sessions                // nil : entrée libre
	help     string                   // où trouver le mot de passe
}

// protect applique les protections communes à toutes les requêtes. L'interface
// n'est destinée qu'à l'utilisateur, mais n'importe quel site ouvert dans son
// navigateur peut tenter de l'appeler : ces contrôles l'en empêchent.
func (s *Server) protect(d *door, next http.Handler) http.Handler {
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
		if !d.host(r) {
			http.Error(w, "Accès refusé : "+d.refusal, http.StatusForbidden)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); strings.HasPrefix(r.URL.Path, "/api/") && site != "" && site != "same-origin" && site != "none" {
			fail(w, http.StatusForbidden, "requête refusée : elle provient d'un autre site")
			return
		}
		checked.ServeHTTP(w, r)
	})
}

// allowedHost accepte les noms de cette machine, et ceux de la configuration.
func (s *Server) allowedHost(r *http.Request) bool {
	name := hostname(r.Host)
	if loopback(name) {
		return true
	}
	for _, h := range s.Hosts {
		if name == h || strings.EqualFold(r.Host, h) {
			return true
		}
	}
	return false
}

// sameAddress vérifie que le visiteur demande l'adresse à laquelle il est arrivé.
func sameAddress(r *http.Request) bool {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	asked, err := netip.ParseAddrPort(r.Host)
	return ok && err == nil && asked.Addr() == local.AddrPort().Addr().Unmap() && int(asked.Port()) == local.Port
}

// hostname isole le nom d'un hôte : « [::1]:8787 » devient « ::1 ».
func hostname(host string) string {
	name := strings.ToLower(host)
	if h, _, err := net.SplitHostPort(name); err == nil {
		name = h
	}
	return strings.TrimSuffix(strings.Trim(name, "[]"), ".")
}

func loopback(name string) bool {
	ip, err := netip.ParseAddr(name)
	return name == "localhost" || err == nil && ip.IsLoopback()
}

// secure indique si le navigateur est en HTTPS, grâce à un serveur mandataire.
func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

const (
	cookieName = "vigifuite"
	sessionTTL = 30 * 24 * time.Hour
)

// sessions gère l'accès par mot de passe. Les appareils connectés sont enregistrés
// dans le coffre : un téléphone le reste quand l'ordinateur redémarre.
type sessions struct {
	store *store.Store
	check func(password string) bool
	key   func() []byte // change avec le mot de passe, ce qui déconnecte tout le monde

	mu     sync.Mutex
	failed int
	wait   time.Time // pas de nouvel essai avant
}

// id est ce qui est enregistré d'un jeton : on ne peut pas en déduire le jeton.
func (a *sessions) id(token string) string {
	h := hmac.New(sha256.New, a.key())
	h.Write([]byte(token))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (a *sessions) valid(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	id := a.id(c.Value)
	var until time.Time
	a.store.View(func(st *model.State) { until = st.Sessions[id] })
	return time.Now().Before(until)
}

// login ouvre une session. Après cinq erreurs, chaque nouvel essai doit attendre
// de plus en plus longtemps.
func (a *sessions) login(password string) (token string, retry time.Duration, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if now.Before(a.wait) {
		return "", a.wait.Sub(now), nil
	}
	if !a.check(password) {
		if a.failed++; a.failed >= 5 {
			a.wait = now.Add(min(time.Duration(1<<min(a.failed-5, 10))*5*time.Second, 15*time.Minute))
		}
		return "", 0, nil
	}
	a.failed = 0
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token = base64.RawURLEncoding.EncodeToString(raw)
	id := a.id(token)
	return token, 0, a.store.Update(func(st *model.State) error {
		maps.DeleteFunc(st.Sessions, func(_ string, until time.Time) bool { return now.After(until) })
		if st.Sessions == nil {
			st.Sessions = map[string]time.Time{}
		}
		st.Sessions[id] = now.Add(sessionTTL).UTC().Truncate(time.Second)
		return nil
	})
}

func (a *sessions) logout(r *http.Request) error {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil
	}
	id := a.id(c.Value)
	return a.store.Update(func(st *model.State) error {
		delete(st.Sessions, id)
		return nil
	})
}

func sessionCookie(r *http.Request, token string) *http.Cookie {
	c := &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())}
	c.Secure = secure(r) // le cookie ne doit alors jamais circuler en clair
	if token == "" {
		c.MaxAge = -1
	}
	return c
}
