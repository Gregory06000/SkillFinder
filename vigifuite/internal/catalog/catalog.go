package catalog

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"vigifuite/internal/text"
)

//go:embed data/catalog.json.gz
var embedded []byte

// Catalog permet de retrouver un service par domaine ou par nom.
type Catalog struct {
	data     Dataset
	byDomain map[string][]int // domaine → fiches
	byName   map[string][]int // nom compact → fiches
	search   []candidate
}

type candidate struct {
	name    string
	domain  string
	folded  string
	compact string
	fame    int // notoriété : nombre de bases qui connaissent le service
}

// Profile rassemble ce que toutes les bases savent d'un service.
type Profile struct {
	Name     string   // nom usuel ; vide si le service est inconnu
	Names    []string // nom et alias
	Domains  []string // domaines rattachés au service
	Password Sourced
	TwoFA    *TwoFA
	TwoFASrc string
	Deletion *Deletion
	// DeletionSrc est la base d'où viennent le lien et la note de suppression.
	DeletionSrc string
}

// Sourced est un lien accompagné de la base dont il provient.
type Sourced struct {
	URL    string
	Origin string
}

// Suggestion est une proposition affichée pendant la saisie.
type Suggestion struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
}

// Open charge le catalogue embarqué.
func Open() (*Catalog, error) {
	zr, err := gzip.NewReader(bytes.NewReader(embedded))
	if err != nil {
		return nil, fmt.Errorf("catalogue embarqué illisible : %w", err)
	}
	var ds Dataset
	if err := json.NewDecoder(zr).Decode(&ds); err != nil {
		return nil, fmt.Errorf("catalogue embarqué invalide : %w", err)
	}
	return New(ds), nil
}

// New indexe un jeu de données.
func New(ds Dataset) *Catalog {
	c := &Catalog{data: ds, byDomain: map[string][]int{}, byName: map[string][]int{}}
	seenDomain, seenName := map[string]bool{}, map[string]bool{}
	fame := map[string]int{} // nombre de bases qui connaissent un domaine
	for d := range ds.Passwords {
		fame[d]++
	}
	for i, r := range ds.Records {
		for _, d := range r.Domains {
			c.byDomain[d] = append(c.byDomain[d], i)
			fame[d]++
			if r.Popular {
				fame[d] += 3
			}
		}
		for _, n := range append([]string{r.Name}, r.Aliases...) {
			key := text.Compact(n)
			c.byName[key] = append(c.byName[key], i)
		}
	}
	// Les fiches sont rangées par priorité (complément français, 2FA Directory,
	// JustDeleteMe) : la première fiche rencontrée pour un domaine l'emporte.
	for _, r := range ds.Records {
		if len(r.Domains) == 0 || seenDomain[r.Domains[0]] || seenName[text.Fold(r.Name)] {
			continue
		}
		seenDomain[r.Domains[0]], seenName[text.Fold(r.Name)] = true, true
		names := append([]string{r.Name}, r.Aliases...)
		// Le complément français réunit toutes les adresses d'un service. Chacune
		// mène à sa fiche, et les autres bases ne la proposent pas en double.
		if r.Origin == Complement {
			for _, d := range r.Domains[1:] {
				seenDomain[d] = true
				names = append(names, d)
			}
		}
		for _, n := range names {
			c.search = append(c.search, candidate{r.Name, r.Domains[0], text.Fold(n), text.Compact(n), fame[r.Domains[0]]})
		}
	}
	return c
}

// Origins renvoie la liste des bases utilisées, pour les afficher et les créditer.
func (c *Catalog) Origins() []Origin { return c.data.Origins }

// Generated renvoie la date de construction du catalogue.
func (c *Catalog) Generated() string { return c.data.Generated }

// Size renvoie le nombre de services proposés à la recherche.
func (c *Catalog) Size() int {
	seen := map[string]bool{}
	for _, s := range c.search {
		seen[s.domain] = true
	}
	return len(seen)
}

// parents énumère un domaine puis ses domaines parents : « a.b.fr », « b.fr ».
func parents(domain string) []string {
	var out []string
	for strings.Contains(domain, ".") {
		out = append(out, domain)
		_, domain, _ = strings.Cut(domain, ".")
	}
	return out
}

// Find réunit les informations connues sur un service. Le domaine est la clé la
// plus fiable ; le nom ne sert que lorsqu'aucun domaine n'est renseigné.
func (c *Catalog) Find(domain, name string) Profile {
	var p Profile
	var picked []Record
	if domain != "" {
		for _, d := range parents(domain) {
			if picked = c.mostSpecific(c.byDomain[d]); len(picked) > 0 {
				break
			}
		}
	} else {
		picked = c.mostSpecific(c.byName[text.Compact(name)])
	}

	seenName, seenDomain := map[string]bool{}, map[string]bool{}
	for _, r := range picked {
		if p.Name == "" {
			p.Name = r.Name
		}
		for _, n := range append([]string{r.Name}, r.Aliases...) {
			if f := text.Fold(n); !seenName[f] {
				seenName[f] = true
				p.Names = append(p.Names, n)
			}
		}
		for _, d := range r.Domains {
			if !seenDomain[d] {
				seenDomain[d] = true
				p.Domains = append(p.Domains, d)
			}
		}
		if p.Deletion == nil && r.Deletion != nil {
			p.Deletion, p.DeletionSrc = r.Deletion, r.Origin
		}
		// Une fiche qui recense des méthodes l'emporte sur une fiche qui n'en
		// recense aucune.
		if r.TwoFA != nil && (p.TwoFA == nil || len(p.TwoFA.Methods) == 0 && len(r.TwoFA.Methods) > 0) {
			p.TwoFA, p.TwoFASrc = r.TwoFA, r.Origin
		}
	}

	// Mot de passe : d'abord le domaine saisi, puis le complément français, puis
	// les autres domaines du même service (amazon.fr → amazon.com).
	for _, d := range parents(domain) {
		if u := c.data.Passwords[d]; u != "" {
			p.Password = Sourced{u, "apple"}
			return p
		}
	}
	for _, r := range picked {
		if r.Password != "" {
			p.Password = Sourced{r.Password, r.Origin}
			return p
		}
	}
	for _, d := range p.Domains {
		if u := c.data.Passwords[d]; u != "" {
			p.Password = Sourced{u, "apple"}
			return p
		}
	}
	return p
}

// mostSpecific garde, pour chaque base, la fiche qui couvre le moins de
// domaines : pour youtube.com, la fiche YouTube plutôt que la fiche Google.
func (c *Catalog) mostSpecific(indexes []int) []Record {
	best := map[string]int{}
	var order []string
	for _, i := range indexes {
		r := c.data.Records[i]
		j, ok := best[r.Origin]
		if !ok {
			order = append(order, r.Origin)
		}
		if !ok || len(r.Domains) < len(c.data.Records[j].Domains) {
			best[r.Origin] = i
		}
	}
	out := make([]Record, 0, len(order))
	for _, o := range order {
		out = append(out, c.data.Records[best[o]])
	}
	return out
}

// Search propose des services dont le nom ou le domaine correspond à la saisie.
func (c *Catalog) Search(query string, limit int) []Suggestion {
	q, short := strings.TrimSpace(text.Fold(query)), text.Compact(query)
	if short == "" {
		return nil
	}
	type hit struct {
		candidate
		score int
	}
	var hits []hit
	for _, s := range c.search {
		score := -1
		switch {
		case s.compact == short || s.domain == q:
			score = 0
		case strings.HasPrefix(s.folded, q) || len(short) >= 4 && strings.HasPrefix(s.compact, short):
			score = 1
		case strings.HasPrefix(s.domain, q):
			score = 2
		case strings.Contains(s.folded, " "+q):
			score = 3
		case len(q) >= 3 && (strings.Contains(s.folded, q) || strings.Contains(s.domain, q)):
			score = 4
		}
		if score >= 0 {
			hits = append(hits, hit{s, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.score != b.score {
			return a.score < b.score
		}
		if a.fame != b.fame {
			return a.fame > b.fame
		}
		return len(a.folded) < len(b.folded)
	})
	var out []Suggestion
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.domain] {
			continue
		}
		seen[h.domain] = true
		if out = append(out, Suggestion{h.name, h.domain}); len(out) == limit {
			break
		}
	}
	return out
}
