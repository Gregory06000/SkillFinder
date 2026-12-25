package hibp

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"vigifuite/internal/fetch"
)

const (
	key   = "0123456789abcdef0123456789abcdef"
	email = "Alice@Exemple.fr"
)

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// server imite l'API et note les adresses demandées.
func server(t *testing.T, routes map[string]string) (*Client, *[]string) {
	t.Helper()
	asked := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("hibp-api-key") != key {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"statusCode":401,"message":"Access denied"}`)
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return &Client{HTTP: fetch.New("Test/1", 0), API: srv.URL + "/api/v3", Passwords: srv.URL}, asked
}

func TestAbonnement(t *testing.T) {
	c, _ := server(t, map[string]string{"/api/v3/subscription/status": `{"SubscriptionName":"Core 1","Description":"x","SubscribedUntil":"2027-01-02T03:04:05","Rpm":10,"IncludesKAnon":false}`})
	p, err := c.Plan(context.Background(), key)
	if err != nil || p.Name != "Core 1" || p.RPM != 10 || p.Anonymous || p.Gap().Seconds() < 6 || p.Until.Year() != 2027 {
		t.Fatalf("abonnement mal lu : %+v, %v", p, err)
	}
	if _, err := c.Plan(context.Background(), strings.Repeat("0", 32)); !errors.Is(err, ErrKey) {
		t.Fatalf("clé refusée mal signalée : %v", err)
	}
}

func TestConsentementObligatoire(t *testing.T) {
	c, asked := server(t, map[string]string{"/api/v3/breachedaccount/alice@exemple.fr": `[{"Name":"Adobe"},{"Name":"LinkedIn"}]`})
	plan := Plan{RPM: 60000}
	if _, err := c.Breaches(context.Background(), key, plan, email, false); !errors.Is(err, ErrConsent) || len(*asked) != 0 {
		t.Fatalf("sans accord, aucune adresse ne doit partir : %v, %v", err, *asked)
	}
	got, err := c.Breaches(context.Background(), key, plan, email, true)
	if err != nil || !slices.Equal(got, []string{"Adobe", "LinkedIn"}) {
		t.Fatalf("%v, %v", got, err)
	}
	if got, err := c.Breaches(context.Background(), key, plan, "bob@exemple.fr", true); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("une adresse absente n'est pas une erreur : %v, %v", got, err)
	}
}

func TestRechercheAnonyme(t *testing.T) {
	h := sha1Hex("alice@exemple.fr")
	path := "/api/v3/breachedaccount/range/" + h[:6]
	c, asked := server(t, map[string]string{path: `[{"hashSuffix":"` + strings.Repeat("0", 34) + `","websites":["Autre"]},{"hashSuffix":"` + h[6:] + `","websites":["Adobe"]}]`})
	plan := Plan{RPM: 60000, Anonymous: true}
	got, err := c.Breaches(context.Background(), key, plan, email, false)
	if err != nil || !slices.Equal(got, []string{"Adobe"}) {
		t.Fatalf("%v, %v", got, err)
	}
	for _, p := range *asked {
		if strings.Contains(p, "alice") || strings.Contains(strings.ToUpper(p), h) {
			t.Fatalf("l'adresse ou son empreinte complète a été envoyée : %s", p)
		}
	}
}

func TestMotDePasse(t *testing.T) {
	c, asked := server(t, map[string]string{"/range/21BD1": "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n"})
	if body, err := c.PasswordRange(context.Background(), "21bd1"); err != nil || !strings.Contains(string(body), ":3") {
		t.Fatalf("%q, %v", body, err)
	}
	for _, bad := range []string{"", "21BD", "21BD12", "motdepasse", "../..", "21BD "} {
		if _, err := c.PasswordRange(context.Background(), bad); err == nil {
			t.Errorf("début d'empreinte %q accepté", bad)
		}
	}
	if len(*asked) != 1 {
		t.Fatalf("une saisie invalide ne doit rien envoyer : %v", *asked)
	}
}
