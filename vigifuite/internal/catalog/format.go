// Package catalog fournit les liens d'action (mot de passe, double
// authentification, suppression de compte) des services connus. Les données
// proviennent de bases publiques et sont embarquées dans l'exécutable : aucune
// requête réseau n'est nécessaire pour les consulter.
package catalog

// Complement est l'origine des fiches du complément français, tenu à la main.
const Complement = "fr"

// Dataset est le contenu du fichier embarqué, produit par tools/gencatalog.
type Dataset struct {
	Generated string            `json:"generated"` // AAAA-MM-JJ
	Origins   []Origin          `json:"origins"`
	Records   []Record          `json:"records"`
	Passwords map[string]string `json:"passwords"` // domaine → page de changement de mot de passe (Apple)
}

// Origin décrit une base publique utilisée.
type Origin struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Licence string `json:"licence"`
	Version string `json:"version"` // identifiant du commit
	Date    string `json:"date"`    // date du commit
	Count   int    `json:"count"`
}

// Record est la fiche d'un service dans une base donnée. Un même service peut
// avoir une fiche par base ; elles sont rapprochées par domaine à la lecture.
type Record struct {
	Origin   string    `json:"o"`
	Name     string    `json:"n"`
	Domains  []string  `json:"d"` // le premier est le domaine principal
	Aliases  []string  `json:"a,omitempty"`
	Popular  bool      `json:"pop,omitempty"`
	Password string    `json:"p,omitempty"`
	TwoFA    *TwoFA    `json:"t,omitempty"`
	Deletion *Deletion `json:"x,omitempty"`
}

// TwoFA décrit la prise en charge de la double authentification.
type TwoFA struct {
	Methods []string `json:"m,omitempty"` // vide : aucune méthode recensée
	URL     string   `json:"u,omitempty"` // documentation officielle du service
}

// Deletion décrit la suppression de compte.
type Deletion struct {
	URL        string `json:"u"`
	Difficulty string `json:"f"` // easy, medium, hard, limited, impossible ; vide si inconnue
	Note       string `json:"t,omitempty"`
	NoteLang   string `json:"l,omitempty"` // fr ou en
	Email      string `json:"e,omitempty"` // contact pour une demande par e-mail
}
