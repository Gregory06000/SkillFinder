package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"vigifuite/internal/domain"
	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
	"vigifuite/internal/risk"
	"vigifuite/internal/text"
)

// hibpBreach est une fuite telle que la décrit l'API v3 de Have I Been Pwned.
type hibpBreach struct {
	Name         string
	Title        string
	Domain       string
	BreachDate   string // AAAA-MM-JJ
	AddedDate    string
	PwnCount     int64
	Description  string // HTML
	DataClasses  []string
	IsVerified   bool
	IsFabricated bool
	IsSensitive  bool
	IsRetired    bool
	IsSpamList   bool
	IsMalware    bool
	IsStealerLog bool
}

// loadHIBP demande d'abord la dernière fuite ajoutée, une réponse minuscule. La
// liste complète n'est téléchargée que si elle a changé, et une fois par jour
// pour récupérer les corrections.
func loadHIBP(ctx context.Context, c *fetch.Client, s Source, prev Snapshot, now time.Time) (result, error) {
	res, err := c.Do(ctx, fetch.Request{URL: s.URL + "/latestbreach"})
	if err != nil {
		return result{}, err
	}
	var latest hibpBreach
	if err := json.Unmarshal(res.Body, &latest); err != nil {
		return result{}, unreadable(s, err)
	}
	marker := latest.Name + " " + latest.AddedDate
	if marker == prev.Marker && now.Sub(prev.FullAt) < 24*time.Hour {
		return result{unchanged: true, marker: marker}, nil
	}

	res, err = c.Do(ctx, fetch.Request{URL: s.URL + "/breaches", MaxBytes: 30 << 20})
	if err != nil {
		return result{}, err
	}
	incidents, err := parseHIBP(s, res.Body)
	return result{incidents: incidents, marker: marker}, err
}

func parseHIBP(s Source, body []byte) ([]model.Incident, error) {
	var list []hibpBreach
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, unreadable(s, err)
	}
	out := make([]model.Incident, 0, len(list))
	for _, b := range list {
		// Les fuites inventées ne concernent personne ; les fuites retirées l'ont
		// été à la demande de leurs victimes.
		if b.Name == "" || b.IsFabricated || b.IsRetired {
			continue
		}
		in := model.Incident{
			Source: s.ID, Kind: s.Kind, Lang: s.Lang, Ref: b.Name,
			Title:     text.OneLine(b.Title),
			Domain:    cleanDomain(b.Domain),
			Date:      parseDate(b.BreachDate),
			Published: parseDate(b.AddedDate),
			Data:      risk.Normalize(b.DataClasses),
			Records:   max(b.PwnCount, 0),
			Summary:   text.Truncate(text.Plain(b.Description), 900),
			URL:       "https://haveibeenpwned.com/PwnedWebsites#" + url.PathEscape(b.Name),
			Trust:     model.TrustConfirmed,
			Sensitive: b.IsSensitive,
			Stealer:   b.IsStealerLog || b.IsMalware,
			Spam:      b.IsSpamList,
		}
		if in.Title == "" {
			in.Title = b.Name
		}
		if !b.IsVerified {
			in.Trust = model.TrustClaimed
		}
		out = append(out, in)
	}
	if len(out) == 0 {
		return nil, unreadable(s, errors.New("liste vide"))
	}
	return out, nil
}

func unreadable(s Source, err error) error {
	return fmt.Errorf("réponse inattendue de %s : %w", s.Name, err)
}

// cleanDomain normalise un domaine publié ; un domaine invalide est ignoré.
func cleanDomain(raw string) string {
	d, err := domain.Normalize(raw)
	if err != nil {
		return ""
	}
	return d
}

func parseDate(s string) time.Time {
	for _, layout := range []string{time.DateOnly, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil && t.Year() > 1990 {
			return t
		}
	}
	return time.Time{}
}
