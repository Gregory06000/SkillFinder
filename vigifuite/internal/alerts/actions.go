package alerts

import (
	"errors"
	"slices"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/risk"
)

// ErrNoStep signale une étape qui ne fait pas partie de l'alerte.
var ErrNoStep = errors.New("cette étape n'existe pas pour cette alerte")

// Steps renvoie la liste d'actions d'une alerte.
func Steps(a *model.Alert) []risk.Step {
	c := risk.Context{Service: a.Subject, Data: risk.Data(a), Past: a.Past, Absent: absent(a), Spam: len(a.Reports) > 0}
	for _, r := range a.Reports {
		c.Stealer = c.Stealer || r.Stealer
		c.Spam = c.Spam && r.Spam
		if (len(r.Data) == 0 || risk.HasCredentials(r.Data)) && r.When().After(c.Since) {
			c.Since = r.When()
		}
	}
	return risk.Steps(c)
}

// Summary résume les signalements d'une alerte.
type Summary struct {
	Leaks int       // nombre de fuites distinctes
	Date  time.Time // date de la plus récente
	Exact bool      // date de la fuite elle-même, et non de sa publication
}

// Summarize compte les fuites réunies dans une alerte. Plusieurs sources décrivent
// souvent la même, avec une date plus ou moins précise.
func Summarize(a *model.Alert) Summary {
	type leak struct {
		model.Incident
		exact bool
	}
	var leaks []leak
	for _, r := range a.Reports {
		i := slices.IndexFunc(leaks, func(l leak) bool { _, same := apart(l.Incident, r.Incident); return same })
		switch exact := !r.Date.IsZero(); {
		case i < 0:
			leaks = append(leaks, leak{r.Incident, exact})
		case exact && (!leaks[i].exact || r.Source == hibp), // la base de référence fait foi
			!exact && !leaks[i].exact && r.Published.Before(leaks[i].Published):
			leaks[i] = leak{r.Incident, exact}
		}
	}
	s := Summary{Leaks: len(leaks)}
	for _, l := range leaks {
		if w := l.When(); w.After(s.Date) {
			s.Date, s.Exact = w, l.exact
		}
	}
	return s
}

// complete indique si toutes les étapes nécessaires sont faites.
func complete(a *model.Alert) bool {
	for _, s := range Steps(a) {
		if _, done := a.Done[s.ID]; !done && !s.Optional {
			return false
		}
	}
	return true
}

// SetStep coche ou décoche une étape. L'alerte est classée quand la dernière
// étape nécessaire est faite, et rouverte si l'une d'elles est décochée.
func SetStep(a *model.Alert, id string, done bool, now time.Time) error {
	valid := false
	for _, s := range Steps(a) {
		valid = valid || s.ID == id
	}
	if !valid {
		return ErrNoStep
	}
	if done {
		mark(a, id, now)
	} else {
		delete(a.Done, id)
	}
	switch finished := complete(a); {
	case finished && a.Status == model.StatusOpen:
		a.Status, a.ClosedAt = model.StatusResolved, now
	case !finished && a.Status == model.StatusResolved:
		a.Status, a.ClosedAt = model.StatusOpen, time.Time{}
	}
	return nil
}

// Resolve classe une alerte en considérant toutes les étapes nécessaires faites.
func Resolve(a *model.Alert, now time.Time) {
	for _, s := range Steps(a) {
		if !s.Optional {
			mark(a, s.ID, now)
		}
	}
	a.Status, a.Auto, a.ClosedAt = model.StatusResolved, false, now
}

// Ignore classe une alerte qui ne concerne pas l'utilisateur.
func Ignore(a *model.Alert, now time.Time) {
	a.Status, a.Auto, a.ClosedAt = model.StatusIgnored, false, now
}

// Reopen remet une alerte à traiter.
func Reopen(a *model.Alert) {
	if complete(a) {
		a.Done = nil
	}
	a.Status, a.Auto, a.Kept, a.ClosedAt = model.StatusOpen, false, true, time.Time{}
}

func mark(a *model.Alert, id string, now time.Time) {
	if a.Done == nil {
		a.Done = map[string]time.Time{}
	}
	if _, ok := a.Done[id]; !ok {
		a.Done[id] = now
	}
}
