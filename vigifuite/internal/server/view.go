package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"vigifuite/internal/alerts"
	"vigifuite/internal/catalog"
	"vigifuite/internal/links"
	"vigifuite/internal/match"
	"vigifuite/internal/model"
	"vigifuite/internal/monitor"
	"vigifuite/internal/notify"
	"vigifuite/internal/risk"
	"vigifuite/internal/sources"
)

// Les structures ci-dessous décrivent ce que reçoit l'interface. Les secrets
// (clé, webhooks, mots de passe) n'y figurent jamais : seule leur présence est
// indiquée.

type stateView struct {
	Monitor  monitor.Status   `json:"monitor"`
	Services []serviceView    `json:"services"`
	Alerts   []alertView      `json:"alerts"`
	Sources  []sources.Status `json:"sources"`
	Settings settingsView     `json:"settings"`
	Phone    phoneView        `json:"phone"`
	About    aboutView        `json:"about"`
}

type serviceView struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Domain string      `json:"domain,omitempty"`
	Email  string      `json:"email,omitempty"`
	Since  time.Time   `json:"since"`
	Level  model.Level `json:"level"` // gravité de ses alertes à traiter
	Open   int         `json:"open"`  // nombre d'alertes à traiter
	Links  links.Set   `json:"links"`
	Custom model.Links `json:"custom"`          // liens choisis par l'utilisateur
	Vague  bool        `json:"vague,omitempty"` // sans site et au nom trop général : impossible à surveiller
}

type alertView struct {
	ID         string       `json:"id"`
	ServiceID  string       `json:"serviceId,omitempty"`
	Subject    string       `json:"subject"`
	Email      string       `json:"email,omitempty"`
	Past       bool         `json:"past"`
	Status     model.Status `json:"status"`
	Auto       bool         `json:"auto"`
	Level      model.Level  `json:"level"`
	Trust      model.Trust  `json:"trust"`
	TrustLabel string       `json:"trustLabel"`
	Leaks      int          `json:"leaks"`           // nombre de fuites réunies dans l'alerte
	Date       time.Time    `json:"date,omitzero"`   // date de la plus récente
	Exact      bool         `json:"exact,omitempty"` // faux : seule la date de publication est connue
	DetectedAt time.Time    `json:"detectedAt"`
	ClosedAt   time.Time    `json:"closedAt,omitzero"`
	Data       []dataView   `json:"data"`
	Records    int64        `json:"records,omitempty"`
	Found      bool         `json:"found,omitempty"`  // l'adresse de l'utilisateur figure dans la fuite
	Absent     bool         `json:"absent,omitempty"` // elle n'y figure pas
	Reports    []reportView `json:"reports"`
	Steps      []stepView   `json:"steps"`
	Links      links.Set    `json:"links"`
}

type dataView struct {
	Label string      `json:"label"`
	Level model.Level `json:"level"`
}

type reportView struct {
	Source     string         `json:"source"`
	Kind       model.Kind     `json:"kind"`
	Lang       string         `json:"lang,omitempty"`
	Title      string         `json:"title"`
	URL        string         `json:"url,omitempty"`
	Date       time.Time      `json:"date,omitzero"`
	Published  time.Time      `json:"published,omitzero"`
	Data       []dataView     `json:"data,omitempty"`
	Records    int64          `json:"records,omitempty"`
	Summary    string         `json:"summary,omitempty"`
	TrustLabel string         `json:"trustLabel"`
	Sensitive  bool           `json:"sensitive,omitempty"`
	Stealer    bool           `json:"stealer,omitempty"`
	Exposure   model.Exposure `json:"exposure,omitempty"`
}

type stepView struct {
	risk.Step
	DoneAt time.Time `json:"doneAt,omitzero"`
}

type settingsView struct {
	Paused        bool        `json:"paused"`
	Interval      int         `json:"interval"`
	NotifyFrom    model.Level `json:"notifyFrom"`
	ConfirmedOnly bool        `json:"confirmedOnly"`
	Discreet      bool        `json:"discreet"`
	Welcomed      bool        `json:"welcomed"`
	HIBP          hibpView    `json:"hibp"`
	Channels      []channel   `json:"channels"`
	Locked        []string    `json:"locked"` // réglages imposés par l'environnement
}

type hibpView struct {
	Key        bool          `json:"key"` // une clé est enregistrée
	SendEmails bool          `json:"sendEmails"`
	Account    model.Account `json:"account"`
	Checked    int           `json:"checked"` // adresses recherchées avec succès
	Error      string        `json:"error,omitempty"`
}

type channel struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Available bool      `json:"available"`
	Enabled   bool      `json:"enabled"`
	Ready     bool      `json:"ready"` // le secret nécessaire est enregistré
	SentAt    time.Time `json:"sentAt,omitzero"`
	Error     string    `json:"error,omitempty"`
	Pending   int       `json:"pending,omitempty"` // messages en attente d'un nouvel essai

	ChatID   string `json:"chatId,omitempty"` // Telegram
	Host     string `json:"host,omitempty"`   // e-mail
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
}

type aboutView struct {
	Version    string           `json:"version"`
	Protection string           `json:"protection"`
	Catalog    int              `json:"catalog"` // nombre de services connus
	Generated  string           `json:"generated"`
	Origins    []catalog.Origin `json:"origins"`
	Password   bool             `json:"password"` // l'accès est protégé par mot de passe
	Quit       bool             `json:"quit"`     // l'application peut être arrêtée d'ici
	Autostart  *bool            `json:"autostart,omitempty"`
}

// getState renvoie tout ce qu'affiche l'interface. Une empreinte évite de
// renvoyer un contenu que le navigateur possède déjà.
func (s *Server) getState(d *door) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := json.Marshal(s.view(d, r))
		if err != nil {
			fail(w, http.StatusInternalServerError, "erreur interne")
			return
		}
		sum := sha256.Sum256(raw)
		tag := `"` + hex.EncodeToString(sum[:12]) + `"`
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(raw)
	}
}

func (s *Server) view(d *door, r *http.Request) stateView {
	set := s.Engine.Settings()
	v := stateView{
		Monitor: s.Engine.Status(), Sources: s.Engine.Sources.Status(set.SourceEnabled),
		Services: []serviceView{}, Alerts: []alertView{}, Phone: s.viewPhone(d, r), About: s.about(d),
	}
	s.Store.View(func(st *model.State) {
		sets := map[string]links.Set{}
		index := map[string]int{}
		for _, svc := range st.Services {
			l := links.Resolve(svc, s.Catalog)
			sets[svc.ID], index[svc.ID] = l, len(v.Services)
			v.Services = append(v.Services, serviceView{
				ID: svc.ID, Name: svc.Name, Domain: svc.Domain, Email: svc.Email, Since: svc.Since, Links: l, Custom: svc.Links,
				Vague: s.vague(svc),
			})
		}
		for i := range st.Alerts {
			a := s.alert(&st.Alerts[i], sets)
			v.Alerts = append(v.Alerts, a)
			if j, ok := index[a.ServiceID]; ok && a.Status == model.StatusOpen {
				v.Services[j].Open++
				v.Services[j].Level = max(v.Services[j].Level, a.Level)
			}
		}
		v.Settings = s.settings(&set, st)
	})
	return v
}

func (s *Server) vague(svc model.Service) bool {
	return match.NewTarget(svc, s.Catalog.Find(svc.Domain, svc.Name)).Vague()
}

func (s *Server) alert(a *model.Alert, sets map[string]links.Set) alertView {
	sum := alerts.Summarize(a)
	v := alertView{
		ID: a.ID, ServiceID: a.ServiceID, Subject: a.Subject, Email: a.Email, Past: a.Past, Status: a.Status, Auto: a.Auto,
		Level: risk.AlertLevel(a), Trust: a.Trust(), TrustLabel: a.Trust().Label(), Leaks: sum.Leaks, Date: sum.Date, Exact: sum.Exact, DetectedAt: a.DetectedAt, ClosedAt: a.ClosedAt,
		Data: describe(risk.Data(a)), Reports: []reportView{}, Steps: []stepView{},
	}
	domain := ""
	absent := 0
	for _, r := range a.Reports {
		v.Records = max(v.Records, r.Records)
		v.Found = v.Found || r.Exposure == model.ExposureFound
		if r.Exposure == model.ExposureAbsent {
			absent++
		}
		if domain == "" {
			domain = r.Domain
		}
		v.Reports = append(v.Reports, reportView{
			Source: r.Source, Kind: r.Kind, Lang: r.Lang, Title: r.Title, URL: r.URL, Date: r.Date, Published: r.Published,
			Data: describe(r.Data), Records: r.Records, Summary: r.Summary, TrustLabel: r.Trust.Label(),
			Sensitive: r.Sensitive, Stealer: r.Stealer, Exposure: r.Exposure,
		})
	}
	v.Absent = len(a.Reports) > 0 && absent == len(a.Reports)
	slices.SortStableFunc(v.Reports, func(x, y reportView) int { return y.when().Compare(x.when()) })
	var ok bool
	if v.Links, ok = sets[a.ServiceID]; !ok {
		// Fuite trouvée grâce à l'adresse e-mail, sur un service non surveillé.
		v.Links = links.Resolve(model.Service{Name: a.Subject, Domain: domain}, s.Catalog)
	}
	for _, step := range alerts.Steps(a) {
		if step.Action == links.Deletion && v.Links.Deletion.Difficulty == links.Impossible && a.Done[step.ID].IsZero() {
			continue // inutile de proposer ce que le service ne permet pas
		}
		v.Steps = append(v.Steps, stepView{Step: step, DoneAt: a.Done[step.ID]})
	}
	return v
}

func (r reportView) when() time.Time {
	if !r.Date.IsZero() {
		return r.Date
	}
	return r.Published
}

func describe(ids []string) []dataView {
	out := []dataView{}
	for _, c := range risk.Describe(ids) {
		out = append(out, dataView{c.Label, c.Level})
	}
	return out
}

func (s *Server) settings(set *model.Settings, st *model.State) settingsView {
	v := settingsView{
		Paused: set.Paused, Interval: set.Interval, NotifyFrom: set.NotifyFrom, ConfirmedOnly: set.ConfirmedOnly,
		Discreet: set.Discreet, Welcomed: set.Welcomed, Locked: append([]string{}, s.Locked...),
		HIBP: hibpView{Key: set.HIBPKey != "", SendEmails: set.SendEmails, Account: st.Account},
	}
	for _, c := range st.Emails {
		if c.Error == "" {
			v.HIBP.Checked++
		} else {
			v.HIBP.Error = c.Error
		}
	}
	for _, c := range []channel{
		{ID: notify.Desktop, Available: notify.DesktopAvailable(), Enabled: set.Desktop, Ready: true},
		{ID: notify.Discord, Available: true, Enabled: set.Discord.Enabled, Ready: set.Discord.URL != ""},
		{ID: notify.Slack, Available: true, Enabled: set.Slack.Enabled, Ready: set.Slack.URL != ""},
		{ID: notify.Telegram, Available: true, Enabled: set.Telegram.Enabled, Ready: set.Telegram.Token != "", ChatID: set.Telegram.ChatID},
		{ID: notify.Mail, Available: true, Enabled: set.Mail.Enabled, Ready: set.Mail.Password != "", Host: set.Mail.Host, Port: set.Mail.Port,
			Username: set.Mail.Username, From: set.Mail.From, To: set.Mail.To},
	} {
		c.Name = notify.Names[c.ID]
		c.SentAt, c.Error = st.Channels[c.ID].SentAt, st.Channels[c.ID].Error
		for _, d := range st.Outbox {
			if d.Channel == c.ID && d.Attempts > 0 {
				c.Pending++
			}
		}
		v.Channels = append(v.Channels, c)
	}
	return v
}

func (s *Server) about(d *door) aboutView {
	v := aboutView{
		Version: s.Version, Protection: s.Protection, Catalog: s.Catalog.Size(), Generated: s.Catalog.Generated(),
		Origins: s.Catalog.Origins(), Password: d.sessions != nil, Quit: s.Quit != nil && !d.phone,
	}
	if s.Autostart != nil && s.Autostart.Available() && !d.phone {
		on := s.Autostart.Enabled()
		v.Autostart = &on
	}
	return v
}

// getNews renvoie les fuites publiées récemment, quel que soit le service.
func (s *Server) getNews(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		reportView
		Domain string      `json:"domain,omitempty"`
		Level  model.Level `json:"level"`
	}
	out := []item{}
	for _, in := range s.Engine.Recent(200) {
		out = append(out, item{
			reportView: reportView{Source: in.Source, Kind: in.Kind, Lang: in.Lang, Title: in.Title, URL: in.URL, Date: in.Date, Published: in.Published,
				Data: describe(in.Data), Records: in.Records, Summary: in.Summary, TrustLabel: in.Trust.Label()},
			Domain: in.Domain, Level: risk.Level(in.Data),
		})
	}
	reply(w, out)
}
