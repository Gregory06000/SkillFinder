package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
)

func source(t *testing.T, id, url string) Source {
	t.Helper()
	for _, s := range All(func(string) string { return url }) {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("source %s absente", id)
	return Source{}
}

func everything(string) bool { return true }

// Les exemples ci-dessous sont fictifs ; seul leur format reprend celui des API.
const hibpSample = `[
 {"Name":"Exemple","Title":"Exemple","Domain":"exemple.com","BreachDate":"2024-05-02","AddedDate":"2024-06-01T07:43:02Z","ModifiedDate":"2024-06-01T07:43:02Z","PwnCount":1500000,"Description":"In May 2024, <a href=\"https://exemple.com\">Exemple</a> suffered a breach &amp; more.","DataClasses":["Email addresses","Passwords"],"IsVerified":true,"IsFabricated":false,"IsSensitive":true,"IsRetired":false,"IsSpamList":false,"IsMalware":false,"IsStealerLog":false,"IsSubscriptionFree":false,"LogoPath":"https://x/y.png","Attribution":null,"DisclosureUrl":null},
 {"Name":"Douteux","Title":"Douteux","Domain":"","BreachDate":"2020-01-01","AddedDate":"2020-02-01T00:00:00Z","PwnCount":3,"DataClasses":[],"IsVerified":false},
 {"Name":"Invente","Title":"Inventé","Domain":"x.com","BreachDate":"2020-01-01","IsFabricated":true},
 {"Name":"Retire","Title":"Retiré","Domain":"y.com","BreachDate":"2020-01-01","IsRetired":true},
 {"Name":"Journaux","Title":"Stealer Logs","Domain":"","BreachDate":"2025-01-01","AddedDate":"2025-02-01T00:00:00Z","DataClasses":["Email addresses","Passwords"],"IsVerified":true,"IsStealerLog":true}
]`

func TestLectureHIBP(t *testing.T) {
	list, err := parseHIBP(source(t, "hibp", ""), []byte(hibpSample))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("%d fuites, attendu 3 (les fuites inventées et retirées sont écartées)", len(list))
	}
	in := list[0]
	if in.Domain != "exemple.com" || in.Date.Format(time.DateOnly) != "2024-05-02" || in.Records != 1500000 ||
		in.Trust != model.TrustConfirmed || !in.Sensitive || !slices.Equal(in.Data, []string{"Email addresses", "Passwords"}) {
		t.Errorf("fuite mal lue : %+v", in)
	}
	if in.Summary != "In May 2024, Exemple suffered a breach & more." {
		t.Errorf("description mal nettoyée : %q", in.Summary)
	}
	if list[1].Trust != model.TrustClaimed || !list[2].Stealer {
		t.Errorf("indicateurs mal lus : %+v", list[1:])
	}
	for _, bad := range []string{`[]`, `{"message":"erreur"}`, `<html>`} {
		if _, err := parseHIBP(source(t, "hibp", ""), []byte(bad)); err == nil {
			t.Errorf("réponse %q acceptée : le cache serait vidé", bad)
		}
	}
}

func TestLectureXON(t *testing.T) {
	list, err := parseXON(source(t, "xposedornot", ""), []byte(`{"status":"success","exposedBreaches":[
	 {"breachID":"Exemple","breachedDate":"2024-05-02T00:00:00+00:00","domain":"exemple.com","exposedData":["Passwords","Email addresses"],"exposedRecords":12,"exposureDescription":"Texte","referenceURL":"","sensitive":false,"verified":true},
	 {"breachID":"Autre","breachedDate":"2023-01-01","domain":"","exposedData":"Names;Phone numbers","exposedRecords":"34","referenceURL":"javascript:alert(1)","sensitive":"Yes","verified":"No"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Date.Year() != 2024 || list[0].Records != 12 || list[0].Trust != model.TrustConfirmed {
		t.Fatalf("première fuite mal lue : %+v", list)
	}
	o := list[1]
	if !slices.Equal(o.Data, []string{"Names", "Phone numbers"}) || o.Records != 34 || !o.Sensitive || o.Trust != model.TrustClaimed || !strings.HasPrefix(o.URL, "https://xposedornot.com") {
		t.Fatalf("variantes d'écriture mal lues : %+v", o)
	}
}

const rssSample = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:media="http://search.yahoo.com/mrss/" xmlns:atom="http://www.w3.org/2005/Atom">
<channel><title>Exemple</title><link>https://exemple.fr</link><atom:link href="https://exemple.fr/feed" rel="self"/>
<item><title>Boutique Exemple : fuite de données de 1,5 million de clients</title><link>https://exemple.fr/1</link><guid isPermaLink="false">id-1</guid>
<pubDate>Tue, 01 Dec 2026 08:00:00 +0100</pubDate><description><![CDATA[<p>Résumé&nbsp;court</p>]]></description>
<content:encoded><![CDATA[<ul><li>Nom, prénom</li><li>Adresse email</li><li>IBAN</li></ul><p>Les mots de passe ne sont pas concernés.</p>]]></content:encoded>
<media:title>Légende de la photo</media:title></item>
<item><title>Mairie &amp; Exemple (revendiquée)</title><link>https://exemple.fr/2</link><pubDate>Mon, 5 Jan 2099 08:00:00 GMT</pubDate><description>Un pirate affirme avoir volé &lt;b&gt;des noms&lt;/b&gt;</description></item>
<item><title>Sans date</title><link>javascript:alert(1)</link></item>
<item><title>🚨</title></item>
</channel></rss>`

func TestLectureRSS(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	s := source(t, "bonjourlafuite", "")
	entries, err := parseFeed([]byte("\ufeff\n" + rssSample))
	if err != nil {
		t.Fatal(err)
	}
	list := feedIncidents(s, entries, now)
	if len(list) != 3 {
		t.Fatalf("%d articles, attendu 3 : %+v", len(list), list)
	}
	a := list[0]
	if a.Title != "Boutique Exemple : fuite de données de 1,5 million de clients" || a.Ref != "id-1" || a.URL != "https://exemple.fr/1" ||
		a.Records != 1500000 || a.Trust != model.TrustListed || !a.Published.Equal(time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("article mal lu : %+v", a)
	}
	slices.Sort(a.Data)
	if want := []string{"Bank account numbers", "Email addresses", "Names"}; !slices.Equal(a.Data, want) {
		t.Errorf("données %v, attendu %v", a.Data, want)
	}
	b := list[1]
	if b.Title != "Mairie & Exemple (revendiquée)" || b.Trust != model.TrustClaimed || !b.Published.Equal(now) || strings.Contains(b.Summary, "<b>") {
		t.Errorf("revendication, date future ou HTML mal traités : %+v", b)
	}
	if c := list[2]; !c.Published.IsZero() || c.URL != s.Site || c.Ref == "" {
		t.Errorf("article sans date mal lu : %+v", c)
	}
}

func TestLectureAtomEtEncodages(t *testing.T) {
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><title>x</title><entry><title type="html">Société &amp;amp; Cie</title><id>tag:1</id>
	<link rel="self" href="https://exemple.fr/self"/><link rel="alternate" href="https://exemple.fr/a"/><updated>2026-11-30T10:00:00Z</updated>
	<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Adresse postale</p></div></content></entry></feed>`
	e, err := parseFeed([]byte(atom))
	if err != nil || len(e) != 1 || e[0].title != "Société & Cie" || e[0].link != "https://exemple.fr/a" || e[0].date.IsZero() || e[0].body != "Adresse postale" {
		t.Fatalf("Atom mal lu : %+v, %v", e, err)
	}
	latin := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><item><title>Soci\xe9t\xe9 \x80</title></item></channel></rss>"
	if e, err := parseFeed([]byte(latin)); err != nil || e[0].title != "Société €" {
		t.Fatalf("encodage mal converti : %+v, %v", e, err)
	}
	if e, err := parseFeed([]byte("<rss><channel><item><title>Un</title></item><item><title>Deux")); err != nil || len(e) < 1 {
		t.Fatalf("un flux tronqué doit rester lisible : %+v, %v", e, err)
	}
	if _, err := parseFeed([]byte("<html><body>Vérification du navigateur</body></html>")); err == nil {
		t.Fatal("une page web n'est pas un flux")
	}
}

func TestNombreDePersonnes(t *testing.T) {
	for title, want := range map[string]int64{
		"Boulanger : 27 millions de clients":                 27_000_000,
		"6,4 millions de comptes piratés":                    6_400_000,
		"340 000 demandeurs d'emploi touchés":                340_000,
		"Breach impacts 850,000 customers":                   850_000,
		"Leak affects 1.4 million customers":                 1_400_000,
		"Près de 45\u202f000 clients concernés":              45_000,
		"Fuite de données : 3,4 To volés en 2026":            0,
		"Cinq conseils pour protéger vos comptes en 2 temps": 0,
	} {
		if got := countPeople(title); got != want {
			t.Errorf("%q : %d, attendu %d", title, got, want)
		}
	}
}

func TestFusionDuCache(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 12, 0, 0, 0, time.UTC) }
	first := merge(Snapshot{}, []model.Incident{{Ref: "a"}, {Ref: "b", Published: day(1)}}, model.KindTracker, day(2))
	for _, in := range first {
		if in.NewSince(day(1)) {
			t.Errorf("au premier chargement, %s ne doit pas passer pour une nouveauté", in.Ref)
		}
	}
	prev := Snapshot{CheckedAt: day(2), Incidents: first}
	second := merge(prev, []model.Incident{{Ref: "a"}, {Ref: "c", Published: day(1)}}, model.KindTracker, day(3))
	by := map[string]model.Incident{}
	for _, in := range second {
		by[in.Ref] = in
	}
	if len(by) != 3 {
		t.Errorf("un article sorti du flux doit rester en cache : %+v", second)
	}
	if !by["c"].NewSince(day(2)) {
		t.Errorf("un article antidaté apparu après l'ajout du service est une nouveauté : %+v", by["c"])
	}
	if by["c"].NewSince(day(3)) || by["a"].NewSince(day(2)) {
		t.Errorf("fuites déjà connues prises pour des nouveautés : %+v", by)
	}
	if out := merge(prev, []model.Incident{{Ref: "c"}}, model.KindDatabase, day(3)); len(out) != 1 || !out[0].Published.Equal(day(3)) {
		t.Errorf("une base est remplacée en entier, et la date de découverte retenue : %+v", out)
	}
}

func TestCacheEtLimites(t *testing.T) {
	var hits, status atomic.Int32
	status.Store(200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if code := int(status.Load()); code != 200 {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(code)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		fmt.Fprint(w, rssSample)
	}))
	defer srv.Close()

	dir, ctx := t.TempDir(), context.Background()
	src := source(t, "bonjourlafuite", srv.URL)
	open := func() *Manager {
		m, err := NewManager(dir, fetch.New("Test/1", 0), []Source{src})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	later := func(m *Manager, d time.Duration) { // fait vieillir la dernière vérification
		s := m.snaps[src.ID]
		s.CheckedAt, s.TriedAt, s.RetryAt = s.CheckedAt.Add(-d), s.TriedAt.Add(-d), s.RetryAt.Add(-d)
		m.snaps[src.ID] = s
	}

	m := open()
	if !m.Refresh(ctx, everything, false) || len(m.Incidents(everything)) != 3 {
		t.Fatalf("premier chargement incomplet : %+v", m.Status(everything))
	}
	if m.Refresh(ctx, everything, false); hits.Load() != 1 {
		t.Fatalf("%d requêtes : le cache doit éviter la deuxième", hits.Load())
	}
	m = open() // redémarrage de l'application
	if m.Refresh(ctx, everything, false); hits.Load() != 1 || len(m.Incidents(everything)) != 3 {
		t.Fatal("le cache doit survivre à un redémarrage")
	}
	later(m, time.Hour)
	if m.Refresh(ctx, everything, false) || hits.Load() != 2 || len(m.Incidents(everything)) != 3 {
		t.Fatal("une réponse 304 ne change rien")
	}

	status.Store(429)
	later(m, time.Hour)
	m.Refresh(ctx, everything, false)
	st := m.Status(everything)[0]
	if st.Error == "" || time.Until(st.RetryAt) < 59*time.Minute || st.Count != 3 {
		t.Fatalf("la consigne d'attente doit être suivie sans perdre le cache : %+v", st)
	}
	status.Store(200)
	later(m, 10*time.Minute)
	if m.Refresh(ctx, everything, true); hits.Load() != 3 {
		t.Fatal("une demande manuelle ne doit pas contourner la limite imposée par le site")
	}
	later(m, time.Hour)
	if m.Refresh(ctx, everything, false); m.Status(everything)[0].Error != "" {
		t.Fatal("la source doit se rétablir après le délai")
	}
	if len(m.Incidents(func(string) bool { return false })) != 0 {
		t.Fatal("une source désactivée ne doit rien fournir")
	}
}

func TestHIBPNeTelechargeQueSiBesoin(t *testing.T) {
	var full atomic.Int32
	latest := `{"Name":"Exemple","AddedDate":"2024-06-01T07:43:02Z"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latestbreach":
			fmt.Fprint(w, latest)
		case "/breaches":
			full.Add(1)
			fmt.Fprint(w, hibpSample)
		}
	}))
	defer srv.Close()
	s, c, ctx, now := source(t, "hibp", srv.URL), fetch.New("Test/1", 0), context.Background(), time.Now()

	res, err := loadHIBP(ctx, c, s, Snapshot{}, now)
	if err != nil || res.unchanged || len(res.incidents) != 3 {
		t.Fatalf("premier chargement : %+v, %v", res, err)
	}
	prev := Snapshot{Marker: res.marker, FullAt: now}
	if res, _ = loadHIBP(ctx, c, s, prev, now.Add(time.Hour)); !res.unchanged || full.Load() != 1 {
		t.Fatal("la liste complète ne doit pas être retéléchargée sans raison")
	}
	latest = `{"Name":"Nouvelle","AddedDate":"2026-06-01T07:43:02Z"}`
	if res, _ = loadHIBP(ctx, c, s, prev, now.Add(time.Hour)); res.unchanged {
		t.Fatal("une nouvelle fuite doit déclencher le téléchargement")
	}
	prev.Marker = res.marker
	if res, _ = loadHIBP(ctx, c, s, prev, now.Add(25*time.Hour)); res.unchanged {
		t.Fatal("la liste complète est relue une fois par jour")
	}
}

func TestStatutSansAdresseTechnique(t *testing.T) {
	raw, _ := json.Marshal(Status{Source: source(t, "hibp", "")})
	if strings.Contains(string(raw), "/api/v3") {
		t.Errorf("l'adresse technique n'a rien à faire dans l'interface : %s", raw)
	}
}

func TestBackoff(t *testing.T) {
	last := time.Duration(0)
	for n := 1; n < 50; n++ {
		d := backoff(n)
		if d < 5*time.Minute || d > maxDelay*6/5 {
			t.Fatalf("échec n° %d : attente de %v", n, d)
		}
		if n <= 6 && d < last*3/2 {
			t.Fatalf("échec n° %d : l'attente doit s'allonger (%v puis %v)", n, last, d)
		}
		last = d
	}
}
