package risk

import (
	"regexp"
	"strings"

	"vigifuite/internal/text"
)

// pattern associe une expression, en français ou en anglais, à un type de
// données. Les expressions s'appliquent à un texte sans accents, en minuscules.
type pattern struct {
	re    *regexp.Regexp
	class string // vide : l'expression est reconnue puis écartée
}

// L'ordre compte : chaque expression reconnue est retirée du texte avant de
// chercher la suivante. « adresse e-mail » n'est donc pas comptée comme une
// adresse postale, ni « nom d'utilisateur » comme un nom.
var patterns = compile([][2]string{
	// Conseils et tournures qui citent une donnée sans dire qu'elle a fuité.
	{`gestionnaires? (?:de|des) mots? de passe|mots? de passe (?:robustes?|uniques?|forts?|solides?|differents?)|password (?:managers?|spray\w*|resets?|polic\w+)|credential stuffing`, ""},
	{`\b(?:chang|modifi|renouvel|reinitialis|choisi|utilis|mett|reset|updat|rotat|creat|using|use|strong|unique)\w* (?:[\w']+ ){0,4}(?:mots? de passe|passwords?|credentials?)`, ""},
	{`(?:usurpations?|vols?|verifications?|controles?|fraudes?) (?:d.|a l.)identites?|identity (?:theft|fraud|verification)`, ""},
	{`\b(?:par|via|by|via|un|cet|an|le|the|phishing|faux|fake) (?:un |an )?(?:e-?mails?|courriels?|mails?|telephones?|phone)\b(?: address)?`, ""},
	{`\b(?:s.|a |ont |ete |est |sont |etre |avoir )adresse(?:e|s|es)?\b|\badresse(?:e|es|s)? (?:un|une|aux|a|au|ce|son|ses)\b`, ""},
	{`(?:sous|au|a son|en son) (?:le |ce )?nom(?: de| du| d.)?|\bnom d(?:u|e la|es) (?:groupe|site|logiciel|pirate|hacker|societe|marque)|(?:under|in) the name|\bbrand names?`, ""},
	{`\bphotos? (?:by|d.illustration|credit|via)|credits? photos?|photo ?:`, ""},

	{`mots? de passe|\bmdp\b|\bpasswords?\b|\bpasscodes?\b|identifiants? de connexion|donnees de connexion|\bcredentials?\b|\blogin details\b`, "Passwords"},
	{`questions? (?:et reponses? )?(?:de securite|secretes?)|security questions?`, "Security questions and answers"},
	{`\bcodes? pin\b|\bpins?\b`, "PINs"},
	{`jetons? (?:de connexion|d.acces|d.authentification|de session)|\b(?:access|auth|session|authentication) tokens?\b`, "Auth tokens"},

	{`(?:quatre|4) derniers chiffres[^,.;]*|numeros? partiels? de carte[^,.;]*|(?:last (?:four|4) digits|partial (?:credit |payment )?card)[^,.;]*`, "Partial credit card data"},
	{`cartes? (?:bancaires?|de credit|de paiement|bleues?|de debit)|\bcb\b|numeros? de cartes?\b|(?:credit|debit|payment|bank) cards?(?: (?:numbers?|data|details|information))?|\bcard numbers?\b|\bcvv2?\b|cryptogrammes?`, "Credit cards"},
	{`\biban\b|\bibans\b|\bribs?\b|(?:coordonnees|donnees|informations|references|details) bancaires?|comptes? bancaires?|releves? d.identite bancaire|bank(?:ing)? (?:account|details?|information|data)(?: numbers?)?|\baccount numbers?\b`, "Bank account numbers"},

	{`(?:numeros? de )?securite sociale|\bnir\b|\bnumeros? de secu\b|social security(?: numbers?)?|\bssns?\b`, "Social security numbers"},
	{`(?:numeros? de )?passeports?|\bpassports?(?: (?:numbers?|details|information))?`, "Passport numbers"},
	{`permis de conduire|driver.?s.? licen[sc]es?(?: numbers?)?|driving licen[sc]es?`, "Driver's licenses"},
	{`(?:cartes?|pieces?|documents?|titres?|papiers?|justificatifs?)(?: nationales?| officiels?)? d.identite|\bcni\b|titres? de sejour|(?:government.issued|national|identity|identification) (?:ids?|cards?|documents?|numbers?)`, "Government issued IDs"},
	{`(?:donnees|empreintes?|informations) (?:biometriques?|digitales?)|\bbiometric(?: data)?\b|\bfingerprints?\b`, "Biometric data"},
	{`(?:donnees|informations|numeros?|avis|references?|dossiers?) (?:fiscales?|fiscaux|fiscal|d.imposition)|\btax (?:records?|information|returns?|ids?|identification numbers?)\b`, "Taxation records"},

	{`(?:donnees|informations|dossiers?|renseignements|documents|comptes?.rendus?|resultats) (?:medicales?|medicaux|de sante|d.examens?)|\bordonnances? (?:medicales?)?\b|\bdiagnosti\w+|(?:medical|health|patient)(?: (?:records?|data|information|histor(?:y|ies)))`, "Personal health data"},
	{`(?:numeros?|contrats?|regimes?|informations?|donnees|noms?|adhesions?|cartes?) (?:d.adherents? )?(?:de |a |d.|sur )?(?:la |l.|votre )?(?:mutuelles?|assurances? (?:maladie|sante)|complementaires? sante)|mutuelle sante|health insurance(?: information| numbers?| details)?`, "Health insurance information"},
	{`messages? prives?|messagerie privee|conversations?|private messages?|direct messages?|\bchat logs?\b`, "Private messages"},
	{`contenus? (?:des?|d.) ?(?:e-?mails?|courriels?|mails?)|\bemail (?:contents?|messages)\b`, "Email messages"},

	{`adresses? (?:e-?mails?|mails?|electroniques?|courriels?|de messagerie|de courriel|de courrier electronique)|\be-?mails?(?: address(?:es)?)?\b|\bcourriels?\b|\bmails?\b`, "Email addresses"},
	{`adresses? ip\b|\bips?\b(?: address(?:es)?)?`, "IP addresses"},
	{`numeros? (?:de )?(?:telephones?|mobiles?|portables?|tel)\b|\btelephones?\b|\b(?:tele)?phone numbers?\b|\b(?:cell|mobile) numbers?\b|coordonnees telephoniques?`, "Phone numbers"},
	{`dates?(?: et lieux?)? de naissance|\bdate of birth\b|\bdates of birth\b|\bbirth ?dates?\b|\bbirthdays?\b|\bdobs?\b|jours? de naissance`, "Dates of birth"},
	{`lieux? de naissance|villes? de naissance|places? of birth`, "Places of birth"},
	{`adresses? (?:web|url|du site|internet|mac)\b|adresses? de sites?`, ""},
	{`adresses? (?:postales?|physiques?|completes?|personnelles?|de livraison|de facturation|du? domicile|des? domiciles?)|coordonnees postales?|\badresses?\b|(?:physical|home|postal|mailing|street|shipping|billing|residential) address(?:es)?|\baddress(?:es)?\b|codes? posta(?:l|ux)`, "Physical addresses"},

	{`noms? d.utilisateurs?|\bidentifiants?\b|\bpseudos?\b|\bpseudonymes?\b|\bpseudonymes\b|\blogins?\b|\bnicknames?\b|\buser ?names?\b|\buser ids?\b`, "Usernames"},
	{`numeros? (?:de |d.)?(?:clients?|abonnes?|adherents?|contrats?|allocataires?|dossiers?|membres?|licences?|comptes? clients?)|references? clients?|(?:customer|account|membership|member) (?:ids?|numbers?)`, "Customer numbers"},
	{`\bfactures?\b|\bcontrats?\b|\binvoices?\b|\bcontracts?\b|donnees contractuelles`, "Contracts"},
	{`noms? de domaines?|domain names?|noms? de code|noms? de l.entreprise|company names?`, ""},
	{`noms? de jeune fille|maiden names?`, "Mothers maiden names"},
	{`\bprenoms?\b|\bnoms?\b|\bidentites?\b|\b(?:full |first |last )?names?\b|\betat civil\b`, "Names"},

	{`\bcivilites?\b|\bsexe\b|\bgenders?\b`, "Genders"},
	{`\bnationalites?\b|\bnationalit(?:y|ies)\b`, "Nationalities"},
	{`(?:historiques?|details?|contenus?|informations?|donnees|numeros?) (?:des?|d.|de |sur les |relatives aux ) ?(?:commandes?|achats?)|\bcommandes passees\b|\bpurchase (?:histor(?:y|ies)|data)\b|\border (?:histor(?:y|ies)|details|information)\b|\bpurchases\b`, "Purchases"},
	{`\bsalaires?\b|\bremunerations?\b|\bbulletins? de (?:paie|salaire)|fiches? de paie|\bsalar(?:y|ies)\b|revenus? (?:fiscaux|annuels|mensuels)|niveaux? de revenus?|\bpayroll\b`, "Income levels"},
	{`\bcurriculum|\bcvs?\b|\bcandidatures?\b|lettres? de motivation|\bresumes\b|job applications?`, "Job applications"},
	{`\bemployeurs?\b|\bemployers?\b`, "Employers"},
	{`(?:intitules?|titres?) de postes?|\bfonctions? (?:professionnelles?|occupees?)|\bjob titles?\b`, "Job titles"},
	{`plaques? d.immatriculation|\bimmatriculations?\b|license plates?|registration plates?`, "Vehicle registration plates"},
	{`(?:donnees|coordonnees) (?:gps|de geolocalisation)|\bgeolocalisation\b|\bgps\b|location data`, "Latitude and longitude pairs"},
	{`situations? (?:familiales?|matrimoniales?|maritales?)|marital status(?:es)?`, "Marital statuses"},
	{`\bphotos?\b|\bphotographies?\b|\bphotographs?\b`, "Photos"},
	{`programmes? de fidelite|cartes? de fidelite|points? de fidelite|numeros? de fidelite|loyalty (?:cards?|program(?:me)?|points|numbers?)`, "Loyalty program details"},
})

func compile(defs [][2]string) []pattern {
	out := make([]pattern, len(defs))
	for i, d := range defs {
		out[i] = pattern{regexp.MustCompile(d[0]), d[1]}
	}
	return out
}

var (
	// Limites de phrases et de propositions : la négation ne vaut que dans la
	// proposition où elle se trouve.
	clauses = regexp.MustCompile(`[.;!?\n•]+(?:\s|$)|\n|\s(?:mais|cependant|toutefois|en revanche|par contre|but|however|although|whereas)\s|(?:^|\s)-\s`)

	negation = regexp.MustCompile(`\b(?:aucun|aucune|aucunes|ni|sans|hors|hormis|excepte|exceptes|sauf|a l.exception|a l.exclusion|(?:ne|n.) ?(?:sont|est|serai(?:en)?t|seront|sera|ont|a|aurai(?:en)?t|figurent?|contien(?:t|nent)|compren(?:d|nent)|comportent?|concernent?|semblent?|font|fait|etai(?:en)?t|avai(?:en)?t) (?:\w+ )?(?:pas|jamais|plus|nullement)|no|not|never|without|except|excluding|neither|nor|wasn.t|weren.t|isn.t|aren.t|didn.t)\b`)

	// « Les mots de passe n'étaient pas chiffrés » ne veut pas dire qu'ils ont
	// été épargnés.
	unprotected = regexp.MustCompile(`(?:pas|not|non|jamais|never|sans|no|aucun|n.t)\s+(?:\w+\s+){0,2}(?:chiffre|hache|protege|sale|securise|encrypt|hash|salt|protect|secure|chiffrement|hachage|encryption)\w*`)
)

// Detect repère les types de données cités dans un texte libre, par exemple la
// description d'un article. Les données mentionnées par une négation (« aucun
// mot de passe n'a fuité ») sont écartées.
func Detect(s string) []string {
	folded := strings.NewReplacer("’", "'", "‑", "-", "‐", "-").Replace(text.Fold(s))
	var out []string
	seen := map[string]bool{}
	for _, clause := range clauses.Split(folded, -1) {
		clause = unprotected.ReplaceAllString(clause, " ")
		if at := negation.FindStringIndex(clause); at != nil {
			clause = beforeNegation(clause, at[0])
		}
		for _, p := range patterns {
			if !p.re.MatchString(clause) {
				continue
			}
			clause = p.re.ReplaceAllString(clause, " | ")
			if p.class != "" && !seen[p.class] {
				seen[p.class] = true
				out = append(out, p.class)
			}
		}
	}
	return Normalize(out)
}

// beforeNegation garde le début d'une proposition quand la négation n'arrive
// qu'après une énumération : « noms, adresses, hors mots de passe » conserve les
// noms et les adresses. « Les mots de passe ne sont pas concernés » nie au
// contraire ce qui précède.
func beforeNegation(clause string, at int) string {
	rest := clause[at:]
	for _, w := range []string{"ne ", "n'", "not", "wasn", "weren", "isn", "aren", "didn"} {
		if strings.HasPrefix(rest, w) {
			// Le sujet de la négation est le dernier élément cité.
			if i := strings.LastIndex(clause[:at], ","); i >= 0 {
				return clause[:i]
			}
			return ""
		}
	}
	return clause[:at]
}
