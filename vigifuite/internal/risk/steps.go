package risk

import (
	"time"

	"vigifuite/internal/text"
)

// Step est une étape de la liste d'actions proposée pour une alerte.
type Step struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Action   string `json:"action,omitempty"` // lien du service à ouvrir : password, twofa ou deletion
	Guide    string `json:"guide,omitempty"`  // mini-fiche qui en dit plus
	Optional bool   `json:"optional,omitempty"`
}

// Context décrit la situation pour laquelle on prépare les étapes.
type Context struct {
	Service string    // nom du service
	Data    []string  // types de données compromis
	Since   time.Time // date de la dernière fuite d'identifiants
	Past    bool      // fuites anciennes, connues avant le début de la surveillance
	Stealer bool      // données volées par un logiciel espion sur l'appareil
	Spam    bool      // simple liste d'adresses
	Absent  bool      // l'adresse de l'utilisateur ne figure pas dans les données examinées
}

// Steps prépare la liste d'actions, dans l'ordre où il faut les faire.
func Steps(c Context) []Step {
	has := families(c.Data)
	unknown := len(c.Data) == 0 && !c.Absent
	credentials := has[Credentials] || c.Stealer
	urgent := credentials || (unknown && !c.Spam)

	var steps []Step
	add := func(s Step) { steps = append(steps, s) }

	if c.Stealer {
		add(Step{ID: "device", Title: "Analyser vos appareils avec un antivirus", Guide: "appareil-infecte",
			Detail: "Ces données viennent d'un logiciel espion installé sur un appareil. Nettoyez-le avant de changer vos mots de passe, sinon les nouveaux seront volés aussi."})
	}
	if !c.Spam {
		add(passwordStep(c, credentials, unknown, urgent))
	}
	if urgent {
		add(Step{ID: "reuse", Title: "Changer ce mot de passe partout où vous l'utilisez aussi", Guide: "mots-de-passe",
			Detail: "Les pirates essaient les mots de passe volés sur les autres sites, en commençant par les boîtes e-mail et les banques."})
	}
	if !c.Spam {
		add(Step{ID: "twofa", Title: "Activer la double authentification", Action: "twofa", Guide: "double-authentification", Optional: !credentials,
			Detail: "Un code demandé en plus du mot de passe bloque un pirate qui connaît ce dernier."})
	}
	if has[Card] {
		add(cardStep(c))
	}
	if has[Bank] {
		add(Step{ID: "bank", Title: "Surveiller votre compte bancaire", Guide: "banque",
			Detail: "Un IBAN volé peut servir à souscrire un abonnement à votre place. Vérifiez vos relevés pendant plusieurs mois et contestez tout prélèvement inconnu auprès de votre banque."})
	}
	if has[Identity] {
		add(Step{ID: "identity", Title: "Guetter les signes d'une usurpation d'identité", Guide: "identite",
			Detail: "Un crédit, une amende ou un abonnement que vous ne connaissez pas doit vous alerter. Conservez le message qui vous informe de la fuite : il servira de preuve."})
	}
	add(Step{ID: "messages", Title: "Se méfier des messages et des appels qui citent vos informations", Guide: "hameconnage",
		Detail: "Un escroc peut se faire passer pour " + c.Service + ", votre banque ou un livreur. Ne cliquez pas sur les liens reçus : tapez vous-même l'adresse du site."})
	if !c.Spam {
		add(Step{ID: "delete", Title: "Supprimer le compte si vous ne vous en servez plus", Action: "deletion", Optional: true,
			Detail: "Un compte supprimé ne pourra pas être touché par la prochaine fuite."})
	}
	return steps
}

func passwordStep(c Context, credentials, unknown, urgent bool) Step {
	s := Step{ID: "password", Title: "Changer le mot de passe " + text.Of(c.Service), Action: "password", Guide: "mots-de-passe", Optional: !urgent}
	switch {
	case c.Absent:
		s.Detail = "Votre adresse e-mail n'apparaît pas dans les données examinées. Changer de mot de passe n'est qu'une précaution."
	case c.Past && !c.Since.IsZero() && urgent:
		s.Detail = "Inutile si vous l'avez déjà changé depuis " + text.MonthYear(c.Since) + ". Choisissez-en un long, différent de tous les autres."
	case credentials:
		s.Detail = "Faites-le dès maintenant, avec un mot de passe long et différent de tous les autres."
	case unknown:
		s.Detail = "On ignore encore quelles données ont fuité. Par précaution, choisissez un nouveau mot de passe, différent de tous les autres."
	default:
		s.Detail = "Les mots de passe ne semblent pas concernés. Le changer reste une bonne précaution s'il est ancien ou utilisé ailleurs."
	}
	return s
}

func cardStep(c Context) Step {
	if Level(onlyCards(c.Data)) < red {
		return Step{ID: "card", Title: "Surveiller les paiements par carte", Guide: "banque",
			Detail: "Seule une partie du numéro a fuité, ce qui ne suffit pas pour payer. Vérifiez vos relevés et ne donnez jamais le reste du numéro par téléphone."}
	}
	if c.Past {
		return Step{ID: "card", Title: "Vérifier si la carte utilisée à l'époque est toujours valable", Guide: "banque",
			Detail: "Si c'est le cas, demandez son remplacement à votre banque et surveillez vos relevés."}
	}
	return Step{ID: "card", Title: "Faire opposition sur votre carte bancaire", Guide: "banque",
		Detail: "Appelez votre banque, ou le serveur interbancaire au 0 892 705 705 (24 h/24, 7 j/7, appel surtaxé). Surveillez ensuite vos relevés."}
}

func onlyCards(ids []string) []string {
	var out []string
	for _, id := range ids {
		if Lookup(id).Family == Card {
			out = append(out, id)
		}
	}
	return out
}
