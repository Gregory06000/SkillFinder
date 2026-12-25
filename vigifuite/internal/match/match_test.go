package match

import (
	"slices"
	"testing"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/model"
)

func open(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Open()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func matches(c *catalog.Catalog, s model.Service, in model.Incident) bool {
	return len(NewIndex([]model.Incident{in}).Find(NewTarget(s, c.Find(s.Domain, s.Name)))) == 1
}

func service(name, domain string) model.Service { return model.Service{Name: name, Domain: domain} }

func TestBasesStructurees(t *testing.T) {
	c := open(t)
	cases := []struct {
		name string
		s    model.Service
		in   model.Incident
		want bool
	}{
		{"même domaine", service("Adobe", "adobe.com"), model.Incident{Title: "Adobe", Domain: "adobe.com"}, true},
		{"sous-domaine touché", service("Acronis", "acronis.com"), model.Incident{Title: "Acronis forum", Domain: "forum.acronis.com"}, true},
		{"domaine parent touché", service("Compte Adobe", "account.adobe.com"), model.Incident{Title: "Adobe", Domain: "adobe.com"}, true},
		{"autre pays, même service", service("Amazon", "amazon.fr"), model.Incident{Title: "Amazon", Domain: "amazon.com"}, true},
		{"nom identique, fuite sans domaine", service("Deezer", "deezer.com"), model.Incident{Title: "Deezer"}, true},
		{"domaine voisin", service("Adobe", "adobe.com"), model.Incident{Title: "Not Adobe", Domain: "notadobe.com"}, false},
		{"site hébergé chez Free", service("Free", "free.fr"), model.Incident{Title: "Mon club", Domain: "monclub.free.fr"}, false},
		{"mot courant sans domaine", service("Next", "next.co.uk"), model.Incident{Title: "Next"}, false},
		{"rien en commun", service("Netflix", "netflix.com"), model.Incident{Title: "LinkedIn", Domain: "linkedin.com"}, false},
		{"suffixe en deux parties", service("Tesco", "tesco.co.uk"), model.Incident{Title: "Argos", Domain: "argos.co.uk"}, false},
		{"filiale d'un autre pays", service("Sephora", "sephora.fr"), model.Incident{Title: "Sephora", Domain: "sephora.com.au"}, false},
		{"société au nom plus long", service("La Poste", "laposte.fr"), model.Incident{Title: "LaPoste", Domain: "lapostemobile.fr"}, false},
		{"site mondial de la marque", service("Intersport", "intersport.fr"), model.Incident{Title: "Intersport", Domain: "intersport.com"}, true},
		{"adresse approximative dans la base", service("Cultura", "cultura.com"), model.Incident{Title: "Cultura", Domain: "cultura.co"}, true},
	}
	for _, k := range cases {
		k.in.Kind = model.KindDatabase
		if got := matches(c, k.s, k.in); got != k.want {
			t.Errorf("%s : %v, attendu %v", k.name, got, k.want)
		}
	}
}

// Titres écrits pour le test, sur le modèle de ceux des sources.
func TestObservatoires(t *testing.T) {
	c := open(t)
	cases := []struct {
		s     model.Service
		title string
		want  bool
	}{
		{service("Free", "free.fr"), "Free", true},
		{service("Free", "free.fr"), "Free Mobile (revendiquée)", true},
		{service("Free", "free.fr"), "Association Free Fight Lyon", false},
		{service("SFR", "sfr.fr"), "SFR : fuite de données clients", true},
		{service("Orange", "orange.fr"), "Fuite de données chez Orange", true},
		{service("Orange", "orange.fr"), "Mairie d'Orange-les-Bains", false},
		{service("But", "but.fr"), "BUT", true},
		{service("La Redoute", "laredoute.fr"), "La Redoute", true},
		{service("Crédit Agricole", "credit-agricole.fr"), "Crédit Agricole Assurances", true},
		{service("Boulanger", "boulanger.com"), "Boulanger", true},
		{service("Boulanger", "boulanger.com"), "Fédération des artisans boulangers", false},
		{service("Mondial Relay", "mondialrelay.fr"), "Mondial Relay (2e fuite)", true},
		{service("Ma banque", "boursobank.com"), "Ma banque en ligne", false},

		// Plusieurs victimes, ou une marque et son groupe.
		{service("Viamedis", "viamedis.net"), "Almerys, Viamedis", true},
		{service("OkCupid", "okcupid.com"), "Match Group (Hinge, OkCupid)", true},
		{service("SFR", "sfr.fr"), "RED by SFR", true},
		{service("Booking", "booking.com"), "Booking", true},
		{service("Carrefour", "carrefour.fr"), "Carrefour Mobile", true},
		{service("Canal+", "canalplus.com"), "Canal +", true},

		// Un mot courant ne suffit pas quand il fait partie d'un autre nom.
		{service("Casino", "casino.fr"), "Casino de Paris", false},
		{service("Action", "action.com"), "Action Logement", false},
		{service("Nature", "nature.com"), "Nature et découvertes", false},
		{service("Kick", "kick.com"), "Fédération de Kick Boxing", false},
		{service("France TV", "france.tv"), "France TV", true},
		{service("France TV", "france.tv"), "Banque de France", false},
		{service("Cash App", "cash.app"), "Easy Cash", false},

		// Fédérations aux noms voisins.
		{service("FFT", "fft.fr"), "Fédération Française de Tennis", true},
		{service("FFT", "fft.fr"), "Fédération Française de Tennis de Table", false},
		{service("FFTT", "fftt.com"), "Fédération Française de Tennis de Table", true},
		{service("FFME", "ffme.fr"), "Fédération Française de la montagne et de l’escalade", true},

		// Filiale d'un autre pays.
		{service("KFC", "kfc.fr"), "KFC", true},
		{service("KFC", "kfc.fr"), "KFC Corée du Sud", false},
		{service("Orange", "orange.fr"), "Orange Belgique", false},
		{service("Orange", "orange.be"), "Orange Belgique", true},
	}
	for _, k := range cases {
		in := model.Incident{Kind: model.KindTracker, Lang: "fr", Title: k.title}
		if got := matches(c, k.s, in); got != k.want {
			t.Errorf("%s / %q : %v, attendu %v", k.s.Name, k.title, got, k.want)
		}
	}
}

func TestPresse(t *testing.T) {
	c := open(t)
	free, orange, target := service("Free", "free.fr"), service("Orange", "orange.fr"), service("Target", "target.com")
	cases := []struct {
		s     model.Service
		title string
		want  bool
	}{
		{service("Cdiscount", "cdiscount.com"), "Cdiscount victime d'une fuite de données", true},
		{service("Cdiscount", "cdiscount.com"), "Les bonnes affaires de Cdiscount", false},
		{service("Ticketmaster", "ticketmaster.fr"), "Ticketmaster confirms massive breach after stolen data for sale online", true},
		{service("Canal+", "canalplus.com"), "Canal Plus : des données clients dérobées", true},

		{free, "Free confirme une fuite de données touchant ses abonnés", true},
		{free, "Free : 19 millions de comptes dans la nature", true},
		{free, "Fuite de données chez Free : ce qu'il faut savoir", true},
		{free, "Free, France's second largest ISP, confirms data breach after leak", true},
		{free, "Free data breach checker tools compared", false},
		{free, "Free VPN apps leaked data of millions of users", false},
		{free, "Un outil free pour détecter les fuites", false},
		{free, "Free condamné à une amende après la fuite de données", false},

		{orange, "Orange alerte ses clients après un piratage", true},
		{orange, "Cyberattaque contre Orange : des données volées", true},
		{orange, "Alerte orange après une fuite de gaz", false},

		{target, "Target data breach exposes 40 million cards", true},
		{target, "Hackers Target Healthcare Organizations, Steal Data", false},
		{target, "Hackers claim breach of Target, leak source code", true},

		{service("Google", "google.com"), "Google confirms data breach in ongoing Salesforce attacks", true},
		{service("Google", "google.com"), "Google warns of data theft attacks on cloud customers", false},
		{service("Microsoft", "microsoft.com"), "Microsoft patches flaw exploited in ransomware attacks", false},
		{service("Telegram", "telegram.org"), "Hackers leaked the stolen data on Telegram", false},
		{service("PayPal", "paypal.com"), "Fuite de données chez PayPal", true},
		{service("LinkedIn", "linkedin.com"), "Fake LinkedIn jobs trick users into running malware, stolen data sold", false},

		{service("SFR", "sfr.fr"), "SFR et RED : une fuite de données", true},
		{service("Boulanger", "boulanger.com"), "Cultura, Boulanger, Truffaut : vague de fuites de données", true},
		{orange, "Une fuite de données chez un sous-traitant touche EDF, Orange et Air France", true},
		{orange, "Orange Belgium discloses data breach impacting 850,000 customers", false},
		{service("Orange", "orange.be"), "Orange Belgium discloses data breach impacting 850,000 customers", true},
		{service("KFC", "kfc.com"), "KFC Japan warns customers of data breach", false},
		{service("Toyota", "toyota.fr"), "Toyota France : des données volées par un pirate", true},
		{service("Leclerc", "e.leclerc"), "Auchan touché par une fuite de données, Leclerc et Carrefour épargnés", false},
		{service("Zoom", "zoom.us"), "Zoom sur les fuites de données en France", false},
		{service("Next", "next.co.uk"), "Next.js flaw exploited to breach servers", false},
		{service("Discord", "discord.com"), "Discord says hackers stole government IDs of 70,000 users", true},
		{service("ING", "ing.com"), "Hackers are leaking and selling data", false},
		{service("Le Monde", "lemonde.fr"), "Une fuite de données touche le monde entier", false},
		{service("Mairie de Lyon", "lyon.fr"), "Cyberattaque à la mairie de Lyon", true},

		{service("Leboncoin", "leboncoin.fr"), "Leboncoin : pourquoi il faut changer votre mot de passe", true},
		{service("Telegram", "telegram.org"), "Telegram : 7 millions de données sur les cadeaux échangés", true},
		{service("Booking", "booking.com"), "Booking.com : alerte sur des données d’identité", true},
		{service("Amendes", "amendes.gouv.fr"), "Amendes.gouv.fr : des milliers de dossiers dans la nature", true},
		{service("Crédit Mutuel", "creditmutuel.fr"), "Trois mises en examen après le piratage du Crédit Mutuel", false},
		{service("Action", "action.com"), "Fuite de données chez Action Logement", false},
		{service("Action", "action.com"), "Fuite de données chez Action : les clients alertés", true},
		{service("France TV", "france.tv"), "Cyberattaque contre France Travail : des données volées", false},
		{service("Dell", "dell.com"), "Attackers exploit Dell flaw in ransomware attacks", false},
		{service("Dell", "dell.com"), "Dell confirms data breach after files are stolen", true},
		{service("Start", "start.io"), "Phishing attacks start after data breach", false},
	}
	for _, k := range cases {
		lang := "en"
		if slices.ContainsFunc([]rune(k.title), func(r rune) bool { return r > 127 && r != '’' }) {
			lang = "fr"
		}
		in := model.Incident{Kind: model.KindPress, Lang: lang, Title: k.title}
		if got := matches(c, k.s, in); got != k.want {
			t.Errorf("%s / %q : %v, attendu %v", k.s.Name, k.title, got, k.want)
		}
	}
}

func TestOrdreChronologique(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	x := NewIndex([]model.Incident{
		{Kind: model.KindDatabase, Ref: "b", Title: "Adobe", Domain: "adobe.com", Date: day(3)},
		{Kind: model.KindDatabase, Ref: "a", Title: "Adobe", Domain: "adobe.com", Published: day(1)},
	})
	got := x.Find(NewTarget(service("Adobe", "adobe.com"), catalog.Profile{}))
	if len(got) != 2 || got[0].Ref != "a" {
		t.Fatalf("ordre inattendu : %+v", got)
	}
}
