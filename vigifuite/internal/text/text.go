// Package text regroupe les opérations de normalisation de texte communes à
// plusieurs modules : retrait des accents, découpage en mots, nettoyage du HTML.
package text

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// accents associe les lettres accentuées courantes à leur forme simple. La
// bibliothèque standard ne fournit pas de normalisation Unicode ; cette table
// couvre les langues européennes, ce qui suffit pour des noms de services.
var accents = map[rune]string{
	'à': "a", 'â': "a", 'ä': "a", 'á': "a", 'ã': "a", 'å': "a", 'ā': "a", 'ą': "a",
	'ç': "c", 'ć': "c", 'č': "c",
	'ď': "d", 'đ': "d",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ę': "e", 'ě': "e",
	'ğ': "g",
	'î': "i", 'ï': "i", 'í': "i", 'ì': "i", 'ī': "i", 'ı': "i",
	'ł': "l",
	'ñ': "n", 'ń': "n", 'ň': "n",
	'ô': "o", 'ö': "o", 'ó': "o", 'ò': "o", 'õ': "o", 'ø': "o", 'ő': "o",
	'ř': "r",
	'ś': "s", 'š': "s", 'ş': "s", 'ș': "s",
	'ť': "t", 'ț': "t",
	'ù': "u", 'û': "u", 'ü': "u", 'ú': "u", 'ū': "u", 'ů': "u", 'ű': "u",
	'ý': "y", 'ÿ': "y",
	'ź': "z", 'ż': "z", 'ž': "z",
	'œ': "oe", 'æ': "ae", 'ß': "ss",
}

// Fold met le texte en minuscules et retire les accents : « Électro Dépôt »
// devient « electro depot ».
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		r = unicode.ToLower(r)
		if simple, ok := accents[r]; ok {
			b.WriteString(simple)
			continue
		}
		// Accents combinants (forme décomposée produite par macOS).
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Token est un mot repéré dans un texte.
type Token struct {
	Norm string // forme normalisée (minuscules, sans accents)
	Raw  string // forme telle qu'écrite dans le texte
}

// Tokens découpe un texte en mots. Les points, « & » et « + » sont conservés
// lorsqu'ils font partie du mot, pour reconnaître « Booking.com », « H&M » ou
// « Canal+ ». Les apostrophes et les traits d'union séparent les mots.
func Tokens(s string) []Token {
	runes := []rune(s)
	var out []Token
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		raw := strings.TrimRight(string(runes[start:end]), ".&")
		if raw != "" {
			out = append(out, Token{Norm: Fold(raw), Raw: raw})
		}
		start = -1
	}
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
	}
	for i, r := range runes {
		switch {
		case isWord(r):
			if start < 0 {
				start = i
			}
		case (r == '.' || r == '&') && start >= 0 && i+1 < len(runes) && isWord(runes[i+1]):
			// Au milieu d'un mot : on continue.
		case r == '+' && start >= 0:
			// « Canal+ », « Disney+ » : le signe fait partie du nom.
		default:
			flush(i)
		}
	}
	flush(len(runes))
	return out
}

var (
	blockTags  = regexp.MustCompile(`(?i)<(br|/p|/li|/div|/h[1-6]|/tr|/ul|/ol)[^>]*>`)
	anyTag     = regexp.MustCompile(`(?s)</?[a-zA-Z!][^>]*>`)
	dropped    = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	spaces     = regexp.MustCompile(`[ \t\r\f\v\x{00A0}\x{202F}]+`)
	blankLines = regexp.MustCompile(`\s*\n\s*`)
)

// Plain convertit un fragment HTML en texte brut sur une ou plusieurs lignes.
// Le résultat est toujours affiché comme du texte, jamais comme du HTML.
func Plain(s string) string {
	s = dropped.ReplaceAllString(s, " ")
	s = blockTags.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	// Un second passage couvre le HTML doublement échappé de certains flux RSS.
	if strings.Contains(s, "<") && strings.Contains(s, ">") {
		s = dropped.ReplaceAllString(s, " ")
		s = blockTags.ReplaceAllString(s, "\n")
		s = anyTag.ReplaceAllString(s, "")
		s = html.UnescapeString(s)
	}
	s = spaces.ReplaceAllString(s, " ")
	s = blankLines.ReplaceAllString(s, "\n")
	return strings.TrimSpace(s)
}

// OneLine réduit un texte à une seule ligne.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Truncate coupe un texte à max caractères, sur une limite de mot si possible.
func Truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)[:max]
	cut := string(runes)
	if i := strings.LastIndexAny(cut, " \n"); i > len(cut)*2/3 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " \n,;:.") + "…"
}

var months = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août",
	"septembre", "octobre", "novembre", "décembre"}

// MonthYear écrit une date sous la forme « mai 2019 ».
func MonthYear(t time.Time) string {
	return months[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// Date écrit une date sous la forme « 3 mai 2019 ».
func Date(t time.Time) string {
	day := strconv.Itoa(t.Day())
	if t.Day() == 1 {
		day = "1er"
	}
	return day + " " + MonthYear(t)
}

// Of place « de » devant un nom, avec l'élision : « de Netflix », « d'Adobe ».
func Of(name string) string {
	if f := Fold(name); f != "" && strings.IndexByte("aeiou", f[0]) >= 0 {
		return "d'" + name
	}
	return "de " + name
}
