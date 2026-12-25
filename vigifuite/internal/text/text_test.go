package text

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Électro Dépôt":        "electro depot",
		"L'ÉQUIPE":             "l'equipe",
		"Cœur de Straße":       "coeur de strasse",
		"e\u0301cole":          "ecole", // forme décomposée (macOS)
		"Île-de-France 75":     "ile-de-france 75",
		"L’e\u2011mail\u00a0:": "l'e-mail :", // typographie française
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestCompact(t *testing.T) {
	cases := map[string]string{
		"La Redoute": "laredoute", "L’Équipe": "lequipe", "Canal+": "canalplus", "Canal +": "canalplus", "H&M": "hm",
		"Booking.com": "bookingcom", "Bip&Go": "bipgo", "+ / -": "",
	}
	for in, want := range cases {
		if got := Compact(in); got != want {
			t.Errorf("Compact(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestPlain(t *testing.T) {
	cases := map[string]string{
		`In October 2013, <em>153 million</em> accounts &amp; more`:             "In October 2013, 153 million accounts & more",
		`<ul><li>Nom, prénom</li><li>Adresse email</li></ul>`:                   "Nom, prénom\nAdresse email",
		`&lt;p&gt;Texte &lt;b&gt;échappé&lt;/b&gt;&lt;/p&gt;`:                   "Texte échappé",
		`<script>alert(1)</script>Fuite`:                                        "Fuite",
		"a\u00a0b\t\tc":                                                         "a b c",
		`5 < 6 et 7 > 3`:                                                        "5 < 6 et 7 > 3",
		`<a href="https://exemple.fr" onclick="x()">Lien</a> <br/> suite <br> `: "Lien\nsuite",
	}
	for in, want := range cases {
		if got := Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("court", 10); got != "court" {
		t.Errorf("un texte court ne doit pas changer : %q", got)
	}
	if got := Truncate("un deux trois quatre", 14); got != "un deux trois…" {
		t.Errorf("coupe inattendue : %q", got)
	}
	if got := Truncate("ééééé", 3); got != "ééé…" {
		t.Errorf("les caractères accentués comptent pour un : %q", got)
	}
}

func TestElision(t *testing.T) {
	for in, want := range map[string]string{"Netflix": "de Netflix", "Adobe": "d'Adobe", "eBay": "d'eBay", "Échangeur": "d'Échangeur", "SFR": "de SFR", "": "de ", "1Password": "de 1Password"} {
		if got := Of(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}
