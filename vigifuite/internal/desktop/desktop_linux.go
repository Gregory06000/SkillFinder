package desktop

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Console n'a rien à faire sur ce système.
func Console() {}

// Detach n'est utile que sous macOS.
func Detach() bool { return false }

// Open ouvre une adresse dans le navigateur.
func Open(url string) error { return exec.Command("xdg-open", url).Start() }

// Alert affiche une erreur qui empêche le lancement.
func Alert(message string) {
	_ = exec.Command("notify-send", "--app-name=VigiFuite", "--", "VigiFuite", message).Run()
}

func entryPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "autostart", "vigifuite.desktop"), err
}

// quote protège un argument selon la norme des fichiers .desktop.
func quote(s string) string {
	s = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(s)
	return `"` + s + `"`
}

func (a Autostart) entry() ([]byte, error) {
	exe, err := program()
	if err != nil {
		return nil, err
	}
	command := quote(exe)
	for _, arg := range a.Args {
		command += " " + quote(arg)
	}
	return []byte("[Desktop Entry]\nType=Application\nName=VigiFuite\nComment=Surveillance des fuites de données\nExec=" + command + "\nTerminal=false\n"), nil
}

// Available indique si le lancement automatique est possible : il faut un bureau.
func (a Autostart) Available() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// Enabled indique si le lancement automatique est actif pour ce programme.
func (a Autostart) Enabled() bool {
	want, err := a.entry()
	if err != nil {
		return false
	}
	path, err := entryPath()
	if err != nil {
		return false
	}
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}

// Set active ou désactive le lancement automatique.
func (a Autostart) Set(on bool) error {
	path, err := entryPath()
	if err != nil {
		return err
	}
	return writeOrRemove(path, on, a.entry)
}
