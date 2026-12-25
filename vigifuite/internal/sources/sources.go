// Package sources interroge les sites qui publient des fuites de données, garde
// leurs réponses en cache et les ramène à un format commun.
//
// Seules des listes complètes et publiques sont téléchargées : aucune requête ne
// révèle quels services l'utilisateur surveille.
package sources

import (
	"context"
	"time"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
)

// Source décrit un site qui publie des fuites de données.
type Source struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Kind  model.Kind    `json:"kind"`
	Lang  string        `json:"lang"`
	Site  string        `json:"site"`  // page publique, pour créditer la source
	About string        `json:"about"` // ce qu'elle apporte, en une phrase
	URL   string        `json:"-"`     // adresse interrogée
	Every time.Duration `json:"-"`     // délai minimal entre deux interrogations

	load loader
}

// loader interroge une source. prev est la dernière réponse connue.
type loader func(ctx context.Context, c *fetch.Client, s Source, prev Snapshot, now time.Time) (result, error)

// result est la réponse d'une source.
type result struct {
	unchanged    bool // rien de nouveau depuis la dernière fois
	incidents    []model.Incident
	etag         string
	lastModified string
	marker       string // repère propre à la source, pour détecter un changement
}

// All renvoie les sources prises en charge. override permet de remplacer
// l'adresse d'une source, par exemple par celle d'un miroir.
func All(override func(id string) string) []Source {
	list := []Source{
		{
			ID: "hibp", Name: "Have I Been Pwned", Kind: model.KindDatabase, Lang: "en",
			Site: "https://haveibeenpwned.com", URL: "https://haveibeenpwned.com/api/v3",
			About: "La base de référence, dont les fuites sont vérifiées une à une.",
			Every: 30 * time.Minute, load: loadHIBP,
		},
		{
			ID: "xposedornot", Name: "XposedOrNot", Kind: model.KindDatabase, Lang: "en",
			Site: "https://xposedornot.com", URL: "https://api.xposedornot.com/v1/breaches",
			About: "Une seconde base ouverte, qui complète la première.",
			Every: 12 * time.Hour, load: loadXON,
		},
		{
			ID: "bonjourlafuite", Name: "Bonjour la fuite", Kind: model.KindTracker, Lang: "fr",
			Site: "https://bonjourlafuite.eu.org", URL: "https://bonjourlafuite.eu.org/feed.xml",
			About: "Observatoire des fuites françaises, avec le détail des données touchées.",
			Every: 30 * time.Minute, load: loadFeed,
		},
		{
			ID: "fuitesinfos", Name: "Fuites Infos", Kind: model.KindTracker, Lang: "fr",
			Site: "https://fuitesinfos.fr", URL: "https://fuitesinfos.fr/feed.xml",
			About: "Observatoire des fuites françaises, confirmées ou revendiquées.",
			Every: 30 * time.Minute, load: loadFeed,
		},
		{
			ID: "zataz", Name: "ZATAZ", Kind: model.KindPress, Lang: "fr",
			Site: "https://www.zataz.com", URL: "https://www.zataz.com/feed/",
			About: "Actualité française du piratage.",
			Every: 30 * time.Minute, load: loadFeed,
		},
		{
			ID: "bleepingcomputer", Name: "BleepingComputer", Kind: model.KindPress, Lang: "en",
			Site: "https://www.bleepingcomputer.com", URL: "https://www.bleepingcomputer.com/feed/",
			About: "Actualité internationale, souvent la première à signaler une grande fuite.",
			Every: 30 * time.Minute, load: loadFeed,
		},
		{
			ID: "databreaches", Name: "DataBreaches.net", Kind: model.KindPress, Lang: "en",
			Site: "https://databreaches.net", URL: "https://databreaches.net/feed/",
			About: "Suivi quotidien des fuites dans le monde.",
			Every: 30 * time.Minute, load: loadFeed,
		},
	}
	for i := range list {
		if u := override(list[i].ID); u != "" {
			list[i].URL = u
		}
	}
	return list
}
