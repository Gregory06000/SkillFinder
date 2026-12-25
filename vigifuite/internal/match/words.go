package match

import "strings"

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
	// des prénoms ou des lieux. Dans un titre, ils ne comptent que s'ils sont
	// clairement présentés comme la victime. Pour compléter la liste, comparer
	// les noms du catalogue à un dictionnaire français et anglais.
	everyday = words(`
		20minutes abode accountable acorns action ada admiral adopt adopte affinity aha airship ajax alan
		alchemy aldo alinea alison allegro alliance ally amp ancestry anthem ants apiary arc arcadia argos
		artsy aspiration assembla attentive au augment aura aven balance basin batch beacons beeper beget
		bell belong berkeley betterment bill bird bleep blind blogger blossom bohemia bol bolt bonsai
		booth boots botanic boulanger box boxed bred breeze brilliant bring brut bubble buddy buffer bulb
		but cameo canary canvas capital capsule carrefour carta cartier casino cat challenges champion
		chase checklist chewy chime circle classmates classy clear clever climbup clio clipper cloaked
		close closer clover clubhouse cm cobalt coda coin colorado columbia comet commun compiled compose
		concur conrad converse cordial cox craft curio curriculum cursor curve cutout delaware delighted
		delta deputy dia dice discourse discover dodo doit domain doodle doppler down draft drift drop
		druide dune duo dwell economist educative element elevate elle emma ente entrust envoyer eon epic
		even examine expo express extra fanatical fanatics fandom fathom fauna fedora feuvert fever flat
		flip flourish flywheel fortune framer framework franz free freelancer front gala galaxy
		gamma gap gather gauges gemini genius geo georgetown gilt glanced gleam glorious gnome gogo grab
		gree greyhound grover guardian guideline gusto halifax hamburg hatch headhunter headway heap hey
		hinge hippopotamus hive honey hoop hover huddle hunter huntington hype iceland illinois indeed
		indigo infinity ing ingress insights intercom intuit invidious invoiced jezebel journey jules
		jumbo keepcool keeper kick knack kraken krystal lacentrale lacroix ladepeche laforet lanef
		laprovence leclerc ledger lemonde leonardo lepoint lequipe lesjours lexpress liberation lime line
		link liquid litmus lobsters localize lookout loom lopinion lovable lush lydia maeva magasin make
		mango marcus marianne marvel mastodon match matrix max medal medium mercury metropolis minds mine
		mint miro mirror misfit mist mma molotov monday moniker monster moot more mote mouser mural
		native nature nebula nest next niche nickel nifty nomad norwegian notion obi obsidian octopus
		odeon ok olympics once opera orange origin otto oui overdrive overtake paddle pandora pantheon
		panther pap parallels parsec particle patagonia paul peacock peak pearson peloton people pepper
		perplexity personal phare photon phrase piazza picard plaid plexus pocket pocketbook polar postman
		potion previewed prey principal privacy progressive pros prosper proton public puma purse pusher
		pushover quick quicken quip quire railway raindrop raisin ramp red redirecting remind render
		republic resend resolver rev rewind riffle ring rippling rogers roland rumble salad sans sas
		saturn score scratch scribe seamless seesaw segment semaphore sentry servicepublic session settle
		shadow shell shortcut shy sierra signal simone simple simplified sketch slack slice slowly sonder
		sonic southwest spaceship speedway splice split spring square stake stan stanford staples start
		stash steam stoat stripe studio subito subway sudouest suez sun swift sync tab tableau tagged
		taiga tangerine tango tapas target teachable teamwork ted telltale tempo tenor termly texas thalia
		things threads three tibia tick tidal tim time ting tito torn total travelers trust turing
		united unity universe up uphold vanguard variantes vend venice vice visa vitality vivaldi voici
		volet voyager washington wave weights which whimsical whirlpool wiggle windsurf windy wire wired
		wise wish wolfram zero zip zola zoom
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
		laposte chronopost dhl ups fedex ameli impots xbox playstation fortnite

		amd anydesk asus atlassian avast bitdefender broadcom citrix crowdstrike debian dell dlink
		docker drupal eset hp hpe intel ivanti jenkins jira joomla kaspersky kubernetes lenovo magento
		malwarebytes mcafee netgear npm nvidia paloaltonetworks prestashop pypi python qualcomm redhat
		sentinelone servicenow snowflake solarwinds sonicwall synology teamviewer tplink trendmicro
		ubuntu veeam virustotal zendesk zyxel
	`)

	// generic contient les libellés trop vagues pour servir de nom : une saisie
	// comme « Ma banque » ne doit pas correspondre à tous les articles bancaires,
	// ni france.tv à tous les titres qui citent la France.
	generic = words(`
		banque mabanque bank mybank mutuelle assurance impot mail mails email emails messagerie webmail
		travail boulot ecole lycee college fac universite hopital mairie ville site siteweb forum blog
		compte moncompte account espaceclient client clients login secure boutique shop store web app
		portail portal telephone mobile internet box operateur jeux jeu games game musique music
		video videos photo photos cloud news info infos voyage voyages train avion hotel hotels sport
		sante docteur medecin pharmacie courses drive livraison colis emploi rencontre divers autre
		test perso pro famille papa maman data online service services support securite security
		community forums www home accueil connexion

		about above alternative author aware band bonus brain builder burst canada captain cash
		clippings coins customer dictionary drone drugs etudiant everyday exact facile files fixer form
		frame france gate govt groups guns healthcare hide hint inbox last libre live macro mailbox
		materiel mines name names newspapers office open panic park plan player plus points postale
		poste promoter pronouns radio recreation redacteur redirect regions rest right river sandbox
		scammer section send server short sign solo status text textures tomorrow transcript typing
		unroll wolf
	`)

	// adjectives : placés devant « data breach », ces noms gardent leur sens
	// ordinaire (« Free data breach checker », « Next data breach »).
	adjectives = words(`free next express action total public super open simple personal three more`)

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

	// qualifiers prolongent le nom d'une entreprise sans en désigner une autre :
	// « Orange Business », « Free Mobile », « Carrefour Voyages ».
	qualifiers = words(`
		assurance assurances bank banque belgique belgium business caraibe city club corp corporation
		cyberdefense direct drive energie entreprises europe fibre france group groupe holding
		immobilier inc international limited location ltd market mobile online optique pay pro reunion
		sa sarl sas services shop store stores suisse telecom voyages
	`)

	// countries associe les pays cités dans les titres à leur suffixe Internet.
	// Une zone sans suffixe est notée « - ». Les sigles s'écrivent en majuscules.
	countries = func() map[string]string {
		m := map[string]string{}
		for _, line := range strings.Split(`
			ae emirats uae
			ar argentina argentine
			at austria autriche
			au australia australie
			bd bangladesh
			be belgie belgique belgium
			bg bulgaria bulgarie
			br brasil brazil bresil
			ca canada quebec
			ch schweiz suisse switzerland
			cl chile chili
			cn china chine
			co colombia colombie
			cy chypre cyprus
			cz tchequie
			de allemagne deutschland germany
			dk danemark denmark
			dz algeria algerie
			ee estonia estonie
			eg egypt egypte
			es espagne espana spain
			fi finland finlande
			fr france
			gr grece greece
			hk hongkong
			hr croatia croatie
			hu hongrie hungary
			id indonesia indonesie
			ie ireland irlande
			il israel
			in inde india
			is iceland islande
			it italia italie italy
			jp japan japon
			ke kenya
			kr coree korea southkorea
			lt lithuania lituanie
			lu luxembourg
			lv latvia lettonie
			ma maroc morocco
			mt malta malte
			mx mexico mexique
			my malaisie malaysia
			ng nigeria
			nl nederland netherlands paysbas
			no norvege norway
			nz newzealand nouvellezelande
			pe peru perou
			ph philippines
			pk pakistan
			pl pologne poland polska
			pt portugal
			ro romania roumanie
			rs serbia serbie
			ru russia russie
			sa arabiesaoudite saudiarabia
			se suede sweden
			sg singapore singapour
			si slovenia slovenie
			sk slovakia slovaquie
			th thailand thailande
			tn tunisia tunisie
			tr turkey turkiye turquie
			tw taiwan
			ua ukraine
			uk uk royaumeuni unitedkingdom
			us us usa america etatsunis unitedstates
			vn vietnam
			za afriquedusud southafrica
			- africa afrique asia asie latinamerica middleeast northamerica
		`, "\n") {
			if f := strings.Fields(line); len(f) > 0 {
				for _, name := range f[1:] {
					m[name] = f[0]
				}
			}
		}
		return m
	}()
)
