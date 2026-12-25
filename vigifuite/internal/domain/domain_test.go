package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"netflix.com": "netflix.com",
		"  HTTPS://www.Netflix.com/fr/login?x=1  ": "netflix.com",
		"www.amazon.co.uk":                         "amazon.co.uk",
		"compte.free.fr:443":                       "compte.free.fr",
		"alice@gmail.com":                          "gmail.com",
		"exemple.fr.":                              "exemple.fr",
		"e.leclerc":                                "e.leclerc",
		"éducation.fr":                             "éducation.fr",
		"":                                         "",
	}
	for in, want := range ok {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
	for _, in := range []string{"netflix", "exemple..fr", "-exemple.fr", "exe mple.fr", "exemple_.fr", "exemple.123",
		"javascript:alert(1)", "exemple.fr\u202e", strings.Repeat("a", 64) + ".fr", "<script>.fr", "https://"} {
		if got, err := Normalize(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Normalize(%q) = %q, %v ; attendu ErrInvalid", in, got, err)
		}
	}
	for _, in := range []string{"http://192.168.1.1/", "127.0.0.1:8787", "localhost", "[::1]", "nas.local", "box.lan"} {
		if got, err := Normalize(in); !errors.Is(err, ErrLocal) {
			t.Errorf("Normalize(%q) = %q, %v ; attendu ErrLocal", in, got, err)
		}
	}
}

func TestCovers(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"adobe.com", "adobe.com", true},
		{"account.adobe.com", "adobe.com", true},
		{"adobe.com", "account.adobe.com", true},
		{"notadobe.com", "adobe.com", false},
		{"adobe.com.exemple.fr", "adobe.com", false},
		{"", "adobe.com", false},
		{"adobe.com", "", false},
	}
	for _, c := range cases {
		if got := Covers(c.a, c.b); got != c.want {
			t.Errorf("Covers(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestWebLink(t *testing.T) {
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "ftp://x.fr", "//x.fr", "https://", "https://banque.fr@pirate.example/"} {
		if got, err := WebLink(bad); err == nil {
			t.Errorf("WebLink(%q) accepté : %q", bad, got)
		}
	}
	if got, err := WebLink(" https://exemple.fr/compte "); err != nil || got != "https://exemple.fr/compte" {
		t.Errorf("WebLink valide refusé : %q, %v", got, err)
	}
}
