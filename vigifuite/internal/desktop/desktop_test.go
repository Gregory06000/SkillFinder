package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstanceUnique(t *testing.T) {
	dir := t.TempDir()
	first, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Announce("http://127.0.0.1:8787/"); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir); !errors.Is(err, ErrRunning) {
		t.Fatalf("un second lancement doit être détecté : %v", err)
	}
	if got := Address(dir); got != "http://127.0.0.1:8787/" {
		t.Fatalf("adresse : %q", got)
	}
	first.Release()
	if Address(dir) != "" {
		t.Fatal("l'adresse doit disparaître à l'arrêt")
	}
	again, err := Acquire(dir)
	if err != nil {
		t.Fatalf("le dossier doit être libéré : %v", err)
	}
	again.Release()
}

// TestDemarrageAutomatique modifie de vrais réglages du système : elle ne tourne
// que sur les machines jetables de l'intégration continue, ou dans un dossier isolé.
func TestDemarrageAutomatique(t *testing.T) {
	switch runtime.GOOS {
	case "linux":
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("DISPLAY", ":0")
	case "darwin":
		t.Setenv("HOME", t.TempDir())
	case "windows":
		if os.Getenv("CI") == "" {
			t.Skip("modifie le registre : réservé à l'intégration continue")
		}
	default:
		t.Skip("non pris en charge")
	}
	// Un programme de test se trouve toujours dans le dossier temporaire.
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	a := Autostart{Args: []string{"--background", "--data", filepath.Join("C:", `un "dossier" à moi`)}}
	if !a.Available() || a.Enabled() {
		t.Fatal("le lancement automatique doit être disponible et inactif")
	}
	if err := a.Set(false); err != nil {
		t.Fatalf("désactiver sans avoir activé : %v", err)
	}
	for range 2 {
		if err := a.Set(true); err != nil {
			t.Fatal(err)
		}
		if !a.Enabled() {
			t.Fatal("activation sans effet")
		}
	}
	if (Autostart{Args: []string{"--autre"}}).Enabled() {
		t.Fatal("un lancement avec d'autres options ne doit pas être reconnu")
	}
	for range 2 {
		if err := a.Set(false); err != nil {
			t.Fatal(err)
		}
		if a.Enabled() {
			t.Fatal("désactivation sans effet")
		}
	}
}
