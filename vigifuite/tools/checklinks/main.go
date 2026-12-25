// checklinks ouvre chaque lien du complément français et signale les pages
// disparues. Lancement, depuis la racine du projet : go run ./tools/checklinks
//
// Les autres liens viennent de bases publiques qui ont leurs propres contrôles.
package main

import (
	"context"
	"encoding/json"
	"fmt"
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
		fmt.Fprintf(os.Stderr, "%d page(s) disparue(s) : corrigez %s puis relancez tools/gencatalog\n", dead, file)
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
	urls := map[string]string{} // lien → service
	for _, r := range records {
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
	checker := links.NewChecker("VigiFuite/liens", false)
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	count := map[string]int{}
	for u, name := range urls {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			res := checker.Check(ctx, u)
			mu.Lock()
			defer mu.Unlock()
			count[res.Status]++
			if res.Status != links.StatusOK {
				fmt.Printf("%-6s %s : %s\n", res.Status, name, u)
			}
		})
	}
	wg.Wait()
	fmt.Printf("%d liens : %d valides, %d non vérifiables par un robot, %d disparus\n", len(urls), count[links.StatusOK], count[links.StatusUnsure], count[links.StatusDead])
	return count[links.StatusDead], nil
}
