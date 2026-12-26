package config

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vigifuite/internal/model"
)

func env(kv ...string) func(string) string {
	m := map[string]string{"VIGIFUITE_DATA": "/donnees"}
	for i := 0; i < len(kv); i += 2 {
		m["VIGIFUITE_"+kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func load(t *testing.T, kv ...string) Config {
	t.Helper()
	c, err := Load(env(kv...))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestValeursParDefaut(t *testing.T) {
	c := load(t)
	if c.Addr(c.Port) != "127.0.0.1:8787" || c.URL(c.Port) != "http://127.0.0.1:8787/" || c.FixedPort || c.Validate() != nil {
		t.Fatalf("%+v, %v", c, c.Validate())
	}
	f := flag.NewFlagSet("", flag.ContinueOnError)
	c.Flags(f)
	if err := f.Parse([]string{"--port", "9000", "--data", "/ailleurs", "--no-browser"}); err != nil || c.Port != 9000 || !c.FixedPort || c.Dir != "/ailleurs" || !c.NoBrowser {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestAccesDepuisLeReseau(t *testing.T) {
	for name, k := range map[string]struct {
		env []string
		ok  bool
	}{
		"noms autorisés sans mot de passe": {[]string{"ALLOWED_HOSTS", "nas.local"}, false},
		"noms autorisés et protégés":       {[]string{"ALLOWED_HOSTS", "nas.local", "PASSWORD", "une phrase assez longue"}, true},
		"mot de passe trop court":          {[]string{"PASSWORD", "court"}, false},
		"écoute large sans mot de passe":   {[]string{"HOST", "0.0.0.0"}, false},
		"écoute large dans un conteneur":   {[]string{"HOST", "0.0.0.0", "MANAGED", "1"}, true},
		"écoute locale IPv6":               {[]string{"HOST", "::1"}, true},
	} {
		if err := load(t, k.env...).Validate(); (err == nil) != k.ok {
			t.Errorf("%s : %v", name, err)
		}
	}
	c := load(t, "ALLOWED_HOSTS", " NAS.local , 192.168.1.10 ", "HOST", "0.0.0.0")
	if !slices.Equal(c.AllowedHosts, []string{"nas.local", "192.168.1.10"}) || c.URL(8787) != "http://127.0.0.1:8787/" {
		t.Fatalf("%+v", c)
	}
	if got := c.Hosts(); !slices.Equal(got, c.AllowedHosts) {
		t.Errorf("0.0.0.0 n'est pas un nom à autoriser : %v", got)
	}
	if got := load(t, "ALLOWED_HOSTS", "nas.local", "HOST", "192.168.1.10").Hosts(); !slices.Equal(got, []string{"192.168.1.10", "nas.local"}) {
		t.Errorf("l'adresse d'écoute doit être acceptée : %v", got)
	}
}

func TestAccesTelephoneDansLesReglages(t *testing.T) {
	for name, k := range map[string]struct {
		env  []string
		want bool
	}{
		"programme installé":          {nil, true},
		"conteneur":                   {[]string{"HOST", "0.0.0.0", "MANAGED", "1"}, false},
		"serveur ouvert au réseau":    {[]string{"HOST", "0.0.0.0", "PASSWORD", "une phrase assez longue"}, false},
		"mot de passe déjà configuré": {[]string{"PASSWORD", "une phrase assez longue"}, false},
		"écoute locale sous un nom":   {[]string{"HOST", "localhost"}, true},
	} {
		if got := load(t, k.env...).PhoneAccess(); got != k.want {
			t.Errorf("%s : %v, attendu %v", name, got, k.want)
		}
	}
}

func TestReglagesImposes(t *testing.T) {
	c := load(t, "HIBP_KEY", "0123456789abcdef0123456789abcdef", "SMTP_HOST", "smtp.exemple.fr", "SMTP_TO", "alice@exemple.fr", "SOURCE_HIBP", "http://miroir")
	s := c.Overrides.Apply(model.DefaultSettings())
	if s.HIBPKey == "" || !s.Mail.Enabled || s.Mail.Port != 587 || s.Mail.From != "alice@exemple.fr" || c.Source("hibp") != "http://miroir" {
		t.Fatalf("réglages : %+v", s)
	}
	if !slices.Equal(c.Overrides.Locked, []string{"hibpKey", "mail"}) {
		t.Fatalf("réglages verrouillés : %v", c.Overrides.Locked)
	}
	if _, err := Load(env("DISCORD_WEBHOOK", "https://exemple.fr/x")); err == nil || !strings.Contains(err.Error(), "Discord") {
		t.Fatalf("webhook invalide accepté : %v", err)
	}
	if _, err := Load(env("PORT", "abc")); err == nil {
		t.Fatal("port invalide accepté")
	}
}

func TestSecretsDansUnFichier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("une phrase secrète\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := load(t, "PASSPHRASE_FILE", path); c.Passphrase != "une phrase secrète" {
		t.Fatalf("phrase lue : %q", c.Passphrase)
	}
	if _, err := Load(env("PASSPHRASE_FILE", path+"-absent")); err == nil {
		t.Fatal("un fichier absent doit être signalé, pas ignoré")
	}
}
