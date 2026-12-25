// Package monitor vérifie régulièrement les sources, met les alertes à jour et
// envoie les notifications.
package monitor

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"vigifuite/internal/alerts"
	"vigifuite/internal/catalog"
	"vigifuite/internal/hibp"
	"vigifuite/internal/links"
	"vigifuite/internal/model"
	"vigifuite/internal/notify"
	"vigifuite/internal/sources"
	"vigifuite/internal/store"
)

// heartbeat est la fréquence à laquelle l'horloge est consultée. Comparer des
// heures réelles, plutôt que programmer un long compte à rebours, permet de
// rattraper la vérification manquée quand l'ordinateur sort de veille.
const heartbeat = 20 * time.Second

// Engine est le moteur de surveillance.
type Engine struct {
	Store     *store.Store
	Sources   *sources.Manager
	Catalog   *catalog.Catalog
	HIBP      *hibp.Client
	Sender    *notify.Sender
	Effective func(model.Settings) model.Settings // réglages imposés par l'environnement

	wake chan struct{}

	mu      sync.Mutex
	known   *known
	running bool
	last    time.Time // fin de la dernière vérification
	next    time.Time // prochaine vérification prévue
	plan    cachedPlan
}

// Status décrit l'activité du moteur pour l'interface.
type Status struct {
	Running bool      `json:"running"`
	Paused  bool      `json:"paused"`
	Last    time.Time `json:"last,omitzero"`
	Next    time.Time `json:"next,omitzero"`
}

// Init prépare le moteur. Elle doit être appelée avant toute autre méthode.
func (e *Engine) Init() {
	e.wake = make(chan struct{}, 1)
	if e.Effective == nil {
		e.Effective = func(s model.Settings) model.Settings { return s }
	}
	e.rebuild()
}

// Settings renvoie les réglages effectifs.
func (e *Engine) Settings() model.Settings {
	var s model.Settings
	e.Store.View(func(st *model.State) { s = st.Settings })
	return e.Effective(s)
}

// Run surveille jusqu'à l'annulation du contexte.
func (e *Engine) Run(ctx context.Context) {
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	e.cycle(ctx, false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.wake:
			e.cycle(ctx, true)
		case <-tick.C:
			if e.due(time.Now()) {
				e.cycle(ctx, false)
			} else {
				e.deliver(ctx)
			}
		}
	}
}

// CheckNow demande une vérification immédiate.
func (e *Engine) CheckNow() {
	select {
	case e.wake <- struct{}{}:
	default: // une demande est déjà en attente
	}
}

// Status décrit l'activité en cours.
func (e *Engine) Status() Status {
	paused := e.Settings().Paused
	e.mu.Lock()
	defer e.mu.Unlock()
	s := Status{Running: e.running, Paused: paused, Last: e.last}
	if !paused {
		s.Next = e.next
	}
	return s
}

func (e *Engine) due(now time.Time) bool {
	if e.Settings().Paused {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	// Round(0) retire l'horloge monotone, qui s'arrête pendant la veille. Une
	// échéance trop lointaine signale une horloge reculée.
	now = now.Round(0)
	return !now.Before(e.next) || e.next.Sub(now) > 2*model.MaxInterval*time.Minute
}

// schedule choisit l'heure de la prochaine vérification. Une part de hasard
// évite que toutes les installations interrogent les sites à la même seconde.
func (e *Engine) schedule(now time.Time, set model.Settings) {
	interval := time.Duration(set.Interval) * time.Minute
	next := now.Add(interval + rand.N(interval/10+1))
	// Une source en panne est réessayée sans attendre le tour suivant.
	for _, s := range e.Sources.Status(set.SourceEnabled) {
		if s.Enabled && s.RetryAt.After(now) && s.RetryAt.Before(next) {
			next = s.RetryAt
		}
	}
	e.mu.Lock()
	e.next = next.Round(0)
	e.mu.Unlock()
}

// Reschedule tient compte d'un nouvel intervalle entre deux vérifications.
func (e *Engine) Reschedule() {
	e.mu.Lock()
	last := e.last
	e.mu.Unlock()
	if last.IsZero() {
		last = time.Now()
	}
	e.schedule(last, e.Settings())
}

// cycle effectue une vérification complète.
func (e *Engine) cycle(ctx context.Context, manual bool) {
	set := e.Settings()
	if set.Paused && !manual {
		return
	}
	e.setRunning(true)
	defer e.setRunning(false)

	if e.Sources.Refresh(ctx, set.SourceEnabled, manual) {
		e.rebuild()
	}
	if ctx.Err() != nil {
		return
	}
	e.checkEmails(ctx, set)
	if err := e.Evaluate(); err != nil {
		slog.Error("mise à jour des alertes impossible", "erreur", err)
	}
	e.deliver(ctx)

	now := time.Now()
	e.schedule(now, set)
	e.mu.Lock()
	e.last = now
	e.mu.Unlock()
}

func (e *Engine) setRunning(on bool) {
	e.mu.Lock()
	e.running = on
	e.mu.Unlock()
}

// rebuild indexe les fuites des sources actives.
func (e *Engine) rebuild() {
	set := e.Settings()
	k := newKnown(e.Sources.Incidents(set.SourceEnabled), e.Catalog)
	e.mu.Lock()
	e.known = k
	e.mu.Unlock()
}

// SourcesChanged tient compte d'un changement dans le choix des sources.
func (e *Engine) SourcesChanged() {
	e.rebuild()
	e.CheckNow()
}

// Evaluate recalcule les alertes avec les informations déjà téléchargées, sans
// accéder au réseau, et met en file les notifications nécessaires.
func (e *Engine) Evaluate() error {
	e.mu.Lock()
	k := e.known
	e.mu.Unlock()
	return e.Store.Update(func(st *model.State) error {
		now := time.Now().UTC()
		alerts.Reconcile(st, k.fresh(), now)
		if settled(st, now) {
			e.enqueue(st, alerts.Pending(st), now)
		}
		return nil
	})
}

// settled indique que l'utilisateur a fini de choisir ses premiers services. D'ici
// là, les fuites trouvées s'affichent sous ses yeux : les notifier une à une
// serait inutile.
func settled(st *model.State, now time.Time) bool {
	return st.Settings.Welcomed || len(st.Services) > 0 && now.Sub(st.Services[0].Since) > 15*time.Minute
}

// enqueue prépare un message par canal pour l'ensemble des nouvelles alertes.
func (e *Engine) enqueue(st *model.State, list []model.Alert, now time.Time) {
	if len(list) == 0 {
		return
	}
	set := e.Effective(st.Settings)
	link := func(a model.Alert) string {
		if s := st.Service(a.ServiceID); s != nil {
			return links.Resolve(*s, e.Catalog).Password.URL
		}
		return ""
	}
	channels := notify.Enabled(&set)
	slog.Info("nouvelles alertes", "nombre", len(list), "canaux", channels)
	for _, ch := range channels {
		discreet := set.Discreet && ch != notify.Desktop
		st.Outbox = append(st.Outbox, model.Delivery{
			ID: model.NewID(), Channel: ch, Message: notify.Compose(list, discreet, link), Created: now, NextTry: now,
		})
	}
}

// Recent renvoie les fuites publiées depuis un an, pour la page d'actualité.
func (e *Engine) Recent(limit int) []model.Incident {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.known.recent(time.Now().AddDate(-1, 0, 0), limit)
}
