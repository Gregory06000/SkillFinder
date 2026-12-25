package risk

import (
	"regexp"
	"slices"
	"strings"

	"vigifuite/internal/text"
)

// pattern associe une expression, en français ou en anglais, à un type de
// données. Les expressions s'appliquent à un texte sans accents, en minuscules.
type pattern struct {
	re    *regexp.Regexp
	class string // vide : l'expression est reconnue puis écartée
}

// bankCard désigne une carte de paiement. « Numéro de carte » seul est ambigu :
// il existe aussi des cartes SIM, de membre ou de transport.
const bankCard = `cartes?(?: bancaires?| bleue?s?| de credit| de paiement| de debit)`

// L'ordre compte : chaque expression reconnue est retirée du texte avant de
// chercher la suivante. « adresse e-mail » n'est donc pas comptée comme une
// adresse postale, ni « numéro de carte de fidélité » comme une carte bancaire.
var patterns = compile([][2]string{
	// Conseils et tournures qui citent une donnée sans dire qu'elle a fuité.
	{`gestionnaires? (?:de|des) mots? de passe|mots? de passe (?:robustes?|uniques?|forts?|solides?|differents?)|password (?:managers?|spray\w*|resets?|polic\w+)|credential (?:stuffing|refresh|rotation)|(?:credit|debit|payment|bank) card (?:fraud|theft|skimm\w+|industry|payments?)|\bpress cards?(?: numbers?)?`, ""},
	{`\b(?:chang(?:er|ez|e|es|ed|ing)|modifi(?:er|ez)|renouvel(?:er|ez)|reinitialis(?:er|ez|e|es|ation)|choisi(?:r|ssez)|utilis(?:er|ez|ant)|mett(?:re|ez) a jour|reset(?:s|ting)?|updat(?:e|ed|ing)|rotat(?:e|ed|ing)|creat(?:e|ing)|us(?:e|ing)) (?:[\w']+ ){0,4}(?:mots? de passe|passwords?|credentials?)|(?:strong|unique|new) passwords?`, ""},
	{`(?:images?|photos?|documents?|pieces?) de verifications? d.identite|preuves? de majorite`, "Government issued IDs"},
	{`(?:usurpations?|vols?|verifications?|controles?|fraudes?) (?:d.|a l.)identites?|identity (?:theft|fraud|verification)`, ""},
	{`\be-?mail addresses\b`, "Email addresses"}, // avant « the email », écarté plus bas
	{`\bphones? numbers?\b`, "Phone numbers"},
	{`\b(?:par|via|by|un|cet|an|le|the|phishing|faux|fake) (?:un |an )?(?:e-?mails?|courriels?|mails?|sms|telephones?|phone)\b(?: address)?`, ""},
	{`\b(?:s.|a |ont |ete |est |sont |etre |avoir )adresse(?:e|s|es)?\b|\badresse(?:e|es|s)? (?:un|une|aux|a|au|ce|son|ses)\b`, ""},
	{`\b(?:to|that|which|will|must|should|can|patch(?:es)?|fix(?:es)?|updates?) address(?:es)?\b|\baddress(?:es|ed|ing)? (?:the|this|these|that|those|an?|multiple|several|critical|security|vulnerabilit\w+|flaws?|issues?|bugs?|concerns?)\b`, ""},
	{`(?:sous|au|a son|en son) (?:le |ce )?nom(?: de| du| d.)?|\bnom d(?:u|e la|es) (?:groupe|site|logiciel|pirate|hacker|marque)|(?:under|in|by) the name|\b(?:brand|file|product|project|publication) names?`, ""},
	{`(?:of the|those|these|other|non-user) addresses`, ""},
	{`\bphotos? (?:by|d.illustration|credit|via|sites?|websites?|shar\w+|print\w*|services?|platforms?|apps?|edit\w+|storage)|(?:credits?|stock) photos?|photo ?:`, ""},
	{`(?:attaques?|offensives?|operations?|actions?|campagnes?|reponses?|manieres?|facons?) coordonnees?|handicap international`, ""},

	{`mots? de passe|\bmdp\b|\bpasswords?\b|\bpasscodes?\b|identifiants (?:de connexion|d.acces)|(?:donnees|informations?|parametres) (?:de connexion|d.authentification|d.acces)|codes? d.acces|\bcredentials?\b|\blogin (?:details|information|data)\b`, "Passwords"},
	{`questions? (?:et reponses? )?(?:de securite|secretes?)|security questions?`, "Security questions and answers"},
	{`\bseed(?: phrases?)?\b|\bmnemoni\w+(?: phrases?)?|phrases? (?:de recuperation|secretes?)|recovery phrases?`, "Mnemonic phrases"},
	{`\bcodes? pin\b|\bpins?\b`, "PINs"},
	{`jetons? (?:de connexion|de renouvellement|d.acces|d.authentification|de session|d.api)|\btokens? (?:d.)?(?:api|acces|integration)\b|\b(?:access|auth|session|authentication) (?:tokens?|cookies?)\b|cookies? de session|\bcle(?:s|fs?)? (?:d.)?(?:api|secretes?|privees?|authentification|acces)\b|\b(?:api|secret|private) keys?\b|codes? de (?:recuperation|secours)|(?:recovery|backup) codes?`, "Auth tokens"},

	{`(?:numeros? (?:de )?(?:la |votre )?)?(?:cartes?|comptes?|programmes?|points?|numeros?|avantages?) (?:de |du programme (?:de )?)?fidelites?|soldes? de points|\bcagnottes?\b|loyalty (?:cards?|accounts?|program(?:me)?s?|points|numbers?)`, "Loyalty program details"},
	{`(?:identifiants?|numeros?|codes?) (?:de |des |d.)?(?:la |votre )?(?:cartes? )?(?:sim|esim|puk)\b|\b(?:imsi|iccid)\b|\bsim cards?(?: numbers?)?`, "IMSI numbers"},
	{`\bimei\b`, "IMEI numbers"},
	{`cartes? cadeaux?|cartes? de (?:membre|visite|presse|transport)|\b(?:gift|membership|library|student|business|id) cards?(?: numbers?)?`, ""},

	{`(?:quatre|4) derniers chiffres (?:de |du |des )(?:leurs? |votre )?numeros? de securite sociale|last (?:four|4) digits of (?:the |their |your )?(?:social security numbers?|ssns?)`, "Partial government issued IDs"},
	{`(?:numeros? de )?securite sociale?\b|\bnir\b|\bnumeros? de secu\b|cartes? vitales?|social security(?: numbers?)?|\bssns?\b`, "Social security numbers"},
	{`(?:numeros? de )?pass(?:e?)ports?\b(?: (?:numbers?|details|information))?`, "Passport numbers"},
	{`numeros? de permis de chass\w+`, ""},
	{`permis de conduire|numeros? de permis\b|driver.?s.? licen[sc]es?(?: numbers?)?|driving licen[sc]es?`, "Driver's licenses"},
	{`(?:cartes?|pieces?|documents?|titres?|papiers?|justificatifs?)(?: nationales?| officiels?)? d.identite|\bcni\b|titres? de sejour|(?:actes?|certificats?|extraits?) de naissance|livrets? de famille|(?:government.issued|national|identity|identification) (?:ids?|cards?|documents?|numbers?)|\baadhaar(?: numbers?)?`, "Government issued IDs"},
	{`(?:donnees|empreintes?|informations) (?:biometriques?|digitales?)|\bbiometric(?: data)?\b|\bfingerprints?\b`, "Biometric data"},
	{`(?:donnees|informations|numeros?|identifiants?|avis|references?|dossiers?) (?:fiscales?|fiscaux|fiscal|d.imposition|spi\b)|revenus? fisca(?:l|ux)(?: de reference)?|parts? fiscales?|prelevements? a la source|\btax (?:records?|information|returns?|ids?|identification numbers?)\b`, "Taxation records"},

	{`(?:quatre|4|six|6) (?:derniers|premiers) (?:chiffres|numeros)(?: (?:de|du|des|la|le|les|leurs?|votre|vos|numeros?))* cartes?(?: bancaires?| bleue?s?| de credit| de paiement)?`, "Partial credit card data"},
	{`numeros? partiels? (?:de |des )(?:la |votre |vos |leurs? )?` + bankCard + `|(?:debut|fin)(?: et (?:la )?fin)? (?:du |des )numeros? de cartes?(?: bancaires?)?|numeros? de ` + bankCard + ` ?\(?(?:partiel|partiellement|tronque|masque)\w*`, "Partial credit card data"},
	{`dates? d.expiration (?:de |des )(?:la |votre |vos |leurs? )?cartes?(?: bancaires?| bleue?s?| de credit| de paiement)?|types? de ` + bankCard, "Partial credit card data"},
	{`(?:first|last) (?:six|6|four|4)(?: and (?:the )?last (?:four|4))? digits(?:(?: and| plus)? (?:the )?expir\w+(?: dates?)?)?(?: (?:of|the|their|your|payment|credit|debit|bank))* cards?(?: numbers?)?`, "Partial credit card data"},
	{`(?:partial|partially \w+|masked|truncated|redacted) (?:credit |debit |payment |bank )?cards?(?: numbers?| data| details)?|(?:credit |debit |payment |bank )?card (?:expir\w+(?: dates?)?|types?)`, "Partial credit card data"},
	{bankCard + `|\bcb\b|numeros? de cartes?(?:$| ?[,;:)|]| (?:et|ou)\b)|(?:credit|debit|payment|bank) cards?(?: (?:numbers?|data|details|information))?|\bcard numbers?\b|\bcvv2?\b|cryptogrammes?`, "Credit cards"},

	{`releves? (?:bancaires?|de comptes?)|(?:historiques?|details?|references?|montants?|donnees relatives) (?:de |des |d.|de la |aux )?(?:transactions?|operations? bancaires?|virements?|paiements?)|transactions? (?:bancaires?|financieres?)|bank statements?|(?:transaction|payment) histor(?:y|ies)`, "Financial transactions"},
	{`soldes? (?:de |du |des |d.)(?:votre |vos |leurs? )?comptes?(?: bancaires?)?|soldes? bancaires?|account balances?`, "Account balances"},
	{`patrimoines? (?:financier|immobilier|declare)`, "Net worths"},
	{`\biban\b|\bibans\b|\bribs?\b|(?:coordonnees|donnees|informations|references|details) bancaires?|comptes? bancaires?|releves? d.identite bancaire|mandats? (?:de prelevement|sepa)|(?:numeros?|n°) de comptes?(?:$| ?[,;:)|]| (?:et|ou|du|de la)\b)|bank(?:ing)? (?:account|details?|information|data)(?: numbers?)?|\baccount numbers?\b`, "Bank account numbers"},
	{`(?:moyens?|modes?|types?) de (?:pai?e?ments?|reglements?)|(?:informations?|donnees) de paiement|payment (?:information|data|details|methods?)`, "Payment methods"},

	{`(?:donnees|informations|dossiers?|renseignements|documents|comptes?.rendus?|resultats|certificats?|antecedents) (?:medicales?|medica(?:l|ux)|de sante|d.examens?|d.analyses?)|dossiers? (?:de |des |du )?patients?|\bordonnances?(?: medicales?)?\b|\bdiagnosti\w+|correction visuelle|arrets? (?:de travail|maladie)|(?:dates?|motifs?|lieux?) (?:et \w+ )?(?:d.|des |de l.)hospitalisations?|donnees vaccin\w+|prescriptions? medicales?|(?:parcours|historiques?) (?:de |des )soins?|resultats? (?:d.examens?|d.analyses?|de consultations?)|medecins? traitants?|teleconsultations?|\bgrossesses?\b|amenorrhee|(?:medical|health(?:.related)?|patient) (?:records?|data|information|histor(?:y|ies))`, "Personal health data"},
	{`(?:numeros?|contrats?|regimes?|informations?|donnees|noms?|adhesions?|cartes?) (?:d.adherents? )?(?:de |a |d.|sur )?(?:la |l.|votre )?(?:mutuelles?|assureurs?(?: de sante)?|assurances? (?:maladie|sante)|complementaires? sante)|mutuelle sante|health insurance(?: information| numbers?| details)?`, "Health insurance information"},
	{`\bhandicaps?\b|\bdisabilit(?:y|ies)\b`, "Disabilities"},
	{`(?:convictions?|opinions?|croyances?|appartenances?) religieuses?|\breligions?\b|religious (?:beliefs?|affiliations?)`, "Religions"},
	{`(?:opinions?|convictions?|appartenances?|affiliations?) (?:politiques?|syndicales?)|political (?:views?|opinions?|affiliations?)`, "Political views"},
	{`origines? (?:ethniques?|raciales?)|\bethnicit(?:y|ies)\b`, "Ethnicities"},
	{`orientations? sexuelles?|sexual orientations?`, "Sexual orientations"},
	{`casiers? judiciaires?|antecedents judiciaires|criminal (?:records?|histor(?:y|ies))`, "Criminal records"},

	{`tickets? (?:de |d.)?(?:support|assistance)|demandes? (?:d.assistance|de support)|echange(?:s|es|e|ees)? avec le (?:support|service client\w*)|support tickets?`, "Support tickets"},
	{`(?:contenus?|textes?) (?:des? )?sms|\bsms messages?\b|\btext messages?\b`, "SMS messages"},
	{`contenus? (?:des?|d.) ?(?:e-?mails?|courriels?|mails?)|(?:e-?mails?|courriels?|mails?) echanges|echanges (?:d.|de |par )(?:e-?mails?|courriels?|mails?)|\bemail (?:contents?|messages)\b`, "Email messages"},
	{`messages? (?:prives?|echange(?:s|es|ees)|envoyes?|recus?)|messagerie privee|conversations?|transcriptions?(?: (?:de|des) discussions?)?|(?:private|personal|direct|forum) (?:forum )?(?:messages?|chats?)|\bchat logs?\b`, "Private messages"},
	{`(?:historiques?|donnees) de navigation|browsing histor(?:y|ies)`, "Browsing histories"},

	{`adresses? (?:e-?mails?|mails?|electroniques?|courriels?|de messagerie|de courriel|de courrier electronique)|coordonnees e-?mails?|\be-?mails?(?: address(?:es)?)?\b|\bcourriels?\b|\bmails?\b`, "Email addresses"},
	{`adresses? ip\b|\bips?\b(?: address(?:es)?)?`, "IP addresses"},
	{`(?:numer[oe]s?|n°|coordonnees) (?:de )?(?:telephones?|mobiles?|portables?|tel|telephoniques?|fax)\b|\btelephones?\b|\btels?\b|\b(?:tele)?phone numbers?\b|\b(?:cell|mobile) numbers?\b`, "Phone numbers"},
	{`dates?(?: et (?:lieux?|villes?))? de naissance|\bdates?(?: and places?)? of births?\b|\bbirth ?dates?\b|\bbirthdays?\b|\bdobs?\b|jours? de naissance`, "Dates of birth"},
	{`annees? de naissance|years? of birth|birth years?`, "Years of birth"},
	{`(?:lieux?|villes?|pays|communes?|departements?) de naissance|places? of birth`, "Places of birth"},
	{`adresses? (?:web|url|du site|internet|mac)\b|adresses? de sites?`, ""},
	{`carnets? d.adresses?|address books?(?: contacts?)?`, "Address book contacts"},
	{`adresses? (?:de |des )?(?:portefeuilles?|wallets?)(?: \w+)?|(?:crypto\w* |bitcoin |ethereum )?wallet address(?:es)?`, "Cryptocurrency wallet addresses"},
	{`justificatifs? de domicile|proofs? of address|adresses? (?:postales?|physiques?|completes?|personnelles?|de livraison|de facturation|du? domicile|des? domiciles?)|coordonnees postales?|(?:physical|home|postal|mailing|street|shipping|billing|residential) address(?:es)?|\badd?ress?(?:es?)?\b|codes? posta(?:l|ux|les?)`, "Physical addresses"},

	{`(?:identifiants?|numeros?|n°) (?:de |d.)?(?:clients?|abonnes?|adherents?|contrats?|allocataires?|dossiers?|membres?|licences?|comptes? clients?)|(?:references?|codes?) (?:clients?|adherents?)|(?:customer|account|membership|member) (?:ids?|numbers?)`, "Customer numbers"},
	{`identifiants? (?:de transactions?|internes?|externes?|(?:de |du |de l.)(?:smartphone|telephone|appareil|terminal|etablissement|projet|produit|document))`, ""},
	{`noms? d.utilisateurs?|\bidentifiants?\b|\bpseudos?\b|\bpseudonymes?\b|\blogins?\b|\b(?:nick|user|screen|player|display|alias|login) ?names?\b|\buser ids?\b`, "Usernames"},
	{`\bfactures?\b|\bcontrats?\b|\bdevis\b|\binvoices?\b|\bcontracts?\b|donnees contractuelles|(?:donnees|donnes|informations?) de facturation|billing (?:information|data|details)`, "Contracts"},
	{`noms? de domaines?|domain names?|noms? de code|noms? (?:du |de l.|des |de la )(?:conseillers?|opticiens?|medecins?|etablissements?|ecoles?|clubs?|comites?(?: \w+)?|fichiers?|produits?|projets?|magasins?)`, ""},
	{`noms? (?:de la |de votre )?societe|noms? de l.entreprise|raisons? sociales?|(?:company|business) names?`, "Company names"},
	{`noms? de jeune fille|maiden names?`, "Mothers maiden names"},
	{`photos? d.identite|\bselfies?\b`, "Photos"},
	{`\bprenoms?\b|\bnoms?\b|\bidentites?\b|\b(?:full |first |last )?names?\b|\betat civil\b|donnees d.identification`, "Names"},

	{`\bcivilites?\b`, "Salutations"},
	{`\bsexe\b|\bgenders?\b`, "Genders"},
	{`\bnationalites?\b|\bnationalit(?:y|ies)\b`, "Nationalities"},
	{`(?:historiques?|details?|contenus?|informations?|donnees|numeros?|n°|dates?|montants?(?: tota(?:l|ux))?|references?|listes?) (?:et \w+ )?(?:des?|d.|de |de la |sur (?:les |la )|relatives? (?:aux|a la) ) ?(?:dernieres? |derniers? )?(?:commandes?|achats?)\b|(?:produits?|articles?|objets?) (?:commandes|achetes)|\bcommandes passees\b|\bpurchase (?:histor(?:y|ies)|data)\b|\border (?:histor(?:y|ies)|details|information)\b|\bpurchases\b`, "Purchases"},
	{`(?:numeros?|historiques?|details?|dates?|informations?|donnees|montants?) (?:et \w+ )?(?:de |du |des |d.|de la |sur les )(?:reservations?|arrivee|sejours?|voyages?|trajets?|vols)\b|(?:travel|booking|reservation) (?:plans|details|data|information|itinerar(?:y|ies)|histor(?:y|ies))`, "Travel plans"},
	{`(?:dates?|heures?|lieux?|historiques?|details?|informations?) (?:et \w+ )?(?:de |du |des |d.|sur les )rendez.vous`, "Appointments"},
	{`\bsalaires?\b|\bremunerations?\b|\bbulletins? de (?:paie|salaire)|fiches? de paie|\bsalar(?:y|ies)\b|(?:household|estimated|annual) incomes?|incomes? levels?|revenus? (?:annuels?|mensuels?|declares?)|(?:niveaux?|justificatifs?|montants?) (?:de |des )revenus?|quotients? familia(?:l|ux)|\bpayroll\b`, "Income levels"},
	{`\bcurriculum|\bcvs?\b|\bcandidatures?\b|lettres? de motivation|\bresumes\b|job applications?`, "Job applications"},
	{`\bemployeurs?\b|\bemployers?\b`, "Employers"},
	{`(?:intitules?|titres?) (?:courants? )?d[eu] postes?|\bfonctions? (?:professionnelles?|occupees?)|\bjob titles?\b`, "Job titles"},
	{`(?:profils?|comptes?|liens?) (?:de |des |sur les |vers les )?reseaux sociaux|social media (?:profiles?|accounts?|handles?|ids?)`, "Social media profiles"},
	{`numeros? (?:de |d.)(?:suivi|colis|expedition)|tracking numbers?`, "Shipment tracking numbers"},
	{`(?:informations?|donnees|details?|caracteristiques) (?:relatives au |sur le |du )?vehicules?|vehicle (?:details|information|data)`, "Vehicle details"},
	{`\buser.agents?\b`, "Browser user agent details"},
	{`(?:bulletins?|releves?) de notes|bulletins? scolaires?|certificats? de scolarite|dossiers? scolaires?|academic records?`, "Academic records"},
	{`plaques? d.immatriculation|\bimmatriculations?\b|license plates?|registration plates?`, "Vehicle registration plates"},
	{`localisations? approximatives?|(?:approximate|general|geographic|geo)(?:al)? ?locations?(?: data)?`, "Geographic locations"},
	{`(?:donnees|coordonnees) (?:gps|de (?:geo)?localisation)|\bgeolocalisation\b|\bgps\b|location data`, "Latitude and longitude pairs"},
	{`situations? (?:familiales?|matrimoniales?|maritales?)|stat(?:ut|us) (?:marital|matrimonial)|marital status(?:es)?`, "Marital statuses"},
	{`\bphotos?\b|\bphotographies?\b|\bphotographs?\b`, "Photos"},
	{`(?:historiques?|journaux|dates?) (?:[\w']+ ){0,4}connexions?|login histor(?:y|ies)`, "Login histories"},
	{`\bcoo+rdonnees\b|(?:donnees|informations?|fiches?|details?) (?:de |du |des )?contacts?\b|\bcontact (?:details|information|info|data)\b`, "Contact details"},
})

// labels complète les expressions par des mots trop courants pour être cherchés
// dans une phrase : ils ne comptent que s'ils forment à eux seuls un élément
// d'une liste, comme « Pays » ou « Profession ».
var labels = func() map[string]string {
	m := map[string]string{}
	for class, words := range map[string]string{
		"Genders":              "genre, gender",
		"Ages":                 "âge, age",
		"Age groups":           "tranche d'âge, catégorie d'âge",
		"Geographic locations": "pays, ville, commune, région, localisation, pays de résidence, lieu de résidence, country, city",
		"Occupations":          "profession, métier, occupation, information professionnelle, situation pro",
		"Socioeconomic levels": "catégorie socio-professionnelle, catégorie socioprofessionnelle, csp",
		"Job titles":           "fonction, poste, poste occupé",
		"Employment statuses":  "situation professionnelle",
		"Professional skills":  "compétence, expérience professionnelle, parcours professionnel",
		"Education levels":     "diplôme, diplôme obtenu, formation, niveau d'étude, cursus",
		"Company names":        "entreprise, société, organisation, company",
		"Spoken languages":     "langue, langue parlée, langue maîtrisée",
		"Signatures":           "signature",
		"Purchases":            "commande, achat, article acheté, article commandé, produit acheté, produit commandé, ticket de caisse",

		"Financial transactions":       "transaction, virement, prélèvement, paiement",
		"Income levels":                "revenu, ressources",
		"Travel plans":                 "réservation, destination, voyage, séjour, itinéraire",
		"Health insurance information": "mutuelle, assureur, dossier de remboursement",
		"Appointments":                 "rendez-vous",
		"Comments":                     "commentaire",
		"Phone numbers":                "phone",
		"Auth tokens":                  "token",
		"Social media profiles":        "réseaux sociaux",
		"Vehicle details":              "véhicule",
		"Physical attributes":          "poids, taille, couleur des yeux, mensuration",
		"Personal interests":           "centre d'intérêt, loisir, préférence",
		"Avatars":                      "avatar",
		"Family structure":             "composition familiale, composition du foyer, enfant, nombre d'enfants, lien de parenté, proche, nombre de personnes à charge",

		// Suites d'énumérations : « adresse e-mail et postale », « d'identité et de contact ».
		"Physical addresses": "postale",
		"Contact details":    "de contact",
	} {
		for _, w := range strings.Split(words, ",") {
			m[item(text.Fold(w))] = class
		}
	}
	return m
}()

var article = regexp.MustCompile(`^(?:les? |la |l'|leurs? |votre |vos |son |sa |ses |des |du |the |their |your )`)

// item ramène un élément de liste à une forme comparable : sans article, au singulier.
func item(s string) string {
	words := strings.Fields(article.ReplaceAllString(strings.Trim(s, " .-•*\"'"), ""))
	for i, w := range words {
		words[i] = strings.TrimSuffix(w, "s")
	}
	return strings.Join(words, " ")
}

var separators = regexp.MustCompile(`[,;:/|()&+\[\]]|\s(?:et|ou|and|or)\s`)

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

	negation = regexp.MustCompile(`\b(?:aucun|aucune|aucunes|ni|sans|hors|hormis|excepte|exceptes|sauf|a l.exception|a l.exclusion|(?:ne|n.) ?(?:sont|est|serai(?:en)?t|seront|sera|ont|a|aurai(?:en)?t|figurent?|contien(?:t|nent)|compren(?:d|nent)|comportent?|concernent?|semblent?|font|fait|etai(?:en)?t|avai(?:en)?t) (?:\w+ )?(?:pas|jamais|plus|nullement)|pas (?:de|d.|le|la|les|l.|leurs?|vos|votre)|no|not|never|without|except|excluding|neither|nor|wasn.t|weren.t|isn.t|aren.t|didn.t)\b`)

	// harmless regroupe les négations qui n'épargnent aucune donnée : « des mots
	// de passe non chiffrés », « une base accessible sans mot de passe », « pas
	// seulement des adresses ».
	harmless = regexp.MustCompile(`(?:pas|not|non|jamais|never|sans|no|aucun|n.t)\s+(?:\w+\s+){0,2}(?:chiffre|hache|protege|sale|securise|encrypt|hash|salt|protect|secure|chiffrement|hachage|encryption)\w*|` +
		`(?:sans|without|no|aucune?)\s+(?:any |a |the )?(?:mots? de passe requis|(?:mots? de passe|passwords?)(?: (?:protection|requis|required|needed))|authenti\w+|autorisation|authorization|protection|securite|security)|` +
		`(?:accessibles?|exposee?s?|ouverte?s?|consultables?|accessible|exposed|open|left)(?: [\w']+){0,4} (?:sans|without)(?: any| a)? (?:mots? de passe|passwords?)|` +
		`(?:pas|not) (?:seulement|uniquement|only|just)|without \w+ing\b|` +
		`n.a (?:pas|toujours pas) (?:encore )?(?:precise|confirme|repondu|communique|indique|detecte|decouvert|reagi|donne suite|souhaite)|` +
		`(?:not|n.t) (?:yet )?(?:discovered|clear|known|immediately|previously|publicly|to|respond\w*|detected|disclose|disclosed until|aware|confirm\w*|say|reveal|specify|provide)\b|` +
		`(?:pas|not|n.t) (?:\w+ ){0,3}(?:all|every|tous|toutes|chaque)\b`)

	// people : « les clients qui n'ont pas changé… » ne nie pas ce qui précède.
	people = regexp.MustCompile(`(?:\bwho|(?:users|customers|people|members|clients|utilisateurs|personnes|abonnes|membres|ceux)(?: qui| who| that)?)\s*$`)
)

// Detect repère les types de données cités dans un texte libre, par exemple la
// description d'un article. Les données mentionnées par une négation (« aucun
// mot de passe n'a fuité ») sont écartées.
func Detect(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(class string) {
		if class != "" && !seen[class] {
			seen[class] = true
			out = append(out, class)
		}
	}
	for _, clause := range clauses.Split(text.Fold(staff.ReplaceAllString(s, "employé")), -1) {
		clause = affirmed(clause)
		for _, p := range patterns {
			if p.re.MatchString(clause) {
				clause = p.re.ReplaceAllString(clause, " | ")
				add(p.class)
			}
		}
		for _, part := range separators.Split(clause, -1) {
			add(labels[item(part)])
		}
	}
	// « Coordonnées (adresse, téléphone) » : le détail suffit.
	if seen["Email addresses"] || seen["Phone numbers"] || seen["Physical addresses"] {
		out = slices.DeleteFunc(out, func(c string) bool { return c == "Contact details" })
	}
	return Normalize(out)
}

// staff : sans accent, « salariés » se confondrait avec « salaries » en anglais.
var staff = regexp.MustCompile(`(?i)salarié`)

// affirmed retire d'une proposition ce qu'elle nie.
func affirmed(clause string) string {
	clause = harmless.ReplaceAllString(clause, " ")
	if !negation.MatchString(clause) {
		return clause
	}
	// Une négation entre parenthèses ne vaut que pour la parenthèse.
	parts := parentheses.Split(clause, -1)
	for i, p := range parts {
		if at := negation.FindStringIndex(p); at != nil {
			parts[i] = beforeNegation(p, at[0])
		}
	}
	return strings.Join(parts, " | ")
}

var parentheses = regexp.MustCompile(`[()]`)

// beforeNegation garde le début d'une proposition quand la négation n'arrive
// qu'après une énumération : « noms, adresses, hors mots de passe » conserve les
// noms et les adresses. « Les mots de passe ne sont pas concernés » nie au
// contraire ce qui précède.
func beforeNegation(clause string, at int) string {
	before, after := clause[:at], clause[at:]
	if people.MatchString(before) {
		return before
	}
	for _, w := range []string{"ne ", "n'", "not", "wasn", "weren", "isn", "aren", "didn"} {
		if strings.HasPrefix(after, w) {
			// Le sujet de la négation est le dernier élément cité.
			return before[:max(0, strings.LastIndex(before, ","))]
		}
	}
	return before
}
