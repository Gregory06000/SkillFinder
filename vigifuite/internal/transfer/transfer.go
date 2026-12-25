// Package transfer exporte la liste de services, pour la sauvegarder ou la
// partager. L'import est lu dans le navigateur : si l'utilisateur choisit l'export
// de son gestionnaire de mots de passe, ceux-ci n'atteignent jamais ce programme.
package transfer

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"time"

	"vigifuite/internal/model"
)

// Item est un service exporté.
type Item struct {
	Name   string       `json:"name"`
	Domain string       `json:"domain,omitempty"`
	Email  string       `json:"email,omitempty"`
	Links  *model.Links `json:"links,omitempty"`
}

type document struct {
	Format   string    `json:"format"`
	Version  int       `json:"version"`
	Exported time.Time `json:"exported"`
	Services []Item    `json:"services"`
}

func items(list []model.Service, emails bool) []Item {
	out := make([]Item, 0, len(list))
	for _, s := range list {
		it := Item{Name: s.Name, Domain: s.Domain}
		if emails {
			it.Email = s.Email
		}
		if s.Links != (model.Links{}) {
			l := s.Links
			it.Links = &l
		}
		out = append(out, it)
	}
	return out
}

// JSON exporte la liste. Les adresses e-mail n'y figurent que sur demande.
func JSON(list []model.Service, emails bool, now time.Time) ([]byte, error) {
	raw, err := json.MarshalIndent(document{"vigifuite", 1, now.UTC().Truncate(time.Second), items(list, emails)}, "", "  ")
	return append(raw, '\n'), err
}

// CSV exporte la liste pour un tableur.
func CSV(list []model.Service, emails bool) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff") // pour qu'Excel reconnaisse les accents
	w := csv.NewWriter(&b)
	head := []string{"nom", "domaine"}
	if emails {
		head = append(head, "email")
	}
	if err := w.Write(head); err != nil {
		return nil, err
	}
	for _, it := range items(list, emails) {
		row := []string{cell(it.Name), cell(it.Domain)}
		if emails {
			row = append(row, cell(it.Email))
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// cell neutralise les valeurs qu'un tableur prendrait pour une formule. L'import
// retire l'apostrophe ajoutée.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r'", rune(s[0])) {
		return "'" + s
	}
	return s
}
