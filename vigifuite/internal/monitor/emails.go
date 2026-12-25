package monitor

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"vigifuite/internal/fetch"
	"vigifuite/internal/hibp"
	"vigifuite/internal/model"
)

const (
	planTTL     = 24 * time.Hour     // durée de validité des informations d'abonnement
	emailTTL    = 7 * 24 * time.Hour // une adresse est revérifiée au moins chaque semaine
	retryEmails = time.Hour          // délai après une erreur
)

type cachedPlan struct {
	key  string
	plan hibp.Plan
	at   time.Time
}

// checkEmails recherche les adresses de l'utilisateur dans les fuites connues de
// Have I Been Pwned. Sans clé, elle ne fait rien.
func (e *Engine) checkEmails(ctx context.Context, set model.Settings) {
	if set.HIBPKey == "" {
		return
	}
	e.mu.Lock()
	stamp := e.known.stamp
	e.mu.Unlock()

	var todo []string
	e.Store.View(func(st *model.State) {
		seen := map[string]bool{"": true}
		for _, s := range st.Services {
			key := model.EmailKey(s.Email)
			if seen[key] {
				continue
			}
			seen[key] = true
			c, done := st.Emails[key]
			age := time.Since(c.CheckedAt)
			switch {
			case !done, c.Error != "" && age > retryEmails, c.Error == "" && (c.Catalog != stamp || age > emailTTL):
				todo = append(todo, key)
			}
		}
	})
	if len(todo) == 0 {
		return
	}
	plan, err := e.Plan(ctx, set.HIBPKey)
	if err != nil {
		return // déjà signalé dans l'interface par Plan
	}
	if !plan.Anonymous && !set.SendEmails {
		return // l'interface explique comment donner son accord
	}

	for _, email := range todo {
		names, err := e.HIBP.Breaches(ctx, set.HIBPKey, plan, email, set.SendEmails)
		if ctx.Err() != nil {
			return
		}
		// L'adresse n'est jamais écrite dans les journaux.
		if err != nil {
			slog.Warn("recherche d'une adresse impossible", "erreur", err)
		}
		var fe *fetch.Error
		if errors.As(err, &fe) && fe.Status == http.StatusTooManyRequests {
			return // les adresses restantes attendront le prochain tour
		}
		saveErr := e.Store.Update(func(st *model.State) error {
			if !st.Uses(email) {
				return nil // retirée par l'utilisateur pendant la recherche
			}
			if st.Emails == nil {
				st.Emails = map[string]model.EmailCheck{}
			}
			c := model.EmailCheck{CheckedAt: time.Now().UTC(), Catalog: stamp, Breaches: names}
			if err != nil { // on garde le dernier résultat connu
				c = st.Emails[email]
				c.CheckedAt, c.Error = time.Now().UTC(), err.Error()
			}
			st.Emails[email] = c
			return nil
		})
		if saveErr != nil {
			slog.Error("résultat non enregistré", "erreur", saveErr)
		}
		if errors.Is(err, hibp.ErrKey) {
			return
		}
	}
}

// Plan renvoie l'abonnement attaché à une clé et met à jour ce qu'en montre
// l'interface.
func (e *Engine) Plan(ctx context.Context, key string) (hibp.Plan, error) {
	e.mu.Lock()
	c := e.plan
	e.mu.Unlock()
	if c.key == key && time.Since(c.at) < planTTL {
		return c.plan, nil
	}
	plan, err := e.HIBP.Plan(ctx, key)
	if ctx.Err() != nil {
		return plan, ctx.Err()
	}
	if err == nil {
		e.mu.Lock()
		e.plan = cachedPlan{key, plan, time.Now()}
		e.mu.Unlock()
	} else {
		slog.Warn("abonnement Have I Been Pwned non vérifié", "erreur", err)
	}
	saveErr := e.Store.Update(func(st *model.State) error {
		if err != nil {
			st.Account.Error = err.Error()
		} else {
			st.Account = model.Account{Plan: plan.Name, RPM: plan.RPM, Anonymous: plan.Anonymous}
		}
		st.Account.CheckedAt = time.Now().UTC()
		return nil
	})
	return plan, errors.Join(err, saveErr)
}
