// Package fetch effectue toutes les requêtes HTTP de l'application, avec retenue :
// délai minimal entre deux requêtes vers un même site, respect des consignes
// « Retry-After », taille des réponses limitée.
package fetch

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// DefaultGap est le délai minimal entre deux requêtes vers un même site.
const DefaultGap = 2 * time.Second

const (
	defaultMaxBytes = 5 << 20
	timeout         = 45 * time.Second
)

// Client est partagé par tous les modules qui accèdent à Internet.
type Client struct {
	http  *http.Client
	agent string
	gap   time.Duration

	mu   sync.Mutex
	next map[string]time.Time // premier instant libre, par site
}

// New prépare un client. agent identifie l'application, jamais l'utilisateur.
func New(agent string, gap time.Duration) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	tr.ResponseHeaderTimeout = 30 * time.Second
	return &Client{
		http:  &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: safeRedirect},
		agent: agent, gap: gap, next: map[string]time.Time{},
	}
}

// Request décrit une requête : GET, ou POST si JSON est renseigné.
type Request struct {
	URL      string
	Header   map[string]string
	JSON     any           // contenu à envoyer
	Secret   bool          // la requête contient une clé : aucune redirection n'est suivie
	Gap      time.Duration // délai minimal propre à cette requête
	MaxBytes int64
}

// Response est une réponse lue en entier.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Error décrit une réponse inutilisable.
type Error struct {
	Host       string
	Status     int
	RetryAfter time.Duration
	Body       []byte
}

func (e *Error) Error() string {
	switch {
	case e.Status == http.StatusTooManyRequests:
		return e.Host + " demande de patienter avant la prochaine requête"
	case e.Status == http.StatusUnauthorized:
		return e.Host + " refuse la clé d'accès"
	case e.Status == http.StatusForbidden:
		return e.Host + " refuse la requête (code 403)"
	case e.Status >= 500:
		return fmt.Sprintf("%s est momentanément indisponible (code %d)", e.Host, e.Status)
	}
	return fmt.Sprintf("%s a répondu avec le code %d", e.Host, e.Status)
}

type secretKey struct{}

// Do envoie la requête après avoir attendu son tour. Une réponse de succès ou
// 304 est renvoyée ; tout autre code devient une *Error. Les messages d'erreur ne
// contiennent jamais l'adresse complète, qui peut renfermer un secret.
func (c *Client) Do(ctx context.Context, r Request) (*Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return nil, errors.New("adresse invalide")
	}
	method, payload := http.MethodGet, io.Reader(nil)
	if r.JSON != nil {
		raw, err := json.Marshal(r.JSON)
		if err != nil {
			return nil, err
		}
		method, payload = http.MethodPost, bytes.NewReader(raw)
	}
	if err := c.wait(ctx, u.Host, max(c.gap, r.Gap)); err != nil {
		return nil, err
	}
	if r.Secret {
		ctx = context.WithValue(ctx, secretKey{}, true)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.URL, payload)
	if err != nil {
		return nil, errors.New("adresse invalide")
	}
	req.Header.Set("User-Agent", c.agent)
	if r.JSON != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.Header {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, explain(u.Host, err)
	}
	defer res.Body.Close()

	limit := r.MaxBytes
	if limit == 0 {
		limit = defaultMaxBytes
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, explain(u.Host, err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("la réponse de %s est anormalement volumineuse", u.Host)
	}
	if res.StatusCode/100 != 2 && res.StatusCode != http.StatusNotModified {
		return nil, &Error{Host: u.Host, Status: res.StatusCode, RetryAfter: retryAfter(res.Header, time.Now()), Body: body}
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// wait réserve le prochain créneau libre pour un site, puis patiente.
func (c *Client) wait(ctx context.Context, host string, gap time.Duration) error {
	c.mu.Lock()
	now := time.Now()
	slot := c.next[host]
	if slot.Before(now) {
		slot = now
	}
	c.next[host] = slot.Add(gap)
	c.mu.Unlock()

	if slot.Equal(now) {
		return ctx.Err()
	}
	timer := time.NewTimer(slot.Sub(now))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// safeRedirect refuse de quitter HTTPS, et de suivre une redirection quand la
// requête contient une clé d'accès.
func safeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("trop de redirections")
	}
	if req.Context().Value(secretKey{}) != nil {
		return http.ErrUseLastResponse
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("redirection vers une adresse non sécurisée")
	}
	return nil
}

// retryAfter lit l'en-tête Retry-After, en secondes ou sous forme de date.
func retryAfter(h http.Header, now time.Time) time.Duration {
	v := h.Get("Retry-After")
	if s, err := strconv.Atoi(v); err == nil && s > 0 {
		return min(time.Duration(s)*time.Second, 24*time.Hour)
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return min(t.Sub(now), 24*time.Hour)
	}
	return 0
}

// explain traduit les pannes réseau courantes en messages lisibles.
func explain(host string, err error) error {
	var dns *net.DNSError
	var netErr net.Error
	var cert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &dns):
		return fmt.Errorf("%s est introuvable : vérifiez votre connexion Internet", host)
	case errors.As(err, &cert):
		return fmt.Errorf("le certificat de sécurité de %s n'est pas valide", host)
	case errors.As(err, &netErr) && netErr.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s ne répond pas", host)
	}
	return fmt.Errorf("connexion à %s impossible", host)
}
