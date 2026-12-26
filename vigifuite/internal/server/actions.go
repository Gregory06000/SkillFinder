package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"vigifuite/internal/alerts"
	"vigifuite/internal/catalog"
	"vigifuite/internal/domain"
	"vigifuite/internal/links"
	"vigifuite/internal/model"
	"vigifuite/internal/notify"
	"vigifuite/internal/sources"
	"vigifuite/internal/text"
	"vigifuite/internal/transfer"
)

func (s *Server) searchCatalog(w http.ResponseWriter, r *http.Request) {
	list := s.Catalog.Search(r.URL.Query().Get("q"), 8)
	if list == nil {
		list = []catalog.Suggestion{}
	}
	reply(w, list)
}

// complete ajoute le site d'un service connu quand seul son nom est saisi : la
// recherche de fuites est bien plus sûre avec un domaine.
func (s *Server) complete(in model.ServiceInput) model.ServiceInput {
	if strings.TrimSpace(in.Domain) != "" {
		if d, err := domain.Normalize(in.Domain); err == nil {
			known := s.Catalog.Find(d, "")
			in.Domain = mainSite(d, known.Domains)
			if strings.TrimSpace(in.Name) == "" {
				in.Name = known.Name
			}
		}
		return in
	}
	if p := s.Catalog.Find("", in.Name); len(p.Domains) > 0 {
		in.Domain = p.Domains[0]
		for _, n := range p.Names {
			if text.Compact(n) == text.Compact(in.Name) {
				in.Name = n // « auchan » devient « Auchan »
				break
			}
		}
	} else if d, err := domain.Normalize(in.Name); err == nil && d != "" {
		in.Domain = d // l'utilisateur a tapé « exemple.fr » dans le nom
	}
	return in
}

// signIn réunit les sous-domaines réservés à la connexion. Les navigateurs
// enregistrent les mots de passe sous ces noms.
var signIn = []string{
	"account", "accounts", "app", "auth", "client", "clients", "compte", "connect", "connexion", "espace-client",
	"espaceclient", "id", "identity", "idmsa", "idp", "login", "m", "mobile", "mon-compte", "moncompte", "my",
	"myaccount", "secure", "signin", "sso", "web",
}

// mainSite ramène une page de connexion (« accounts.google.com ») au site du
// service (« google.com »), parmi ses domaines connus.
func mainSite(d string, known []string) string {
	for _, site := range known {
		if sub, ok := strings.CutSuffix(d, "."+site); ok && slices.Contains(signIn, sub) {
			return site
		}
	}
	return d
}

func (s *Server) addService(w http.ResponseWriter, r *http.Request) {
	var in model.ServiceInput
	if !read(w, r, &in) {
		return
	}
	in = s.complete(in)
	var added model.Service
	if !s.update(w, func(st *model.State) error {
		svc, err := st.AddService(in, time.Now().UTC())
		if err == nil {
			added = *svc
		}
		return err
	}) {
		return
	}
	s.listChanged()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	reply(w, map[string]any{"id": added.ID, "vague": s.vague(added)})
}

func (s *Server) updateService(w http.ResponseWriter, r *http.Request) {
	var in model.ServiceInput
	if !read(w, r, &in) {
		return
	}
	if s.update(w, func(st *model.State) error {
		_, err := st.UpdateService(r.PathValue("id"), in, time.Now().UTC())
		return err
	}) {
		s.listChanged()
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) removeService(w http.ResponseWriter, r *http.Request) {
	if s.update(w, func(st *model.State) error { return st.RemoveService(r.PathValue("id")) }) {
		s.evaluate()
		w.WriteHeader(http.StatusNoContent)
	}
}

// listChanged recherche tout de suite les fuites déjà connues. Les adresses
// e-mail ajoutées sont ensuite recherchées en tâche de fond, si une clé est
// enregistrée.
func (s *Server) listChanged() {
	s.evaluate()
	if s.Engine.Settings().HIBPKey != "" {
		s.Engine.CheckNow()
	}
}

func (s *Server) importServices(w http.ResponseWriter, r *http.Request) {
	var in struct{ Services []model.ServiceInput }
	if !read(w, r, &in) {
		return
	}
	for i := range in.Services {
		in.Services[i] = s.complete(in.Services[i])
	}
	var res model.ImportResult
	if s.update(w, func(st *model.State) error {
		res = st.Import(in.Services, time.Now().UTC())
		return nil
	}) {
		s.listChanged()
		reply(w, res)
	}
}

func (s *Server) exportServices(w http.ResponseWriter, r *http.Request) {
	emails := r.URL.Query().Get("emails") == "1"
	now := time.Now()
	var raw []byte
	var err error
	name, kind := "vigifuite-"+now.Format(time.DateOnly), ""
	s.Store.View(func(st *model.State) {
		if r.URL.Query().Get("format") == "csv" {
			name, kind = name+".csv", "text/csv; charset=utf-8"
			raw, err = transfer.CSV(st.Services, emails)
		} else {
			name, kind = name+".json", "application/json; charset=utf-8"
			raw, err = transfer.JSON(st.Services, emails, now)
		}
	})
	if err != nil {
		fail(w, http.StatusInternalServerError, "l'export a échoué")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(raw)
}

// checkLinks vérifie les liens d'un service, à la demande de l'utilisateur.
// Seul le site concerné est contacté, comme s'il l'ouvrait dans son navigateur.
func (s *Server) checkLinks(w http.ResponseWriter, r *http.Request) {
	var svc *model.Service
	s.Store.View(func(st *model.State) {
		if found := st.Service(r.PathValue("id")); found != nil {
			c := *found
			svc = &c
		}
	})
	if svc == nil {
		fail(w, http.StatusNotFound, model.ErrNotFound.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	set := links.Resolve(*svc, s.Catalog)
	urls := map[string]string{links.Password: set.Password.URL, links.TwoFA: set.TwoFA.URL, links.Deletion: set.Deletion.URL}

	var mu sync.Mutex
	var wg sync.WaitGroup
	checks := map[string]model.LinkCheck{}
	for kind, url := range urls {
		wg.Go(func() {
			var res model.LinkCheck
			found := true
			if url != "" {
				res = s.Links.Check(ctx, url)
			} else if kind == links.Password {
				res, found = s.Links.Discover(ctx, svc.Domain)
			} else {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if found {
				checks[kind] = res
			}
		})
	}
	wg.Wait()
	if s.update(w, func(st *model.State) error {
		found := st.Service(svc.ID)
		if found == nil {
			return model.ErrNotFound
		}
		found.Checks = checks
		return nil
	}) {
		reply(w, checks)
	}
}

func (s *Server) setStep(w http.ResponseWriter, r *http.Request) {
	var in struct{ Done bool }
	if !read(w, r, &in) {
		return
	}
	if s.update(w, func(st *model.State) error {
		a := st.Alert(r.PathValue("id"))
		if a == nil {
			return model.ErrNotFound
		}
		return alerts.SetStep(a, r.PathValue("step"), in.Done, time.Now().UTC())
	}) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	var in struct{ Status model.Status }
	if !read(w, r, &in) {
		return
	}
	if s.update(w, func(st *model.State) error {
		a := st.Alert(r.PathValue("id"))
		if a == nil {
			return model.ErrNotFound
		}
		switch now := time.Now().UTC(); in.Status {
		case model.StatusOpen:
			alerts.Reopen(a)
		case model.StatusResolved:
			alerts.Resolve(a, now)
		case model.StatusIgnored:
			alerts.Ignore(a, now)
		default:
			return errors.New("état d'alerte inconnu")
		}
		return nil
	}) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) checkNow(w http.ResponseWriter, _ *http.Request) {
	s.Engine.CheckNow()
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) testChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("channel")
	if _, ok := notify.Names[id]; !ok {
		fail(w, http.StatusNotFound, "canal inconnu")
		return
	}
	set := s.Engine.Settings()
	err := s.Engine.Sender.Send(r.Context(), id, &set, notify.TestMessage())
	if r.Context().Err() != nil {
		return
	}
	if !s.update(w, func(st *model.State) error {
		if st.Channels == nil {
			st.Channels = map[string]model.Channel{}
		}
		c := model.Channel{SentAt: time.Now().UTC()}
		if err != nil {
			c = model.Channel{SentAt: st.Channels[id].SentAt, Error: err.Error()}
		}
		st.Channels[id] = c
		return nil
	}) {
		return
	}
	if err != nil {
		slog.Warn("essai de notification refusé", "canal", id, "erreur", err)
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// telegramChats liste les conversations où le bot de l'utilisateur a reçu un
// message, pour lui éviter de chercher un identifiant.
func (s *Server) telegramChats(w http.ResponseWriter, r *http.Request) {
	token := s.Engine.Settings().Telegram.Token
	if token == "" {
		fail(w, http.StatusBadRequest, "enregistrez d'abord le jeton de votre bot")
		return
	}
	list, err := s.Engine.Sender.TelegramChats(r.Context(), token)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if list == nil {
		list = []notify.Chat{}
	}
	reply(w, list)
}

// passwordRange relaie le début de l'empreinte d'un mot de passe. Le mot de passe
// lui-même ne quitte jamais le navigateur.
func (s *Server) passwordRange(w http.ResponseWriter, r *http.Request) {
	raw, err := s.Engine.HIBP.PasswordRange(r.Context(), r.PathValue("prefix"))
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(raw)
}

func (s *Server) setAutostart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Enabled bool }
	if !read(w, r, &in) {
		return
	}
	if s.Autostart == nil || !s.Autostart.Available() {
		fail(w, http.StatusNotImplemented, "le lancement automatique n'est pas disponible ici")
		return
	}
	if err := s.Autostart.Set(in.Enabled); err != nil {
		slog.Error("lancement automatique non modifié", "erreur", err)
		fail(w, http.StatusInternalServerError, "ce réglage n'a pas pu être modifié : "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getLog(w http.ResponseWriter, _ *http.Request) {
	if s.Log == nil {
		fail(w, http.StatusNotFound, "aucun journal disponible")
		return
	}
	raw, err := s.Log()
	if err != nil {
		fail(w, http.StatusInternalServerError, "le journal est illisible")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="vigifuite-journal.txt"`)
	_, _ = w.Write(raw)
}

// reset efface toutes les données de l'utilisateur. Le cache des sources, qui ne
// contient que des informations publiques, est conservé.
func (s *Server) reset(w http.ResponseWriter, _ *http.Request) {
	if err := s.Store.Reset(); err != nil {
		unsaved(w, err)
		return
	}
	s.phone.close()
	slog.Info("données effacées à la demande de l'utilisateur")
	s.Engine.SourcesChanged()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) quit(w http.ResponseWriter, _ *http.Request) {
	if s.Quit == nil {
		fail(w, http.StatusNotImplemented, "arrêtez VigiFuite depuis l'outil qui l'a lancé (Docker, par exemple)")
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go s.Quit()
}

// settingsInput décrit une modification partielle des réglages. Un champ absent
// n'est pas modifié ; un secret vide est effacé.
type settingsInput struct {
	Paused   *bool
	Interval *int
	Source   *struct {
		ID      string
		Enabled bool
	}
	NotifyFrom    *model.Level
	ConfirmedOnly *bool
	Discreet      *bool
	Welcomed      *bool
	Desktop       *bool
	Discord       *webhookInput
	Slack         *webhookInput
	Telegram      *struct {
		Enabled *bool
		Token   *string
		ChatID  *string
	}
	Mail *struct {
		Enabled  *bool
		Host     *string
		Port     *int
		Username *string
		Password *string
		From     *string
		To       *string
	}
	HIBPKey    *string
	SendEmails *bool
}

type webhookInput struct {
	Enabled *bool
	URL     *string
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func (in *webhookInput) apply(w *model.Webhook) {
	if in == nil {
		return
	}
	set(&w.URL, in.URL)
	set(&w.Enabled, in.Enabled)
	if in.URL != nil && *in.URL == "" {
		w.Enabled = false
	}
}

func (in *settingsInput) apply(c *model.Settings) {
	set(&c.Paused, in.Paused)
	set(&c.Interval, in.Interval)
	set(&c.NotifyFrom, in.NotifyFrom)
	set(&c.ConfirmedOnly, in.ConfirmedOnly)
	set(&c.Discreet, in.Discreet)
	set(&c.Welcomed, in.Welcomed)
	set(&c.Desktop, in.Desktop)
	set(&c.HIBPKey, in.HIBPKey)
	set(&c.SendEmails, in.SendEmails)
	in.Discord.apply(&c.Discord)
	in.Slack.apply(&c.Slack)
	if src := in.Source; src != nil {
		c.SourcesOff = slices.DeleteFunc(c.SourcesOff, func(id string) bool { return id == src.ID })
		if !src.Enabled {
			c.SourcesOff = append(c.SourcesOff, src.ID)
		}
	}
	if t := in.Telegram; t != nil {
		if t.Token != nil && *t.Token != c.Telegram.Token {
			c.Telegram.ChatID, c.Telegram.Enabled = "", false // un autre bot a d'autres conversations
		}
		set(&c.Telegram.Token, t.Token)
		set(&c.Telegram.ChatID, t.ChatID)
		set(&c.Telegram.Enabled, t.Enabled)
	}
	if m := in.Mail; m != nil {
		set(&c.Mail.Host, m.Host)
		set(&c.Mail.Port, m.Port)
		set(&c.Mail.Username, m.Username)
		set(&c.Mail.Password, m.Password)
		set(&c.Mail.From, m.From)
		set(&c.Mail.To, m.To)
		set(&c.Mail.Enabled, m.Enabled)
	}
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsInput
	if !read(w, r, &in) {
		return
	}
	if in.Source != nil && !slices.ContainsFunc(s.Engine.Sources.Status(func(string) bool { return true }), func(src sources.Status) bool { return src.ID == in.Source.ID }) {
		fail(w, http.StatusBadRequest, "source inconnue")
		return
	}
	var before, after model.Settings
	if !s.update(w, func(st *model.State) error {
		before = st.Settings
		in.apply(&st.Settings)
		if err := st.Settings.Validate(); err != nil {
			return err
		}
		if t := st.Settings.Telegram; t.Enabled && t.ChatID == "" {
			return errors.New("choisissez la conversation Telegram avant d'activer ce canal")
		}
		if before.HIBPKey != st.Settings.HIBPKey { // les résultats dépendent de la clé
			st.Account, st.Emails = model.Account{}, nil
		}
		after = st.Settings
		return nil
	}) {
		return
	}
	switch {
	case in.Source != nil:
		s.Engine.SourcesChanged()
	case before.HIBPKey != after.HIBPKey && after.HIBPKey != "",
		after.SendEmails && !before.SendEmails,
		before.Paused && !after.Paused:
		s.Engine.CheckNow()
	case before.Interval != after.Interval:
		s.Engine.Reschedule()
	}
	if before.HIBPKey != after.HIBPKey || before.Welcomed != after.Welcomed {
		s.evaluate()
	}
	w.WriteHeader(http.StatusNoContent)
}
