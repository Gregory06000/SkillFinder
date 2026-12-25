package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDelaiEntreRequetes(t *testing.T) {
	var mu sync.Mutex
	var times []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		times = append(times, time.Now())
	}))
	defer srv.Close()

	const gap = 40 * time.Millisecond
	c := New("Test/1", gap)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := c.Do(context.Background(), Request{URL: srv.URL}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if total := times[len(times)-1].Sub(times[0]); total < 3*gap-10*time.Millisecond {
		t.Fatalf("4 requêtes simultanées envoyées en %v, attendu au moins %v", total, 3*gap)
	}
}

func TestErreurs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/limite":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/enorme":
			_, _ = w.Write([]byte(strings.Repeat("a", 2000)))
		case "/agent":
			_, _ = w.Write([]byte(r.UserAgent()))
		case "/boucle":
			http.Redirect(w, r, "/boucle", http.StatusFound)
		}
	}))
	defer srv.Close()
	c := New("Test/1", 0)
	get := func(path string, r Request) (*Response, error) {
		r.URL = srv.URL + path
		return c.Do(context.Background(), r)
	}

	var e *Error
	if _, err := get("/limite", Request{}); !errors.As(err, &e) || e.RetryAfter != 2*time.Minute {
		t.Errorf("limite d'API mal comprise : %v", err)
	}
	if _, err := get("/enorme", Request{MaxBytes: 1000}); err == nil {
		t.Error("une réponse trop volumineuse doit être refusée")
	}
	if res, err := get("/agent", Request{}); err != nil || string(res.Body) != "Test/1" {
		t.Errorf("agent inattendu : %v, %v", res, err)
	}
	if _, err := get("/boucle", Request{}); err == nil {
		t.Error("une boucle de redirections doit être interrompue")
	}
	srv.Close()
	if _, err := get("/agent", Request{}); err == nil || !strings.Contains(err.Error(), "impossible") {
		t.Errorf("panne réseau mal expliquée : %v", err)
	}
}

// Une clé d'accès ne doit jamais être transmise à un autre site.
func TestCleNonTransmise(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = leaked || r.Header.Get("Hibp-Api-Key") != ""
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	_, err := New("Test/1", 0).Do(context.Background(), Request{URL: srv.URL, Secret: true, Header: map[string]string{"hibp-api-key": "secret"}})
	if err == nil || leaked {
		t.Fatalf("redirection suivie avec une clé d'accès (erreur : %v, fuite : %v)", err, leaked)
	}
}

func TestAttenteAnnulable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c := New("Test/1", time.Hour)
	if _, err := c.Do(context.Background(), Request{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Do(ctx, Request{URL: srv.URL}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("l'attente doit pouvoir être interrompue : %v", err)
	}
}
