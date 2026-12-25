package web

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func find(s, pattern string) []string {
	var out []string
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// Chaque étape d'une alerte renvoie à une fiche qui existe vraiment.
func TestFichesDesEtapes(t *testing.T) {
	steps, err := os.ReadFile("../internal/risk/steps.go")
	if err != nil {
		t.Fatal(err)
	}
	guides, err := fs.ReadFile(Files, "js/guides.js")
	if err != nil {
		t.Fatal(err)
	}
	known, used := find(string(guides), `id: '([\w-]+)'`), find(string(steps), `Guide: +"([\w-]+)"`)
	if len(known) == 0 || len(used) == 0 {
		t.Fatalf("aucune fiche trouvée : %d connues, %d utilisées", len(known), len(used))
	}
	for _, id := range used {
		if !slices.Contains(known, id) {
			t.Errorf("la fiche %q n'existe pas dans guides.js", id)
		}
	}
}

// L'interface n'appelle aucun autre serveur : ni police, ni script, ni image.
func TestAucuneRessourceExterne(t *testing.T) {
	err := fs.WalkDir(Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".css") && !strings.HasSuffix(path, ".js") {
			return err
		}
		raw, err := fs.ReadFile(Files, path)
		for _, link := range find(string(raw), `((?:src=|url\(|@import|import |fetch\()["'(]*https?://[^\s"')]+)`) {
			t.Errorf("%s charge une ressource externe : %s", path, link)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
