package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/fetch"
	"vigifuite/internal/hibp"
	"vigifuite/internal/links"
	"vigifuite/internal/model"
	"vigifuite/internal/monitor"
	"vigifuite/internal/notify"
	"vigifuite/internal/sources"
	"vigifuite/internal/store"
	"vigifuite/internal/vault"
)

type app struct {
	*testing.T
	srv    *Server
	h      http.Handler
	cookie *http.Cookie
}

// launch prépare l'application avec une fuite fictive déjà en cache.
func launch(t *testing.T, tune func(*Server)) *app {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	v, err := vault.Open(vault.Options{Dir: dir})
	must(err)
	st, err := store.Open(v)
	must(err)
	cat, err := catalog.Open()
	must(err)
	old := time.Now().AddDate(-2, 0, 0)
	raw, _ := json.Marshal([]model.Incident{{
		Source: "hibp", Kind: model.KindDatabase, Ref: "Tartempion", Title: "Tartempion", Domain: "tartempion.fr",
		Date: old, Published: old, Data: []string{"Passwords", "Email addresses"}, Records: 1200, URL: "https://exemple.fr/fuite", Trust: model.TrustConfirmed,
	}, {
		Source: "hibp", Kind: model.KindDatabase, Ref: "Boutique", Title: "Boutique", Domain: "boutique.example",
		Published: time.Now().AddDate(0, 0, -10), Data: []string{"Email addresses"}, Trust: model.TrustConfirmed,
	}})
	cache := filepath.Join(dir, "cache")
	must(os.MkdirAll(cache, 0o700))
	must(os.WriteFile(filepath.Join(cache, "hibp.json"), raw, 0o600))
	client := fetch.New("Test/1", 0)
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/range/") {
			_, _ = io.WriteString(w, "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n")
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(outside.Close)
	m, err := sources.NewManager(cache, client, sources.All(func(id string) string { return outside.URL + "/" + id }))
	must(err)
	e := &monitor.Engine{
		Store: st, Sources: m, Catalog: cat, Sender: &notify.Sender{HTTP: client},
		HIBP: &hibp.Client{HTTP: client, API: outside.URL, Passwords: outside.URL},
	}
	e.Init()
	s := &Server{
		Store: st, Engine: e, Catalog: cat, Links: links.NewChecker("Test/1", false), Version: "essai",
		Web: fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>VigiFuite</title>")}},
	}
	if tune != nil {
		tune(s)
	}
	return &app{T: t, srv: s, h: s.Handler()}
}

func (a *app) call(method, path, body string, header ...string) *httptest.ResponseRecorder {
	a.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if a.cookie != nil {
		r.AddCookie(a.cookie)
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
			continue
		}
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	return w
}

func (a *app) want(code int, method, path, body string, header ...string) *httptest.ResponseRecorder {
	a.Helper()
	w := a.call(method, path, body, header...)
	if w.Code != code {
		a.Fatalf("%s %s : code %d, attendu %d (%s)", method, path, w.Code, code, w.Body)
	}
	return w
}

func (a *app) state() (v stateView) {
	a.Helper()
	if err := json.Unmarshal(a.want(200, "GET", "/api/state", "").Body.Bytes(), &v); err != nil {
		a.Fatal(err)
	}
	return v
}

func TestAutresSitesRefuses(t *testing.T) {
	a := launch(t, nil)
	for _, host := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787", "LOCALHOST"} {
		a.want(200, "GET", "/api/state", "", "Host", host)
	}
	for _, host := range []string{"pirate.example", "pirate.example:8787", "127.0.0.1.pirate.example", "localhost.pirate.example", "192.168.1.20:8787", ""} {
		a.want(403, "GET", "/api/state", "", "Host", host)
	}
	a.want(403, "GET", "/api/state", "", "Sec-Fetch-Site", "cross-site")
	a.want(403, "GET", "/api/export?format=csv", "", "Sec-Fetch-Site", "same-site")
	a.want(403, "POST", "/api/services", `{"name":"X"}`, "Sec-Fetch-Site", "cross-site")
	a.want(403, "POST", "/api/services", `{"name":"X"}`, "Origin", "https://pirate.example")
	a.want(415, "POST", "/api/services", `{"name":"X"}`, "Content-Type", "text/plain")
	if n := len(a.state().Services); n != 0 {
		t.Fatalf("%d service(s) ajouté(s) par un autre site", n)
	}
	csp := a.want(200, "GET", "/", "").Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
		t.Errorf("politique de sécurité trop faible : %s", csp)
	}
}

func TestAccesReseauAvecMotDePasse(t *testing.T) {
	a := launch(t, func(s *Server) { s.Hosts, s.Password = []string{"nas.local"}, "une phrase secrète" })
	a.want(200, "GET", "/", "", "Host", "nas.local:8787")
	a.want(200, "GET", "/api/health", "")
	a.want(401, "GET", "/api/state", "", "Host", "nas.local:8787")
	a.want(401, "GET", "/api/state", "", "Cookie", "vigifuite=")
	a.want(401, "GET", "/api/export", "")

	w := a.want(204, "POST", "/api/login", `{"password":"une phrase secrète"}`)
	a.cookie = w.Result().Cookies()[0]
	if !a.cookie.HttpOnly || a.cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie mal protégé : %+v", a.cookie)
	}
	a.want(200, "GET", "/api/state", "")
	a.want(204, "POST", "/api/logout", "")
	a.want(401, "GET", "/api/state", "")

	for range 5 {
		a.want(401, "POST", "/api/login", `{"password":"essai"}`)
	}
	a.want(429, "POST", "/api/login", `{"password":"une phrase secrète"}`)
}

func TestSecretsJamaisRenvoyes(t *testing.T) {
	a := launch(t, nil)
	secrets := []string{"0123456789abcdef0123456789abcdef", "JETONDISCORD", "JETONSLACK", "123456789:AAEabcdefghijklmnopqrstuvwxyz", "motdepassesmtp"}
	a.want(204, "PATCH", "/api/settings", `{
		"hibpKey":"`+secrets[0]+`",
		"discord":{"url":"https://discord.com/api/webhooks/1/`+secrets[1]+`","enabled":true},
		"slack":{"url":"https://hooks.slack.com/services/`+secrets[2]+`"},
		"telegram":{"token":"`+secrets[3]+`"},
		"mail":{"host":"smtp.exemple.fr","to":"alice@exemple.fr","password":"`+secrets[4]+`"}}`)
	body := a.want(200, "GET", "/api/state", "").Body.String()
	for _, s := range secrets {
		if strings.Contains(body, s) {
			t.Errorf("un secret est renvoyé à l'interface : %s", s)
		}
	}
	v := a.state().Settings
	if !v.HIBP.Key || !v.Channels[1].Enabled || !v.Channels[2].Ready || v.Channels[2].Enabled || v.Channels[4].Port != 587 {
		t.Errorf("présence des secrets mal indiquée : %+v", v)
	}
	// Modifier un réglage ne touche pas aux secrets ; un secret vide est effacé.
	a.want(204, "PATCH", "/api/settings", `{"discord":{"enabled":false},"interval":120}`)
	if v := a.state().Settings; !v.Channels[1].Ready || v.Channels[1].Enabled || v.Interval != 120 {
		t.Errorf("modification partielle : %+v", v)
	}
	a.want(204, "PATCH", "/api/settings", `{"hibpKey":"","discord":{"url":""}}`)
	if v := a.state().Settings; v.HIBP.Key || v.Channels[1].Ready {
		t.Errorf("secrets non effacés : %+v", v)
	}
	a.want(400, "PATCH", "/api/settings", `{"discord":{"url":"https://pirate.example/api/webhooks/1"}}`)
	a.want(400, "PATCH", "/api/settings", `{"source":{"id":"inconnue","enabled":false}}`)
	a.want(400, "PATCH", "/api/settings", `{"telegram":{"enabled":true}}`)
}

func TestGestionDesServices(t *testing.T) {
	a := launch(t, nil)
	a.want(201, "POST", "/api/services", `{"name":"Tartempion","domain":"https://www.tartempion.fr/compte","email":"alice@exemple.fr"}`)
	a.want(409, "POST", "/api/services", `{"domain":"tartempion.fr","email":"alice@exemple.fr"}`)
	a.want(400, "POST", "/api/services", `{"name":" "}`)
	a.want(400, "POST", "/api/services", `{"name":"X","domain":"pas un site"}`)

	v := a.state()
	if len(v.Services) != 1 || v.Services[0].Domain != "tartempion.fr" || v.Services[0].Open != 1 || v.Services[0].Level != model.LevelHigh {
		t.Fatalf("la fuite connue doit apparaître dès l'ajout : %+v", v.Services)
	}
	id := v.Services[0].ID
	a.want(204, "PUT", "/api/services/"+id, `{"name":"Tartempion","domain":"tartempion.fr","links":{"password":"https://tartempion.fr/mdp"}}`)
	if s := a.state().Services[0]; s.Email != "" || s.Links.Password.Source != links.FromUser {
		t.Fatalf("modification non appliquée : %+v", s)
	}
	a.want(400, "PUT", "/api/services/"+id, `{"name":"T","domain":"tartempion.fr","links":{"password":"javascript:alert(1)"}}`)
	a.want(204, "DELETE", "/api/services/"+id, "")
	a.want(404, "DELETE", "/api/services/"+id, "")
	if v := a.state(); len(v.Services)+len(v.Alerts) != 0 {
		t.Fatalf("la suppression doit emporter les alertes : %+v", v)
	}

	// Un nom connu suffit : le site est retrouvé dans le catalogue.
	a.want(201, "POST", "/api/services", `{"name":"netflix"}`)
	a.want(201, "POST", "/api/services", `{"name":"exemple.fr"}`)
	if body := a.want(201, "POST", "/api/services", `{"name":"Banque"}`).Body.String(); !strings.Contains(body, `"vague":true`) {
		t.Errorf("un nom trop général doit être signalé : %s", body)
	}
	for _, s := range a.state().Services {
		if s.Vague != (s.Name == "Banque") {
			t.Errorf("%s : Vague = %v", s.Name, s.Vague)
		}
		if s.Vague {
			a.want(204, "DELETE", "/api/services/"+s.ID, "")
		}
	}
	a.want(201, "POST", "/api/services", `{"domain":"github.com"}`)
	if s := a.state().Services; s[0].Domain != "netflix.com" || s[0].Name != "Netflix" || s[1].Domain != "exemple.fr" || s[2].Name != "GitHub" {
		t.Fatalf("saisie non complétée : %+v", s)
	}
}

func TestSuiviDuneAlerte(t *testing.T) {
	a := launch(t, nil)
	a.want(201, "POST", "/api/services", `{"domain":"tartempion.fr"}`)
	al := a.state().Alerts[0]
	if !al.Past || al.Records != 1200 || al.Data[0].Label != "Mots de passe" || al.Reports[0].URL == "" || len(al.Steps) < 4 {
		t.Fatalf("détail incomplet : %+v", al)
	}
	path := "/api/alerts/" + al.ID
	for _, s := range al.Steps {
		if !s.Optional {
			a.want(204, "PUT", path+"/steps/"+s.ID, `{"done":true}`)
		}
	}
	if al := a.state().Alerts[0]; al.Status != model.StatusResolved || al.Steps[0].DoneAt.IsZero() {
		t.Fatalf("l'alerte doit se classer quand tout est fait : %+v", al)
	}
	a.want(204, "PUT", path+"/steps/password", `{"done":false}`)
	if al := a.state().Alerts[0]; al.Status != model.StatusOpen {
		t.Fatal("décocher une étape doit rouvrir l'alerte")
	}
	a.want(204, "PUT", path+"/status", `{"status":"ignored"}`)
	if s := a.state().Services[0]; s.Open != 0 || s.Level != model.LevelNone {
		t.Fatalf("une alerte écartée ne compte plus : %+v", s)
	}
	a.want(400, "PUT", path+"/status", `{"status":"autre"}`)
	a.want(400, "PUT", path+"/steps/inconnue", `{"done":true}`)
	a.want(404, "PUT", "/api/alerts/inconnue/status", `{"status":"open"}`)
}

func TestSuppressionImpossible(t *testing.T) {
	a := launch(t, func(s *Server) {
		s.Catalog = catalog.New(catalog.Dataset{Records: []catalog.Record{{
			Name: "Tartempion", Domains: []string{"tartempion.fr"}, Deletion: &catalog.Deletion{Difficulty: "impossible"},
		}}})
	})
	proposed := func() bool {
		return slices.ContainsFunc(a.state().Alerts[0].Steps, func(s stepView) bool { return s.Action == links.Deletion })
	}
	a.want(201, "POST", "/api/services", `{"domain":"tartempion.fr"}`)
	if proposed() {
		t.Error("une suppression impossible ne doit pas être proposée")
	}
	a.want(204, "PUT", "/api/services/"+a.state().Services[0].ID, `{"name":"Tartempion","domain":"tartempion.fr","links":{"deletion":"https://tartempion.fr/supprimer"}}`)
	if !proposed() {
		t.Error("un lien trouvé par l'utilisateur doit être proposé")
	}
}

func TestImportExport(t *testing.T) {
	a := launch(t, nil)
	w := a.want(200, "POST", "/api/import", `{"services":[{"name":"Netflix"},{"name":"Netflix","domain":"netflix.com"},{"name":"X","domain":"n'importe quoi"},{"name":"Tartempion","domain":"tartempion.fr","email":"alice@exemple.fr"}]}`)
	var res model.ImportResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Added != 2 || res.Duplicates != 1 || len(res.Rejected) != 1 {
		t.Fatalf("import : %+v, %v", res, err)
	}
	for _, path := range []string{"/api/export?format=csv", "/api/export?format=json"} {
		w := a.want(200, "GET", path, "")
		if b := w.Body.String(); strings.Contains(b, "alice") || !strings.Contains(b, "tartempion.fr") || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
			t.Errorf("%s : %s", path, b)
		}
		if !strings.Contains(a.want(200, "GET", path+"&emails=1", "").Body.String(), "alice@exemple.fr") {
			t.Errorf("%s : adresses demandées mais absentes", path)
		}
	}
	// Un navigateur enregistre l'adresse de la page de connexion.
	a.want(200, "POST", "/api/import", `{"services":[{"domain":"accounts.google.com"},{"name":"Mon site","domain":"alice.github.io"}]}`)
	sites := map[string]string{}
	for _, svc := range a.state().Services {
		sites[svc.Domain] = svc.Name
	}
	if sites["google.com"] != "Google" || sites["alice.github.io"] != "Mon site" {
		t.Errorf("sites importés : %v", sites)
	}
	a.want(204, "POST", "/api/reset", "")
	if v := a.state(); len(v.Services)+len(v.Alerts) != 0 {
		t.Fatal("les données doivent être effacées")
	}
}

func TestReponsesEconomes(t *testing.T) {
	a := launch(t, nil)
	tag := a.want(200, "GET", "/api/state", "").Header().Get("ETag")
	a.want(304, "GET", "/api/state", "", "If-None-Match", tag)
	a.want(201, "POST", "/api/services", `{"name":"Netflix"}`)
	a.want(200, "GET", "/api/state", "", "If-None-Match", tag)

	if b := a.want(200, "GET", "/api/catalog?q=netfl", "").Body.String(); !strings.Contains(b, "netflix.com") {
		t.Errorf("suggestions : %s", b)
	}
	if b := a.want(200, "GET", "/api/passwords/21BD1", "").Body.String(); !strings.Contains(b, "0018A45C") {
		t.Errorf("mot de passe : %s", b)
	}
	a.want(502, "GET", "/api/passwords/azertyuiop", "")
	if b := a.want(200, "GET", "/api/news", "").Body.String(); !strings.Contains(b, "Boutique") || strings.Contains(b, "Tartempion") {
		t.Errorf("actualité : %s", b)
	}
	a.want(501, "POST", "/api/quit", "")
	a.want(501, "PUT", "/api/autostart", `{"enabled":true}`)
	a.want(404, "GET", "/api/inconnue", "")
	a.want(413, "POST", "/api/import", `{"services":[{"name":"`+strings.Repeat("x", maxBody)+`"}]}`)
}

func TestMessagesLisibles(t *testing.T) {
	for in, want := range map[string]string{"élément absent": "Élément absent.", "Déjà fait !": "Déjà fait !", "": "", "voir (ici)": "Voir (ici)"} {
		if got := sentence(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}
