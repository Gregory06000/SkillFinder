package config

import (
	"slices"
	"strings"
	"testing"

	"vigifuite/internal/model"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m["VIGIFUITE_"+kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestValeursParDefaut(t *testing.T) {
	c, err := Load(env())
	if err != nil {
		t.Skip("dossier utilisateur indisponible :", err)
	}
	if c.Addr() != "127.0.0.1:8787" || c.Dir == "" || c.Validate() != nil {
		t.Fatalf("%+v", c)
	}
}

func TestAccesDepuisLeReseau(t *testing.T) {
	c, _ := Load(env("DATA", "/d", "ALLOWED_HOSTS", " NAS.local , 192.168.1.10 "))
	if !slices.Equal(c.AllowedHosts, []string{"nas.local", "192.168.1.10"}) {
		t.Fatalf("hôtes : %v", c.AllowedHosts)
	}
	if c.Validate() == nil {
		t.Fatal("ouvrir l'accès sans mot de passe doit être refusé")
	}
	if c.Password = "court"; c.Validate() == nil {
		t.Fatal("un mot de passe trop court doit être refusé")
	}
	if c.Password = "une phrase assez longue"; c.Validate() != nil {
		t.Fatal(c.Validate())
	}
}

func TestReglagesImposes(t *testing.T) {
	c, err := Load(env("DATA", "/d", "HIBP_KEY", "0123456789abcdef0123456789abcdef",
		"SMTP_HOST", "smtp.exemple.fr", "SMTP_TO", "alice@exemple.fr", "SOURCE_HIBP", "http://miroir"))
	if err != nil {
		t.Fatal(err)
	}
	s := c.Overrides.Apply(model.DefaultSettings())
	if s.HIBPKey == "" || !s.Mail.Enabled || s.Mail.Port != 587 || s.Mail.From != "alice@exemple.fr" || c.Source("hibp") != "http://miroir" {
		t.Fatalf("réglages : %+v", s)
	}
	if !slices.Equal(c.Overrides.Locked, []string{"hibpKey", "mail"}) {
		t.Fatalf("réglages verrouillés : %v", c.Overrides.Locked)
	}
	if _, err := Load(env("DATA", "/d", "DISCORD_WEBHOOK", "https://exemple.fr/x")); err == nil || !strings.Contains(err.Error(), "Discord") {
		t.Fatalf("webhook invalide accepté : %v", err)
	}
	if _, err := Load(env("DATA", "/d", "PORT", "abc")); err == nil {
		t.Fatal("port invalide accepté")
	}
}
