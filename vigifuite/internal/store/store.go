// Package store conserve l'état de l'application en mémoire et l'enregistre dans
// le coffre chiffré à chaque modification.
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"

	"vigifuite/internal/model"
)

// Vault est le coffre dans lequel l'état est enregistré.
type Vault interface {
	Content() []byte
	Write([]byte) error
}

// Store donne accès à l'état de façon sûre entre plusieurs tâches.
type Store struct {
	mu       sync.RWMutex
	vault    Vault
	state    *model.State
	saved    []byte
	revision uint64
}

// Open charge l'état depuis le coffre, ou prépare celui d'une première installation.
func Open(v Vault) (*Store, error) {
	s := &Store{vault: v, state: model.NewState(), revision: 1}
	raw := v.Content()
	if raw == nil {
		return s, nil
	}
	st := model.NewState()
	if err := json.Unmarshal(raw, st); err != nil {
		return nil, fmt.Errorf("contenu du coffre illisible : %w", err)
	}
	if st.Version > model.StateVersion {
		return nil, fmt.Errorf("ces données ont été enregistrées par une version plus récente de VigiFuite (format %d)", st.Version)
	}
	st.Version = model.StateVersion
	s.state, s.saved = st, raw
	return s, nil
}

// View donne un accès en lecture. fn ne doit rien modifier ni conserver.
func (s *Store) View(fn func(*model.State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.state)
}

// Update applique une modification puis l'enregistre. Tout se passe sur une
// copie : si fn ou l'écriture échoue, l'état précédent reste en place.
func (s *Store) Update(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	draft, err := clone(s.state)
	if err != nil {
		return err
	}
	if err := fn(draft); err != nil {
		return err
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		return err
	}
	if bytes.Equal(raw, s.saved) {
		return nil
	}
	if err := s.vault.Write(raw); err != nil {
		return fmt.Errorf("enregistrement impossible : %w", err)
	}
	s.state, s.saved = draft, raw
	s.revision++
	return nil
}

// Reset efface toutes les données. Le coffre garde la version précédente comme
// copie de secours : une seconde écriture efface aussi celle-ci.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	blank := model.NewState()
	raw, err := json.Marshal(blank)
	if err != nil {
		return err
	}
	for range 2 {
		if err := s.vault.Write(raw); err != nil {
			return fmt.Errorf("enregistrement impossible : %w", err)
		}
		s.state, s.saved = blank, raw
	}
	s.revision++
	return nil
}

// Revision change à chaque modification enregistrée.
func (s *Store) Revision() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

func clone(st *model.State) (*model.State, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	out := new(model.State)
	return out, json.Unmarshal(raw, out)
}
