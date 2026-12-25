// Commande gencatalog : construit le catalogue de liens embarqué dans
// l'exécutable à partir de copies locales des bases publiques.
//
//	git clone --depth 1 https://github.com/jdm-contrib/jdm
//	git clone --depth 1 https://github.com/2factorauth/twofactorauth
//	git clone --depth 1 https://github.com/apple/password-manager-resources
//	go run ./tools/gencatalog -jdm ./jdm -tfa ./twofactorauth -apple ./password-manager-resources
package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/text"
)

//go:embed complement_fr.json
var complement []byte

func main() {
	log.SetFlags(0)
	jdm := flag.String("jdm", "", "copie locale de jdm-contrib/jdm")
	tfa := flag.String("tfa", "", "copie locale de 2factorauth/twofactorauth")
	apple := flag.String("apple", "", "copie locale de apple/password-manager-resources")
	out := flag.String("out", "internal/catalog/data/catalog.json.gz", "fichier produit")
	flag.Parse()
	if *jdm == "" || *tfa == "" || *apple == "" {
		flag.Usage()
		os.Exit(2)
	}

	ds := catalog.Dataset{Generated: time.Now().UTC().Format(time.DateOnly)}

	fr := must(readComplement())
	jdmRecords := must(readJDM(filepath.Join(*jdm, "_data", "sites.json")))
	tfaRecords := must(readTFA(filepath.Join(*tfa, "entries")))
	ds.Passwords = must(readApple(filepath.Join(*apple, "quirks", "change-password-URLs.json")))
	ds.Records = append(append(fr, tfaRecords...), jdmRecords...)

	ds.Origins = []catalog.Origin{
		{ID: "jdm", Name: "JustDeleteMe", URL: "https://justdeleteme.xyz/fr", Licence: "MIT", Count: len(jdmRecords)},
		{ID: "tfa", Name: "2FA Directory", URL: "https://2fa.directory/fr/", Licence: "MIT", Count: len(tfaRecords)},
		{ID: "apple", Name: "Apple Password Manager Resources", URL: "https://github.com/apple/password-manager-resources", Licence: "MIT", Count: len(ds.Passwords)},
		{ID: catalog.Complement, Name: "Complément français VigiFuite", Licence: "MIT", Date: ds.Generated, Count: len(fr)},
	}
	for i, dir := range []string{*jdm, *tfa, *apple} {
		ds.Origins[i].Version, ds.Origins[i].Date = gitVersion(dir)
	}

	raw := must(json.Marshal(ds))
	var buf bytes.Buffer
	zw := must(gzip.NewWriterLevel(&buf, gzip.BestCompression))
	must(zw.Write(raw))
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s : %d fiches, %d liens de mot de passe, %d Ko\n", *out, len(ds.Records), len(ds.Passwords), buf.Len()/1024)
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

func gitVersion(dir string) (version, date string) {
	b, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%h %cs").Output()
	if err != nil {
		log.Fatalf("version de %s illisible : %v", dir, err)
	}
	version, date, _ = strings.Cut(strings.TrimSpace(string(b)), " ")
	return version, date
}

func readComplement() ([]catalog.Record, error) {
	var recs []catalog.Record
	if err := json.Unmarshal(complement, &recs); err != nil {
		return nil, fmt.Errorf("complement_fr.json : %w", err)
	}
	for i := range recs {
		recs[i].Origin = catalog.Complement
		recs[i].Popular = true
	}
	return recs, nil
}

// readJDM lit la base JustDeleteMe.
func readJDM(path string) ([]catalog.Record, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sites []struct {
		Name       string   `json:"name"`
		Meta       string   `json:"meta"`
		URL        string   `json:"url"`
		URLFr      string   `json:"url_fr"`
		Difficulty string   `json:"difficulty"`
		Notes      string   `json:"notes"`
		NotesFr    string   `json:"notes_fr"`
		Email      string   `json:"email"`
		Domains    []string `json:"domains"`
	}
	if err := json.Unmarshal(b, &sites); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	var recs []catalog.Record
	for _, s := range sites {
		link := s.URL
		if s.URLFr != "" {
			link = s.URLFr
		}
		if !webURL(link) || len(s.Domains) == 0 {
			continue
		}
		del := &catalog.Deletion{URL: link, Difficulty: s.Difficulty, Email: s.Email}
		if s.NotesFr != "" {
			del.Note, del.NoteLang = cleanNote(s.NotesFr), "fr"
		} else if s.Notes != "" {
			del.Note, del.NoteLang = cleanNote(s.Notes), "en"
		}
		recs = append(recs, catalog.Record{
			Origin: "jdm", Name: s.Name, Popular: s.Meta == "popular",
			Domains: orderDomains(s.Name, s.Domains, ""), Deletion: del,
		})
	}
	return recs, nil
}

var regionSuffix = regexp.MustCompile(`\s*\[[A-Z]{2}\]$`)

// readTFA lit les fiches de 2FA Directory.
func readTFA(dir string) ([]catalog.Record, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("aucune fiche dans %s (%v)", dir, err)
	}
	sort.Strings(files)
	var recs []catalog.Record
	known := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var doc map[string]struct {
			Domain        string   `json:"domain"`
			More          []string `json:"additional-domains"`
			Methods       []string `json:"tfa"`
			Documentation string   `json:"documentation"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, fmt.Errorf("%s : %w", f, err)
		}
		for name, e := range doc {
			t := &catalog.TwoFA{Methods: e.Methods}
			if webURL(e.Documentation) {
				t.URL = e.Documentation
			}
			domains := append([]string{e.Domain}, e.More...)
			for _, d := range domains {
				known[d] = true
			}
			recs = append(recs, catalog.Record{
				Origin: "tfa", Name: regionSuffix.ReplaceAllString(name, ""), TwoFA: t,
				Domains: orderDomains(name, domains, e.Domain),
			})
		}
	}
	// Certaines fiches portent sur un sous-domaine technique (store.steampowered.com,
	// accounts.nintendo.com) : on y rattache aussi le domaine principal.
	for i, r := range recs {
		for _, d := range r.Domains {
			sub, parent, _ := strings.Cut(d, ".")
			if technicalLabels[sub] && strings.Contains(parent, ".") && !known[parent] {
				known[parent] = true
				recs[i].Domains = append([]string{parent}, recs[i].Domains...)
				break
			}
		}
	}
	return recs, nil
}

var technicalLabels = map[string]bool{
	"accounts": true, "app": true, "appleid": true, "auth": true, "home": true, "id": true,
	"login": true, "my": true, "secure": true, "store": true, "web": true, "www": true,
}

func readApple(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var all map[string]string
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	for d, u := range all {
		if !webURL(u) {
			delete(all, d)
		}
	}
	return all, nil
}

func webURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// orderDomains place en tête le domaine le plus parlant pour un public
// francophone : celui qui porte le nom du service, en .fr ou .com de préférence.
func orderDomains(name string, domains []string, main string) []string {
	compact := strings.Join(strings.FieldsFunc(text.Fold(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), "")
	score := func(d string) float64 {
		labels := strings.Split(d, ".")
		s := -float64(len(d)) / 100
		base := strings.ReplaceAll(labels[max(0, len(labels)-2)], "-", "")
		switch {
		case base == compact:
			s += 10
		case strings.HasPrefix(base, compact) || strings.HasPrefix(compact, base):
			s += 4
		}
		switch labels[len(labels)-1] {
		case "fr":
			s += 3
		case "com":
			s += 2
		}
		s -= 3 * float64(len(labels)-2)
		if d == main {
			s++
		}
		return s
	}
	out := append([]string(nil), domains...)
	for i := range out {
		out[i] = strings.ToLower(strings.TrimSpace(out[i]))
	}
	sort.SliceStable(out, func(i, j int) bool { return score(out[i]) > score(out[j]) })
	return out
}

var markdownLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)

// cleanNote convertit une note (Markdown et HTML mêlés) en texte simple.
func cleanNote(s string) string {
	s = markdownLink.ReplaceAllStringFunc(s, func(m string) string {
		p := markdownLink.FindStringSubmatch(m)
		if p[1] == p[2] || !webURL(p[2]) {
			return p[1]
		}
		return p[1] + " (" + p[2] + ")"
	})
	s = strings.NewReplacer("**", "", "`", "").Replace(s)
	return text.Truncate(text.OneLine(text.Plain(s)), 900)
}
