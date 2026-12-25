package sources

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vigifuite/internal/domain"
	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
	"vigifuite/internal/risk"
	"vigifuite/internal/text"
)

// loadFeed lit un flux RSS ou Atom.
func loadFeed(ctx context.Context, c *fetch.Client, s Source, prev Snapshot, now time.Time) (result, error) {
	h := conditional(prev)
	h["Accept"] = "application/rss+xml, application/atom+xml, application/xml;q=0.9, */*;q=0.5"
	res, err := c.Do(ctx, fetch.Request{URL: s.URL, Header: h})
	if err != nil {
		return result{}, err
	}
	if res.Status == 304 {
		return result{unchanged: true}, nil
	}
	entries, err := parseFeed(res.Body)
	if err != nil {
		return result{}, unreadable(s, err)
	}
	return result{
		incidents:    feedIncidents(s, catchUp(ctx, c, s, prev, entries, now), now),
		etag:         res.Header.Get("ETag"),
		lastModified: res.Header.Get("Last-Modified"),
	}, nil
}

// firstReach est la période relue au premier lancement.
const firstReach = 30 * 24 * time.Hour

// catchUp relit les pages précédentes du flux quand aucun de ses articles n'est
// connu, au premier lancement ou après une absence. Une page qui manque n'est pas
// une panne : les articles déjà lus sont gardés.
func catchUp(ctx context.Context, c *fetch.Client, s Source, prev Snapshot, entries []entry, now time.Time) []entry {
	since := prev.CheckedAt
	if since.IsZero() {
		since = now.Add(-firstReach)
	}
	known, seen := references(prev.Incidents), map[string]bool{}
	reached := func(list []entry) bool {
		return slices.ContainsFunc(list, func(e entry) bool {
			return known[e.id] || known[e.link] || !e.date.IsZero() && e.date.Before(since)
		})
	}
	for _, e := range entries {
		seen[e.id+"\n"+e.link] = true
	}
	for page := 2; page <= s.Pages && !reached(entries); page++ {
		res, err := c.Do(ctx, fetch.Request{URL: pageURL(s.URL, page)})
		if err != nil {
			break
		}
		older, _ := parseFeed(res.Body)
		older = slices.DeleteFunc(older, func(e entry) bool { return seen[e.id+"\n"+e.link] })
		if len(older) == 0 {
			break // le site ne propose pas d'autres pages
		}
		for _, e := range older {
			seen[e.id+"\n"+e.link] = true
		}
		entries = append(entries, older...)
	}
	return entries
}

// pageURL suit la convention de WordPress, qu'utilisent les sites concernés.
func pageURL(feed string, page int) string {
	u, err := url.Parse(feed)
	if err != nil {
		return feed
	}
	q := u.Query()
	q.Set("paged", strconv.Itoa(page))
	u.RawQuery = q.Encode()
	return u.String()
}

// conditional prépare une requête qui n'aboutit que si le contenu a changé.
func conditional(prev Snapshot) map[string]string {
	return map[string]string{"If-None-Match": prev.ETag, "If-Modified-Since": prev.LastModified}
}

// entry est un article de flux.
type entry struct {
	id, title, link, body string
	date                  time.Time
}

const (
	nsAtom    = "http://www.w3.org/2005/Atom"
	nsRSS1    = "http://purl.org/rss/1.0/"
	nsContent = "http://purl.org/rss/1.0/modules/content/"
	nsDC      = "http://purl.org/dc/elements/1.1/"
)

// element est le contenu brut d'une balise.
type element struct {
	Attrs []xml.Attr `xml:",any,attr"`
	Text  string     `xml:",chardata"`
	Inner string     `xml:",innerxml"`
}

func (e element) attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// parseFeed accepte RSS 2.0, RSS 1.0 et Atom.
func parseFeed(body []byte) ([]entry, error) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimLeft(body, "\ufeff \t\r\n")))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charsetReader

	var out []entry
	isFeed := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if len(out) > 0 { // fin de flux abîmée : on garde ce qui a été lu
				break
			}
			return nil, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "rss", "RDF", "feed":
			isFeed = true
		case "item", "entry":
			if isFeed {
				e, err := parseEntry(d)
				if err != nil && e.title == "" {
					break
				}
				out = append(out, e)
			}
		}
	}
	if !isFeed {
		return nil, errors.New("ce n'est pas un flux RSS")
	}
	return out, nil
}

func parseEntry(d *xml.Decoder) (entry, error) {
	var e entry
	var updated time.Time
	for {
		tok, err := d.Token()
		if err != nil {
			return e, err
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if e.date.IsZero() {
				e.date = updated
			}
			return e, nil
		case xml.StartElement:
			var el element
			if err := d.DecodeElement(&el, &t); err != nil {
				return e, err
			}
			e.set(t.Name, el, &updated)
		}
	}
}

func (e *entry) set(n xml.Name, el element, updated *time.Time) {
	// Les balises des extensions (media:title, media:content…) sont ignorées.
	if n.Space != "" && n.Space != nsAtom && n.Space != nsRSS1 && n.Space != nsContent && n.Space != nsDC {
		return
	}
	value := strings.TrimSpace(el.Text)
	switch n.Local {
	case "title":
		e.title = text.OneLine(text.Plain(value))
	case "guid", "id":
		e.id = value
	case "link":
		if href := el.attr("href"); href != "" {
			if rel := el.attr("rel"); rel == "" || rel == "alternate" {
				e.link = href
			}
		} else if value != "" {
			e.link = value
		}
	case "pubDate", "published", "date":
		e.date = parseFeedDate(value)
	case "updated":
		*updated = parseFeedDate(value)
	case "description", "encoded", "summary", "content":
		if value == "" || el.attr("type") == "xhtml" {
			value = el.Inner
		}
		if plain := text.Plain(value); len(plain) > len(e.body) {
			e.body = plain
		}
	}
}

func parseFeedDate(s string) time.Time {
	for _, layout := range []string{
		time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
		"2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 MST", time.RFC822Z, time.RFC822,
		"2006-01-02T15:04:05", "2006-01-02T15:04Z07:00", time.DateTime, time.DateOnly,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// charsetReader convertit les encodages d'Europe de l'Ouest en UTF-8.
func charsetReader(label string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return in, nil
	case "iso-8859-1", "iso-8859-15", "latin1", "windows-1252", "cp1252":
		raw, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		return strings.NewReader(decodeWindows1252(raw)), nil
	}
	return nil, fmt.Errorf("encodage %q non pris en charge", label)
}

// Caractères propres à Windows-1252, entre 0x80 et 0x9F.
var windows1252 = [32]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

func decodeWindows1252(raw []byte) string {
	if utf8.Valid(raw) { // certains flux annoncent un encodage et en utilisent un autre
		return string(raw)
	}
	var b strings.Builder
	for _, c := range raw {
		switch {
		case c < 0x80 || c >= 0xA0:
			b.WriteRune(rune(c))
		case windows1252[c-0x80] != 0:
			b.WriteRune(windows1252[c-0x80])
		}
	}
	return b.String()
}

var (
	claimed   = regexp.MustCompile(`\brevendi(?:qu|c)|\bpretend|affirm(?:e|ent) avoir|\bpresum|non confirme|\bclaim(?:s|ed)?\b|\balleged|\bpurported|\bdement(?:i|ie|ent)?\b|\bden(?:ies|ied)\b`)
	confirmed = regexp.MustCompile(`\bconfirm(?:e|ent|s|ed)\b|\breconnai(?:t|ssent)\b|\bdisclos|\badmits?\b|\bnotif`)
)

// feedIncidents transforme les articles d'un flux en fuites.
func feedIncidents(s Source, entries []entry, now time.Time) []model.Incident {
	seen := map[string]bool{}
	var out []model.Incident
	for _, e := range entries {
		body := footer.ReplaceAllString(e.body, "")
		name, trust := mark(e.title)
		title := text.Truncate(name, 240)
		if strings.IndexFunc(title, unicode.IsLetter) < 0 {
			continue
		}
		in := model.Incident{
			Source: s.ID, Kind: s.Kind, Lang: s.Lang,
			Ref:     reference(e, seen),
			Title:   title,
			Data:    risk.Detect(e.title + "\n" + body),
			Records: countPeople(e.title),
			Summary: text.Truncate(body, 600),
			URL:     s.Site,
			Trust:   model.TrustReported,
		}
		if link, err := domain.WebLink(e.link); err == nil && link != "" {
			in.URL = link
		}
		if !e.date.IsZero() {
			in.Published = e.date
			if in.Published.After(now) {
				in.Published = now
			}
		}
		about := text.Fold(e.title)
		if s.Kind == model.KindTracker {
			in.Trust = model.TrustListed
			about += "\n" + text.Fold(body)
		}
		if claimed.MatchString(about) && !confirmed.MatchString(text.Fold(e.title)) {
			in.Trust = model.TrustClaimed
		}
		if trust != 0 {
			in.Trust = trust
		}
		out = append(out, in)
	}
	return out
}

// footer est la signature que WordPress ajoute aux résumés, ou la marque d'un
// texte coupé.
var footer = regexp.MustCompile(`(?s)\s*(?:Cet article .{0,400}est apparu en premier sur|The post .{0,400}appeared first on)\s.*$|\s*\[(?:\.{3}|…)\]\s*$`)

// marks traduit la pastille que Bonjour la fuite place devant le nom de la
// victime : fuite confirmée, revendication crédible ou peu fiable.
var marks = map[rune]model.Trust{'🟢': model.TrustConfirmed, '🟠': model.TrustClaimed, '🔴': model.TrustClaimed}

// mark sépare un titre de sa pastille.
func mark(title string) (string, model.Trust) {
	r, size := utf8.DecodeRuneInString(title)
	if trust, ok := marks[r]; ok {
		return strings.TrimLeft(title[size:], "\ufe0f "), trust
	}
	return title, 0
}

// reference choisit un identifiant stable et unique dans le flux.
func reference(e entry, seen map[string]bool) string {
	for _, ref := range []string{e.id, e.link} {
		if ref != "" && len(ref) <= 500 && !seen[ref] {
			seen[ref] = true
			return ref
		}
	}
	sum := sha256.Sum256([]byte(e.title + "\n" + e.date.Format(time.RFC3339)))
	return hex.EncodeToString(sum[:12])
}

var people = regexp.MustCompile(`(\d{1,3}(?:[ .,\x{00A0}\x{202F}]\d{3})+|\d+(?:[.,]\d+)?)\s*(millions?|milliards?|billions?|m|k)?\s+(?:de |d['’])?(?:\w+ ){0,2}?(?:comptes|clients|personnes|utilisateurs|abonn[ée]s|adh[ée]rents|membres|patients|allocataires|demandeurs|usagers|salari[ée]s|accounts|customers|people|users|individuals|patients|members|subscribers|employees)`)

// countPeople lit le nombre de personnes annoncé dans un titre : « 6,4 millions
// de clients », « 340 000 comptes », « 850,000 customers ».
func countPeople(title string) int64 {
	m := people.FindStringSubmatch(strings.ToLower(title))
	if m == nil {
		return 0
	}
	number, unit := m[1], m[2]
	if unit == "" || len(number) > 3 && strings.IndexFunc(number[len(number)-3:], func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		// Séparateurs de milliers : on ne garde que les chiffres.
		number = strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return r
			}
			return -1
		}, number)
	}
	v, err := strconv.ParseFloat(strings.Replace(number, ",", ".", 1), 64)
	if err != nil {
		return 0
	}
	switch {
	case strings.HasPrefix(unit, "milliard"), strings.HasPrefix(unit, "billion"):
		v *= 1e9
	case strings.HasPrefix(unit, "m"):
		v *= 1e6
	case unit == "k":
		v *= 1e3
	}
	if v < 1 || v > 1e11 {
		return 0
	}
	return int64(v)
}
