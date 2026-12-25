//go:build !windows && !darwin && !linux

package desktop

import (
	"errors"
	"os/exec"
)

// Console n'a rien à faire sur ce système.
func Console() {}

// Detach n'est utile que sous macOS.
func Detach() bool { return false }

// Open ouvre une adresse dans le navigateur.
func Open(url string) error { return exec.Command("xdg-open", url).Start() }

// Alert ne peut rien afficher sur ce système.
func Alert(string) {}

// Available indique si le lancement automatique est possible.
func (a Autostart) Available() bool { return false }

// Enabled indique si le lancement automatique est actif.
func (a Autostart) Enabled() bool { return false }

// Set n'est pas disponible sur ce système.
func (a Autostart) Set(bool) error { return errors.New("indisponible sur ce système") }
