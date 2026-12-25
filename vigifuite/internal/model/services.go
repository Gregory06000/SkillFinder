package model

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vigifuite/internal/domain"
	"vigifuite/internal/text"
)

// Limites de la liste de services.
const (
	MaxServices = 1000
	maxName     = 80
)

// Erreurs affichées telles quelles à l'utilisateur.
var (
	ErrDuplicate = errors.New("ce service est déjà dans votre liste")
	ErrNotFound  = errors.New("cet élément n'existe plus")
	ErrTooMany   = errors.New("la liste est limitée à 1 000 services")
	ErrNoName    = errors.New("indiquez le nom du service ou son site web")
)

// ServiceInput est la saisie de l'utilisateur, ou une ligne importée.
type ServiceInput struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
	Email  string `json:"email"`
	Links  Links  `json:"links"`
}

// clean valide la saisie et complète le nom à partir du domaine si besoin.
func (in ServiceInput) clean() (ServiceInput, error) {
	var err error
	in.Name = cleanName(in.Name)
	if in.Domain, err = domain.Normalize(in.Domain); err != nil {
		return in, err
	}
	if in.Name == "" {
		in.Name = in.Domain
	}
	if in.Name == "" {
		return in, ErrNoName
	}
	if in.Email, err = CleanEmail(in.Email); err != nil {
		return in, err
	}
	for _, p := range []*string{&in.Links.Password, &in.Links.TwoFA, &in.Links.Deletion} {
		if *p, err = domain.WebLink(*p); err != nil {
			return in, err
		}
	}
	return in, nil
}

// cleanName retire les caractères invisibles, qui permettraient de maquiller un
// nom importé, et limite la longueur.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
	return text.Truncate(text.OneLine(s), maxName)
}

// AddService ajoute un service à la liste. Si le même site y figure déjà sans
// adresse e-mail, ce service est complété plutôt que répété.
func (s *State) AddService(in ServiceInput, now time.Time) (*Service, error) {
	in, err := in.clean()
	if err != nil {
		return nil, err
	}
	if s.duplicate(in, "") {
		return nil, ErrDuplicate
	}
	for i := range s.Services {
		o := &s.Services[i]
		if !in.sameSite(o) {
			continue
		}
		if in.Email == "" {
			return nil, ErrDuplicate
		}
		if o.Email == "" {
			o.Email = in.Email
			o.Links.Password = cmp.Or(o.Links.Password, in.Links.Password)
			o.Links.TwoFA = cmp.Or(o.Links.TwoFA, in.Links.TwoFA)
			o.Links.Deletion = cmp.Or(o.Links.Deletion, in.Links.Deletion)
			return o, nil
		}
	}
	if len(s.Services) >= MaxServices {
		return nil, ErrTooMany
	}
	s.Services = append(s.Services, Service{
		ID: NewID(), Name: in.Name, Domain: in.Domain, Email: in.Email, Links: in.Links, Since: now,
	})
	return &s.Services[len(s.Services)-1], nil
}

// UpdateService modifie un service. S'il désigne désormais un autre site, ses
// alertes sont retirées et la surveillance repart de zéro.
func (s *State) UpdateService(id string, in ServiceInput, now time.Time) (*Service, error) {
	svc := s.Service(id)
	if svc == nil {
		return nil, ErrNotFound
	}
	in, err := in.clean()
	if err != nil {
		return nil, err
	}
	if s.duplicate(in, id) {
		return nil, ErrDuplicate
	}
	renamed := text.Fold(svc.Name) != text.Fold(in.Name)
	if svc.Domain != in.Domain || (in.Domain == "" && renamed) {
		s.dropAlerts(id)
		svc.Since = now
	} else if svc.Name != in.Name {
		for i := range s.Alerts {
			if s.Alerts[i].ServiceID == id {
				s.Alerts[i].Subject = in.Name
			}
		}
	}
	svc.Name, svc.Domain, svc.Email, svc.Links = in.Name, in.Domain, in.Email, in.Links
	s.forgetEmails()
	return svc, nil
}

// RemoveService supprime un service et ses alertes.
func (s *State) RemoveService(id string) error {
	for i := range s.Services {
		if s.Services[i].ID == id {
			s.Services = append(s.Services[:i], s.Services[i+1:]...)
			s.dropAlerts(id)
			s.forgetEmails()
			return nil
		}
	}
	return ErrNotFound
}

// sameSite indique si un service désigne le même site ou, faute de site, porte le
// même nom.
func (in ServiceInput) sameSite(o *Service) bool {
	return o.Domain == in.Domain && (in.Domain != "" || text.Fold(o.Name) == text.Fold(in.Name))
}

// duplicate indique si un autre service a le même site et la même adresse
// e-mail. Un même site avec deux adresses est permis.
func (s *State) duplicate(in ServiceInput, except string) bool {
	return slices.ContainsFunc(s.Services, func(o Service) bool {
		return o.ID != except && in.sameSite(&o) && strings.EqualFold(o.Email, in.Email)
	})
}

func (s *State) dropAlerts(serviceID string) {
	kept := s.Alerts[:0]
	for _, a := range s.Alerts {
		if a.ServiceID != serviceID {
			kept = append(kept, a)
		}
	}
	s.Alerts = kept
}

// forgetEmails efface tout ce qui concerne les adresses e-mail que
// l'utilisateur a retirées de sa liste.
func (s *State) forgetEmails() {
	used := map[string]bool{}
	for _, svc := range s.Services {
		used[EmailKey(svc.Email)] = true
	}
	for e := range s.Emails {
		if !used[e] {
			delete(s.Emails, e)
		}
	}
	kept := s.Alerts[:0]
	for _, a := range s.Alerts {
		if a.ServiceID != "" || used[EmailKey(a.Email)] {
			kept = append(kept, a)
		}
	}
	s.Alerts = kept
}

// Uses indique si une adresse (sous la forme d'EmailKey) figure dans la liste.
func (s *State) Uses(email string) bool {
	return slices.ContainsFunc(s.Services, func(o Service) bool { return EmailKey(o.Email) == email })
}

// EmailKey est la forme d'une adresse utilisée pour les comparaisons.
func EmailKey(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// ImportResult résume un import.
type ImportResult struct {
	Added      int              `json:"added"`
	Completed  int              `json:"completed"` // adresse e-mail ajoutée à un service déjà présent
	Duplicates int              `json:"duplicates"`
	Rejected   []ImportRejected `json:"rejected"`
}

// ImportRejected décrit une ligne refusée.
type ImportRejected struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Import ajoute une liste de services et rend compte de chaque refus.
func (s *State) Import(list []ServiceInput, now time.Time) ImportResult {
	res := ImportResult{Rejected: []ImportRejected{}}
	for _, in := range list {
		before := len(s.Services)
		switch _, err := s.AddService(in, now); {
		case err == nil && len(s.Services) == before:
			res.Completed++
		case err == nil:
			res.Added++
		case errors.Is(err, ErrDuplicate):
			res.Duplicates++
		default:
			name := cleanName(in.Name)
			if name == "" {
				name = cleanName(in.Domain)
			}
			res.Rejected = append(res.Rejected, ImportRejected{Name: name, Reason: err.Error()})
		}
	}
	return res
}
