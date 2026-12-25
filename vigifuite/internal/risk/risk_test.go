package risk

import (
	"slices"
	"testing"
	"time"

	"vigifuite/internal/model"
)

func TestNiveaux(t *testing.T) {
	cases := []struct {
		name string
		data []string
		want model.Level
	}{
		{"inconnu", nil, model.LevelModerate},
		{"coordonnées", []string{"Email addresses", "Names"}, model.LevelModerate},
		{"IBAN", []string{"Email addresses", "Bank account numbers"}, model.LevelHigh},
		{"mot de passe", []string{"Email addresses", "passwords"}, model.LevelCritical},
		{"usurpation possible", []string{"Names", "Dates of birth", "Physical addresses"}, model.LevelHigh},
		{"type jamais vu", []string{"Quantum states"}, model.LevelModerate},
		{"apostrophe typographique", []string{"Driver’s licenses"}, model.LevelCritical},
	}
	for _, c := range cases {
		if got := Level(c.data); got != c.want {
			t.Errorf("%s : gravité %v, attendu %v", c.name, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	got := Normalize([]string{"passwords", "Passwords", "Password", " Email addresses ", "None", "", "Truc inconnu"})
	if want := []string{"Passwords", "Email addresses", "Truc inconnu"}; !slices.Equal(got, want) {
		t.Fatalf("%v, attendu %v", got, want)
	}
}

func TestDescribeTrieParGravite(t *testing.T) {
	got := Describe([]string{"Names", "Passwords", "Bank account numbers", "Races", "Ethnicities"})
	if len(got) != 4 || got[0].Label != "Mots de passe" || got[len(got)-1].Label != "Noms et prénoms" {
		t.Fatalf("ordre ou doublons inattendus : %+v", got)
	}
}

func TestAdresseAbsenteEcartee(t *testing.T) {
	a := &model.Alert{Reports: []model.Report{
		{Incident: model.Incident{Data: []string{"Passwords"}}, Exposure: model.ExposureAbsent},
		{Incident: model.Incident{Data: []string{"Names"}}},
	}}
	if got := AlertLevel(a); got != model.LevelModerate {
		t.Fatalf("une fuite où l'adresse ne figure pas ne doit pas compter : %v", got)
	}
}

func TestDetection(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"Nom, prénom\nAdresse postale\nAdresse email\nNuméro de téléphone\nIBAN",
			[]string{"Names", "Physical addresses", "Email addresses", "Phone numbers", "Bank account numbers"}},
		{"Les données concernées : noms, prénoms, adresses e‑mail et mots de passe hachés.",
			[]string{"Passwords", "Email addresses", "Names"}},
		{"Aucun mot de passe ni coordonnée bancaire n'a été compromis.", nil},
		{"Noms et adresses e-mail ont fuité. Les mots de passe et les données bancaires ne sont pas concernés.",
			[]string{"Email addresses", "Names"}},
		{"Les mots de passe n'étaient pas chiffrés.", []string{"Passwords"}},
		{"Les mots de passe ont été dérobés mais aucune donnée bancaire.", []string{"Passwords"}},
		{"Noms, prénoms, dates de naissance, hors mots de passe.", []string{"Names", "Dates of birth"}},
		{"Noms, e-mails, les mots de passe ne sont pas concernés", []string{"Names", "Email addresses"}},
		{"Numéro de sécurité sociale, date de naissance, nom de la mutuelle",
			[]string{"Social security numbers", "Dates of birth", "Health insurance information"}},
		{"Nom d'utilisateur, adresse IP", []string{"Usernames", "IP addresses"}},
		{"Les quatre derniers chiffres de la carte bancaire", []string{"Partial credit card data"}},
		{"Copie de la carte nationale d'identité et du permis de conduire",
			[]string{"Government issued IDs", "Driver's licenses"}},
		{"The stolen data includes names, email addresses, phone numbers and hashed passwords.",
			[]string{"Passwords", "Email addresses", "Phone numbers", "Names"}},
		{"No passwords or payment card data were exposed.", nil},
		{"Names, Social Security numbers and medical records were stolen.",
			[]string{"Social security numbers", "Personal health data", "Names"}},
		{"However, passwords were not affected. Home addresses were exposed.", []string{"Physical addresses"}},
		{"L'entreprise a été victime d'une cyberattaque.", nil},
		{"Pensez à utiliser un gestionnaire de mots de passe.", nil},
		{"Il est conseillé de changer votre mot de passe et de se méfier des usurpations d'identité.", nil},
		{"Users are advised to reset their passwords.", nil},
		{"Free a adressé un e-mail à ses clients et les a prévenus par téléphone.", nil},
		{"L'opérateur mobile s'adresse à ses abonnés.", nil},
		{"Le groupe connu sous le nom de Lapsus revendique le vol.", nil},
		{"L'Assurance maladie et une mutuelle ont été visées.", nil},
		{"Ce genre d'attaque se multiplie (photo d'illustration).", nil},
		{"Des adresses et des numéros de mobile ont été dérobés.", []string{"Physical addresses", "Phone numbers"}},
		{"Les pirates ont dérobé les identifiants et mots de passe des clients.", []string{"Passwords", "Usernames"}},
	}
	for _, c := range cases {
		got := Detect(c.in)
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q\n  trouvé  %v\n  attendu %v", c.in, got, want)
		}
	}
}

func steps(data ...string) []string {
	var ids []string
	for _, s := range Steps(Context{Service: "Exemple", Data: data, Since: time.Now()}) {
		if !s.Optional {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

func TestEtapes(t *testing.T) {
	cases := []struct {
		data []string
		want []string
	}{
		{[]string{"Email addresses", "Passwords"}, []string{"password", "reuse", "twofa", "messages"}},
		{[]string{"Names", "Email addresses"}, []string{"messages"}},
		{[]string{"Credit cards"}, []string{"card", "messages"}},
		{[]string{"Bank account numbers"}, []string{"bank", "messages"}},
		{[]string{"Government issued IDs"}, []string{"identity", "messages"}},
		{nil, []string{"password", "reuse", "messages"}},
	}
	for _, c := range cases {
		if got := steps(c.data...); !slices.Equal(got, c.want) {
			t.Errorf("%v : étapes %v, attendu %v", c.data, got, c.want)
		}
	}
	for _, s := range Steps(Context{Service: "Exemple", Data: []string{"Passwords"}, Stealer: true}) {
		if s.ID == "device" {
			return
		}
	}
	t.Error("un logiciel espion impose de nettoyer l'appareil d'abord")
}
