// Package notify prévient l'utilisateur d'une nouvelle fuite : notification du
// système, Discord, Slack, Telegram ou e-mail.
package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
	"vigifuite/internal/risk"
	"vigifuite/internal/text"
)

// Canaux disponibles.
const (
	Desktop  = "desktop"
	Discord  = "discord"
	Slack    = "slack"
	Telegram = "telegram"
	Mail     = "mail"
)

// maxItems limite le nombre de fuites détaillées dans un même message.
const maxItems = 8

// Names donne le nom affiché de chaque canal.
var Names = map[string]string{
	Desktop: "Notification du système", Discord: "Discord", Slack: "Slack", Telegram: "Telegram", Mail: "E-mail",
}

// Enabled liste les canaux activés par l'utilisateur.
func Enabled(s *model.Settings) []string {
	var out []string
	for _, c := range []struct {
		id string
		on bool
	}{
		{Desktop, s.Desktop && DesktopAvailable()},
		{Discord, s.Discord.Enabled},
		{Slack, s.Slack.Enabled},
		{Telegram, s.Telegram.Enabled},
		{Mail, s.Mail.Enabled},
	} {
		if c.on {
			out = append(out, c.id)
		}
	}
	return out
}

// Compose prépare un seul message pour un groupe d'alertes. Les adresses e-mail
// de l'utilisateur n'y figurent jamais. link renvoie la page de changement de mot
// de passe d'un service, si elle est connue.
func Compose(list []model.Alert, discreet bool, link func(model.Alert) string) model.Message {
	m := model.Message{Title: "Fuite de données"}
	if len(list) > 1 {
		m.Title = fmt.Sprintf("%d fuites de données", len(list))
	}
	for i := range list {
		m.Level = max(m.Level, risk.AlertLevel(&list[i]))
	}
	if discreet {
		m.Text = "Un service que vous surveillez est touché. Ouvrez VigiFuite pour savoir lequel et quoi faire."
		if len(list) > 1 {
			m.Text = "Des services que vous surveillez sont touchés. Ouvrez VigiFuite pour savoir lesquels et quoi faire."
		}
		return m
	}
	if len(list) == 1 {
		m.Title += " : " + list[0].Subject
	}
	for i := range list {
		if i == maxItems {
			m.Text = fmt.Sprintf("Et %d autres, à voir dans VigiFuite.", len(list)-maxItems)
			return m
		}
		m.Items = append(m.Items, describe(&list[i], link(list[i])))
	}
	m.Text = "Ouvrez VigiFuite pour suivre les étapes à faire."
	return m
}

func describe(a *model.Alert, link string) model.MessageItem {
	level := risk.AlertLevel(a)
	var data []string
	for _, c := range risk.Describe(risk.Data(a)) {
		data = append(data, strings.ToLower(c.Label[:1])+c.Label[1:])
	}
	what := "Données touchées : encore inconnues."
	if n := len(data); n > 0 {
		if n > 6 {
			data = append(data[:6], fmt.Sprintf("et %d autres types", n-6))
		}
		what = "Données touchées : " + strings.Join(data, ", ") + "."
	}
	detail := fmt.Sprintf("Gravité %s, fuite %s.", level.Label(), a.Trust().Label())
	for _, r := range a.Reports {
		if !r.Date.IsZero() {
			detail += " Elle date du " + text.Date(r.Date) + "."
			break
		}
	}
	return model.MessageItem{Name: a.Subject, Level: level, Lines: []string{what, detail}, Link: link}
}

// TestMessage est envoyé quand l'utilisateur essaie un canal.
func TestMessage() model.Message {
	return model.Message{
		Title: "Essai de VigiFuite",
		Text:  "Ce canal fonctionne. Vous serez prévenu ici dès qu'une fuite touchera l'un de vos services.",
	}
}

// Sender envoie les messages.
type Sender struct {
	HTTP        *fetch.Client
	TelegramAPI string // vide : adresse officielle
	AppURL      string // adresse de l'interface, ouverte au clic sur une notification
}

// Send envoie un message sur un canal.
func (s *Sender) Send(ctx context.Context, channel string, set *model.Settings, m model.Message) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	switch channel {
	case Desktop:
		return s.sendDesktop(ctx, m)
	case Discord:
		return s.discord(ctx, set.Discord.URL, m)
	case Slack:
		return s.slack(ctx, set.Slack.URL, m)
	case Telegram:
		return s.telegram(ctx, set.Telegram, m)
	case Mail:
		return sendMail(ctx, set.Mail, m)
	}
	return errors.New("canal inconnu : " + channel)
}

// Permanent indique qu'un nouvel essai ne servirait à rien : webhook supprimé,
// jeton refusé, adresse rejetée.
func Permanent(err error) bool {
	var fe *fetch.Error
	if errors.As(err, &fe) {
		return fe.Status/100 == 4 && fe.Status != 408 && fe.Status != 429
	}
	return errors.Is(err, errRefused)
}

var errRefused = errors.New("refusé")

// refused crée une erreur définitive.
func refused(message string) error { return &sendError{message, errRefused} }

// Plain écrit un message en texte simple.
func Plain(m model.Message) string {
	var b strings.Builder
	for _, it := range m.Items {
		fmt.Fprintf(&b, "%s %s\n", badge(it.Level), it.Name)
		for _, l := range it.Lines {
			b.WriteString(l + "\n")
		}
		if it.Link != "" {
			b.WriteString("Changer le mot de passe : " + it.Link + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(m.Text)
	return b.String()
}

func badge(l model.Level) string {
	switch l {
	case model.LevelCritical:
		return "🔴"
	case model.LevelHigh:
		return "🟠"
	case model.LevelModerate:
		return "🟡"
	}
	return "🟢"
}
