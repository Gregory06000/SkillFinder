package alerts

import (
	"testing"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/risk"
)

// published simule les fuites publiées par les sources, rattachées par domaine.
type published []model.Incident

func (p published) For(s model.Service) []model.Incident {
	var out []model.Incident
	for _, in := range p {
		if in.Domain != "" && in.Domain == s.Domain {
			out = append(out, in)
		}
	}
	return out
}

func (p published) Breach(name string) (model.Incident, bool) {
	for _, in := range p {
		if in.Source == hibp && in.Ref == name {
			return in, true
		}
	}
	return model.Incident{}, false
}

var start = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func on(d int) time.Time { return start.AddDate(0, 0, d) }

func state(t *testing.T, services ...model.ServiceInput) *model.State {
	t.Helper()
	st := model.NewState()
	for _, in := range services {
		if _, err := st.AddService(in, start); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

var shop = model.ServiceInput{Name: "Boutique", Domain: "boutique.fr"}

func breach(ref string, date, added time.Time, data ...string) model.Incident {
	return model.Incident{Source: hibp, Kind: model.KindDatabase, Ref: ref, Title: ref, Domain: "boutique.fr", Date: date, Published: added, Data: data, Trust: model.TrustConfirmed}
}

func tracker(source, ref string, date time.Time, data ...string) model.Incident {
	return model.Incident{Source: source, Kind: model.KindTracker, Ref: ref, Title: "Boutique", Domain: "boutique.fr", Published: date, Data: data, Trust: model.TrustListed}
}

func press(ref string, date time.Time) model.Incident {
	return model.Incident{Source: "zataz", Kind: model.KindPress, Ref: ref, Title: "Boutique : fuite de données", Domain: "boutique.fr", Published: date, Trust: model.TrustReported}
}

func check(t *testing.T, got, want any, what string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s : %v, attendu %v", what, got, want)
	}
}

func TestFuitesAnciennesReunies(t *testing.T) {
	st := state(t, shop)
	known := published{
		breach("Boutique2012", on(-5000), on(-3000), "Passwords"),
		breach("Boutique2021", on(-2000), on(-1900), "Email addresses"),
		tracker("bonjourlafuite", "x", on(-100), "Names"),
	}
	Reconcile(st, known, on(0))
	check(t, len(st.Alerts), 1, "les fuites anciennes forment une seule alerte")
	a := &st.Alerts[0]
	check(t, len(a.Reports), 3, "signalements")
	check(t, a.Past, true, "alerte ancienne")
	check(t, risk.AlertLevel(a), model.LevelHigh, "le niveau critique est réservé aux fuites récentes")
	check(t, len(Pending(st)), 0, "une fuite ancienne ne déclenche pas de notification")

	id := a.ID
	Reconcile(st, known, on(1))
	check(t, len(st.Alerts), 1, "relancer ne crée rien")
	check(t, st.Alerts[0].ID, id, "relancer garde la même alerte")
	check(t, len(st.Alerts[0].Reports), 3, "relancer n'ajoute pas de doublon")
}

func TestFuiteRecenteAvantLAjout(t *testing.T) {
	st := state(t, shop)
	known := published{
		breach("Boutique2012", on(-5000), on(-3000), "Passwords"),
		tracker("bonjourlafuite", "x", on(-10), "Passwords"),
	}
	Reconcile(st, known, on(0))
	check(t, len(st.Alerts), 2, "la fuite qui fait l'actualité n'est pas mêlée aux anciennes")
	check(t, st.Alerts[1].Past, false, "elle est traitée comme nouvelle")
	check(t, risk.AlertLevel(&st.Alerts[1]), model.LevelCritical, "avec toute sa gravité")
	check(t, len(Pending(st)), 1, "et notifiée")
}

// Une base peut publier aujourd'hui une fuite connue ailleurs depuis dix ans.
func TestFuiteAncienneRepubliee(t *testing.T) {
	st := state(t, shop)
	again := breach("Boutique-2016", on(-3790), on(-5), "Passwords")
	again.Source = "xposedornot"
	Reconcile(st, published{again, breach("Boutique", on(-3780), on(-3700), "Passwords")}, on(0))
	check(t, len(st.Alerts), 1, "les deux bases décrivent la même fuite")
	check(t, st.Alerts[0].Past, true, "elle est ancienne")
	check(t, len(Pending(st)), 0, "et ne déclenche pas de notification")
}

func TestFuiteAncienneAggravee(t *testing.T) {
	st := state(t, shop)
	known := published{tracker("bonjourlafuite", "x", on(-60), "Passwords")}
	Reconcile(st, known, on(0))
	check(t, len(Pending(st)), 0, "fuite ancienne")
	known = append(known, breach("Boutique", on(-65), on(5), "Passwords"))
	Reconcile(st, known, on(5))
	check(t, len(st.Alerts), 1, "même fuite")
	check(t, len(Pending(st)), 0, "rien de plus grave qu'annoncé")

	st = state(t, shop)
	known = published{tracker("bonjourlafuite", "x", on(-60), "Bank account numbers")}
	Reconcile(st, known, on(0))
	known = append(known, breach("Boutique", on(-65), on(5), "Passwords"))
	Reconcile(st, known, on(5))
	check(t, len(Pending(st)), 1, "une base révèle que des mots de passe ont aussi fuité")
}

func TestNouvelleFuiteSuivieJusquAuBout(t *testing.T) {
	st := state(t, shop)
	known := published{press("article", on(5))}
	Reconcile(st, known, on(5))
	check(t, len(Pending(st)), 1, "une nouvelle fuite est notifiée")
	check(t, len(Pending(st)), 0, "une seule fois")

	// L'observatoire précise les données : la gravité augmente.
	known = append(known, tracker("bonjourlafuite", "b", on(6), "Email addresses", "Passwords"))
	Reconcile(st, known, on(6))
	check(t, len(st.Alerts), 1, "même fuite, même alerte")
	check(t, len(Pending(st)), 1, "la gravité a augmenté : nouvelle notification")

	// D'autres articles n'apportent rien de neuf.
	known = append(known, press("article 2", on(8)), tracker("observatoire", "f", on(9), "Names"))
	Reconcile(st, known, on(9))
	check(t, len(st.Alerts), 1, "toujours la même alerte")
	check(t, len(Pending(st)), 0, "pas de notification répétée")

	a := &st.Alerts[0]
	for _, s := range Steps(a) {
		if !s.Optional {
			if err := SetStep(a, s.ID, true, on(10)); err != nil {
				t.Fatal(err)
			}
		}
	}
	check(t, a.Status, model.StatusResolved, "toutes les étapes faites")

	// HIBP ajoute la même fuite plus tard, avec un type de données en plus.
	known = append(known, breach("Boutique", on(3), on(40), "Passwords", "Email addresses"))
	Reconcile(st, known, on(40))
	check(t, len(st.Alerts), 1, "fuite ajoutée tardivement par une base")
	check(t, st.Alerts[0].Status, model.StatusResolved, "rien de nouveau à faire")
	known[len(known)-1].Data = append(known[len(known)-1].Data, "Credit cards")
	Reconcile(st, known, on(41))
	check(t, st.Alerts[0].Status, model.StatusOpen, "une carte bancaire ajoute une étape")

	// Une vraie nouvelle fuite, survenue après le traitement.
	Resolve(&st.Alerts[0], on(42))
	known = append(known, breach("Boutique2", on(43), on(45), "Passwords"))
	Reconcile(st, known, on(45))
	check(t, len(st.Alerts), 2, "nouvelle fuite, nouvelle alerte")
	check(t, len(Pending(st)), 1, "et nouvelle notification")
}

func TestFuitesDistinctes(t *testing.T) {
	st := state(t, shop)
	known := published{
		tracker("bonjourlafuite", "1", on(2), "Names"), tracker("observatoire", "1", on(3), "Names"),
		tracker("bonjourlafuite", "2", on(17), "Names"), tracker("observatoire", "2", on(18), "Names"),
	}
	Reconcile(st, known, on(20))
	check(t, len(st.Alerts), 2, "deux fuites rapprochées restent distinctes")
	for _, a := range st.Alerts {
		check(t, len(a.Reports), 2, "chaque fuite réunit ses deux sources")
	}
}

func TestArticleTardifApresTraitement(t *testing.T) {
	st := state(t, shop)
	known := published{tracker("bonjourlafuite", "1", on(-40), "Names")}
	Reconcile(st, known, on(0))
	Ignore(&st.Alerts[0], on(1))
	known = append(known, press("nouvelle affaire", on(10)))
	Reconcile(st, known, on(10))
	check(t, len(st.Alerts), 2, "un article éloigné ne doit pas être absorbé par une alerte classée")
	check(t, len(Pending(st)), 1, "il est notifié")
}

func TestResume(t *testing.T) {
	a := model.Alert{Reports: []model.Report{
		{Incident: tracker("bonjourlafuite", "x", on(-20), "Names")},
		{Incident: breach("Boutique", on(-30), on(-5), "Names")},
		{Incident: breach("Boutique2012", on(-5000), on(-3000), "Passwords")},
	}}
	s := Summarize(&a)
	check(t, s.Leaks, 2, "deux sources décrivent la même fuite")
	check(t, s.Date.Equal(on(-30)) && s.Exact, true, "la date de la fuite prime sur celle de l'article")
	a.Reports = a.Reports[:1]
	s = Summarize(&a)
	check(t, s.Date.Equal(on(-20)) && !s.Exact, true, "à défaut, la date de publication")
}

func TestReglagesDeNotification(t *testing.T) {
	st := state(t, shop)
	st.Settings.NotifyFrom, st.Settings.ConfirmedOnly = model.LevelHigh, true
	known := published{press("a", on(1))}
	Reconcile(st, known, on(1))
	check(t, len(Pending(st)), 0, "sous le seuil choisi")
	known[0].Data = []string{"Passwords"}
	Reconcile(st, known, on(2))
	check(t, len(Pending(st)), 0, "simple article de presse, non confirmé")
	known = append(known, tracker("bonjourlafuite", "b", on(3)))
	Reconcile(st, known, on(3))
	check(t, len(Pending(st)), 1, "grave et recensée")
}

func TestAdresseRecherchee(t *testing.T) {
	st := state(t, model.ServiceInput{Name: "Boutique", Domain: "boutique.fr", Email: "Alice@exemple.fr"})
	known := published{breach("Ancienne", on(-900), on(-800), "Passwords")}
	Reconcile(st, known, on(0))
	check(t, st.Alerts[0].Status, model.StatusOpen, "sans recherche, l'alerte est à traiter")

	st.Emails = map[string]model.EmailCheck{"alice@exemple.fr": {CheckedAt: on(1)}}
	Reconcile(st, known, on(1))
	a := &st.Alerts[0]
	check(t, a.Status, model.StatusIgnored, "fuite ancienne sans l'adresse")
	check(t, a.Auto, true, "classée d'office")
	Reopen(a)
	Reconcile(st, known, on(1))
	check(t, st.Alerts[0].Status, model.StatusOpen, "l'utilisateur a le dernier mot")

	// Fuite récente : jamais classée d'office, gravité ramenée à modérée.
	known = append(known, breach("Récente", on(5), on(6), "Passwords"))
	st.Emails["alice@exemple.fr"] = model.EmailCheck{CheckedAt: on(6)}
	Reconcile(st, known, on(6))
	check(t, len(st.Alerts), 2, "nouvelle alerte")
	b := &st.Alerts[1]
	check(t, b.Status, model.StatusOpen, "à l'utilisateur de décider")
	check(t, risk.AlertLevel(b), model.LevelModerate, "gravité")
	check(t, Steps(b)[0].Optional, true, "changer de mot de passe devient une précaution")

	// Une fuite que HIBP ne révèle pas publiquement reste incertaine.
	known[1].Sensitive = true
	Reconcile(st, known, on(7))
	check(t, st.Alerts[1].Reports[0].Exposure, model.ExposureUnknown, "fuite sensible")

	st.Emails["alice@exemple.fr"] = model.EmailCheck{CheckedAt: on(8), Breaches: []string{"Récente"}}
	Reconcile(st, known, on(8))
	check(t, risk.AlertLevel(&st.Alerts[1]), model.LevelCritical, "adresse trouvée")
}

func TestAdresseTrouveeAilleurs(t *testing.T) {
	st := state(t, model.ServiceInput{Name: "Autre", Domain: "autre.fr", Email: "alice@exemple.fr"})
	known := published{breach("Boutique", on(-900), on(-800), "Passwords")}
	st.Emails = map[string]model.EmailCheck{"alice@exemple.fr": {CheckedAt: on(0), Breaches: []string{"Boutique", "Inconnue"}}}
	Reconcile(st, known, on(0))
	Reconcile(st, known, on(1))
	check(t, len(st.Alerts), 2, "une alerte par site non surveillé")
	check(t, st.Alerts[0].Subject, "Boutique", "nom du site")
	check(t, len(Pending(st)), 0, "fuites anciennes : pas de notification")

	if _, err := st.AddService(model.ServiceInput{Name: "Boutique", Domain: "boutique.fr", Email: "alice@exemple.fr"}, on(2)); err != nil {
		t.Fatal(err)
	}
	Reconcile(st, known, on(2))
	check(t, len(st.Alerts), 2, "l'alerte rejoint le service ajouté")
	for _, a := range st.Alerts {
		if a.Subject == "Boutique" {
			check(t, a.ServiceID != "", true, "alerte rattachée au service")
			check(t, a.Reports[0].Exposure, model.ExposureFound, "adresse trouvée")
		}
	}
	st.Emails["alice@exemple.fr"] = model.EmailCheck{CheckedAt: on(9), Breaches: []string{"Boutique", "Inconnue", "Nouvelle"}}
	known = append(known, model.Incident{Source: hibp, Kind: model.KindDatabase, Ref: "Nouvelle", Title: "Nouvelle", Domain: "nouvelle.fr", Date: on(3), Published: on(8), Data: []string{"Passwords"}})
	Reconcile(st, known, on(9))
	check(t, len(Pending(st)), 1, "nouvelle fuite contenant l'adresse, sur un site non surveillé")
}

func TestActions(t *testing.T) {
	st := state(t, shop)
	Reconcile(st, published{breach("Boutique", on(1), on(2), "Passwords")}, on(2))
	a := &st.Alerts[0]
	if err := SetStep(a, "inconnue", true, on(2)); err == nil {
		t.Fatal("étape inconnue acceptée")
	}
	Resolve(a, on(3))
	check(t, complete(a), true, "étapes marquées comme faites")
	if err := SetStep(a, "password", false, on(3)); err != nil {
		t.Fatal(err)
	}
	check(t, a.Status, model.StatusOpen, "décocher une étape rouvre l'alerte")
	Resolve(a, on(4))
	Reopen(a)
	check(t, len(a.Done), 0, "rouvrir une alerte terminée remet les étapes à faire")
	Ignore(a, on(5))
	Reconcile(st, published{breach("Boutique", on(1), on(2), "Passwords", "Credit cards")}, on(6))
	check(t, st.Alerts[0].Status, model.StatusIgnored, "une alerte écartée par l'utilisateur le reste")
}
