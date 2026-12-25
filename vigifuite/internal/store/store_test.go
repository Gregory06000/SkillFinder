package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/vault"
)

type memoryVault struct {
	content []byte
	writes  int
	fail    error
}

func (m *memoryVault) Content() []byte { return m.content }
func (m *memoryVault) Write(b []byte) error {
	if m.fail != nil {
		return m.fail
	}
	m.content, m.writes = b, m.writes+1
	return nil
}
func (m *memoryVault) Overwrite(b []byte) error { return m.Write(b) }

func add(name string) func(*model.State) error {
	return func(st *model.State) error {
		_, err := st.AddService(model.ServiceInput{Name: name}, time.Now())
		return err
	}
}

func count(s *Store) (n int) {
	s.View(func(st *model.State) { n = len(st.Services) })
	return n
}

func TestEnregistrementEtRelecture(t *testing.T) {
	dir := t.TempDir()
	open := func() *Store {
		v, err := vault.Open(vault.Options{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		s, err := Open(v)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if err := s.Update(add("Netflix")); err != nil {
		t.Fatal(err)
	}
	if s = open(); count(s) != 1 {
		t.Fatalf("%d service(s) après relecture, attendu 1", count(s))
	}
}

func TestEchecSansEffet(t *testing.T) {
	v := &memoryVault{}
	s, err := Open(v)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("refus")
	err = s.Update(func(st *model.State) error {
		_ = add("Netflix")(st)
		return boom
	})
	if !errors.Is(err, boom) || count(s) != 0 || v.writes != 0 {
		t.Fatalf("une modification refusée a laissé une trace : %v, %d service(s)", err, count(s))
	}
	v.fail = errors.New("disque plein")
	if err := s.Update(add("Netflix")); !errors.Is(err, v.fail) || count(s) != 0 {
		t.Fatalf("un échec d'écriture doit annuler la modification : %v, %d service(s)", err, count(s))
	}
}

func TestPasDEcritureInutile(t *testing.T) {
	v := &memoryVault{}
	s, _ := Open(v)
	if err := s.Update(add("Netflix")); err != nil {
		t.Fatal(err)
	}
	rev := s.Revision()
	if err := s.Update(func(*model.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if v.writes != 1 || s.Revision() != rev {
		t.Fatalf("écriture inutile : %d écritures, révision %d puis %d", v.writes, rev, s.Revision())
	}
}

func TestEffacementComplet(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(vault.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Open(v)
	for _, name := range []string{"Netflix", "Deezer"} {
		if err := s.Update(add(name)); err != nil {
			t.Fatal(err)
		}
	}
	damaged := filepath.Join(dir, "coffre.json.endommage")
	if err := os.WriteFile(damaged, []byte("ancien coffre"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(); err != nil || count(s) != 0 {
		t.Fatalf("%v, %d service(s)", err, count(s))
	}
	if _, err := os.Stat(damaged); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("le coffre endommagé mis de côté doit aussi disparaître : %v", err)
	}
	// Sans le coffre principal, c'est la copie de secours qui est relue.
	if err := os.Remove(filepath.Join(dir, "coffre.json")); err != nil {
		t.Fatal(err)
	}
	if v, err = vault.Open(vault.Options{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(v); err != nil || count(s) != 0 {
		t.Fatalf("la copie de secours contient encore les données effacées : %v, %d service(s)", err, count(s))
	}
}

func TestFormatPlusRecent(t *testing.T) {
	if _, err := Open(&memoryVault{content: []byte(`{"version":99}`)}); err == nil {
		t.Fatal("un format inconnu doit être refusé, sous peine de perdre des données")
	}
}

func TestAccesConcurrents(t *testing.T) {
	s, _ := Open(&memoryVault{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_ = s.Update(add(model.NewID()))
				count(s)
			}
		})
	}
	wg.Wait()
	if n := count(s); n != 160 {
		t.Fatalf("%d services, attendu 160", n)
	}
}
