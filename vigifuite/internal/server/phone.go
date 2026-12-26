package server

import (
	"bytes"
	"cmp"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"vigifuite/internal/lan"
	"vigifuite/internal/model"
	"vigifuite/internal/qr"
)

// phonePort est le port habituel de cet accès.
const phonePort = 8800

// Remplacés dans les tests.
var (
	addresses  = lan.Addresses
	iterations = 600_000 // recommandation OWASP pour PBKDF2-HMAC-SHA256
)

// phone est l'accès depuis un téléphone du réseau local. Il a son propre port :
// l'interface habituelle reste réservée à cet ordinateur.
type phone struct {
	mu      sync.Mutex
	srv     *http.Server // nil : accès fermé
	port    int
	failure string // pourquoi il n'a pas pu s'ouvrir, ou s'est arrêté
}

// open écoute le réseau local, de préférence sur le port que le téléphone connaît
// déjà. Si le port habituel est pris, le système en choisit un autre (0).
func (p *phone) open(h http.Handler, known int) (port int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv != nil {
		return p.port, nil
	}
	var l net.Listener
	for _, wanted := range []int{cmp.Or(known, phonePort), phonePort, 0} {
		if l, err = lan.Listen(wanted); err == nil {
			break
		}
	}
	if err != nil {
		err = fmt.Errorf("aucun port n'est disponible pour cet accès : %w", err)
		p.failure = err.Error()
		return 0, err
	}
	port = l.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute}
	p.srv, p.port, p.failure = srv, port, ""
	go func() {
		if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("l'accès depuis le téléphone s'est arrêté", "erreur", err)
			p.stop(srv, err.Error())
		}
	}()
	slog.Info("accès depuis le téléphone ouvert", "port", port)
	return port, nil
}

// close ferme l'accès et coupe les connexions en cours.
func (p *phone) close() {
	p.mu.Lock()
	srv := p.srv
	p.mu.Unlock()
	if srv != nil {
		p.stop(srv, "")
		slog.Info("accès depuis le téléphone fermé")
	}
}

func (p *phone) stop(srv *http.Server, failure string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv == srv {
		p.srv, p.port, p.failure = nil, 0, failure
	}
	_ = srv.Close()
}

// status renvoie le port ouvert, ou zéro, et la cause d'un échec éventuel.
func (p *phone) status() (port int, failure string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.port, p.failure
}

// Resume rouvre l'accès depuis le téléphone s'il l'était à l'arrêt précédent.
func (s *Server) Resume() {
	saved := s.savedPhone()
	if !s.PhoneAccess || saved.Hash == nil {
		return
	}
	port, err := s.phone.open(s.phoneHandler(), saved.Port)
	if err == nil && port != saved.Port {
		err = s.Store.Update(func(st *model.State) error { st.Phone.Port = port; return nil })
	}
	if err != nil {
		slog.Error("accès depuis le téléphone mal rouvert", "erreur", err)
	}
}

// Close ferme l'accès depuis le téléphone, à l'arrêt de l'application.
func (s *Server) Close() { s.phone.close() }

func (s *Server) phoneHandler() http.Handler {
	return s.handler(&door{
		phone: true, host: sameAddress,
		refusal:  "ouvrez VigiFuite avec l'adresse affichée dans ses réglages, partie Téléphone.",
		sessions: &sessions{store: s.Store, check: s.checkPhone, key: func() []byte { return s.savedPhone().Hash }},
		help:     "saisissez le mot de passe choisi sur votre ordinateur, dans les réglages de VigiFuite",
	})
}

func (s *Server) savedPhone() (p model.Phone) {
	s.Store.View(func(st *model.State) {
		p = model.Phone{Port: st.Phone.Port, Salt: bytes.Clone(st.Phone.Salt), Hash: bytes.Clone(st.Phone.Hash)}
	})
	return p
}

func (s *Server) checkPhone(password string) bool {
	p := s.savedPhone()
	hash, err := pbkdf2.Key(sha256.New, password, p.Salt, iterations, sha256.Size)
	return err == nil && subtle.ConstantTimeCompare(hash, p.Hash) == 1
}

// openPhone ouvre l'accès avec le mot de passe choisi, ou en change. Dans les deux
// cas, les appareils déjà connectés doivent saisir le nouveau.
func (s *Server) openPhone(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !read(w, r, &in) {
		return
	}
	if !s.PhoneAccess {
		fail(w, http.StatusNotImplemented, "ici, cet accès dépend de la configuration de VigiFuite")
		return
	}
	if err := checkPassword(in.Password); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	hash, err := pbkdf2.Key(sha256.New, in.Password, salt, iterations, sha256.Size)
	if err != nil {
		fail(w, http.StatusInternalServerError, "ce mot de passe n'a pas pu être enregistré")
		return
	}
	before, _ := s.phone.status()
	port, err := s.phone.open(s.phoneHandler(), s.savedPhone().Port)
	if err != nil {
		slog.Error("accès depuis le téléphone impossible", "erreur", err)
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !s.update(w, func(st *model.State) error {
		st.Phone, st.Sessions = model.Phone{Port: port, Salt: salt, Hash: hash}, nil
		return nil
	}) {
		if before == 0 {
			s.phone.close()
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// closePhone ferme l'accès et oublie le mot de passe. Le port est gardé : si l'accès
// est rouvert un jour, le téléphone retrouvera la même adresse.
func (s *Server) closePhone(w http.ResponseWriter, _ *http.Request) {
	if s.update(w, func(st *model.State) error {
		st.Phone, st.Sessions = model.Phone{Port: st.Phone.Port}, nil
		return nil
	}) {
		s.phone.close()
		w.WriteHeader(http.StatusNoContent)
	}
}

// Mots de passe essayés en premier par un curieux, même suivis de quelques chiffres.
var common = []string{"12345678", "87654321", "azerty", "qwerty", "motdepasse", "password", "vigifuite"}

func checkPassword(p string) error {
	if utf8.RuneCountInString(p) < 8 {
		return errors.New("choisissez un mot de passe d'au moins 8 caractères")
	}
	low := strings.ToLower(p)
	different := map[rune]bool{}
	for _, r := range low {
		different[r] = true
	}
	if len(different) < 4 || slices.ContainsFunc(common, func(word string) bool {
		rest, ok := strings.CutPrefix(low, word)
		return ok && len(rest) < 5
	}) {
		return errors.New("ce mot de passe est trop facile à deviner")
	}
	return nil
}

// phoneURLs liste les adresses à ouvrir sur le téléphone, la plus probable en premier.
func (s *Server) phoneURLs(r *http.Request) []string {
	if !s.PhoneAccess {
		// L'interface elle-même est ouverte au réseau : l'adresse qui a mené
		// jusqu'ici convient aussi au téléphone.
		if loopback(hostname(r.Host)) {
			return nil
		}
		if secure(r) {
			return []string{"https://" + r.Host + "/"}
		}
		return []string{"http://" + r.Host + "/"}
	}
	var out []string
	if port, _ := s.phone.status(); port != 0 {
		for _, ip := range addresses() {
			out = append(out, fmt.Sprintf("http://%s:%d/", ip, port))
		}
	}
	return out
}

// phoneCode dessine le code QR d'une de ces adresses.
func (s *Server) phoneCode(w http.ResponseWriter, r *http.Request) {
	url := r.URL.Query().Get("url")
	if !slices.Contains(s.phoneURLs(r), url) {
		fail(w, http.StatusNotFound, "cette adresse n'est plus celle de VigiFuite")
		return
	}
	code, err := qr.Encode(url)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = w.Write(code.SVG())
}

type phoneView struct {
	Here     bool     `json:"here"`     // la page est ouverte par cet accès
	Settable bool     `json:"settable"` // il se règle ici ; sinon, dans la configuration
	Open     bool     `json:"open"`
	URLs     []string `json:"urls"`
	Devices  int      `json:"devices"` // appareils connectés
	Error    string   `json:"error,omitempty"`
	System   string   `json:"system"` // l'aide dépend du pare-feu
}

func (s *Server) viewPhone(d *door, r *http.Request) phoneView {
	v := phoneView{Here: d.phone, Settable: s.PhoneAccess && !d.phone, URLs: []string{}, System: runtime.GOOS}
	if d.phone {
		return v
	}
	v.URLs = append(v.URLs, s.phoneURLs(r)...)
	port, failure := s.phone.status()
	v.Open, v.Error = port != 0 || len(v.URLs) > 0, failure
	if v.Open {
		now := time.Now()
		s.Store.View(func(st *model.State) {
			for _, until := range st.Sessions {
				if now.Before(until) {
					v.Devices++
				}
			}
		})
	}
	return v
}
