// Package hibp interroge les services de Have I Been Pwned qui portent sur
// l'utilisateur lui-même : recherche de ses adresses e-mail (avec sa propre clé)
// et vérification d'un mot de passe (gratuite).
//
// Le k-anonymat est utilisé chaque fois que possible : seul le début d'une
// empreinte est envoyé, et la comparaison finale a lieu sur la machine.
package hibp

import (
	"context"
	"crypto/sha1" //nolint:gosec // imposé par l'API ; ne sert pas à protéger un secret
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"vigifuite/internal/fetch"
)

// Adresses officielles.
const (
	DefaultAPI       = "https://haveibeenpwned.com/api/v3"
	DefaultPasswords = "https://api.pwnedpasswords.com"
)

// Erreurs affichées à l'utilisateur.
var (
	ErrKey      = errors.New("Have I Been Pwned refuse cette clé : vérifiez-la, ou renouvelez votre abonnement")
	ErrConsent  = errors.New("votre abonnement ne permet pas la recherche anonyme : autorisez l'envoi de vos adresses à Have I Been Pwned pour activer cette recherche")
	errBadShape = errors.New("réponse inattendue de Have I Been Pwned")
)

// Client interroge Have I Been Pwned.
type Client struct {
	HTTP      *fetch.Client
	API       string
	Passwords string
}

// Plan décrit l'abonnement attaché à une clé.
type Plan struct {
	Name      string    `json:"name"`
	RPM       int       `json:"rpm"`       // requêtes permises par minute
	Anonymous bool      `json:"anonymous"` // recherche par k-anonymat
	Until     time.Time `json:"until,omitzero"`
}

// Gap est le délai à respecter entre deux recherches.
func (p Plan) Gap() time.Duration {
	return time.Minute/time.Duration(max(p.RPM, 1)) + 200*time.Millisecond
}

// Plan vérifie une clé et décrit l'abonnement correspondant.
func (c *Client) Plan(ctx context.Context, key string) (Plan, error) {
	body, err := c.get(ctx, key, "/subscription/status", 0)
	if err != nil {
		return Plan{}, err
	}
	var s struct {
		SubscriptionName string
		SubscribedUntil  string // sans fuseau horaire
		Rpm              int
		IncludesKAnon    bool
	}
	if err := json.Unmarshal(body, &s); err != nil {
		return Plan{}, errBadShape
	}
	until, _ := time.Parse(time.DateOnly, s.SubscribedUntil[:min(10, len(s.SubscribedUntil))])
	return Plan{Name: s.SubscriptionName, RPM: s.Rpm, Anonymous: s.IncludesKAnon, Until: until}, nil
}

// Breaches renvoie le nom des fuites où figure une adresse. L'adresse complète
// n'est envoyée que si consent est vrai et si l'abonnement n'offre pas mieux.
func (c *Client) Breaches(ctx context.Context, key string, plan Plan, email string, consent bool) ([]string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if plan.Anonymous {
		return c.anonymous(ctx, key, plan, email)
	}
	if !consent {
		return nil, ErrConsent
	}
	body, err := c.get(ctx, key, "/breachedaccount/"+url.PathEscape(email), plan.Gap())
	if notFound(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []struct{ Name string }
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, errBadShape
	}
	names := make([]string, 0, len(list))
	for _, b := range list {
		names = append(names, b.Name)
	}
	return names, nil
}

// anonymous n'envoie que les six premiers caractères de l'empreinte de
// l'adresse. Le site répond avec toutes les adresses qui partagent ce début ;
// celles qui ne correspondent pas sont aussitôt oubliées.
func (c *Client) anonymous(ctx context.Context, key string, plan Plan, email string) ([]string, error) {
	sum := sha1.Sum([]byte(email))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	body, err := c.get(ctx, key, "/breachedaccount/range/"+hash[:6], plan.Gap())
	if notFound(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []struct {
		HashSuffix string   `json:"hashSuffix"`
		Websites   []string `json:"websites"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, errBadShape
	}
	for _, e := range list {
		if strings.EqualFold(e.HashSuffix, hash[6:]) {
			return e.Websites, nil
		}
	}
	return []string{}, nil
}

func (c *Client) get(ctx context.Context, key, path string, gap time.Duration) ([]byte, error) {
	res, err := c.HTTP.Do(ctx, fetch.Request{
		URL: c.API + path, Header: map[string]string{"hibp-api-key": key}, Secret: true, Gap: gap,
	})
	var fe *fetch.Error
	if errors.As(err, &fe) && fe.Status == http.StatusUnauthorized {
		return nil, ErrKey
	}
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

func notFound(err error) bool {
	var fe *fetch.Error
	return errors.As(err, &fe) && fe.Status == http.StatusNotFound
}

var prefix = regexp.MustCompile(`^[0-9A-F]{5}$`)

// PasswordRange renvoie les empreintes de mots de passe connus qui commencent
// par les cinq caractères donnés. Le mot de passe et son empreinte complète
// restent dans le navigateur, qui fait la comparaison.
func (c *Client) PasswordRange(ctx context.Context, start string) ([]byte, error) {
	start = strings.ToUpper(start)
	if !prefix.MatchString(start) {
		return nil, errors.New("début d'empreinte invalide")
	}
	// Add-Padding complète la réponse avec de fausses lignes, pour que sa taille
	// ne trahisse pas le début demandé.
	res, err := c.HTTP.Do(ctx, fetch.Request{URL: c.Passwords + "/range/" + start, Header: map[string]string{"Add-Padding": "true"}})
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}
