package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

var secret = []byte(`{"services":[{"name":"Exemple","email":"alice@exemple.fr"}]}`)

func mustOpen(t *testing.T, o Options) *Vault {
	t.Helper()
	v, err := Open(o)
	if err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	return v
}

func mustWrite(t *testing.T, v *Vault, data []byte) {
	t.Helper()
	if err := v.Write(data); err != nil {
		t.Fatalf("écriture : %v", err)
	}
}

func TestAllerRetour(t *testing.T) {
	for name, pass := range map[string]string{"fichier de clé": "", "phrase secrète": "correct cheval batterie agrafe"} {
		t.Run(name, func(t *testing.T) {
			o := Options{Dir: t.TempDir(), Passphrase: pass}
			v := mustOpen(t, o)
			if v.Content() != nil {
				t.Fatal("un coffre neuf doit être vide")
			}
			mustWrite(t, v, secret)

			raw, _ := os.ReadFile(filepath.Join(o.Dir, vaultFile))
			if bytes.Contains(raw, []byte("alice")) || bytes.Contains(raw, []byte("Exemple")) {
				t.Fatal("des données apparaissent en clair dans le fichier")
			}
			if got := mustOpen(t, o).Content(); !bytes.Equal(got, secret) {
				t.Fatalf("contenu relu : %q", got)
			}
		})
	}
}

func TestDroitsDesFichiers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("les droits Unix ne s'appliquent pas à Windows")
	}
	dir := filepath.Join(t.TempDir(), "donnees")
	mustWrite(t, mustOpen(t, Options{Dir: dir}), secret)
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, vaultFile): 0o600, filepath.Join(dir, keyFile): 0o600} {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := st.Mode().Perm(); got != want {
			t.Errorf("%s : droits %o, attendu %o", path, got, want)
		}
	}
}

func TestMauvaisePhraseSecrete(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, mustOpen(t, Options{Dir: dir, Passphrase: "bonne"}), secret)
	before, _ := os.ReadFile(filepath.Join(dir, vaultFile))

	if _, err := Open(Options{Dir: dir, Passphrase: "mauvaise"}); !errors.Is(err, ErrCannotDecrypt) {
		t.Errorf("erreur attendue ErrCannotDecrypt, obtenu %v", err)
	}
	if _, err := Open(Options{Dir: dir}); !errors.Is(err, ErrPassphraseNeeded) {
		t.Errorf("erreur attendue ErrPassphraseNeeded, obtenu %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, vaultFile))
	if !bytes.Equal(before, after) {
		t.Error("un échec d'ouverture ne doit jamais modifier le coffre")
	}
}

func TestCleManquante(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, mustOpen(t, Options{Dir: dir}), secret)
	if err := os.Remove(filepath.Join(dir, keyFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Options{Dir: dir}); !errors.Is(err, ErrKeyMissing) {
		t.Errorf("erreur attendue ErrKeyMissing, obtenu %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, keyFile)); err == nil {
		t.Error("aucune nouvelle clé ne doit être créée quand un coffre existe déjà")
	}
}

func TestAlterationDetectee(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, mustOpen(t, Options{Dir: dir, Passphrase: "x"}), secret)
	path := filepath.Join(dir, vaultFile)

	alter := func(name string, change func(*envelope)) {
		t.Run(name, func(t *testing.T) {
			raw, _ := os.ReadFile(path)
			defer os.WriteFile(path, raw, 0o600)
			var env envelope
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatal(err)
			}
			change(&env)
			changed, _ := json.Marshal(env)
			if err := os.WriteFile(path, changed, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(Options{Dir: dir, Passphrase: "x"}); !errors.Is(err, ErrCannotDecrypt) {
				t.Errorf("altération non détectée : %v", err)
			}
			_ = os.Rename(path+".endommage", path)
		})
	}
	alter("contenu", func(e *envelope) { e.Data[3] ^= 1 })
	alter("nonce", func(e *envelope) { e.Nonce[0] ^= 1 })
	alter("nonce tronqué", func(e *envelope) { e.Nonce = e.Nonce[:4] })
	alter("itérations affaiblies", func(e *envelope) { e.KDF.Iterations = 1 })
	alter("itérations démesurées", func(e *envelope) { e.KDF.Iterations = 1 << 40 })
}

func TestReprisePuisEcriture(t *testing.T) {
	o := Options{Dir: t.TempDir()}
	v := mustOpen(t, o)
	mustWrite(t, v, []byte("version 1"))
	mustWrite(t, v, []byte("version 2"))
	path := filepath.Join(o.Dir, vaultFile)

	t.Run("fichier endommagé", func(t *testing.T) {
		if err := os.WriteFile(path, []byte("{tronqué"), 0o600); err != nil {
			t.Fatal(err)
		}
		v := mustOpen(t, o)
		if string(v.Content()) != "version 1" {
			t.Fatalf("la copie de secours devait être reprise, obtenu %q", v.Content())
		}
		mustWrite(t, v, []byte("version 3"))
		if got := mustOpen(t, o).Content(); string(got) != "version 3" {
			t.Fatalf("contenu après reprise : %q", got)
		}
	})
	t.Run("coupure entre les deux renommages", func(t *testing.T) {
		if err := os.Rename(path, path+".bak"); err != nil {
			t.Fatal(err)
		}
		if got := mustOpen(t, o).Content(); string(got) != "version 3" {
			t.Fatalf("contenu après coupure : %q", got)
		}
	})
}

func TestAjoutPhraseSecrete(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, mustOpen(t, Options{Dir: dir}), secret)

	v := mustOpen(t, Options{Dir: dir, Passphrase: "nouvelle"})
	if !bytes.Equal(v.Content(), secret) || v.Protection() != "passphrase" {
		t.Fatal("la migration doit conserver le contenu et changer la protection")
	}
	for _, f := range []string{keyFile, vaultFile + ".bak"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s permettrait de lire les données sans la phrase secrète", f)
		}
	}
	if _, err := Open(Options{Dir: dir}); !errors.Is(err, ErrPassphraseNeeded) {
		t.Errorf("le coffre doit désormais exiger la phrase secrète : %v", err)
	}
}

func TestFichierDeCleAilleurs(t *testing.T) {
	dir, keyDir := t.TempDir(), t.TempDir()
	o := Options{Dir: dir, KeyFile: filepath.Join(keyDir, "sous", "ma.cle")}
	mustWrite(t, mustOpen(t, o), secret)
	if _, err := os.Stat(filepath.Join(dir, keyFile)); err == nil {
		t.Error("la clé ne doit pas être écrite à côté du coffre")
	}
	if got := mustOpen(t, o).Content(); !bytes.Equal(got, secret) {
		t.Errorf("contenu relu : %q", got)
	}
}
