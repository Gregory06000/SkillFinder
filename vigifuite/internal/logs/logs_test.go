package logs

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("pas de console") }

func TestJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.txt")
	var screen bytes.Buffer
	l, err := Open(path, &screen)
	if err != nil {
		t.Fatal(err)
	}
	before := slog.Default()
	defer slog.SetDefault(before)
	l.Setup(slog.LevelInfo)
	slog.Debug("détail")
	slog.Info("source vérifiée", "source", "hibp")
	raw, err := l.Content()
	if s := string(raw); err != nil || !strings.Contains(s, `msg="source vérifiée" source=hibp`) || strings.Contains(s, "détail") || screen.String() != s {
		t.Fatalf("%v\n%s", err, s)
	}
	_ = l.Close()
	if n, err := l.Write([]byte("x")); n != 1 || err != nil {
		t.Fatal("écrire après la fermeture ne doit rien casser")
	}
}

func TestTailleLimitee(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.txt")
	l, err := Open(path, broken{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	line := []byte(strings.Repeat("x", 1023) + "\n")
	for range 3 * maxSize / len(line) {
		if _, err := l.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{path, l.previous()} {
		if info, err := os.Stat(p); err != nil || info.Size() > maxSize {
			t.Fatalf("%s : %v, %v", p, info, err)
		}
	}
}
