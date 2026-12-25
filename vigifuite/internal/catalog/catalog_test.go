package catalog

import (
	"net/url"
	"strings"
	"testing"
)

func open(t *testing.T) *Catalog {
	t.Helper()
	c, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCatalogueEmbarque(t *testing.T) {
	c := open(t)
	if n := c.Size(); n < 4000 {
		t.Errorf("seulement %d services dans le catalogue", n)
	}
	for _, r := range c.data.Records {
		if r.Name == "" || len(r.Domains) == 0 {
			t.Errorf("fiche incomplète : %+v", r)
		}
		links := []string{r.Password}
		if r.TwoFA != nil {
			links = append(links, r.TwoFA.URL)
		}
		if r.Deletion != nil {
			links = append(links, r.Deletion.URL)
		}
		for _, l := range links {
			if l == "" {
				continue
			}
			if u, err := url.Parse(l); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
				t.Errorf("%s : lien invalide %q", r.Name, l)
			}
		}
	}
	for _, o := range c.Origins() {
		if o.Licence == "" || o.Count == 0 || o.Date == "" {
			t.Errorf("origine incomplète : %+v", o)
		}
	}
}

func TestFind(t *testing.T) {
	c := open(t)

	t.Run("domaine exact", func(t *testing.T) {
		p := c.Find("netflix.com", "")
		if p.Name != "Netflix" || !strings.Contains(p.Password.URL, "netflix.com") || p.Deletion == nil {
			t.Errorf("fiche Netflix incomplète : %+v", p)
		}
		if p.TwoFA == nil || len(p.TwoFA.Methods) != 0 {
			t.Errorf("Netflix doit être connu sans méthode 2FA recensée : %+v", p.TwoFA)
		}
	})
	t.Run("sous-domaine", func(t *testing.T) {
		if p := c.Find("m.facebook.com", ""); p.Name != "Facebook" {
			t.Errorf("m.facebook.com doit mener à Facebook, obtenu %q", p.Name)
		}
	})
	t.Run("fiche la plus précise", func(t *testing.T) {
		if p := c.Find("youtube.com", ""); p.Name != "YouTube" {
			t.Errorf("youtube.com doit mener à YouTube, obtenu %q", p.Name)
		}
	})
	t.Run("domaine principal d'une fiche technique", func(t *testing.T) {
		if p := c.Find("steampowered.com", ""); p.TwoFA == nil || len(p.TwoFA.Methods) == 0 {
			t.Error("la fiche 2FA de store.steampowered.com doit valoir pour steampowered.com")
		}
	})
	t.Run("complément français", func(t *testing.T) {
		p := c.Find("free.fr", "")
		if p.Name != "Free" || p.Password.Origin != "fr" {
			t.Errorf("fiche Free inattendue : %+v", p)
		}
	})
	t.Run("par nom, sans domaine", func(t *testing.T) {
		if p := c.Find("", "pole emploi"); p.Name != "France Travail" {
			t.Errorf("l'alias « Pôle emploi » doit mener à France Travail, obtenu %q", p.Name)
		}
	})
	t.Run("service inconnu", func(t *testing.T) {
		p := c.Find("service-inconnu.example", "Inconnu")
		if p.Name != "" || p.Password.URL != "" || p.TwoFA != nil || p.Deletion != nil {
			t.Errorf("aucun lien ne doit être inventé : %+v", p)
		}
	})
	t.Run("un suffixe public n'est pas un service", func(t *testing.T) {
		if p := c.Find("exemple.co.uk", ""); p.Name != "" {
			t.Errorf("exemple.co.uk ne doit correspondre à rien, obtenu %q", p.Name)
		}
	})
}

func TestSearch(t *testing.T) {
	c := open(t)
	first := map[string]string{
		"net":            "netflix.com",
		"free":           "free.fr",
		"amaz":           "amazon.fr",
		"credit ag":      "credit-agricole.fr",
		"impot":          "impots.gouv.fr",
		"pole emploi":    "francetravail.fr",
		"leboncoin":      "leboncoin.fr",
		"twitter":        "x.com",
		"sncf-connect.c": "sncf-connect.com",
	}
	for q, want := range first {
		got := c.Search(q, 5)
		if len(got) == 0 || got[0].Domain != want {
			t.Errorf("Search(%q) = %v, attendu %s en premier", q, got, want)
		}
	}
	// Toutes les adresses d'un service mènent à une seule proposition.
	for _, q := range []string{"interrail", "interrail.eu", "eurail"} {
		if got := c.Search(q, 5); len(got) != 1 || got[0].Domain != "interrail.com" {
			t.Errorf("Search(%q) = %v, attendu une seule proposition", q, got)
		}
	}
	if got := c.Search("  ", 5); got != nil {
		t.Errorf("une recherche vide ne doit rien proposer : %v", got)
	}
	if got := c.Search("a", 5); len(got) != 5 {
		t.Errorf("la limite doit être respectée : %d résultats", len(got))
	}
}
