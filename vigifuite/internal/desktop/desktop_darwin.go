package desktop

import (
	"bytes"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
)

// Console n'a rien à faire sur ce système.
func Console() {}

// Open ouvre une adresse dans le navigateur.
func Open(url string) error { return exec.Command("open", url).Start() }

// Alert affiche une erreur qui empêche le lancement.
func Alert(message string) {
	// Le texte est transmis en argument : il ne peut pas être exécuté.
	_ = exec.Command("osascript", "-e", "on run argv", "-e", `display alert "VigiFuite" message (item 1 of argv) as critical`, "-e", "end run", message).Run()
}

func agentPath() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "fr.vigifuite.app.plist"), err
}

func (a Autostart) agent() ([]byte, error) {
	exe, err := program()
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>fr.vigifuite.app</string>
<key>RunAtLoad</key><true/>
<key>ProgramArguments</key><array>`)
	for _, arg := range append([]string{exe}, a.Args...) {
		b.WriteString("<string>")
		_ = xml.EscapeText(&b, []byte(arg))
		b.WriteString("</string>")
	}
	b.WriteString("</array>\n</dict></plist>\n")
	return b.Bytes(), nil
}

// Available indique si le lancement automatique est possible.
func (a Autostart) Available() bool { return true }

// Enabled indique si le lancement automatique est actif pour ce programme.
func (a Autostart) Enabled() bool {
	want, err := a.agent()
	if err != nil {
		return false
	}
	path, err := agentPath()
	if err != nil {
		return false
	}
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}

// Set active ou désactive le lancement automatique.
func (a Autostart) Set(on bool) error {
	path, err := agentPath()
	if err != nil {
		return err
	}
	return writeOrRemove(path, on, a.agent)
}
