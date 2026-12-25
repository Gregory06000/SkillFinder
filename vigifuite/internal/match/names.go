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

// words construit un ensemble de noms compactés.
func words(list string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(list) {
		m[w] = true
	}
	return m
}

var (
	// everyday contient les noms de services qui sont aussi des mots courants,
	// en français ou en anglais. Dans un titre, ils ne comptent que s'ils sont
	// clairement présentés comme la victime.
	everyday = words(`
		action adopt adopte alinea alliance ally bird bolt boulanger box buffer but capital carrefour
		casino challenges champion chase closer converse delta elle epic express fortune free gala gap
		gemini geo guardian hinge indeed ing jules kraken lacroix ladepeche laprovence leclerc ledger
		lemonde lepoint lequipe lexpress liberation lime line lopinion mango marianne match medium mint
		mirror mma monday nature nest next notion once orange origin oui paul people picard pocket
		public puma quick red ring shadow shell signal slack square steam stripe subway sudouest sun
		target time total trust united unity vice visa voici wave wired wish zoom
	`)

	// cited contient les services souvent cités dans l'actualité sans être
	// victimes : auteurs d'une alerte, produits concernés par une faille, canaux
	// où les pirates publient, marques imitées par des escrocs.
	cited = words(`
		google microsoft apple amazon facebook meta instagram whatsapp telegram signal messenger
		discord github gitlab cloudflare linkedin twitter x youtube tiktok snapchat reddit pinterest
		android windows chrome firefox safari outlook gmail hotmail office365 microsoft365 icloud
		paypal netflix spotify steam roblox zoom slack teams dropbox adobe cisco oracle salesforce
		fortinet sap vmware ibm samsung sony openai chatgpt claude anthropic gemini copilot
		aws azure wordpress shopify okta mozilla visa mastercard booking bookingcom airbnb
		laposte chronopost dhl ups fedex ameli impots
	`)

	// generic contient les libellés trop vagues pour servir de nom : une saisie
	// comme « Ma banque » ne doit pas correspondre à tous les articles bancaires.
	generic = words(`
		banque mabanque bank mybank mutuelle assurance impot mail mails email emails messagerie webmail
		travail boulot ecole lycee college fac universite hopital mairie ville site siteweb forum blog
		compte moncompte account espaceclient client clients login secure boutique shop store web app
		portail portal telephone mobile internet box operateur jeux jeu games game musique music
		video videos photo photos cloud news info infos voyage voyages train avion hotel sport
		sante docteur medecin pharmacie courses drive livraison colis emploi rencontre divers autre
		test perso pro famille papa maman data online service services support securite security
		community forums www home accueil connexion
	`)

	// adjectives : placés devant « data breach », ces noms gardent leur sens
	// ordinaire (« Free data breach checker », « Next data breach »).
	adjectives = words(`free next express action total public super open`)

	// hosts : un site hébergé chez ces fournisseurs n'a rien à voir avec eux.
	hosts = words(`
		free.fr orange.fr wanadoo.fr sfr.fr club-internet.fr blogspot.com wordpress.com over-blog.com
		canalblog.com forumactif.com forumactif.org github.io gitlab.io netlify.app vercel.app herokuapp.com
		tumblr.com wixsite.com weebly.com myshopify.com webador.fr e-monsite.com jimdo.com jimdofree.com
	`)

	// secondLevel : suffixes en deux parties, après lesquels se trouve le nom.
	secondLevel = words(`
		co.uk org.uk ac.uk gov.uk com.br com.au com.mx com.tr com.ar com.cn co.jp co.kr co.in co.nz co.za
		gouv.fr asso.fr com.fr nom.fr tm.fr
	`)
)

// name est une appellation d'un service, prête à être comparée.
type name struct {
	compact  string // minuscules, sans accents, espaces ni ponctuation
	everyday bool   // aussi un mot courant
	cited    bool   // souvent cité sans être victime
	acronym  bool   // trois lettres ou moins : majuscules exigées
}

// Target est un service prêt à être comparé aux fuites.
type Target struct {
	domains []string
	names   []name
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
	addName := func(raw string) {
		c := compact(raw)
		if len(c) < 2 || generic[c] || seen[c] {
			return
		}
		seen[c] = true
		t.names = append(t.names, name{c, everyday[c], cited[c], len(c) <= 3})
	}

	addDomain(s.Domain)
	for _, d := range p.Domains {
		addDomain(d)
	}
	// Un service connu garde ses noms officiels : l'utilisateur a pu l'appeler
	// « Ma banque » ou « Compte de Paul ».
	if p.Name == "" {
		addName(s.Name)
	}
	for _, n := range p.Names {
		addName(n)
	}
	if l := mainLabel(s.Domain); len(l) >= 4 {
		addName(l)
	}
	return t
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
// devient « plus » pour rapprocher « Canal+ » de canalplus.com.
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
		default:
			flush(i)
		}
	}
	flush(len(s))
	return out
}

// compact réduit un nom à ses lettres et chiffres : « La Redoute » et
// « laredoute » deviennent identiques.
func compact(s string) string {
	var b strings.Builder
	for _, w := range split(s) {
		b.WriteString(w.norm)
	}
	return b.String()
}
