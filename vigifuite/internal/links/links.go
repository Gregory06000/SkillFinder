// Package links choisit les pages d'action d'un service : changer le mot de
// passe, activer la double authentification, supprimer le compte.
package links

import (
	"vigifuite/internal/catalog"
	"vigifuite/internal/model"
)

// Types de liens.
const (
	Password = "password"
	TwoFA    = "twofa"
	Deletion = "deletion"
)

// Provenances ajoutées à celles du catalogue.
const (
	FromUser     = "user"     // choisi par l'utilisateur
	FromStandard = "standard" // adresse normalisée, vérifiée sur le site
)

// Link est un lien d'action.
type Link struct {
	URL    string           `json:"url,omitempty"`
	Source string           `json:"source,omitempty"`
	Check  *model.LinkCheck `json:"check,omitempty"` // dernière vérification
}

// Set réunit les liens d'un service.
type Set struct {
	Home     string       `json:"home,omitempty"`
	Password Link         `json:"password"`
	TwoFA    TwoFactor    `json:"twofa"`
	Deletion DeletionLink `json:"deletion"`
}

// TwoFactor décrit la double authentification d'un service.
type TwoFactor struct {
	Link
	// Listed est vrai si les bases publiques recensent au moins une méthode.
	// Dans le cas contraire, le service en propose peut-être une malgré tout.
	Listed  bool     `json:"listed"`
	Methods []string `json:"methods,omitempty"`
}

// DeletionLink décrit la suppression de compte.
type DeletionLink struct {
	Link
	Difficulty string `json:"difficulty,omitempty"`
	Note       string `json:"note,omitempty"`
	NoteLang   string `json:"noteLang,omitempty"`
	NoteSource string `json:"noteSource,omitempty"` // base qui a rédigé la note
	Email      string `json:"email,omitempty"`
}

var methods = map[string]string{
	"totp": "application d'authentification", "u2f": "clé de sécurité", "custom-software": "application du service",
	"custom-hardware": "boîtier du service", "email": "e-mail", "sms": "SMS", "call": "appel téléphonique",
}

// Les méthodes sont présentées de la plus sûre à la moins sûre.
var order = []string{"u2f", "totp", "custom-hardware", "custom-software", "email", "sms", "call"}

// Impossible qualifie la suppression d'un compte que le service ne permet pas.
const Impossible = "impossible"

var difficulties = map[string]string{
	"easy": "facile", "medium": "en plusieurs étapes", "hard": "difficile", "limited": "limitée à certains pays", "impossible": Impossible,
}

// Resolve réunit les liens d'un service : ceux de l'utilisateur d'abord, puis
// ceux du catalogue, enfin l'adresse standard si elle a été vérifiée.
func Resolve(s model.Service, c *catalog.Catalog) Set {
	p := c.Find(s.Domain, s.Name)
	var out Set
	switch {
	case s.Domain != "":
		out.Home = "https://" + s.Domain
	case len(p.Domains) > 0:
		out.Home = "https://" + p.Domains[0]
	}

	found := s.Checks[Password]
	switch {
	case s.Links.Password != "":
		out.Password = Link{URL: s.Links.Password, Source: FromUser}
	case p.Password.URL != "":
		out.Password = Link{URL: p.Password.URL, Source: p.Password.Origin}
	case found.Status == StatusOK && found.URL == standardURL(s.Domain):
		out.Password = Link{URL: found.URL, Source: FromStandard}
	}

	if p.TwoFA != nil {
		out.TwoFA.URL, out.TwoFA.Source = p.TwoFA.URL, p.TwoFASrc
		if p.TwoFA.URL == "" {
			out.TwoFA.Source = ""
		}
		out.TwoFA.Listed = len(p.TwoFA.Methods) > 0
		for _, id := range order {
			for _, m := range p.TwoFA.Methods {
				if m == id {
					out.TwoFA.Methods = append(out.TwoFA.Methods, methods[id])
				}
			}
		}
	}
	if s.Links.TwoFA != "" {
		out.TwoFA.Link = Link{URL: s.Links.TwoFA, Source: FromUser}
	}

	if d := p.Deletion; d != nil {
		out.Deletion = DeletionLink{
			Link: Link{URL: d.URL, Source: p.DeletionSrc}, Difficulty: difficulties[d.Difficulty],
			Note: d.Note, NoteLang: d.NoteLang, NoteSource: p.DeletionSrc, Email: d.Email,
		}
	}
	if s.Links.Deletion != "" {
		out.Deletion.Link = Link{URL: s.Links.Deletion, Source: FromUser}
		if out.Deletion.Difficulty == Impossible { // l'utilisateur a trouvé comment faire
			out.Deletion.Difficulty, out.Deletion.Note = "", ""
		}
	}

	for kind, l := range map[string]*Link{Password: &out.Password, TwoFA: &out.TwoFA.Link, Deletion: &out.Deletion.Link} {
		if ck, ok := s.Checks[kind]; ok && l.URL != "" && ck.URL == l.URL {
			l.Check = &ck
		}
	}
	return out
}

// standardURL est l'adresse normalisée par le W3C, qui redirige vers la page de
// changement de mot de passe des sites qui l'ont mise en place.
func standardURL(domain string) string {
	if domain == "" {
		return ""
	}
	return "https://" + domain + "/.well-known/change-password"
}
