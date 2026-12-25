package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/fetch"
	"vigifuite/internal/hibp"
	"vigifuite/internal/model"
	"vigifuite/internal/notify"
	"vigifuite/internal/sources"
	"vigifuite/internal/store"
	"vigifuite/internal/vault"
)

// internet imite les sites interrogés. Son contenu est fictif.
type internet struct {
	mu       sync.Mutex
	breaches []map[string]any
	articles []string
	discord  []string // messages reçus
	refuse   int      // code renvoyé par Discord, 0 pour accepter
	emails   map[string][]string
	asked    []string
	during   func() // appelée pendant la recherche d'une adresse
}

func (n *internet) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked = append(n.asked, r.URL.Path)
	switch {
	case r.URL.Path == "/hibp/latestbreach":
		_ = json.NewEncoder(w).Encode(n.breaches[len(n.breaches)-1])
	case r.URL.Path == "/hibp/breaches":
		_ = json.NewEncoder(w).Encode(n.breaches)
	case r.URL.Path == "/hibp/subscription/status":
		fmt.Fprint(w, `{"SubscriptionName":"Core 1","Rpm":60000}`)
	case strings.HasPrefix(r.URL.Path, "/hibp/breachedaccount/"):
		if n.during != nil {
			n.during()
		}
		list, ok := n.emails[strings.TrimPrefix(r.URL.Path, "/hibp/breachedaccount/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out := []map[string]string{}
		for _, name := range list {
			out = append(out, map[string]string{"Name": name})
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.URL.Path == "/feed":
		fmt.Fprintf(w, `<rss version="2.0"><channel>%s</channel></rss>`, strings.Join(n.articles, ""))
	case r.URL.Path == "/discord":
		if n.refuse != 0 {
			w.WriteHeader(n.refuse)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		n.discord = append(n.discord, string(raw))
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}

func (n *internet) publish(title, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.articles = append(n.articles, fmt.Sprintf(`<item><title>%s</title><guid>%d</guid><pubDate>%s</pubDate><description>%s</description></item>`,
		title, len(n.articles), time.Now().Format(time.RFC1123Z), body))
}

func (n *internet) add(name, domain string, added time.Time, data ...string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.breaches = append(n.breaches, map[string]any{"Name": name, "Title": name, "Domain": domain, "BreachDate": added.AddDate(0, 0, -3).Format(time.DateOnly),
		"AddedDate": added.UTC().Format(time.RFC3339), "DataClasses": data, "IsVerified": true})
}

func (n *internet) sent() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.discord)
}

type bench struct {
	t   *testing.T
	dir string
	url string
	net *internet
}

func newBench(t *testing.T) *bench {
	n := &internet{emails: map[string][]string{}}
	n.add("Ancienne", "tartempion.fr", time.Now().AddDate(-3, 0, 0), "Passwords", "Email addresses")
	srv := httptest.NewServer(n)
	t.Cleanup(srv.Close)
	return &bench{t, t.TempDir(), srv.URL, n}
}

// start lance l'application comme après un redémarrage, une heure plus tard.
func (b *bench) start() *Engine {
	b.t.Helper()
	b.age(time.Hour)
	must := func(err error) {
		if err != nil {
			b.t.Helper()
			b.t.Fatal(err)
		}
	}
	v, err := vault.Open(vault.Options{Dir: b.dir})
	must(err)
	st, err := store.Open(v)
	must(err)
	cat, err := catalog.Open()
	must(err)
	client := fetch.New("Test/1", 0)
	list := sources.All(func(id string) string {
		switch id {
		case "hibp":
			return b.url + "/hibp"
		case "bonjourlafuite":
			return b.url + "/feed"
		}
		return b.url + "/panne"
	})
	m, err := sources.NewManager(filepath.Join(b.dir, "cache"), client, list)
	must(err)
	e := &Engine{
		Store: st, Sources: m, Catalog: cat, Sender: &notify.Sender{HTTP: client},
		HIBP: &hibp.Client{HTTP: client, API: b.url + "/hibp", Passwords: b.url},
		Effective: func(s model.Settings) model.Settings {
			s.Desktop, s.Discord = false, model.Webhook{Enabled: true, URL: b.url + "/discord"}
			return s
		},
	}
	e.Init()
	return e
}

// age vieillit le cache et les notifications en attente.
func (b *bench) age(d time.Duration) {
	path := filepath.Join(b.dir, "cache", "sources.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	snaps := map[string]sources.Snapshot{}
	if err := json.Unmarshal(raw, &snaps); err != nil {
		b.t.Fatal(err)
	}
	for id, s := range snaps {
		s.CheckedAt, s.TriedAt, s.RetryAt = s.CheckedAt.Add(-d), s.TriedAt.Add(-d), s.RetryAt.Add(-d)
		snaps[id] = s
	}
	raw, _ = json.Marshal(snaps)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		b.t.Fatal(err)
	}
}

func (e *Engine) addForTest(t *testing.T, in model.ServiceInput) {
	t.Helper()
	if err := e.Store.Update(func(st *model.State) error {
		st.Settings.Welcomed = true
		_, err := st.AddService(in, time.Now().UTC())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Evaluate(); err != nil {
		t.Fatal(err)
	}
}

func (e *Engine) state() (out model.State) {
	e.Store.View(func(st *model.State) { out = *st })
	return out
}

func TestSurveillanceDeBoutEnBout(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	b.net.publish("Mairie de Lyon", "Noms")

	e := b.start()
	e.cycle(ctx, false)
	e.addForTest(t, model.ServiceInput{Name: "Tartempion", Domain: "tartempion.fr"})
	if st := e.state(); len(st.Alerts) != 1 || !st.Alerts[0].Past || b.net.sent() != 0 {
		t.Fatalf("à l'ajout, la fuite ancienne s'affiche sans notification : %+v", st.Alerts)
	}

	time.Sleep(1100 * time.Millisecond) // les dates des flux sont à la seconde près
	b.net.publish("Tartempion : fuite de données", "Adresse email, mots de passe")
	e = b.start()
	e.cycle(ctx, false)
	if st := e.state(); len(st.Alerts) != 2 || b.net.sent() != 1 || len(st.Outbox) != 0 {
		t.Fatalf("nouvelle fuite : %d alertes, %d message(s), %d en attente", len(st.Alerts), b.net.sent(), len(st.Outbox))
	}
	if msg := b.net.discord[0]; !strings.Contains(msg, "Tartempion") || !strings.Contains(msg, "mots de passe") {
		t.Errorf("message incomplet : %s", msg)
	}
	e = b.start()
	e.cycle(ctx, false)
	if len(e.state().Alerts) != 2 || b.net.sent() != 1 {
		t.Fatalf("un redémarrage ne doit rien répéter : %d message(s)", b.net.sent())
	}
	for _, p := range b.net.asked {
		if strings.Contains(strings.ToLower(p), "tartempion") {
			t.Fatalf("la liste de l'utilisateur ne doit jamais apparaître dans une requête : %s", p)
		}
	}
}

func TestPremierLancement(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	b.net.publish("Tartempion : fuite de données", "Adresse email, mots de passe")
	e := b.start()
	e.cycle(ctx, false)
	choose := func(welcomed bool, since time.Time) {
		_ = e.Store.Update(func(st *model.State) error {
			st.Services, st.Alerts, st.Settings.Welcomed = nil, nil, welcomed
			_, err := st.AddService(model.ServiceInput{Name: "Tartempion", Domain: "tartempion.fr"}, since)
			return err
		})
		if err := e.Evaluate(); err != nil {
			t.Fatal(err)
		}
		e.deliver(ctx)
	}
	choose(false, time.Now())
	if n := len(e.state().Alerts); n != 2 || b.net.sent() != 0 {
		t.Fatalf("pendant le choix des services : %d alertes affichées, %d message(s)", n, b.net.sent())
	}
	_ = e.Store.Update(func(st *model.State) error { st.Settings.Welcomed = true; return nil })
	_ = e.Evaluate()
	if e.deliver(ctx); b.net.sent() != 1 {
		t.Fatalf("la fuite récente doit être notifiée ensuite : %d message(s)", b.net.sent())
	}
	choose(false, time.Now().Add(-time.Hour))
	if b.net.sent() != 2 {
		t.Fatal("fermer la page sans terminer ne doit pas empêcher les notifications")
	}
}

func TestNotificationReessayee(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	e := b.start()
	e.cycle(ctx, false)
	e.addForTest(t, model.ServiceInput{Name: "Tartempion", Domain: "tartempion.fr"})
	b.net.add("Nouvelle", "tartempion.fr", time.Now().Add(time.Minute), "Passwords")
	b.net.refuse = http.StatusInternalServerError

	e = b.start()
	e.cycle(ctx, false)
	st := e.state()
	if len(st.Outbox) != 1 || st.Outbox[0].Attempts != 1 || st.Channels[notify.Discord].Error == "" {
		t.Fatalf("un envoi raté doit rester en attente et être signalé : %+v, %+v", st.Outbox, st.Channels)
	}
	b.net.refuse = 0
	if e.deliver(ctx); b.net.sent() != 0 {
		t.Fatal("le nouvel essai doit attendre son heure")
	}
	_ = e.Store.Update(func(st *model.State) error { st.Outbox[0].NextTry = time.Now().Add(-time.Second); return nil })
	e.deliver(ctx)
	if st := e.state(); b.net.sent() != 1 || len(st.Outbox) != 0 || st.Channels[notify.Discord].Error != "" {
		t.Fatalf("le message doit finir par partir : %d envoyé(s), %+v", b.net.sent(), st.Channels)
	}

	// Un webhook supprimé ne sert à rien de réessayer.
	b.net.refuse = http.StatusNotFound
	_ = e.Store.Update(func(st *model.State) error {
		st.Outbox = []model.Delivery{{ID: "x", Channel: notify.Discord}}
		return nil
	})
	if e.deliver(ctx); len(e.state().Outbox) != 0 {
		t.Fatal("un refus définitif doit abandonner l'envoi")
	}

	// Un canal désactivé n'envoie rien, et ne prétend pas l'avoir fait.
	_ = e.Store.Update(func(st *model.State) error {
		st.Outbox, st.Channels = []model.Delivery{{ID: "y", Channel: notify.Slack}}, nil
		return nil
	})
	e.deliver(ctx)
	if st := e.state(); len(st.Outbox) != 0 || len(st.Channels) != 0 {
		t.Fatalf("message d'un canal désactivé : %+v, %+v", st.Outbox, st.Channels)
	}
}

func TestRechercheDesAdresses(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	b.net.add("Forum", "forum.fr", time.Now().AddDate(-1, 0, 0), "Passwords")
	b.net.emails["alice@exemple.fr"] = []string{"Forum"}
	e := b.start()
	e.addForTest(t, model.ServiceInput{Name: "Tartempion", Domain: "tartempion.fr", Email: "alice@exemple.fr"})
	_ = e.Store.Update(func(st *model.State) error { st.Settings.HIBPKey = strings.Repeat("a", 32); return nil })

	e.cycle(ctx, false)
	for _, p := range b.net.asked {
		if strings.Contains(p, "alice") {
			t.Fatal("sans accord explicite, l'adresse ne doit pas quitter la machine")
		}
	}
	if st := e.state(); st.Account.Plan != "Core 1" || st.Account.Anonymous {
		t.Fatalf("abonnement non affiché : %+v", st.Account)
	}

	_ = e.Store.Update(func(st *model.State) error { st.Settings.SendEmails = true; return nil })
	e.cycle(ctx, true)
	st := e.state()
	if len(st.Alerts) != 2 || st.Alerts[0].Status != model.StatusIgnored || st.Alerts[1].Subject != "Forum" || st.Alerts[1].ServiceID != "" {
		t.Fatalf("adresse absente d'une fuite et présente dans une autre : %+v", st.Alerts)
	}
	count := len(b.net.asked)
	e.cycle(ctx, true)
	for _, p := range b.net.asked[count:] {
		if strings.Contains(p, "breachedaccount") {
			t.Fatal("une adresse ne doit pas être recherchée de nouveau sans raison")
		}
	}

	// L'utilisateur retire son adresse pendant qu'elle est recherchée.
	_ = e.Store.Update(func(st *model.State) error { st.Emails = nil; return nil })
	b.net.during = func() {
		_ = e.Store.Update(func(st *model.State) error { return st.RemoveService(st.Services[0].ID) })
	}
	e.cycle(ctx, true)
	if st := e.state(); len(st.Services)+len(st.Emails)+len(st.Alerts) != 0 {
		t.Fatalf("une adresse retirée est revenue : %+v, %+v", st.Emails, st.Alerts)
	}
}

func TestPlanification(t *testing.T) {
	b := newBench(t)
	e := b.start()
	e.cycle(context.Background(), false)
	st, now := e.Status(), time.Now()
	// Des sources sont en panne : la reprise est prévue avant l'intervalle d'une heure.
	if wait := st.Next.Sub(now); wait < 4*time.Minute || wait > 10*time.Minute || st.Running || st.Last.IsZero() {
		t.Fatalf("prochaine vérification dans %v : %+v", wait, st)
	}
	set := e.Settings()
	for _, s := range e.Sources.Status(func(string) bool { return true }) {
		if s.Error != "" {
			set.SourcesOff = append(set.SourcesOff, s.ID)
		}
	}
	e.schedule(now, set)
	if wait := e.Status().Next.Sub(now); wait < time.Hour || wait > 67*time.Minute {
		t.Fatalf("prochaine vérification dans %v, attendu une heure environ", wait)
	}
	if e.due(now.Add(30*time.Minute)) || !e.due(now.Add(2*time.Hour)) || !e.due(now.AddDate(0, 0, -30)) {
		t.Fatal("échéance mal évaluée (veille ou horloge reculée)")
	}
	_ = e.Store.Update(func(st *model.State) error { st.Settings.Paused = true; return nil })
	if e.due(now.Add(48*time.Hour)) || !e.Status().Next.IsZero() {
		t.Fatal("en pause, aucune vérification automatique")
	}
}

func TestArretPropre(t *testing.T) {
	b := newBench(t)
	e := b.start()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	e.CheckNow()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("le moteur ne s'arrête pas")
	}
}

func TestActualite(t *testing.T) {
	now := time.Now()
	k := newKnown([]model.Incident{
		{Kind: model.KindPress, Title: "Une faille corrigée dans un navigateur", Published: now},
		{Kind: model.KindPress, Title: "Fuite de données chez Exemple", Published: now.Add(-time.Hour)},
		{Kind: model.KindTracker, Title: "Tartempion", Published: now.Add(-2 * time.Hour)},
		{Kind: model.KindDatabase, Title: "Ancienne", Published: now.AddDate(-3, 0, 0)},
		{Kind: model.KindDatabase, Title: "Sans date"},
	}, nil)
	since := now.AddDate(-1, 0, 0)
	got := k.recent(since, 10)
	if len(got) != 2 || got[0].Title != "Fuite de données chez Exemple" || len(k.recent(since, 1)) != 1 {
		t.Fatalf("actualité inattendue : %+v", got)
	}
}
