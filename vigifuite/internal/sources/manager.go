package sources

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
)

const (
	// snapshotFormat change quand la lecture des sources évolue : les réponses
	// en cache sont alors redemandées en entier.
	snapshotFormat = 2

	retention    = 400 * 24 * time.Hour // articles gardés après leur disparition du flux
	maxPerSource = 5000

	manualGap = 5 * time.Minute // délai minimal entre deux vérifications demandées par l'utilisateur
	maxDelay  = 6 * time.Hour   // attente maximale après des échecs répétés

	missedShown = 3 * 24 * time.Hour // durée pendant laquelle une période manquée est rappelée
)

// Period est un intervalle de temps.
type Period struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Snapshot est la dernière réponse connue d'une source.
type Snapshot struct {
	Format       int              `json:"format"`
	ETag         string           `json:"etag,omitempty"`
	LastModified string           `json:"lastModified,omitempty"`
	Marker       string           `json:"marker,omitempty"`
	CheckedAt    time.Time        `json:"checkedAt,omitzero"` // dernière vérification réussie
	FullAt       time.Time        `json:"fullAt,omitzero"`    // dernier téléchargement complet
	TriedAt      time.Time        `json:"triedAt,omitzero"`   // dernière tentative
	RetryAt      time.Time        `json:"retryAt,omitzero"`   // pas de nouvelle tentative avant
	Limited      bool             `json:"limited,omitempty"`  // le site a demandé de patienter
	Failures     int              `json:"failures,omitempty"`
	Error        string           `json:"error,omitempty"`
	Missed       *Period          `json:"missed,omitempty"` // dernière période dont des articles ont pu échapper
	Incidents    []model.Incident `json:"-"`                // enregistrés dans un fichier à part
}

// Status décrit l'état d'une source pour l'interface.
type Status struct {
	Source
	Enabled   bool      `json:"enabled"`
	CheckedAt time.Time `json:"checkedAt,omitzero"`
	RetryAt   time.Time `json:"retryAt,omitzero"`
	Error     string    `json:"error,omitempty"`
	Count     int       `json:"count"`
	Missed    *Period   `json:"missed,omitempty"`
}

// Manager tient à jour le cache de toutes les sources. Ce cache ne contient que
// des informations publiques.
type Manager struct {
	client *fetch.Client
	dir    string
	list   []Source

	refreshing sync.Mutex // une seule mise à jour à la fois

	mu    sync.RWMutex
	snaps map[string]Snapshot
}

// NewManager charge le cache présent dans dir.
func NewManager(dir string, client *fetch.Client, list []Source) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{client: client, dir: dir, list: list, snaps: map[string]Snapshot{}}
	metas := map[string]Snapshot{}
	if err := readJSON(m.metaPath(), &metas); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("cache des sources illisible, il sera reconstruit", "erreur", err)
	}
	for id := range metas {
		if !slices.ContainsFunc(list, func(s Source) bool { return s.ID == id }) && filepath.Base(id) == id {
			os.Remove(m.incidentsPath(id)) // source retirée de l'application
		}
	}
	for _, s := range list {
		snap := metas[s.ID]
		if err := readJSON(m.incidentsPath(s.ID), &snap.Incidents); err != nil {
			continue // jamais chargée, ou fichier perdu : la source repart de zéro
		}
		if snap.Format != snapshotFormat {
			snap.ETag, snap.LastModified, snap.Marker = "", "", ""
		}
		m.snaps[s.ID] = snap
	}
	return m, nil
}

func (m *Manager) metaPath() string { return filepath.Join(m.dir, "sources.json") }

func (m *Manager) incidentsPath(id string) string { return filepath.Join(m.dir, id+".json") }

// Refresh interroge les sources dont c'est le tour et indique si de nouvelles
// informations sont disponibles. manual signale une demande de l'utilisateur,
// qui raccourcit les délais sans jamais dépasser les limites des sites.
func (m *Manager) Refresh(ctx context.Context, enabled func(string) bool, manual bool) bool {
	m.refreshing.Lock()
	defer m.refreshing.Unlock()

	var wg sync.WaitGroup
	var mu sync.Mutex
	changed := false
	for _, s := range m.list {
		if !enabled(s.ID) || !m.due(s, manual) {
			continue
		}
		wg.Go(func() {
			if m.refresh(ctx, s) {
				mu.Lock()
				changed = true
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if ctx.Err() == nil {
		m.saveMeta()
	}
	return changed
}

func (m *Manager) snapshot(id string) Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.snaps[id]
}

func (m *Manager) due(s Source, manual bool) bool {
	snap, now := m.snapshot(s.ID), time.Now()
	if snap.TriedAt.After(now) { // l'horloge a été reculée
		return true
	}
	if manual {
		if snap.Error != "" {
			return !(snap.Limited && now.Before(snap.RetryAt)) && now.Sub(snap.TriedAt) >= time.Minute
		}
		return now.Sub(snap.CheckedAt) >= max(manualGap, s.Every/12)
	}
	if snap.Error != "" {
		return !now.Before(snap.RetryAt)
	}
	// Une petite marge évite de sauter un tour quand les délais coïncident.
	return now.Sub(snap.CheckedAt) >= s.Every-2*time.Minute
}

func (m *Manager) refresh(ctx context.Context, s Source) (changed bool) {
	prev := m.snapshot(s.ID)
	now := time.Now()
	res, err := s.load(ctx, m.client, s, prev, now)
	if ctx.Err() != nil {
		return false // arrêt de l'application : ce n'est pas une panne
	}

	next := prev
	next.TriedAt = now
	if err != nil {
		next.Failures++
		next.Error = err.Error()
		delay := backoff(next.Failures)
		next.Limited = false
		var fe *fetch.Error
		if errors.As(err, &fe) && fe.RetryAfter > 0 {
			delay, next.Limited = max(delay, fe.RetryAfter), true
		}
		next.RetryAt = now.Add(delay)
		slog.Warn("source indisponible", "source", s.ID, "erreur", err, "nouvel essai dans", delay.Round(time.Second))
	} else {
		next.Failures, next.Error, next.RetryAt, next.Limited = 0, "", time.Time{}, false
		next.Format = snapshotFormat
		if !res.unchanged {
			if s.Kind != model.KindDatabase && len(prev.Incidents) > 0 && !overlap(prev.Incidents, res.incidents) {
				// Le flux a été entièrement renouvelé depuis la dernière lecture.
				next.Missed = &Period{prev.CheckedAt, now}
			}
			next.Incidents = merge(prev, res.incidents, s.Kind, now)
			next.ETag, next.LastModified, next.Marker, next.FullAt = res.etag, res.lastModified, res.marker, now
			if err := writeJSON(m.incidentsPath(s.ID), next.Incidents); err != nil {
				slog.Error("cache non enregistré", "source", s.ID, "erreur", err)
			}
			changed = true
		}
		next.CheckedAt = now
		slog.Info("source vérifiée", "source", s.ID, "fuites", len(next.Incidents), "nouveau", !res.unchanged)
	}
	m.mu.Lock()
	m.snaps[s.ID] = next
	m.mu.Unlock()
	return changed
}

// backoff espace les tentatives après chaque échec : 5, 10, 20, 40 minutes…
// Une part de hasard évite que tous les utilisateurs reviennent en même temps.
func backoff(failures int) time.Duration {
	d := maxDelay
	if failures < 8 {
		d = min(5*time.Minute<<(failures-1), maxDelay)
	}
	return d + rand.N(d/5)
}

// overlap indique si deux listes ont une fuite en commun.
func overlap(a, b []model.Incident) bool {
	known := references(a)
	return slices.ContainsFunc(b, func(in model.Incident) bool { return known[in.Ref] })
}

func references(list []model.Incident) map[string]bool {
	refs := make(map[string]bool, len(list))
	for _, in := range list {
		refs[in.Ref] = true
	}
	return refs
}

// merge complète la nouvelle réponse avec ce que le cache savait déjà.
func merge(prev Snapshot, fresh []model.Incident, kind model.Kind, now time.Time) []model.Incident {
	known := make(map[string]model.Incident, len(prev.Incidents))
	for _, in := range prev.Incidents {
		known[in.Ref] = in
	}
	present := make(map[string]bool, len(fresh))
	out := make([]model.Incident, 0, len(fresh))
	for _, in := range fresh {
		present[in.Ref] = true
		if old, ok := known[in.Ref]; ok {
			in.Absent = old.Absent
			if in.Published.IsZero() || !old.Published.IsZero() && old.Published.Before(in.Published) {
				in.Published = old.Published
			}
		} else if !prev.CheckedAt.IsZero() {
			in.Absent = prev.CheckedAt
			if in.Published.IsZero() {
				in.Published = now
			}
		}
		out = append(out, in)
	}
	// Un flux ne contient que les derniers articles : on garde les précédents.
	if kind != model.KindDatabase {
		for _, in := range prev.Incidents {
			if !present[in.Ref] && now.Sub(in.Published) < retention {
				out = append(out, in)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Published.After(out[j].Published) })
	if len(out) > maxPerSource {
		out = out[:maxPerSource]
	}
	return out
}

// Incidents renvoie toutes les fuites connues des sources actives.
func (m *Manager) Incidents(enabled func(string) bool) []model.Incident {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Incident
	for _, s := range m.list {
		if enabled(s.ID) {
			out = append(out, m.snaps[s.ID].Incidents...)
		}
	}
	return out
}

// Status décrit chaque source.
func (m *Manager) Status(enabled func(string) bool) []Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Status, 0, len(m.list))
	for _, s := range m.list {
		snap := m.snaps[s.ID]
		st := Status{
			Source: s, Enabled: enabled(s.ID), CheckedAt: snap.CheckedAt, RetryAt: snap.RetryAt,
			Error: snap.Error, Count: len(snap.Incidents),
		}
		if snap.Missed != nil && time.Since(snap.Missed.To) < missedShown {
			st.Missed = snap.Missed
		}
		out = append(out, st)
	}
	return out
}

func (m *Manager) saveMeta() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if err := writeJSON(m.metaPath(), m.snaps); err != nil {
		slog.Error("cache non enregistré", "erreur", err)
	}
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func writeJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
