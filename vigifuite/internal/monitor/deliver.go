package monitor

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"vigifuite/internal/model"
	"vigifuite/internal/notify"
)

// Attente avant chaque nouvel essai d'envoi. Après le dernier, le message est
// abandonné : l'alerte reste visible dans l'interface.
var retries = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour}

// deliver envoie les notifications en attente.
func (e *Engine) deliver(ctx context.Context) {
	now := time.Now().UTC()
	var due []model.Delivery
	e.Store.View(func(st *model.State) {
		for _, d := range st.Outbox {
			if !d.NextTry.After(now) {
				due = append(due, d)
			}
		}
	})
	if len(due) == 0 {
		return
	}
	set := e.Settings()
	active := notify.Enabled(&set)
	for _, d := range due {
		if !slices.Contains(active, d.Channel) {
			e.drop(d) // canal désactivé entre-temps
			continue
		}
		err := e.Sender.Send(ctx, d.Channel, &set, d.Message)
		if ctx.Err() != nil {
			return // arrêt de l'application : l'envoi reprendra au prochain lancement
		}
		e.settle(d, err)
	}
}

// drop retire un message de la file sans l'envoyer.
func (e *Engine) drop(d model.Delivery) {
	if err := e.Store.Update(func(st *model.State) error {
		st.Outbox = slices.DeleteFunc(st.Outbox, func(x model.Delivery) bool { return x.ID == d.ID })
		return nil
	}); err != nil {
		slog.Error("message non retiré de la file", "erreur", err)
	}
}

// settle enregistre le résultat d'un envoi.
func (e *Engine) settle(d model.Delivery, sendErr error) {
	now := time.Now().UTC()
	err := e.Store.Update(func(st *model.State) error {
		if st.Channels == nil {
			st.Channels = map[string]model.Channel{}
		}
		c := st.Channels[d.Channel]
		done := true
		if sendErr == nil {
			c = model.Channel{SentAt: now}
		} else {
			c.Error = sendErr.Error()
			// Une notification du système n'a plus d'intérêt après coup.
			done = notify.Permanent(sendErr) || d.Attempts >= len(retries) || d.Channel == notify.Desktop
		}
		st.Channels[d.Channel] = c
		for i := range st.Outbox {
			if st.Outbox[i].ID != d.ID {
				continue
			}
			if done {
				st.Outbox = slices.Delete(st.Outbox, i, i+1)
			} else {
				st.Outbox[i].NextTry = now.Add(retries[d.Attempts])
				st.Outbox[i].Attempts++
			}
			break
		}
		return nil
	})
	if sendErr != nil {
		slog.Warn("notification non envoyée", "canal", d.Channel, "erreur", sendErr)
	} else if err == nil {
		slog.Info("notification envoyée", "canal", d.Channel)
	}
	if err != nil {
		slog.Error("résultat d'envoi non enregistré", "erreur", err)
	}
}
