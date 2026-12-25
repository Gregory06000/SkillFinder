package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"vigifuite/internal/config"
	"vigifuite/internal/fetch"
	"vigifuite/internal/risk"
	"vigifuite/internal/sources"
	"vigifuite/internal/text"
)

// checkSources interroge réellement chaque source et montre ce que VigiFuite en
// comprend. Elle sert à diagnostiquer une panne et à détecter, dans l'intégration
// continue, un site qui a changé de format.
func checkSources(ctx context.Context, conf config.Config, out io.Writer) error {
	slog.SetDefault(slog.New(slog.DiscardHandler)) // les erreurs figurent dans le compte rendu
	// Dossier à part : l'essai ne touche pas au cache de l'application.
	dir, err := os.MkdirTemp("", "vigifuite-sources")
	if err != nil {
		// L'image Docker n'a pas de dossier temporaire, seulement celui des données.
		dir, err = os.MkdirTemp(conf.Dir, "essai-")
	}
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	m, err := sources.NewManager(dir, fetch.New(agent(), fetch.DefaultGap), sources.All(conf.Source))
	if err != nil {
		return err
	}
	all := func(string) bool { return true }
	m.Refresh(ctx, all, false)

	broken := 0
	for _, s := range m.Status(all) {
		list := m.Incidents(func(id string) bool { return id == s.ID })
		problem := s.Error
		if problem == "" && len(list) == 0 {
			problem = "aucune entrée reconnue"
		}
		if problem != "" {
			broken++
			fmt.Fprintf(out, "✗ %s : %s\n", s.Name, problem)
			continue
		}
		dated, detailed := 0, 0
		last := list[0]
		for _, in := range list {
			if !in.Published.IsZero() {
				dated++
			}
			if len(in.Data) > 0 {
				detailed++
			}
			if in.Published.After(last.Published) {
				last = in
			}
		}
		fmt.Fprintf(out, "✓ %s : %d entrées, %d datées, %d avec le détail des données\n", s.Name, len(list), dated, detailed)
		when := "date d'ajout inconnue"
		if !last.Published.IsZero() {
			when = last.Published.Format(time.DateOnly)
		}
		fmt.Fprintf(out, "    la plus récente : %s (%s), gravité %s\n    %s\n", text.Truncate(last.Title, 100), when, risk.Level(last.Data).Label(), last.URL)
	}
	if broken > 0 {
		return fmt.Errorf("%d source(s) en erreur", broken)
	}
	return nil
}
