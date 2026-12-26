package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"vigifuite/internal/lan"
	"vigifuite/internal/model"
)

const secret = "trois petits chats"

func init() { iterations = 1000 } // un calcul lent n'apporte rien aux tests

// direct ignore un éventuel serveur mandataire : le réseau local n'en a pas besoin.
var direct = &http.Client{Transport: &http.Transport{}}

// device est un téléphone. Il passe par le vrai port, ouvert sur le réseau.
type device struct {
	*app
	url    string
	cookie *http.Cookie
}

func (a *app) device() *device {
	a.Helper()
	port, failure := a.srv.phone.status()
	if port == 0 {
		a.Fatalf("accès fermé : %s", failure)
	}
	return &device{app: a, url: fmt.Sprintf("http://127.0.0.1:%d", port)}
}

func (d *device) want(code int, method, path, body string, header ...string) string {
	d.Helper()
	r, err := http.NewRequest(method, d.url+path, strings.NewReader(body))
	if err != nil {
		d.Fatal(err)
	}
	r.Header.Set("Origin", d.url)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if d.cookie != nil {
		r.AddCookie(d.cookie)
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
			continue
		}
		r.Header.Set(header[i], header[i+1])
	}
	res, err := direct.Do(r)
	if err != nil {
		d.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != code {
		d.Fatalf("téléphone, %s %s : code %d, attendu %d (%s)", method, path, res.StatusCode, code, raw)
	}
	for _, c := range res.Cookies() {
		d.cookie = c
	}
	return string(raw)
}

// restart relance l'application avec les mêmes données.
func (a *app) restart(tune func(*Server)) *app {
	a.Helper()
	a.srv.Close()
	old := a.srv
	s := &Server{Store: old.Store, Engine: old.Engine, Catalog: old.Catalog, Web: old.Web, PhoneAccess: old.PhoneAccess, Password: old.Password}
	if tune != nil {
		tune(s)
	}
	s.Resume()
	a.Cleanup(s.Close)
	return &app{T: a.T, srv: s, h: s.Handler()}
}

func withPhone(t *testing.T) *app {
	t.Helper()
	a := launch(t, func(s *Server) { s.PhoneAccess, s.Quit = true, func() {} })
	t.Cleanup(a.srv.Close)
	return a
}

func TestAccesDepuisUnTelephone(t *testing.T) {
	a := withPhone(t)
	if p := a.state().Phone; p.Open || !p.Settable || p.Here || p.Devices != 0 {
		t.Fatalf("l'accès doit être fermé au départ : %+v", p)
	}
	for _, weak := range []string{"", "court", "12345678", "aaaaaaaa", "Azerty123", "motdepasse1"} {
		a.want(400, "PUT", "/api/phone", `{"password":"`+weak+`"}`)
	}
	if port, _ := a.srv.phone.status(); port != 0 {
		t.Fatal("un mot de passe refusé ne doit rien ouvrir")
	}
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)

	phone := a.device()
	phone.want(200, "GET", "/", "")
	phone.want(200, "GET", "/api/health", "")
	if help := phone.want(401, "GET", "/api/state", ""); !strings.Contains(help, "sur votre ordinateur") {
		t.Errorf("aide de connexion : %s", help)
	}
	phone.want(401, "POST", "/api/login", `{"password":"autre chose"}`)
	phone.want(204, "POST", "/api/login", `{"password":"`+secret+`"}`)
	if !phone.cookie.HttpOnly || phone.cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie mal protégé : %+v", phone.cookie)
	}

	// Le téléphone lit et agit, mais ne commande pas l'ordinateur.
	phone.want(201, "POST", "/api/services", `{"domain":"tartempion.fr"}`)
	var v stateView
	if err := json.Unmarshal([]byte(phone.want(200, "GET", "/api/state", "")), &v); err != nil {
		t.Fatal(err)
	}
	if !v.Phone.Here || v.Phone.Settable || len(v.Phone.URLs) != 0 || !v.About.Password || v.About.Quit || len(v.Services) != 1 {
		t.Errorf("vue du téléphone : %+v, %+v", v.Phone, v.About)
	}
	for _, k := range [][2]string{{"PUT", "phone"}, {"DELETE", "phone"}, {"GET", "phone/code.svg"}, {"PUT", "autostart"}, {"POST", "reset"}, {"POST", "quit"}} {
		phone.want(403, k[0], "/api/"+k[1], "")
	}

	// L'interface habituelle n'a pas changé : aucun mot de passe sur l'ordinateur.
	if p := a.state().Phone; !p.Open || p.Devices != 1 || p.Here || a.state().About.Password {
		t.Errorf("vue de l'ordinateur : %+v", p)
	}

	phone.want(204, "POST", "/api/logout", "")
	phone.want(401, "GET", "/api/state", "")
	if n := a.state().Phone.Devices; n != 0 {
		t.Errorf("%d appareil(s) après la déconnexion", n)
	}
}

// L'adresse proposée doit vraiment répondre, sous Windows, macOS et Linux.
func TestAdresseProposee(t *testing.T) {
	a := withPhone(t)
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	urls := a.state().Phone.URLs
	if len(urls) == 0 {
		t.Skip("cette machine n'est reliée à aucun réseau local")
	}
	phone := &device{app: a, url: strings.TrimSuffix(urls[0], "/")}
	phone.want(204, "POST", "/api/login", `{"password":"`+secret+`"}`)
	phone.want(200, "GET", "/api/state", "")
}

// Un site malveillant ouvert sur le téléphone ne doit pas atteindre VigiFuite.
func TestTelephoneAutresSitesRefuses(t *testing.T) {
	a := withPhone(t)
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	phone := a.device()
	port := phone.url[strings.LastIndex(phone.url, ":"):]
	for _, host := range []string{"pirate.example" + port, "localhost" + port, "192.168.1.20" + port, "127.0.0.1:1", "127.0.0.1"} {
		phone.want(403, "GET", "/", "", "Host", host)
	}
	phone.want(403, "POST", "/api/login", `{"password":"`+secret+`"}`, "Origin", "https://pirate.example")
	for range 5 {
		phone.want(401, "POST", "/api/login", `{"password":"essai"}`)
	}
	phone.want(429, "POST", "/api/login", `{"password":"`+secret+`"}`)
}

func TestTelephoneApresUnRedemarrage(t *testing.T) {
	a := withPhone(t)
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	phone := a.device()
	phone.want(204, "POST", "/api/login", `{"password":"`+secret+`"}`)
	a.srv.Store.View(func(st *model.State) {
		raw, _ := json.Marshal(st)
		if len(st.Sessions) != 1 || strings.Contains(string(raw), phone.cookie.Value) || strings.Contains(string(raw), secret) {
			t.Error("ni le mot de passe ni le jeton ne doivent être enregistrés")
		}
	})

	a = a.restart(nil)
	if again := a.device(); again.url != phone.url {
		t.Errorf("l'adresse a changé : %s, puis %s", phone.url, again.url)
	}
	phone.want(200, "GET", "/api/state", "") // toujours connecté

	a.want(204, "PUT", "/api/phone", `{"password":"un autre mot de passe"}`)
	phone.want(401, "GET", "/api/state", "")
	phone.want(204, "POST", "/api/login", `{"password":"un autre mot de passe"}`)

	a.want(204, "DELETE", "/api/phone", "")
	if _, err := direct.Get(phone.url); err == nil {
		t.Error("l'accès répond encore après sa fermeture")
	}
	if a.state().Phone.Open || a.restart(nil).state().Phone.Open {
		t.Error("l'accès doit rester fermé")
	}

	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	if a.device().url != phone.url {
		t.Error("l'adresse doit rester la même après une fermeture")
	}
	a.want(204, "POST", "/api/reset", "")
	if port, _ := a.srv.phone.status(); port != 0 {
		t.Error("effacer les données doit fermer l'accès")
	}
}

// Le mot de passe fixé par la configuration garde aussi les appareils connectés.
func TestSessionsDuServeur(t *testing.T) {
	a := launch(t, func(s *Server) { s.Password = secret })
	a.cookie = a.want(204, "POST", "/api/login", `{"password":"`+secret+`"}`).Result().Cookies()[0]
	b := a.restart(nil)
	b.cookie = a.cookie
	b.want(200, "GET", "/api/state", "")
	c := b.restart(func(s *Server) { s.Password = "un autre mot de passe" })
	c.cookie = a.cookie
	c.want(401, "GET", "/api/state", "")
	b.want(501, "PUT", "/api/phone", `{"password":"`+secret+`"}`)

	// Un appareil oublié depuis un mois doit saisir le mot de passe.
	if err := b.srv.Store.Update(func(st *model.State) error {
		for id := range st.Sessions {
			st.Sessions[id] = time.Now().Add(-time.Minute)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.want(401, "GET", "/api/state", "")
}

func TestCodeQR(t *testing.T) {
	defer func(f func() []netip.Addr) { addresses = f }(addresses)
	addresses = func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("10.0.0.5")}
	}
	a := withPhone(t)
	if urls := a.state().Phone.URLs; len(urls) != 0 {
		t.Fatalf("adresses proposées alors que l'accès est fermé : %v", urls)
	}
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	port, _ := a.srv.phone.status()
	urls := a.state().Phone.URLs
	if !slices.Equal(urls, []string{fmt.Sprintf("http://192.168.1.20:%d/", port), fmt.Sprintf("http://10.0.0.5:%d/", port)}) {
		t.Fatalf("adresses : %v", urls)
	}
	for _, url := range urls {
		if w := a.want(200, "GET", "/api/phone/code.svg?url="+url, ""); w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg") {
			t.Errorf("image attendue : %.80s", w.Body)
		}
	}
	a.want(404, "GET", "/api/phone/code.svg?url=http://pirate.example/", "")
	a.want(404, "GET", "/api/phone/code.svg", "")
}

// Sur un serveur, l'adresse utilisée par l'ordinateur convient au téléphone.
func TestCodeQRDuServeur(t *testing.T) {
	a := launch(t, func(s *Server) { s.Hosts, s.Password = []string{"nas.local"}, secret })
	a.cookie = a.want(204, "POST", "/api/login", `{"password":"`+secret+`"}`).Result().Cookies()[0]
	see := func(header ...string) phoneView {
		var v stateView
		if err := json.Unmarshal(a.want(200, "GET", "/api/state", "", header...).Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v.Phone
	}
	if p := see(); p.Open || p.Settable {
		t.Errorf("ouvert depuis le serveur lui-même : %+v", p)
	}
	if p := see("Host", "nas.local:8787"); !p.Open || p.Settable || p.Devices != 1 || !slices.Equal(p.URLs, []string{"http://nas.local:8787/"}) {
		t.Errorf("ouvert par le réseau : %+v", p)
	}
	if p := see("Host", "nas.local", "X-Forwarded-Proto", "https"); !slices.Equal(p.URLs, []string{"https://nas.local/"}) {
		t.Errorf("derrière un serveur mandataire : %+v", p)
	}
	a.want(200, "GET", "/api/phone/code.svg?url=http://nas.local:8787/", "", "Host", "nas.local:8787")
}

func TestPortDuTelephoneOccupe(t *testing.T) {
	busy, err := lan.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	taken := busy.Addr().(*net.TCPAddr).Port
	a := withPhone(t)
	a.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	if err := a.srv.Store.Update(func(st *model.State) error { st.Phone.Port = taken; return nil }); err != nil {
		t.Fatal(err)
	}
	a = a.restart(nil)
	port, failure := a.srv.phone.status()
	var saved int
	a.srv.Store.View(func(st *model.State) { saved = st.Phone.Port })
	if port == 0 || port == taken || saved != port {
		t.Errorf("port %d (enregistré : %d, occupé : %d) : %s", port, saved, taken, failure)
	}
	b := withPhone(t) // une seconde application, dont le port habituel est pris
	b.want(204, "PUT", "/api/phone", `{"password":"`+secret+`"}`)
	if other, _ := b.srv.phone.status(); other == 0 || other == port {
		t.Errorf("port de la seconde application : %d", other)
	}
}
