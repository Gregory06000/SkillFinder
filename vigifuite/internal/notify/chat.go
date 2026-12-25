package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
	"vigifuite/internal/text"
)

// Couleurs des encadrés Discord.
var colors = map[model.Level]int{
	model.LevelNone: 0x2E7D32, model.LevelModerate: 0xF2C200, model.LevelHigh: 0xE8710A, model.LevelCritical: 0xC62828,
}

func (s *Sender) discord(ctx context.Context, url string, m model.Message) error {
	type embed struct {
		Title       string `json:"title,omitempty"`
		Description string `json:"description"`
		URL         string `json:"url,omitempty"`
		Color       int    `json:"color"`
	}
	var embeds []embed
	for _, it := range m.Items {
		desc := strings.Join(it.Lines, "\n")
		if it.Link != "" {
			desc += "\n[Changer le mot de passe](" + it.Link + ")"
		}
		embeds = append(embeds, embed{Title: text.Truncate(it.Name, 200), Description: text.Truncate(desc, 1000), URL: it.Link, Color: colors[it.Level]})
	}
	if m.Text != "" {
		embeds = append(embeds, embed{Description: m.Text, Color: colors[m.Level]})
	}
	_, err := s.HTTP.Do(ctx, fetch.Request{URL: url, Secret: true, JSON: map[string]any{
		"username": "VigiFuite",
		"content":  badge(m.Level) + " **" + discordEscape(m.Title) + "**",
		"embeds":   embeds,
		// Un nom de service ne doit pas pouvoir notifier tout un serveur.
		"allowed_mentions": map[string]any{"parse": []string{}},
	}})
	return explain("Discord", err)
}

func discordEscape(s string) string {
	return strings.NewReplacer("*", "\\*", "_", "\\_", "`", "\\`", "~", "\\~", "|", "\\|").Replace(s)
}

func (s *Sender) slack(ctx context.Context, url string, m model.Message) error {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	var b strings.Builder
	fmt.Fprintf(&b, "%s *%s*\n", badge(m.Level), esc(m.Title))
	for _, it := range m.Items {
		fmt.Fprintf(&b, "\n%s *%s*\n%s\n", badge(it.Level), esc(it.Name), esc(strings.Join(it.Lines, "\n")))
		if it.Link != "" {
			fmt.Fprintf(&b, "<%s|Changer le mot de passe>\n", strings.NewReplacer(">", "%3E", "|", "%7C").Replace(it.Link))
		}
	}
	b.WriteString("\n" + esc(m.Text))
	_, err := s.HTTP.Do(ctx, fetch.Request{URL: url, Secret: true, JSON: map[string]any{"text": b.String()}})
	return explain("Slack", err)
}

// telegramLimit est la longueur maximale d'un message Telegram.
const telegramLimit = 4096

func (s *Sender) telegram(ctx context.Context, t model.Telegram, m model.Message) error {
	if t.ChatID == "" {
		return fmt.Errorf("%w : aucune conversation Telegram choisie", errRefused)
	}
	esc := html.EscapeString
	out := badge(m.Level) + " <b>" + esc(m.Title) + "</b>\n"
	end := "\n" + esc(m.Text)
	for _, it := range m.Items {
		part := "\n" + badge(it.Level) + " <b>" + esc(it.Name) + "</b>\n" + esc(strings.Join(it.Lines, "\n")) + "\n"
		if it.Link != "" {
			part += `<a href="` + esc(it.Link) + `">Changer le mot de passe</a>` + "\n"
		}
		// Couper au milieu d'une balise ferait refuser tout le message.
		if utf8.RuneCountInString(out+part+end) > telegramLimit {
			break
		}
		out += part
	}
	_, err := s.HTTP.Do(ctx, fetch.Request{URL: s.telegramURL(t.Token, "sendMessage"), Secret: true, JSON: map[string]any{
		"chat_id": t.ChatID, "text": out + end, "parse_mode": "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	}})
	return explain("Telegram", err)
}

func (s *Sender) telegramURL(token, method string) string {
	api := s.TelegramAPI
	if api == "" {
		api = "https://api.telegram.org"
	}
	return api + "/bot" + token + "/" + method
}

// Chat est une conversation Telegram proposée à l'utilisateur.
type Chat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TelegramChats liste les conversations qui ont récemment écrit au bot, pour
// éviter à l'utilisateur de chercher un identifiant.
func (s *Sender) TelegramChats(ctx context.Context, token string) ([]Chat, error) {
	res, err := s.HTTP.Do(ctx, fetch.Request{URL: s.telegramURL(token, "getUpdates"), Secret: true})
	if err != nil {
		return nil, explain("Telegram", err)
	}
	type chat struct {
		ID        json.Number `json:"id"`
		Title     string      `json:"title"`
		FirstName string      `json:"first_name"`
		LastName  string      `json:"last_name"`
	}
	var doc struct {
		Result []struct {
			Message     *struct{ Chat chat } `json:"message"`
			ChannelPost *struct{ Chat chat } `json:"channel_post"`
			MyMember    *struct{ Chat chat } `json:"my_chat_member"`
		} `json:"result"`
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		return nil, errors.New("réponse inattendue de Telegram")
	}
	out := []Chat{}
	seen := map[string]bool{}
	for _, u := range doc.Result {
		for _, m := range []*struct{ Chat chat }{u.Message, u.ChannelPost, u.MyMember} {
			if m == nil || seen[m.Chat.ID.String()] || m.Chat.ID == "" {
				continue
			}
			seen[m.Chat.ID.String()] = true
			name := m.Chat.Title
			if name == "" {
				name = strings.TrimSpace(m.Chat.FirstName + " " + m.Chat.LastName)
			}
			out = append(out, Chat{ID: m.Chat.ID.String(), Name: text.Truncate(name, 80)})
		}
	}
	return out, nil
}

// explain remplace les codes techniques par une cause compréhensible.
func explain(name string, err error) error {
	var fe *fetch.Error
	if !errors.As(err, &fe) {
		return err
	}
	why := ""
	switch fe.Status {
	case 401, 403, 404, 410:
		why = "l'adresse ou le jeton n'est plus valable"
		if name == "Telegram" && fe.Status == 403 {
			why = "le bot n'a pas le droit d'écrire dans cette conversation : envoyez-lui d'abord un message"
		}
	case 400:
		why = "le message a été refusé"
		if name == "Telegram" {
			why = "conversation introuvable : vérifiez l'identifiant et envoyez d'abord un message au bot"
		}
	case 429:
		why = "trop de messages, nouvel essai plus tard"
	default:
		why = fmt.Sprintf("service momentanément indisponible (code %d)", fe.Status)
	}
	return &sendError{fmt.Sprintf("%s : %s", name, why), err}
}

type sendError struct {
	message string
	cause   error
}

func (e *sendError) Error() string { return e.message }
func (e *sendError) Unwrap() error { return e.cause }
