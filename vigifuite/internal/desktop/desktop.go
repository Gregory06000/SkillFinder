// Package desktop intègre l'application au système : ouverture du navigateur,
// instance unique, lancement automatique.
package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrRunning indique que l'application est déjà lancée avec le même dossier.
var ErrRunning = errors.New("VigiFuite est déjà lancé avec ce dossier de données")

const (
	lockFile    = "verrou"
	addressFile = "adresse.txt"
)

// Instance garantit qu'un seul programme utilise le dossier de données. Le système
// libère le verrou même si l'application s'arrête brutalement.
type Instance struct {
	dir  string
	lock *os.File
}

// Acquire réserve le dossier de données, ou renvoie ErrRunning.
func Acquire(dir string) (*Instance, error) {
	f, err := lock(filepath.Join(dir, lockFile))
	if err != nil {
		return nil, err
	}
	return &Instance{dir, f}, nil
}

// Announce enregistre l'adresse de l'interface, pour qu'un second lancement
// l'ouvre au lieu d'échouer.
func (i *Instance) Announce(url string) error {
	return os.WriteFile(filepath.Join(i.dir, addressFile), []byte(url+"\n"), 0o600)
}

// Release libère le dossier.
func (i *Instance) Release() {
	_ = os.Remove(filepath.Join(i.dir, addressFile))
	_ = i.lock.Close()
}

// Address renvoie l'adresse de l'application déjà lancée.
func Address(dir string) string {
	raw, _ := os.ReadFile(filepath.Join(dir, addressFile))
	return strings.TrimSpace(string(raw))
}

// Autostart lance l'application, sans ouvrir le navigateur, à l'ouverture de la
// session de l'utilisateur.
type Autostart struct {
	Args []string // options à transmettre
}

// program renvoie le chemin de l'application, s'il est durable.
func program() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if strings.Contains(exe, "/AppTranslocation/") {
		return "", errors.New("déplacez d'abord VigiFuite dans le dossier Applications, puis relancez-le")
	}
	if strings.HasPrefix(exe, filepath.Clean(os.TempDir())+string(filepath.Separator)) {
		return "", errors.New("déplacez d'abord VigiFuite hors du dossier temporaire, puis relancez-le")
	}
	return exe, nil
}
