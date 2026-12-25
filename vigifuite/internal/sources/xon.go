package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"vigifuite/internal/domain"
	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
	"vigifuite/internal/risk"
	"vigifuite/internal/text"
)

// xonBreach est une fuite telle que la décrit l'API publique d'XposedOrNot.
type xonBreach struct {
	ID          string    `json:"breachID"`
	Date        string    `json:"breachedDate"`
	Domain      string    `json:"domain"`
	Data        flexList  `json:"exposedData"`
	Records     flexInt   `json:"exposedRecords"`
	Description string    `json:"exposureDescription"`
	Reference   string    `json:"referenceURL"`
	Sensitive   flexBool  `json:"sensitive"`
	Verified    *flexBool `json:"verified"`
}

// loadXON télécharge la liste complète. L'API ne dit pas quand une fuite a été
// ajoutée : le cache retient la date à laquelle il l'a vue pour la première fois.
func loadXON(ctx context.Context, c *fetch.Client, s Source, prev Snapshot, _ time.Time) (result, error) {
	res, err := c.Do(ctx, fetch.Request{URL: s.URL, MaxBytes: 30 << 20, Header: conditional(prev)})
	if err != nil {
		return result{}, err
	}
	if res.Status == 304 {
		return result{unchanged: true}, nil
	}
	incidents, err := parseXON(s, res.Body)
	return result{incidents: incidents, etag: res.Header.Get("ETag"), lastModified: res.Header.Get("Last-Modified")}, err
}

func parseXON(s Source, body []byte) ([]model.Incident, error) {
	var doc struct {
		Breaches []xonBreach `json:"exposedBreaches"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, unreadable(s, err)
	}
	out := make([]model.Incident, 0, len(doc.Breaches))
	for _, b := range doc.Breaches {
		if b.ID == "" {
			continue
		}
		in := model.Incident{
			Source: s.ID, Kind: s.Kind, Lang: s.Lang, Ref: b.ID,
			Title:     text.OneLine(b.ID),
			Domain:    cleanDomain(b.Domain),
			Date:      parseDate(b.Date),
			Data:      risk.Normalize(b.Data),
			Records:   max(int64(b.Records), 0),
			Summary:   text.Truncate(text.Plain(b.Description), 900),
			URL:       s.Site + "/breaches",
			Trust:     model.TrustConfirmed,
			Sensitive: bool(b.Sensitive),
		}
		if link, err := domain.WebLink(b.Reference); err == nil && link != "" {
			in.URL = link
		}
		if b.Verified != nil && !bool(*b.Verified) {
			in.Trust = model.TrustClaimed
		}
		out = append(out, in)
	}
	if len(out) == 0 {
		return nil, unreadable(s, errors.New("liste vide"))
	}
	return out, nil
}

// Les types suivants acceptent les différentes écritures rencontrées dans les
// réponses : liste ou texte séparé par des points-virgules, booléen ou « Yes ».

type flexList []string

func (f *flexList) UnmarshalJSON(raw []byte) error {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		*f = list
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	*f = strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == ',' })
	return nil
}

type flexBool bool

func (f *flexBool) UnmarshalJSON(raw []byte) error {
	switch strings.ToLower(strings.Trim(string(raw), `"`)) {
	case "true", "yes", "1":
		*f = true
	default:
		*f = false
	}
	return nil
}

type flexInt int64

func (f *flexInt) UnmarshalJSON(raw []byte) error {
	var n json.Number
	if json.Unmarshal(bytes.Trim(raw, `"`), &n) != nil {
		return nil // nombre absent ou illisible : information facultative
	}
	if v, err := n.Float64(); err == nil {
		*f = flexInt(v)
	}
	return nil
}
