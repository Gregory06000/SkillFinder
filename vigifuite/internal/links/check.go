package links

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"syscall"
	"time"

	"vigifuite/internal/model"
)

// Résultats possibles d'une vérification.
const (
	StatusOK     = "ok"
	StatusDead   = "dead"   // page supprimée ou site disparu
	StatusUnsure = "unsure" // site injoignable ou fermé aux robots : à ouvrir soi-même
)

// Checker vérifie des liens à la demande de l'utilisateur. Il ne contacte que
// les sites des services concernés, comme le ferait le navigateur.
type Checker struct {
	client *http.Client
	agent  string
	now    func() time.Time
	online func(context.Context) bool
}

var errPrivate = errors.New("adresse du réseau local refusée")

// Chiffrements qu'un navigateur accepte encore, mais que Go n'utilise plus de
// lui-même. Sans eux, la page d'un site ancien semblerait ne pas fonctionner.
// Aucune donnée n'est envoyée : on demande seulement si la page existe.
var oldCiphers = []uint16{
	tls.TLS_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_RSA_WITH_AES_128_CBC_SHA, tls.TLS_RSA_WITH_AES_256_CBC_SHA,
}

// NewChecker prépare un vérificateur. allowLocal n'est vrai que dans les tests.
func NewChecker(agent string, allowLocal bool) *Checker {
	proxied := http.DefaultTransport.(*http.Transport).Clone()
	proxied.ResponseHeaderTimeout = 8 * time.Second
	ciphers := slices.Clone(oldCiphers)
	for _, suite := range tls.CipherSuites() {
		ciphers = append(ciphers, suite.ID)
	}
	proxied.TLSClientConfig = &tls.Config{CipherSuites: ciphers}
	direct := proxied.Clone()
	direct.Proxy = nil
	dialer := &net.Dialer{Timeout: 6 * time.Second}
	if !allowLocal {
		// Un domaine piégé ne doit pas permettre d'explorer le réseau local.
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !public(ap.Addr().Unmap()) {
				return errPrivate
			}
			return nil
		}
	}
	direct.DialContext = dialer.DialContext
	return &Checker{
		agent: agent, now: time.Now, online: online,
		client: &http.Client{
			Timeout:   12 * time.Second,
			Transport: guard{direct: direct, proxied: proxied},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 8 {
					return errors.New("trop de redirections")
				}
				return nil
			},
		},
	}
}

// guard n'utilise le contrôle des adresses que pour les connexions directes :
// derrière un proxy, c'est lui qui se connecte aux sites.
type guard struct{ direct, proxied http.RoundTripper }

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if p, err := http.ProxyFromEnvironment(r); err == nil && p != nil {
		return g.proxied.RoundTrip(r)
	}
	return g.direct.RoundTrip(r)
}

func public(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// Check vérifie un lien.
func (c *Checker) Check(ctx context.Context, link string) model.LinkCheck {
	status, _ := c.Visit(ctx, link)
	return model.LinkCheck{URL: link, Status: status, At: c.now().UTC()}
}

// Visit ouvre un lien et rend son état, avec la réponse du site qui l'explique :
// un code HTTP ou une erreur.
func (c *Checker) Visit(ctx context.Context, link string) (status, answer string) {
	code, err := c.get(ctx, link)
	answer = strconv.Itoa(code)
	if err != nil {
		answer = err.Error()
		var e *url.Error
		if errors.As(err, &e) {
			answer = e.Err.Error() // sans l'adresse, déjà connue
		}
	}
	var dns *net.DNSError
	switch {
	case code == http.StatusNotFound, code == http.StatusGone,
		errors.As(err, &dns) && dns.IsNotFound && c.online(ctx):
		return StatusDead, answer
	case err == nil && code/100 == 2:
		return StatusOK, answer
	}
	return StatusUnsure, answer
}

// online indique si la connexion Internet fonctionne. Sans elle, certains systèmes
// répondent qu'aucun site n'existe : tous les liens sembleraient avoir disparu.
func online(ctx context.Context) bool {
	_, err := net.DefaultResolver.LookupHost(ctx, "haveibeenpwned.com")
	return err == nil
}

// Discover cherche la page de changement de mot de passe d'un site grâce à
// l'adresse normalisée. Certains sites répondent « 200 » à n'importe quelle
// adresse : une adresse volontairement inexistante permet de les écarter, comme
// le prévoit la norme.
func (c *Checker) Discover(ctx context.Context, domain string) (model.LinkCheck, bool) {
	page := standardURL(domain)
	if page == "" {
		return model.LinkCheck{}, false
	}
	if code, err := c.get(ctx, "https://"+domain+"/.well-known/resource-that-should-not-exist-whose-status-code-should-not-be-200"); err != nil || code/100 == 2 {
		return model.LinkCheck{}, false
	}
	res := c.Check(ctx, page)
	return res, res.Status == StatusOK
}

func (c *Checker) get(ctx context.Context, link string) (int, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return 0, errors.New("lien invalide")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	req.Header.Set("Accept-Language", "fr,en;q=0.7")
	// Certains sites redirigent sans fin un visiteur qui refuse leur cookie : il est
	// accepté, puis oublié aussitôt la page lue.
	client := *c.client
	client.Jar, _ = cookiejar.New(nil)
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.CopyN(io.Discard, res.Body, 16<<10)
	return res.StatusCode, nil
}
