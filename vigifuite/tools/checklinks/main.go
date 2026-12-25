// checklinks vérifie que chaque site du complément français existe, ouvre chacun
// de ses liens et signale ce qui a disparu. Lancement, depuis la racine du
// projet : go run ./tools/checklinks
//
// Les autres liens viennent de bases publiques qui ont leurs propres contrôles.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/links"
)

const file = "tools/gencatalog/complement_fr.json"

func main() {
	dead, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "checklinks :", err)
		os.Exit(1)
	}
	if dead > 0 {
		fmt.Fprintf(os.Stderr, "%d site(s) ou page(s) introuvable(s) : corrigez %s puis relancez tools/gencatalog\n", dead, file)
		os.Exit(1)
	}
}

func run() (dead int, err error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	var records []catalog.Record
	if err := json.Unmarshal(raw, &records); err != nil {
		return 0, fmt.Errorf("%s : %w", file, err)
	}
	sites, urls := map[string]string{}, map[string]string{} // domaine ou lien → service
	for _, r := range records {
		for _, d := range r.Domains {
			sites[d] = r.Name
		}
		found := []string{r.Password}
		if r.TwoFA != nil {
			found = append(found, r.TwoFA.URL)
		}
		if r.Deletion != nil {
			found = append(found, r.Deletion.URL)
		}
		for _, u := range found {
			if u != "" {
				urls[u] = r.Name
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if !exists(ctx, "github.com") {
		return 0, errors.New("pas de connexion Internet")
	}
	missing := each(sites, func(d string) (string, string) {
		if exists(ctx, d) || exists(ctx, "www."+d) {
			return links.StatusOK, ""
		}
		return links.StatusDead, "nom inconnu du réseau"
	})[links.StatusDead]
	fmt.Printf("%d sites : %d introuvables\n", len(sites), missing)

	checker := links.NewChecker("VigiFuite/liens", false)
	count := each(urls, func(u string) (string, string) { return checker.Visit(ctx, u) })
	fmt.Printf("%d liens : %d valides, %d non vérifiables par un robot, %d disparus\n", len(urls), count[links.StatusOK], count[links.StatusUnsure], count[links.StatusDead])
	return missing + count[links.StatusDead], nil
}

// each contrôle des adresses, quelques-unes à la fois, affiche celles qui posent
// question avec la réponse obtenue, et compte les résultats.
func each(list map[string]string, check func(string) (status, answer string)) map[string]int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	count := map[string]int{}
	for address, name := range list {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			status, answer := check(address)
			mu.Lock()
			defer mu.Unlock()
			count[status]++
			if status != links.StatusOK {
				fmt.Printf("%-6s %s : %s (%s)\n", status, name, address, answer)
			}
		})
	}
	wg.Wait()
	return count
}

// exists indique si un nom de site est connu du réseau, sans le visiter.
func exists(ctx context.Context, host string) bool {
	_, err := net.DefaultResolver.LookupHost(ctx, host)
	var dns *net.DNSError
	return !errors.As(err, &dns) || !dns.IsNotFound
}
