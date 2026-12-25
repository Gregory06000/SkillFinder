package links

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/model"
)

func dataset() *catalog.Catalog {
	return catalog.New(catalog.Dataset{
		Records: []catalog.Record{
			{Origin: "tfa", Name: "Exemple", Domains: []string{"exemple.fr"}, TwoFA: &catalog.TwoFA{Methods: []string{"sms", "totp"}, URL: "https://exemple.fr/2fa"}},
			{Origin: "tfa", Name: "Banque", Domains: []string{"banque.fr"}, TwoFA: &catalog.TwoFA{}},
			{Origin: "jdm", Name: "Exemple", Domains: []string{"exemple.fr"}, Deletion: &catalog.Deletion{URL: "https://exemple.fr/supprimer", Difficulty: "hard", Note: "Écrivez au support."}},
			{Origin: catalog.Complement, Name: "Musée", Domains: []string{"musee.fr"}, Deletion: &catalog.Deletion{URL: "https://musee.fr/compte", Note: "Bouton en bas de la page."}},
		},
		Passwords: map[string]string{"exemple.fr": "https://exemple.fr/mdp"},
	})
}

func TestChoixDesLiens(t *testing.T) {
	c := dataset()
	s := model.Service{Name: "Exemple", Domain: "exemple.fr"}
	set := Resolve(s, c)
	if set.Home != "https://exemple.fr" || set.Password.URL != "https://exemple.fr/mdp" || set.Password.Source != "apple" ||
		set.Deletion.Difficulty != "difficile" || !set.TwoFA.Listed || !slices.Equal(set.TwoFA.Methods, []string{"application d'authentification", "SMS"}) {
		t.Errorf("liens du catalogue : %+v", set)
	}

	s.Links.Password = "https://exemple.fr/perso"
	s.Checks = map[string]model.LinkCheck{Password: {URL: "https://exemple.fr/mdp", Status: StatusOK}, Deletion: {URL: "https://exemple.fr/supprimer", Status: StatusDead}}
	set = Resolve(s, c)
	if set.Password.Source != FromUser || set.Password.Check != nil {
		t.Errorf("le lien de l'utilisateur l'emporte, sans la vérification d'un autre lien : %+v", set.Password)
	}
	if set.Deletion.Check == nil || set.Deletion.Check.Status != StatusDead {
		t.Errorf("vérification oubliée : %+v", set.Deletion)
	}

	museum := model.Service{Name: "Musée", Domain: "musee.fr"}
	for s, want := range map[*model.Service]string{{Domain: "exemple.fr"}: "jdm", &museum: catalog.Complement} {
		if d := Resolve(*s, c).Deletion; d.Source != want || d.NoteSource != want {
			t.Errorf("%s : lien et note attribués à %q et %q, attendu %q", s.Domain, d.Source, d.NoteSource, want)
		}
	}
	museum.Links.Deletion = "https://musee.fr/adieu"
	if d := Resolve(museum, c).Deletion; d.Source != FromUser || d.NoteSource != catalog.Complement || d.Difficulty != "" {
		t.Errorf("la note garde son origine quand l'utilisateur corrige le lien : %+v", d)
	}

	if set := Resolve(model.Service{Name: "Banque", Domain: "banque.fr"}, c); set.TwoFA.Listed || set.TwoFA.URL != "" || set.Password.URL != "" {
		t.Errorf("service sans méthode recensée : %+v", set)
	}
	unknown := model.Service{Name: "Inconnu", Domain: "inconnu.fr", Checks: map[string]model.LinkCheck{Password: {URL: "https://inconnu.fr/.well-known/change-password", Status: StatusOK}}}
	if set := Resolve(unknown, c); set.Password.Source != FromStandard {
		t.Errorf("adresse standard vérifiée ignorée : %+v", set.Password)
	}
	if set := Resolve(model.Service{Name: "Mon club"}, c); set.Home != "" {
		t.Errorf("aucun lien ne doit être inventé : %+v", set)
	}
}

func checker(srv *httptest.Server) *Checker {
	c := NewChecker("Test/1", true)
	c.client.Transport = srv.Client().Transport
	return c
}

func TestVerification(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
		case "/redirige":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/robot":
			w.WriteHeader(http.StatusForbidden)
		case "/boucle":
			http.Redirect(w, r, "/boucle", http.StatusFound)
		case "/cookie":
			if _, err := r.Cookie("vu"); err != nil {
				http.SetCookie(w, &http.Cookie{Name: "vu", Value: "1"})
				http.Redirect(w, r, "/cookie", http.StatusFound)
			}
		case "/sans-memoire":
			if len(r.Cookies()) > 0 {
				w.WriteHeader(http.StatusForbidden)
			}
			http.SetCookie(w, &http.Cookie{Name: "suivi", Value: "1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := checker(srv)
	for path, want := range map[string]string{"/ok": StatusOK, "/redirige": StatusOK, "/cookie": StatusOK, "/robot": StatusUnsure, "/boucle": StatusUnsure, "/disparue": StatusDead} {
		if got := c.Check(context.Background(), srv.URL+path); got.Status != want || got.At.IsZero() {
			t.Errorf("%s : %+v, attendu %s", path, got, want)
		}
	}
	for range 2 {
		if got := c.Check(context.Background(), srv.URL+"/sans-memoire"); got.Status != StatusOK {
			t.Error("un cookie ne doit pas être gardé d'une vérification à l'autre")
		}
	}
	for path, want := range map[string]string{"/robot": "403", "/boucle": "trop de redirections", "/disparue": "404"} {
		if _, answer := c.Visit(context.Background(), srv.URL+path); answer != want {
			t.Errorf("%s : réponse %q, attendu %q", path, answer, want)
		}
	}
	if got := c.Check(context.Background(), "file:///etc/passwd"); got.Status != StatusUnsure {
		t.Errorf("seul le web est vérifié : %+v", got)
	}
}

func TestAncienChiffrement(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.TLS = &tls.Config{MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_128_GCM_SHA256}}
	srv.StartTLS()
	defer srv.Close()
	c := NewChecker("Test/1", true)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	c.client.Transport.(guard).direct.(*http.Transport).TLSClientConfig.RootCAs = roots
	if status, answer := c.Visit(context.Background(), srv.URL); status != StatusOK {
		t.Errorf("site ancien mais ouvert par les navigateurs : %s, %s", status, answer)
	}
}

type failing struct{ err error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestSiteDisparuOuPanneInternet(t *testing.T) {
	c := NewChecker("Test/1", true)
	c.client.Transport = failing{&net.DNSError{Err: "no such host", Name: "exemple.fr", IsNotFound: true}}
	for connected, want := range map[bool]string{true: StatusDead, false: StatusUnsure} {
		c.online = func(context.Context) bool { return connected }
		if got := c.Check(context.Background(), "https://exemple.fr/"); got.Status != want {
			t.Errorf("connexion %v : %s, attendu %s", connected, got.Status, want)
		}
	}
}

func TestAdresseStandard(t *testing.T) {
	for name, k := range map[string]struct {
		always200, supported, want bool
	}{
		"site compatible":              {false, true, true},
		"site non compatible":          {false, false, false},
		"site qui répond toujours oui": {true, true, false},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case k.always200, r.URL.Path == "/mot-de-passe":
			case strings.HasSuffix(r.URL.Path, "/change-password") && k.supported:
				http.Redirect(w, r, "/mot-de-passe", http.StatusFound)
			default:
				http.NotFound(w, r)
			}
		}))
		_, ok := checker(srv).Discover(context.Background(), strings.TrimPrefix(srv.URL, "https://"))
		if ok != k.want {
			t.Errorf("%s : %v, attendu %v", name, ok, k.want)
		}
		srv.Close()
	}
}

func TestReseauLocalInterdit(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	c := NewChecker("Test/1", false)
	c.client.Transport = c.client.Transport.(guard).direct
	c.client.Timeout = time.Second
	if _, err := c.get(context.Background(), srv.URL); !errors.Is(err, errPrivate) || hit {
		t.Fatalf("le réseau local ne doit pas être accessible : %v", err)
	}
	for ip, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "169.254.1.1": false, "100.64.0.1": false, "::1": false, "fd00::1": false, "2001:4860:4860::8888": true, "0.0.0.0": false} {
		if got := public(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s : %v, attendu %v", ip, got, want)
		}
	}
}
