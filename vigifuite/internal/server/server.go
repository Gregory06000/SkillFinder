// Package server fournit l'interface web et l'API locale qu'elle utilise.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/links"
	"vigifuite/internal/model"
	"vigifuite/internal/monitor"
	"vigifuite/internal/store"
)

// App est le nom renvoyé par le contrôle d'état. Il permet de reconnaître une
// instance déjà lancée.
const App = "vigifuite"

// Server répond aux requêtes de l'interface.
type Server struct {
	Store   *store.Store
	Engine  *monitor.Engine
	Catalog *catalog.Catalog
	Links   *links.Checker
	Web     fs.FS // fichiers de l'interface

	Version    string
	Protection string   // façon dont le coffre est protégé
	Locked     []string // réglages imposés par l'environnement
	Hosts      []string // noms acceptés en plus de la machine locale
	Password   string   // mot de passe d'accès, facultatif
	// PhoneAccess permet d'ouvrir l'accès depuis un téléphone dans les réglages. Sinon,
	// il dépend de la configuration : conteneur, ou mot de passe d'accès déjà défini.
	PhoneAccess bool
	Log         func() ([]byte, error)

	Quit      func() // arrête l'application ; nil si ce n'est pas possible d'ici
	Autostart Autostart

	phone phone
}

// Autostart lance l'application à l'ouverture de la session.
type Autostart interface {
	Available() bool
	Enabled() bool
	Set(bool) error
}

// contentTypes fixe le type des fichiers de l'interface. Go se fie sinon au
// système, et certains logiciels modifient ces associations sous Windows.
var contentTypes = map[string]string{
	".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".txt": "text/plain; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2",
}

// Handler sert l'interface habituelle.
func (s *Server) Handler() http.Handler {
	d := &door{
		host:    s.allowedHost,
		refusal: "ce nom d'hôte n'est pas autorisé. Pour ouvrir VigiFuite depuis un autre appareil, définissez VIGIFUITE_ALLOWED_HOSTS et VIGIFUITE_PASSWORD.",
		help:    "saisissez le mot de passe choisi à l'installation",
	}
	if s.Password != "" {
		d.sessions = &sessions{
			store: s.Store, key: func() []byte { return []byte(s.Password) },
			check: func(p string) bool { return subtle.ConstantTimeCompare([]byte(p), []byte(s.Password)) == 1 },
		}
	}
	return s.handler(d)
}

// handler assemble l'interface, l'API et leurs protections, pour une entrée.
func (s *Server) handler(d *door) http.Handler {
	// Ce qui touche à l'ordinateur lui-même ne se commande pas depuis le téléphone.
	here := func(h http.HandlerFunc) http.HandlerFunc {
		if !d.phone {
			return h
		}
		return func(w http.ResponseWriter, _ *http.Request) {
			fail(w, http.StatusForbidden, "cette action se fait sur l'ordinateur où VigiFuite est installé")
		}
	}
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", s.getState(d))
	api.HandleFunc("GET /api/news", s.getNews)
	api.HandleFunc("GET /api/catalog", s.searchCatalog)
	api.HandleFunc("POST /api/services", s.addService)
	api.HandleFunc("PUT /api/services/{id}", s.updateService)
	api.HandleFunc("DELETE /api/services/{id}", s.removeService)
	api.HandleFunc("POST /api/services/{id}/links", s.checkLinks)
	api.HandleFunc("POST /api/import", s.importServices)
	api.HandleFunc("GET /api/export", s.exportServices)
	api.HandleFunc("PUT /api/alerts/{id}/steps/{step}", s.setStep)
	api.HandleFunc("PUT /api/alerts/{id}/status", s.setStatus)
	api.HandleFunc("POST /api/check", s.checkNow)
	api.HandleFunc("PATCH /api/settings", s.updateSettings)
	api.HandleFunc("POST /api/channels/{channel}/test", s.testChannel)
	api.HandleFunc("GET /api/telegram/chats", s.telegramChats)
	api.HandleFunc("GET /api/passwords/{prefix}", s.passwordRange)
	api.HandleFunc("GET /api/log", s.getLog)
	api.HandleFunc("PUT /api/phone", here(s.openPhone))
	api.HandleFunc("DELETE /api/phone", here(s.closePhone))
	api.HandleFunc("GET /api/phone/code.svg", here(s.phoneCode))
	api.HandleFunc("PUT /api/autostart", here(s.setAutostart))
	api.HandleFunc("POST /api/reset", here(s.reset))
	api.HandleFunc("POST /api/quit", here(s.quit))
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { fail(w, http.StatusNotFound, "adresse inconnue") })

	root := http.NewServeMux()
	root.HandleFunc("GET /api/health", s.health)
	root.HandleFunc("POST /api/login", s.login(d))
	root.HandleFunc("POST /api/logout", s.logout(d))
	root.Handle("/api/", s.authenticated(d, api))
	files := http.FileServerFS(s.Web)
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, http.StatusMethodNotAllowed, "action impossible à cette adresse")
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if t := contentTypes[path.Ext(r.URL.Path)]; t != "" {
			w.Header().Set("Content-Type", t)
		}
		files.ServeHTTP(w, r)
	})
	return s.protect(d, root)
}

// authenticated réserve l'API aux appareils connectés, si un mot de passe est défini.
func (s *Server) authenticated(d *door, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if d.sessions != nil && !d.sessions.valid(r) {
			fail(w, http.StatusUnauthorized, d.help)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// health permet au conteneur, et à une seconde instance, de savoir que
// l'application fonctionne. Elle ne révèle rien sur l'utilisateur.
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	reply(w, map[string]string{"app": App, "version": s.Version})
}

func (s *Server) login(d *door) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var in struct{ Password string }
		if !read(w, r, &in) {
			return
		}
		if d.sessions == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		token, wait, err := d.sessions.login(in.Password)
		switch {
		case err != nil:
			unsaved(w, err)
		case wait > 0:
			slog.Warn("accès bloqué après trop de mots de passe erronés", "attente", wait.Round(time.Second))
			fail(w, http.StatusTooManyRequests, "trop d'essais : patientez un peu avant de recommencer")
		case token == "":
			slog.Warn("mot de passe d'accès refusé")
			fail(w, http.StatusUnauthorized, "ce mot de passe n'est pas le bon")
		default:
			slog.Info("appareil connecté avec le mot de passe d'accès")
			http.SetCookie(w, sessionCookie(r, token))
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func (s *Server) logout(d *door) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.sessions != nil {
			if err := d.sessions.logout(r); err != nil {
				unsaved(w, err)
				return
			}
		}
		http.SetCookie(w, sessionCookie(r, ""))
		w.WriteHeader(http.StatusNoContent)
	}
}

// maxBody suffit pour importer mille services.
const maxBody = 2 << 20

// read lit le corps JSON d'une requête. Elle répond elle-même en cas d'erreur.
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "format de requête inattendu")
		return false
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v)
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		fail(w, http.StatusRequestEntityTooLarge, "ces données sont trop volumineuses")
	case err != nil && !errors.Is(err, io.EOF):
		fail(w, http.StatusBadRequest, "requête illisible")
	default:
		return true
	}
	return false
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("réponse interrompue", "erreur", err)
	}
}

// fail renvoie un message destiné à l'utilisateur.
func fail(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": sentence(message)})
}

// sentence met en forme un message d'erreur : majuscule et point final.
func sentence(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	s = strings.ToUpper(string(r[:1])) + string(r[1:])
	if !strings.ContainsAny(s[len(s)-1:], ".!?)") {
		s += "."
	}
	return s
}

// update modifie l'état et répond en cas d'erreur. Les erreurs de fn viennent de
// la saisie de l'utilisateur ; les autres, de l'enregistrement.
func (s *Server) update(w http.ResponseWriter, fn func(*model.State) error) bool {
	var refused error
	err := s.Store.Update(func(st *model.State) error {
		refused = fn(st)
		return refused
	})
	switch {
	case errors.Is(refused, model.ErrNotFound):
		fail(w, http.StatusNotFound, refused.Error())
	case errors.Is(refused, model.ErrDuplicate):
		fail(w, http.StatusConflict, refused.Error())
	case refused != nil:
		fail(w, http.StatusBadRequest, refused.Error())
	case err != nil:
		unsaved(w, err)
	default:
		return true
	}
	return false
}

func unsaved(w http.ResponseWriter, err error) {
	slog.Error("modification non enregistrée", "erreur", err)
	fail(w, http.StatusInternalServerError, "la modification n'a pas pu être enregistrée. Vérifiez l'espace disponible et les droits du dossier de données")
}

// evaluate recalcule les alertes après une modification de la liste.
func (s *Server) evaluate() {
	if err := s.Engine.Evaluate(); err != nil {
		slog.Error("mise à jour des alertes impossible", "erreur", err)
	}
}
