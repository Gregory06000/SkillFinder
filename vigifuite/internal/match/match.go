package match

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"vigifuite/internal/domain"
	"vigifuite/internal/model"
	"vigifuite/internal/text"
)

// maxWords est le nombre maximal de mots d'un nom de service, comme « Fédération
// française de la montagne et de l'escalade ».
const maxWords = 10

// Index range les fuites connues pour retrouver rapidement celles qui
// concernent un service.
type Index struct {
	incidents []model.Incident
	byDomain  map[string][]int
	byName    map[string][]mention
}

// mention est l'apparition d'une suite de mots dans un titre.
type mention struct {
	incident   int
	raw        string // mots tels qu'écrits
	start, end int    // position dans le titre
	first      bool   // au début du titre
}

// NewIndex prépare la recherche.
func NewIndex(incidents []model.Incident) *Index {
	x := &Index{incidents: incidents, byDomain: map[string][]int{}, byName: map[string][]mention{}}
	for i, in := range incidents {
		for _, d := range ancestors(in.Domain) {
			x.byDomain[d] = append(x.byDomain[d], i)
		}
		ws := split(in.Title)
		if in.Kind == model.KindDatabase {
			// Le titre d'une base est le nom de la victime : on le compare en entier.
			if c := text.Compact(in.Title); c != "" {
				x.byName[c] = append(x.byName[c], mention{incident: i, raw: in.Title, end: len(in.Title), first: true})
			}
			continue
		}
		for a := range ws {
			key := ""
			for b := a; b < len(ws) && b < a+maxWords; b++ {
				if b > a && strings.ContainsAny(in.Title[ws[b-1].end:ws[b].start], ",;:()") {
					break // un nom ne franchit pas une ponctuation
				}
				key += ws[b].norm
				x.byName[key] = append(x.byName[key], mention{i, in.Title[ws[a].start:ws[b].end], ws[a].start, ws[b].end, a == 0})
			}
		}
	}
	return x
}

// ancestors énumère un domaine et ses parents, sans remonter jusqu'à un
// hébergeur : « monsite.free.fr » ne concerne pas Free.
func ancestors(d string) []string {
	var out []string
	for strings.Contains(d, ".") && !secondLevel[d] {
		if len(out) > 0 && hosts[d] {
			break
		}
		out = append(out, d)
		_, d, _ = strings.Cut(d, ".")
	}
	return out
}

// Find renvoie les fuites qui concernent un service, de la plus ancienne à la
// plus récente.
func (x *Index) Find(t Target) []model.Incident {
	found := map[int]bool{}
	for _, d := range t.domains {
		for _, i := range x.byDomain[d] {
			found[i] = true
		}
		// La fuite peut aussi porter sur le domaine parent du service.
		for _, p := range ancestors(d) {
			for _, i := range x.byDomain[p] {
				if domain.Covers(x.incidents[i].Domain, d) {
					found[i] = true
				}
			}
		}
	}
	for _, n := range t.names {
		for _, m := range x.byName[n.compact] {
			if in := x.incidents[m.incident]; !found[m.incident] && !t.elsewhere(in, m) && !t.namesake(in, n) && n.concerned(in, m) {
				found[m.incident] = true
			}
		}
	}
	out := make([]model.Incident, 0, len(found))
	for i := range found {
		out = append(out, x.incidents[i])
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.When().Equal(b.When()) {
			return a.When().Before(b.When())
		}
		return a.Source+a.Ref < b.Source+b.Ref
	})
	return out
}

// elsewhere écarte la filiale d'un autre pays : une fuite chez « KFC Japan » ne
// touche pas les clients français de KFC.
func (t Target) elsewhere(in model.Incident, m mention) bool {
	if in.Kind == model.KindDatabase {
		return false
	}
	ws := split(in.Title[m.end:])
	for n := min(3, len(ws)); n > 0; n-- {
		key := ""
		for _, w := range ws[:n] {
			key += w.norm
		}
		code, known := countries[key]
		if !known || !isCapitalized(in.Title[m.end:m.end+ws[n-1].end]) || len(key) == 2 && !isUpper(ws[0].raw) {
			continue
		}
		if strings.Trim(in.Title[m.end:m.end+ws[0].start], " -") != "" {
			return false // le pays appartient à la suite de la phrase
		}
		return code != t.country && !(code == "fr" && t.country == "")
	}
	return false
}

// namesake écarte un site qui porte le même nom sans être celui du service : celui
// d'un autre pays (sephora.com.au pour sephora.fr) ou d'une autre société
// (lapostemobile.fr pour laposte.fr). Sans certitude, la fuite est gardée.
func (t Target) namesake(in model.Incident, n name) bool {
	if in.Domain == "" || len(t.domains) == 0 {
		return false
	}
	if c := country(in.Domain); c != "" && t.country != "" && c != t.country {
		return true
	}
	label := text.Compact(mainLabel(in.Domain))
	return label != n.compact && strings.HasPrefix(label, n.compact)
}

// concerned décide si une mention désigne bien le service, et en victime.
func (n name) concerned(in model.Incident, m mention) bool {
	if strings.HasPrefix(n.compact, "federationfrancaise") && discipline.MatchString(text.Fold(in.Title[m.end:])) {
		return false // « … de tennis » n'est pas « … de tennis de table »
	}
	switch in.Kind {
	case model.KindDatabase:
		// Sans domaine commun, seul un nom sans ambiguïté suffit.
		return !n.everyday && !n.acronym
	case model.KindTracker:
		// Le titre est le nom de la victime, dans n'importe quelle casse.
		if whole(in.Title, m) {
			return true
		}
	}
	if n.acronym && !isUpper(m.raw) || n.everyday && !isCapitalized(m.raw) {
		return false
	}
	if in.Kind == model.KindTracker {
		return !n.everyday || leak.MatchString(text.Fold(in.Title)) && n.victim(in, m)
	}
	return AboutLeak(in) && (!n.everyday && !n.cited || n.victim(in, m))
}

// discipline repère la suite d'un nom de fédération : « de table », « à l'arc ».
var discipline = regexp.MustCompile(`^ (?:de |d'|a |sur )`)

var (
	edgeBefore = regexp.MustCompile(`(?:^|[,;:/(\[|–—]|\s-|\b(?:by|via|chez|groupe|group|societe|enseignes?|magasins?|site|banque|operateur|application))\s*$`)
	edgeAfter  = regexp.MustCompile(`^(?:$|[,;:/()\]|–—]|-\s|(?:by|via)\b)`)
)

// whole indique si une mention occupe à elle seule une partie du titre d'un
// observatoire : « Casino », « Carrefour Mobile » ou « Match Group (Hinge,
// OkCupid) », mais pas « Casino de Paris ».
func whole(title string, m mention) bool {
	after := strings.TrimSpace(text.Fold(title[m.end:]))
	for !edgeAfter.MatchString(after) {
		next, rest, _ := strings.Cut(after, " ")
		if !qualifiers[strings.Trim(next, ",;:.")] {
			return false
		}
		if strings.ContainsAny(next, ",;:") {
			break
		}
		after = strings.TrimSpace(rest)
	}
	return edgeBefore.MatchString(text.Fold(title[:m.start]))
}

// continued repère un nom propre plus long que celui du service : « Action
// Logement » n'est pas Action. Dans un titre anglais où chaque mot prend une
// majuscule, rien ne permet de le savoir.
func continued(in model.Incident, m mention) bool {
	next := nextProper.FindStringSubmatch(in.Title[m.end:])
	return next != nil && !qualifiers[text.Fold(next[1])] && (in.Lang == "fr" || !titleCase(in.Title))
}

var nextProper = regexp.MustCompile(`^[ -](\p{Lu}[\p{L}\p{Nd}]*)`)

// titleCase indique si la plupart des mots d'un titre portent une majuscule.
func titleCase(title string) bool {
	upper, long := 0, 0
	for i, w := range split(title) {
		if i > 0 && len(w.raw) > 3 {
			long++
			if isCapitalized(w.raw) {
				upper++
			}
		}
	}
	return upper*3 > long*2
}

// qualifier reconnaît un mot qui prolonge le nom d'une entreprise.
var qualifier = `(?:\s+(?:` + strings.Join(slices.Sorted(maps.Keys(qualifiers)), "|") + `)\b)?`

var (
	// leak reconnaît une fuite ou un piratage dans un titre de presse.
	leak = regexp.MustCompile(`\bfuites?\b|dans la nature|(?:millions?|milliers|000) (?:de |d.)(?:donnees|enregistrements|fiches)|\bvols? de donnees|donnees (?:[\w'-]+ ){0,4}(?:volees?|derobees?|exposees?|compromises?|revendiquees?|en vente|en fuite|personnelles|d'identite)|\bviolations? de donnees|changer (?:de|votre|vos|son|ses|leurs?) mots? de passe|\bpirat(?:e|es|age|ages|ee|ees)\b|\bhack(?:e|es|ee|ees|ed|s)?\b|cyber.?attaques?|\bintrusions?\b|rancongiciel|ransomware|\b(?:data )?breach(?:es|ed)?\b|\bleak(?:s|ed|ing)?\b|\bstolen\b|\bstole\b|\bsteal(?:s|ing)?\b|\bdata theft\b|\bcyber.?attacks?\b|\bexposed\b|\bexposes\b|\bcompromised\b|\bhacking\b|\bresets? (?:\w+ ){0,3}passwords?`)

	// strongLeak le reconnaît dans un résumé, où les mots du piratage sont partout.
	strongLeak = regexp.MustCompile(`\bfuites?\b|violations? de donnees|vols? de donnees|annonces? cybercriminelles?|donnees (?:[\w'-]+ ){0,4}(?:volees|derobees|compromises|exposees|personnelles)|data (?:breach|leak|theft)|stolen data|(?:data|information|records) (?:was|were|has been|have been) (?:stolen|exposed|leaked|compromised)`)

	// aftermath repère les suites judiciaires d'une fuite déjà ancienne.
	aftermath = regexp.MustCompile(`\bamende\b|\bamendes (?:record|administratives?|de|pour|contre|infligees)\b|\bcondamn|\bsanction|\bproces\b|\barret(?:e|es|ee|ation|ations)\b|\binterpell|garde a vue|\bmis(?:es?)? en examen|\binculpe|\bprison\b|\bindemnis|action de groupe|\blawsuits?\b|\bsettle(?:s|d|ment|ments)?\b|\bfined?\b|\barrest(?:s|ed)?\b|\bsentenced\b|pleads? guilty|\bpleaded\b|class action|\bextradit|\bjailed\b|\bindicted\b|\bcharged (?:with|over|for|in)\b|\bone year (?:after|later)\b|\bun an apres\b`)

	// Contextes qui désignent une victime. Les textes sont sans accents.
	beforeVictim = regexp.MustCompile(`(?:\b(?:stolen|leaked|chez|contre|cible|touche|frappe|vise|pirate|affecte|paralyse|concerne|de|du|des|d.)|\b(?:clients?|abonnes?|utilisateurs?|adherents?|membres?|donnees|comptes?|operateur|enseigne|groupe|distributeur|chaine|marque|societe|entreprise|banque|journal|magazine|editeur|site)(?: d[eu]s?| d.)?|\b(?:breach|hack|attack|leak|theft|incident|hackers?|ransomware|cyberattack) (?:at|of|on|hits?|against|from|breach|target)|\b(?:stolen|leaked|taken|data) from|\bhits?|\b(?:retailer|bank|isp|operator|carrier|company|giant|platform|app|chain|firm|provider|maker|service))\s*$`)

	afterVictim = regexp.MustCompile(`^` + qualifier + `(?:` +
		// « … victime d'une fuite », « … hit by », « … a été piraté »
		`\s*(?:,[^,]{1,60},)?\s*(?:a ete|est|aurait ete|serait|ete|was|is|has been|been|gets?|got)?\s*(?:de nouveau |a nouveau |encore |again )?(?:victime|pirate|hacke|hack(?:ed)?\b|vise|touche|cible|frappe|breached|hit by|compromised|attaque\b|attacked)` +
		// « … confirme une fuite », « … discloses data breach »
		`|\s*(?:,[^,]{1,60},)?\s*(?:confirme|reconnait|admet|subit|enquete sur|confirms?|discloses?|suffers?|admits?|investigat\w+|reports?|reveals?)\b[^,:]{0,60}?(?:fuite|piratage|attaque|vol|intrusion|incident|breach|hack|leak|theft|attack|stolen)` +
		`|\s*says (?:\w+ ){0,3}(?:stole|stolen|breach(?:ed)?|hacked|leaked|accessed)\b` +
		// « … customer data », « … accounts exposed »
		`|\s*(?:customers?|users?|clients?|accounts?|employees?|members?)\b[^,:]{0,40}(?:data|info\w*|details|records|exposed|leaked|stolen|donnees)` +
		// « … : 3 millions de comptes »
		`|\s*:\s*(?:une? |des |les |la |le |nouvelle |vos |\d[\d ,.]* )*(?:\w+ ){0,3}(?:fuites?|donnees|piratage|cyber.?attaque|vol|clients?|comptes?|millions?)\b)`)

	// nounVictim couvre « Target data breach », sauf pour les noms qui sont
	// aussi des adjectifs (« Free data breach checker »).
	nounVictim = regexp.MustCompile(`^(?:'s)?` + qualifier + `\s+(?:data )?(?:breach|hack|leak|cyberattack|theft)\b`)

	// speaker : une entreprise dont le nom est un mot courant parle d'elle-même
	// quand elle s'exprime en tête de titre (« Orange alerte ses clients »). Une
	// entreprise souvent citée parle plutôt des autres.
	speaker = regexp.MustCompile(`^\s*(?:,[^,]{1,60},)?\s*(?:alerte|annonce|previent|informe|notifie|avertit|prend la parole|says?|warns?|notifies|alerts?)\b`)
)

// victim indique si le contexte d'une mention désigne la victime d'une fuite.
func (n name) victim(in model.Incident, m mention) bool {
	title := in.Title
	before, after := text.Fold(title[:m.start]), text.Fold(title[m.end:])
	if n.everyday && continued(in, m) {
		return false
	}
	if afterVictim.MatchString(after) || nounVictim.MatchString(after) && !adjectives[n.compact] {
		return true
	}
	if enumerated(title, m) {
		return true
	}
	if n.everyday && !n.cited && strings.TrimSpace(before) == "" && speaker.MatchString(after) {
		return true
	}
	if !beforeVictim.MatchString(before) {
		return false
	}
	// « de », « du », « from » sont trop fréquents pour une marque souvent citée :
	// on demande alors que la fuite soit nommée juste avant.
	if n.cited {
		return citedBefore.MatchString(before)
	}
	return true
}

var (
	listAfter  = regexp.MustCompile(`^(?:\s*(?:,|\bet\b|\band\b|&)\s*[^,:]{2,30}?)*\s*:(.*)$`)
	listBefore = regexp.MustCompile(`^(?:[^,:]{2,30}(?:,|\s+et|\s+and|\s+&)\s+)*$`)
	// Appliqué au titre d'origine : seuls des noms propres forment une liste.
	listInText = regexp.MustCompile(`(?i:\b(?:chez|contre|touche|touchent|frappe|vise|at|hits?|against))\s+(?:(?:[Ll][’']|[Ll]a |[Ll]es? |[Tt]he )?\p{Lu}[^,:;.]{1,30}(?:,|\s+et|\s+and|\s+&)\s+(?:[Ll][’']|[Ll]a |[Ll]es? |[Tt]he )?){1,8}$`)
	massLeak   = regexp.MustCompile(`\bfuites?\b|dans la nature|donnees (?:[\w'-]+ ){0,4}(?:volees|derobees)|\bdata (?:breach|leak|theft)`)
)

// enumerated reconnaît un nom cité dans une liste de victimes, en tête de titre
// (« Cultura, Boulanger, Truffaut : fuite de données ») ou après « chez »,
// « touche », etc.
func enumerated(title string, m mention) bool {
	if listInText.MatchString(title[:m.start]) {
		return true
	}
	before, after := text.Fold(title[:m.start]), text.Fold(title[m.end:])
	list := listAfter.FindStringSubmatch(after)
	isList := strings.TrimSpace(before) != "" || !strings.HasPrefix(strings.TrimSpace(after), ":")
	return list != nil && isList && listBefore.MatchString(before) && massLeak.MatchString(list[1])
}

var citedBefore = regexp.MustCompile(`(?:(?:fuite|vol|piratage|cyberattaque|intrusion|donnees|clients?|comptes?|utilisateurs?)(?: de donnees)? (?:chez|de|du|contre|d.)|\b(?:breach|hack|attack|leak|theft|cyberattack) (?:at|of|on|hits?|against|from)|\b(?:stolen|leaked) from)\s*$`)

func isUpper(s string) bool {
	return strings.ToUpper(s) == s
}

// isCapitalized vérifie que chaque mot important commence par une majuscule.
func isCapitalized(s string) bool {
	for _, w := range split(s) {
		for _, r := range w.raw {
			if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
				return false
			}
			break
		}
	}
	return true
}

// AboutLeak indique si un article de presse annonce une fuite, et non ses suites
// judiciaires ou un autre sujet.
func AboutLeak(in model.Incident) bool {
	title := text.Fold(in.Title)
	return !aftermath.MatchString(title) && (leak.MatchString(title) || strongLeak.MatchString(text.Fold(in.Summary)))
}
