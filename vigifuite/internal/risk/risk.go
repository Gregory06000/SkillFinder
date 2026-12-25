// Package risk évalue une fuite : il traduit les types de données compromises,
// en déduit la gravité et propose les étapes à suivre.
package risk

import (
	"sort"
	"strings"

	"vigifuite/internal/model"
	"vigifuite/internal/text"
)

var byID = func() map[string]Class {
	m := make(map[string]Class, len(classes))
	for _, c := range classes {
		m[key(c.ID)] = c
	}
	return m
}()

// key rapproche les variantes d'écriture : casse, apostrophes, pluriel.
func key(id string) string {
	id = strings.NewReplacer("’", "'", "‘", "'").Replace(text.OneLine(text.Fold(id)))
	return strings.TrimSuffix(id, "s")
}

// Lookup décrit un type de données. Un type inconnu garde son nom d'origine et
// compte comme une gravité modérée.
func Lookup(id string) Class {
	if c, ok := byID[key(id)]; ok {
		return c
	}
	return Class{ID: id, Label: id, Family: Profile, Level: yellow}
}

// Normalize remplace les types de données par leur nom de référence, sans doublon.
func Normalize(ids []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		id = text.Truncate(text.OneLine(id), 80)
		if id == "" || strings.EqualFold(id, "none") || strings.EqualFold(id, "other") {
			continue
		}
		c := Lookup(id)
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	return out
}

// Describe renvoie les types de données, du plus grave au moins grave.
func Describe(ids []string) []Class {
	var out []Class
	seen := map[string]bool{}
	for _, id := range ids {
		if c := Lookup(id); !seen[c.Label] {
			seen[c.Label] = true
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level > out[j].Level })
	return out
}

// Level évalue la gravité d'une fuite. Sans information sur les données, la
// gravité est modérée : l'utilisateur doit vérifier, sans s'alarmer.
func Level(ids []string) model.Level {
	level := yellow
	has := map[string]bool{}
	for _, id := range ids {
		c := Lookup(id)
		has[c.ID] = true
		level = max(level, c.Level)
	}
	// Nom, date de naissance et adresse réunis suffisent à usurper une identité.
	if has["Names"] && has["Dates of birth"] && has["Physical addresses"] {
		level = max(level, orange)
	}
	return level
}

// Data réunit les types de données de tous les signalements d'une alerte, en
// écartant les fuites où l'adresse de l'utilisateur ne figure pas.
func Data(a *model.Alert) []string {
	var ids []string
	for _, r := range a.Reports {
		if r.Exposure != model.ExposureAbsent {
			ids = append(ids, r.Data...)
		}
	}
	return Normalize(ids)
}

// AlertLevel évalue la gravité d'une alerte. Le niveau critique est réservé aux
// fuites récentes, où chaque heure compte : pour une fuite ancienne, il reste à
// vérifier que le nécessaire a été fait.
func AlertLevel(a *model.Alert) model.Level {
	level := Level(Data(a))
	if a.Past {
		level = min(level, orange)
	}
	return level
}

// HasCredentials indique si les données permettent de se connecter à un compte.
func HasCredentials(ids []string) bool { return families(ids)[Credentials] }

func families(ids []string) map[Family]bool {
	m := map[Family]bool{}
	for _, id := range ids {
		m[Lookup(id).Family] = true
	}
	return m
}
