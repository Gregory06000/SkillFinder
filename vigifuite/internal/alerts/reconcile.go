// Package alerts crée les alertes à partir des fuites publiées, réunit les
// signalements d'une même fuite et suit le traitement de chaque alerte.
package alerts

import (
	"maps"
	"slices"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/risk"
)

// hibp est la seule source qui permet de rechercher une adresse e-mail.
const hibp = "hibp"

// recent est l'ancienneté sous laquelle une fuite est traitée comme nouvelle même
// si elle précède l'ajout du service : c'est souvent elle qui pousse à l'ajouter.
const recent = 30 * day

// isPast indique si une fuite était déjà ancienne quand la surveillance a commencé.
func isPast(in model.Incident, since time.Time) bool { return !in.NewSince(since.Add(-recent)) }

// Known donne accès aux fuites déjà téléchargées.
type Known interface {
	// For renvoie les fuites qui concernent un service, de la plus ancienne à la
	// plus récente.
	For(s model.Service) []model.Incident
	// Breach renvoie une fuite de Have I Been Pwned d'après son nom.
	Breach(name string) (model.Incident, bool)
}

// Reconcile met les alertes à jour d'après les fuites connues. Sans information
// nouvelle, elle ne change rien : elle peut être relancée à tout moment.
func Reconcile(st *model.State, known Known, now time.Time) {
	for _, s := range st.Services {
		fresh := map[string]bool{} // alertes signalées depuis l'ajout du service
		incidents := known.For(s)
		// Les fuites anciennes d'abord : quand une base publie aujourd'hui une
		// fuite connue ailleurs depuis des années, elle rejoint l'alerte ancienne.
		for _, old := range []bool{true, false} {
			for _, in := range incidents {
				if isPast(in, s.Since) != old {
					continue
				}
				id := attach(st, s, in, now)
				if in.NewSince(s.Since) {
					fresh[id] = true
				}
			}
		}
		for i := range st.Alerts {
			if a := &st.Alerts[i]; a.ServiceID == s.ID {
				a.Subject = s.Name
				expose(a, s, st.Emails)
				settle(a, now)
				if a.Past && !fresh[a.ID] {
					// Une fuite ancienne s'affiche mais ne déclenche pas de notification.
					a.Notified = max(a.Notified, severity(a))
				}
			}
		}
	}
	reconcileEmails(st, known, now)
}

// attach range une fuite dans les alertes d'un service et renvoie l'identifiant
// de l'alerte choisie.
func attach(st *model.State, s model.Service, in model.Incident, now time.Time) string {
	var best, past *model.Alert
	closest := noMatch
	for i := range st.Alerts {
		a := &st.Alerts[i]
		if a.ServiceID != s.ID {
			continue
		}
		if a.Past {
			past = a
		}
		for j := range a.Reports {
			if r := &a.Reports[j]; r.Source == in.Source && r.Ref == in.Ref {
				r.Incident = in // la source a pu préciser ou corriger ses informations
				return a.ID
			}
		}
		if d, ok := gap(a, in); ok && d < closest {
			best, closest = a, d
		}
	}

	if best == nil && isPast(in, s.Since) {
		if past == nil {
			st.Alerts = append(st.Alerts, model.Alert{ID: model.NewID(), ServiceID: s.ID, Past: true, Status: model.StatusOpen, DetectedAt: now})
			past = &st.Alerts[len(st.Alerts)-1]
		}
		best = past
	}
	if best == nil {
		st.Alerts = append(st.Alerts, model.Alert{ID: model.NewID(), ServiceID: s.ID, Status: model.StatusOpen, DetectedAt: now})
		best = &st.Alerts[len(st.Alerts)-1]
	}
	best.Reports = append(best.Reports, model.Report{Incident: in})
	return best.ID
}

const day = 24 * time.Hour

// Écarts maximaux entre deux signalements d'une même fuite.
const (
	betweenDates    = 45 * day // deux dates de fuite, parfois approximatives
	betweenArticles = 21 * day // deux articles sans date de fuite
	untilArticle    = 90 * day // de la fuite à sa révélation
	noMatch         = 365 * day
)

// gap mesure l'écart entre une fuite et une alerte, si elles peuvent désigner le
// même événement.
func gap(a *model.Alert, in model.Incident) (time.Duration, bool) {
	if !a.ClosedAt.IsZero() && in.Date.After(a.ClosedAt) {
		return 0, false // nouvelle fuite, survenue après le traitement de la précédente
	}
	best := noMatch
	for _, r := range a.Reports {
		d, ok := apart(r.Incident, in)
		if !ok {
			continue
		}
		if r.Source == in.Source && in.Kind != model.KindPress {
			return 0, false // une base ne publie pas deux fois la même fuite
		}
		best = min(best, d)
	}
	return best, best < noMatch
}

// apart mesure l'écart entre deux signalements et indique s'il est compatible
// avec un même événement.
func apart(a, b model.Incident) (time.Duration, bool) {
	switch {
	case !a.Date.IsZero() && !b.Date.IsZero():
		d := a.Date.Sub(b.Date).Abs()
		return d, d <= betweenDates
	case a.Date.IsZero() && b.Date.IsZero():
		d := a.Published.Sub(b.Published).Abs()
		return d, d <= betweenArticles && !a.Published.IsZero() && !b.Published.IsZero()
	case a.Date.IsZero():
		a, b = b, a
	}
	d := b.Published.Sub(a.Date)
	return d.Abs(), !b.Published.IsZero() && d >= -7*day && d <= untilArticle
}

// expose reporte sur une alerte le résultat des recherches d'adresse e-mail.
func expose(a *model.Alert, s model.Service, checks map[string]model.EmailCheck) {
	for i := range a.Reports {
		r := &a.Reports[i]
		if r.Source != hibp {
			continue
		}
		r.Exposure = model.ExposureUnknown
		if s.Email == "" {
			// Adresse du compte inconnue : on ne peut que confirmer une présence.
			for _, c := range checks {
				if slices.Contains(c.Breaches, r.Ref) {
					r.Exposure = model.ExposureFound
				}
			}
			continue
		}
		c, checked := checks[model.EmailKey(s.Email)]
		switch {
		case !checked:
		case slices.Contains(c.Breaches, r.Ref):
			r.Exposure = model.ExposureFound
		case !r.Sensitive && !r.Published.After(c.CheckedAt):
			r.Exposure = model.ExposureAbsent
		}
	}
}

// absent indique si l'adresse de l'utilisateur manque dans toutes les fuites de
// l'alerte. Le signalement d'une autre source est couvert par celui de Have I
// Been Pwned lorsqu'ils portent sur le même événement.
func absent(a *model.Alert) bool {
	var missing []model.Report
	for _, r := range a.Reports {
		if r.Exposure == model.ExposureAbsent {
			missing = append(missing, r)
		}
	}
	for _, r := range a.Reports {
		covered := slices.ContainsFunc(missing, func(m model.Report) bool {
			_, same := apart(m.Incident, r.Incident)
			return same || m.Source == r.Source && m.Ref == r.Ref
		})
		if r.Exposure == model.ExposureFound || !covered {
			return false
		}
	}
	return len(missing) > 0
}

// settle met l'état d'une alerte en accord avec son contenu.
func settle(a *model.Alert, now time.Time) {
	switch {
	case a.Status == model.StatusOpen && a.Past && !a.Kept && absent(a):
		// Fuite ancienne où l'adresse ne figure pas : rien à faire. Pour une fuite
		// récente, c'est à l'utilisateur d'en décider.
		a.Status, a.Auto, a.ClosedAt = model.StatusIgnored, true, now
	case a.Status == model.StatusIgnored && a.Auto && !absent(a):
		a.Status, a.Auto, a.ClosedAt = model.StatusOpen, false, time.Time{}
	case a.Status == model.StatusResolved && !complete(a):
		// De nouvelles données compromises ajoutent des étapes à faire.
		a.Status, a.ClosedAt = model.StatusOpen, time.Time{}
	}
}

// reconcileEmails crée une alerte pour chaque fuite où figure une adresse de
// l'utilisateur, sur un site qu'il ne surveille pas encore.
func reconcileEmails(st *model.State, known Known, now time.Time) {
	covered := map[string]bool{} // fuites déjà rattachées à un service
	since := map[string]time.Time{}
	for _, s := range st.Services {
		key := model.EmailKey(s.Email)
		if t, ok := since[key]; key != "" && (!ok || s.Since.Before(t)) {
			since[key] = s.Since
		}
		for _, in := range known.For(s) {
			if in.Source == hibp {
				covered[key+"|"+in.Ref] = true
			}
		}
	}

	existing := map[string]bool{}
	st.Alerts = slices.DeleteFunc(st.Alerts, func(a model.Alert) bool {
		if a.ServiceID != "" || len(a.Reports) == 0 {
			return false
		}
		key, ref := model.EmailKey(a.Email), a.Reports[0].Ref
		if covered[key+"|"+ref] || covered["|"+ref] {
			return true // le site est maintenant surveillé
		}
		existing[key+"|"+ref] = true
		return false
	})

	for _, email := range slices.Sorted(maps.Keys(st.Emails)) {
		for _, ref := range st.Emails[email].Breaches {
			if covered[email+"|"+ref] || covered["|"+ref] || existing[email+"|"+ref] {
				continue
			}
			in, ok := known.Breach(ref)
			if !ok {
				in = model.Incident{Source: hibp, Kind: model.KindDatabase, Ref: ref, Title: ref, Trust: model.TrustConfirmed}
			}
			a := model.Alert{
				ID: model.NewID(), Subject: in.Title, Email: email, Past: isPast(in, since[email]),
				Status: model.StatusOpen, DetectedAt: now,
				Reports: []model.Report{{Incident: in, Exposure: model.ExposureFound}},
			}
			if a.Past {
				a.Notified = severity(&a)
			}
			st.Alerts = append(st.Alerts, a)
		}
	}
}

// severity est la gravité des données, sans tenir compte de l'ancienneté : elle
// sert à repérer qu'une alerte s'est aggravée.
func severity(a *model.Alert) model.Level { return risk.Level(risk.Data(a)) }

// Pending renvoie les alertes à notifier et les marque comme notifiées. Une
// alerte n'est signalée de nouveau que si sa gravité augmente.
func Pending(st *model.State) []model.Alert {
	var out []model.Alert
	for i := range st.Alerts {
		a := &st.Alerts[i]
		level := severity(a)
		if a.Status != model.StatusOpen || level <= a.Notified || risk.AlertLevel(a) < st.Settings.NotifyFrom ||
			st.Settings.ConfirmedOnly && a.Trust() < model.TrustListed {
			continue
		}
		a.Notified = level
		out = append(out, *a)
	}
	return out
}
