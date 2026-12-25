// Package logs écrit le journal de l'application : à l'écran et dans un fichier de
// taille limitée. Les messages ne contiennent ni adresse e-mail, ni clé, ni nom de
// service, afin de pouvoir être joints à un rapport de bug.
package logs

import (
	"io"
	"log/slog"
	"os"
	"sync"
	"time"
)

// maxSize est la taille à partir de laquelle un nouveau fichier est commencé. Un
// seul ancien fichier est conservé.
const maxSize = 1 << 20

// File est un journal.
type File struct {
	mu   sync.Mutex
	path string
	size int64
	file *os.File
	echo io.Writer
}

// Open ouvre le journal. echo reçoit une copie de chaque ligne.
func Open(path string, echo io.Writer) (*File, error) {
	l := &File{path: path, echo: echo}
	return l, l.open()
}

// Setup dirige tous les messages de l'application vers ce journal.
func (l *File) Setup(level slog.Level) {
	slog.SetDefault(slog.New(slog.NewTextHandler(l, &slog.HandlerOptions{Level: level, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			a.Value = slog.StringValue(a.Value.Time().Format(time.DateTime))
		}
		return a
	}})))
}

func (l *File) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if info, err := f.Stat(); err == nil {
		l.size = info.Size()
	}
	l.file = f
	return nil
}

func (l *File) previous() string { return l.path + ".ancien" }

// Write ajoute une ligne. Une erreur à l'écran est sans conséquence : lancée d'un
// double-clic sous Windows, l'application n'a pas de console.
func (l *File) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.echo != nil {
		_, _ = l.echo.Write(p)
	}
	if l.file == nil {
		return len(p), nil
	}
	if l.size+int64(len(p)) > maxSize {
		_ = l.file.Close()
		_ = os.Rename(l.path, l.previous())
		if err := l.open(); err != nil {
			l.file = nil
			return len(p), nil
		}
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	return n, err
}

// Content renvoie tout le journal conservé.
func (l *File) Content() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	old, _ := os.ReadFile(l.previous())
	raw, err := os.ReadFile(l.path)
	return append(old, raw...), err
}

// Close ferme le fichier.
func (l *File) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
