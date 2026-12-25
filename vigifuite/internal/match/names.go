// Package match rapproche les fuites publiées par les sources des services que
// l'utilisateur surveille. Tout se passe sur sa machine : la liste de ses
// services n'est jamais envoyée aux sources.
package match

import (
	"strings"
	"unicode"

	"vigifuite/internal/catalog"
	"vigifuite/internal/model"
	"vigifuite/internal/text"
)

// name est une appellation d'un service, prête à être comparée.
type name struct {
	compact  string // minuscules, sans accents, espaces ni ponctuation
	everyday bool   // aussi un mot courant, ou nom deviné d'après le domaine
	cited    bool   // souvent cité sans être victime
	acronym  bool   // trois lettres ou moins : majuscules exigées
}

// Target est un service prêt à être comparé aux fuites.
type Target struct {
	domains []string
	names   []name
	country string // pays du domaine saisi, s'il est connu
}

// NewTarget prépare un service, à partir de sa saisie et de ce que le catalogue
// sait de lui.
func NewTarget(s model.Service, p catalog.Profile) Target {
	var t Target
	seen := map[string]bool{}
	addDomain := func(d string) {
		if d != "" && !seen["."+d] {
			seen["."+d] = true
			t.domains = append(t.domains, d)
		}
	}
	addName := func(raw string, guessed bool) {
		c := text.Compact(raw)
		if len(c) < 2 || generic[c] || seen[c] {
			return
		}
		seen[c] = true
		t.names = append(t.names, name{c, everyday[c] || guessed, cited[c], len(c) <= 3})
	}

	addDomain(s.Domain)
	for _, d := range p.Domains {
		addDomain(d)
	}
	// Un service connu garde ses noms officiels : l'utilisateur a pu l'appeler
	// « Ma banque » ou « Compte de Paul ».
	if p.Name == "" {
		addName(s.Name, false)
	}
	for _, n := range p.Names {
		addName(n, false)
	}
	// Le domaine complète les noms : booking.com donne « Booking ». Celui d'un
	// service connu sous un autre nom est moins sûr : cash.app donne « Cash ».
	if l := mainLabel(s.Domain); len(l) >= 4 {
		addName(l, p.Name != "")
	}
	t.country = country(s.Domain)
	return t
}

// Vague indique qu'aucune fuite ne pourra être reconnue : le service n'a pas de
// site, et son nom est trop général (« Banque », « Office »).
func (t Target) Vague() bool { return len(t.domains) == 0 && len(t.names) == 0 }

// country renvoie le pays d'un domaine. Les suffixes comme .com, .tv, .io ou .co
// servent partout : ils n'indiquent rien.
func country(d string) string {
	suffix := d[strings.LastIndex(d, ".")+1:]
	for _, code := range countries {
		if code == suffix && code != "co" {
			return code
		}
	}
	return ""
}

// mainLabel extrait le nom principal d'un domaine : « compte.free.fr » → « free ».
func mainLabel(d string) string {
	labels := strings.Split(d, ".")
	n := len(labels)
	if n < 2 {
		return ""
	}
	if n > 2 && secondLevel[strings.Join(labels[n-2:], ".")] {
		return labels[n-3]
	}
	return labels[n-2]
}

// word est un mot d'un titre, avec sa position.
type word struct {
	norm       string
	raw        string
	start, end int // positions dans le texte, en octets
}

// split découpe un titre en mots faits de lettres et de chiffres. Le signe « + »
// devient « plus » pour rapprocher « Canal+ » ou « Canal + » de canalplus.com.
func split(s string) []word {
	var out []word
	start := -1
	flush := func(end int) {
		if start >= 0 {
			out = append(out, word{text.Fold(s[start:end]), s[start:end], start, end})
			start = -1
		}
	}
	for i, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.Is(unicode.Mn, r):
			if start < 0 {
				start = i
			}
		case r == '+' && start >= 0:
			flush(i)
			out[len(out)-1].norm += "plus"
			out[len(out)-1].raw += "+"
			out[len(out)-1].end = i + 1
		case r == '+' && len(out) > 0:
			out = append(out, word{"plus", "+", i, i + 1})
		default:
			flush(i)
		}
	}
	flush(len(s))
	return out
}
