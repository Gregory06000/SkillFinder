package model

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func TestAjoutModificationSuppression(t *testing.T) {
	st := NewState()
	svc, err := st.AddService(ServiceInput{Name: "  Netflix ", Domain: "https://www.netflix.com/fr", Email: "Alice@Exemple.FR"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Name != "Netflix" || svc.Domain != "netflix.com" || svc.Email != "Alice@exemple.fr" || !svc.Since.Equal(now) {
		t.Fatalf("saisie mal normalisée : %+v", svc)
	}
	if _, err := st.AddService(ServiceInput{Name: "netflix", Domain: "netflix.com", Email: "alice@exemple.fr"}, now); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("doublon accepté : %v", err)
	}
	if _, err := st.AddService(ServiceInput{Domain: "netflix.com", Email: "bob@exemple.fr"}, now); err != nil {
		t.Fatalf("un même site avec une autre adresse doit être accepté : %v", err)
	}

	id := st.Services[0].ID
	st.Alerts = []Alert{{ID: "a", ServiceID: id}, {ID: "b", ServiceID: st.Services[1].ID}, {ID: "c", Email: "alice@exemple.fr"}}
	st.Emails = map[string]EmailCheck{"alice@exemple.fr": {}, "bob@exemple.fr": {}}
	if _, err := st.UpdateService(id, ServiceInput{Name: "Netflix France", Domain: "netflix.com", Email: "Alice@exemple.fr"}, now); err != nil {
		t.Fatal(err)
	}
	if a := st.Alert("a"); a == nil || a.Subject != "Netflix France" {
		t.Fatalf("renommer un service ne doit pas perdre ses alertes : %+v", a)
	}
	if svc, err := st.UpdateService(id, ServiceInput{Name: "Canal+", Domain: "canalplus.com", Email: "Alice@exemple.fr"}, now.Add(time.Hour)); err != nil || !svc.Since.After(now) {
		t.Fatal(err)
	}
	if st.Alert("a") != nil {
		t.Fatal("changer de site doit retirer les alertes de l'ancien site")
	}
	if err := st.RemoveService(id); err != nil {
		t.Fatal(err)
	}
	if st.Alert("b") == nil || st.Alert("c") != nil {
		t.Fatalf("la suppression doit garder les alertes des autres services et oublier l'adresse : %+v", st.Alerts)
	}
	if _, ok := st.Emails["alice@exemple.fr"]; ok || len(st.Emails) != 1 {
		t.Fatalf("une adresse retirée doit être oubliée : %v", st.Emails)
	}
	if err := st.RemoveService(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("suppression d'un service absent : %v", err)
	}
}

func TestSaisiesRefusees(t *testing.T) {
	st := NewState()
	for _, in := range []ServiceInput{
		{},
		{Name: " \u200b "},
		{Name: "Box", Domain: "192.168.1.1"},
		{Name: "X", Domain: "pas un domaine"},
		{Name: "X", Email: "pas-une-adresse"},
		{Name: "X", Email: "Alice <alice@exemple.fr>"},
		{Name: "X", Links: Links{Password: "javascript:alert(1)"}},
	} {
		if svc, err := st.AddService(in, now); err == nil {
			t.Errorf("saisie acceptée : %+v → %+v", in, svc)
		}
	}
	svc, err := st.AddService(ServiceInput{Name: "Pay\u202epal\x00" + strings.Repeat("a", 200)}, now)
	if err != nil || strings.ContainsAny(svc.Name, "\u202e\x00") || len([]rune(svc.Name)) > maxName+1 {
		t.Errorf("nom mal nettoyé : %+v, %v", svc, err)
	}
}

func TestImport(t *testing.T) {
	st := NewState()
	res := st.Import([]ServiceInput{
		{Name: "Netflix", Domain: "netflix.com"},
		{Name: "Netflix", Domain: "www.netflix.com"},
		{Domain: "sfr.fr"},
		{Name: "Imprimante", Domain: "http://192.168.0.12"},
		{Domain: "???"},
	}, now)
	if res.Added != 2 || res.Duplicates != 1 || len(res.Rejected) != 2 || res.Rejected[0].Name != "Imprimante" {
		t.Fatalf("bilan d'import inattendu : %+v", res)
	}
}

func TestImportCompleteUnService(t *testing.T) {
	st := NewState()
	res := st.Import([]ServiceInput{
		{Name: "Netflix", Domain: "netflix.com", Links: Links{Password: "https://netflix.com/perso"}},
		{Name: "Netflix", Domain: "netflix.com", Email: "alice@exemple.fr", Links: Links{Password: "https://netflix.com/autre", TwoFA: "https://netflix.com/2fa"}},
		{Name: "Netflix", Domain: "netflix.com", Email: "bob@exemple.fr"},
		{Name: "Netflix", Domain: "netflix.com"},
		{Name: "Netflix", Domain: "netflix.com", Email: "Alice@exemple.fr"},
	}, now)
	if res.Added != 2 || res.Completed != 1 || res.Duplicates != 2 || len(st.Services) != 2 {
		t.Fatalf("bilan : %+v, services : %+v", res, st.Services)
	}
	if s := st.Services[0]; s.Email != "alice@exemple.fr" || s.Links.Password != "https://netflix.com/perso" || s.Links.TwoFA != "https://netflix.com/2fa" {
		t.Errorf("service mal complété : %+v", s)
	}
}

func TestReglages(t *testing.T) {
	s := DefaultSettings()
	s.Interval, s.NotifyFrom = 1, 9
	s.Mail = Mail{Enabled: true, Host: " smtp.exemple.fr ", To: "alice@exemple.fr"}
	s.Discord = Webhook{Enabled: true, URL: "https://discord.com/api/webhooks/1/abc"}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.Interval != MinInterval || s.NotifyFrom != LevelCritical || s.Mail.Port != 587 || s.Mail.From != "alice@exemple.fr" || s.Mail.Host != "smtp.exemple.fr" {
		t.Fatalf("réglages mal complétés : %+v", s)
	}
	for name, change := range map[string]func(*Settings){
		"webhook vers un autre site": func(s *Settings) { s.Discord.URL = "https://pirate.example/api/webhooks/1/abc" },
		"webhook avec identifiants":  func(s *Settings) { s.Discord.URL = "https://a@discord.com/api/webhooks/1/abc" },
		"webhook en clair":           func(s *Settings) { s.Discord.URL = "http://discord.com/api/webhooks/1/abc" },
		"slack activé sans adresse":  func(s *Settings) { s.Slack.Enabled = true },
		"jeton telegram invalide":    func(s *Settings) { s.Telegram.Token = "abc" },
		"telegram activé sans jeton": func(s *Settings) { s.Telegram.Enabled = true },
		"serveur d'envoi invalide":   func(s *Settings) { s.Mail.Host = "smtp.exemple.fr\r\nX: y" },
		"destinataire invalide":      func(s *Settings) { s.Mail.To = "a@b.fr\r\nBcc: c@d.fr" },
		"clé HIBP invalide":          func(s *Settings) { s.HIBPKey = "ma clé" },
	} {
		bad := s
		change(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s : aurait dû être refusé", name)
		}
	}
	s.SourcesOff = []string{"zataz"}
	if s.SourceEnabled("zataz") || !s.SourceEnabled("hibp") {
		t.Error("activation des sources mal interprétée")
	}
}
