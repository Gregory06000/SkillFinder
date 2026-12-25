package model

import (
	"errors"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
)

// Limites du réglage de l'intervalle de vérification, en minutes.
const (
	MinInterval     = 30
	MaxInterval     = 24 * 60
	DefaultInterval = 60
)

// Settings contient les réglages de l'utilisateur, secrets compris. Cette
// structure ne doit jamais être envoyée telle quelle à l'interface.
type Settings struct {
	Paused        bool     `json:"paused,omitempty"`
	Interval      int      `json:"interval"`                // minutes
	SourcesOff    []string `json:"sourcesOff,omitempty"`    // sources désactivées
	NotifyFrom    Level    `json:"notifyFrom"`              // gravité minimale pour notifier
	ConfirmedOnly bool     `json:"confirmedOnly,omitempty"` // ne pas notifier les fuites non confirmées
	Discreet      bool     `json:"discreet,omitempty"`      // ne pas nommer les services dans les messages externes
	Desktop       bool     `json:"desktop"`
	Discord       Webhook  `json:"discord,omitzero"`
	Slack         Webhook  `json:"slack,omitzero"`
	Telegram      Telegram `json:"telegram,omitzero"`
	Mail          Mail     `json:"mail,omitzero"`
	HIBPKey       string   `json:"hibpKey,omitempty"`
	// SendEmails autorise l'envoi des adresses complètes à Have I Been Pwned
	// quand l'abonnement ne permet pas la recherche anonyme (k-anonymat).
	SendEmails bool `json:"sendEmails,omitempty"`
	Welcomed   bool `json:"welcomed,omitempty"` // l'écran d'accueil a été vu
}

// Webhook décrit un canal Discord ou Slack.
type Webhook struct {
	Enabled bool   `json:"enabled,omitempty"`
	URL     string `json:"url,omitempty"`
}

// Telegram décrit un canal Telegram.
type Telegram struct {
	Enabled bool   `json:"enabled,omitempty"`
	Token   string `json:"token,omitempty"`
	ChatID  string `json:"chatId,omitempty"`
}

// Mail décrit l'envoi par e-mail (SMTP).
type Mail struct {
	Enabled  bool   `json:"enabled,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
}

// DefaultSettings renvoie les réglages d'une première installation.
func DefaultSettings() Settings {
	return Settings{Interval: DefaultInterval, NotifyFrom: LevelModerate, Desktop: true}
}

// SourceEnabled indique si une source est active.
func (s *Settings) SourceEnabled(id string) bool {
	for _, off := range s.SourcesOff {
		if off == id {
			return false
		}
	}
	return true
}

var (
	telegramToken = regexp.MustCompile(`^\d{5,20}:[A-Za-z0-9_-]{20,100}$`)
	telegramChat  = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z0-9_]{4,64})$`)
	hibpKey       = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
)

// Validate nettoie les réglages et signale la première erreur, en termes
// compréhensibles par l'utilisateur.
func (s *Settings) Validate() error {
	s.Interval = min(max(s.Interval, MinInterval), MaxInterval)
	s.NotifyFrom = min(max(s.NotifyFrom, LevelModerate), LevelCritical)

	for _, p := range []*string{&s.Discord.URL, &s.Slack.URL, &s.Telegram.Token, &s.Telegram.ChatID,
		&s.Mail.Host, &s.Mail.Username, &s.Mail.From, &s.Mail.To, &s.HIBPKey} {
		*p = strings.TrimSpace(*p)
	}
	if err := checkWebhook("Discord", s.Discord, []string{"discord.com", "discordapp.com", "ptb.discord.com", "canary.discord.com"}, "/api/webhooks/"); err != nil {
		return err
	}
	if err := checkWebhook("Slack", s.Slack, []string{"hooks.slack.com", "hooks.slack-gov.com"}, "/"); err != nil {
		return err
	}
	if s.Telegram.Token != "" && !telegramToken.MatchString(s.Telegram.Token) {
		return errors.New("le jeton Telegram n'est pas valide (il ressemble à 123456789:AAE…, donné par @BotFather)")
	}
	if s.Telegram.ChatID != "" && !telegramChat.MatchString(s.Telegram.ChatID) {
		return errors.New("l'identifiant de conversation Telegram n'est pas valide")
	}
	if s.Telegram.Enabled && s.Telegram.Token == "" {
		return errors.New("indiquez le jeton du bot Telegram avant d'activer ce canal")
	}
	if err := s.Mail.validate(); err != nil {
		return err
	}
	if s.HIBPKey != "" && !hibpKey.MatchString(s.HIBPKey) {
		return errors.New("la clé Have I Been Pwned n'est pas valide (copiez-la telle qu'elle apparaît sur haveibeenpwned.com)")
	}
	return nil
}

func checkWebhook(name string, w Webhook, hosts []string, path string) error {
	if w.URL == "" {
		if w.Enabled {
			return errors.New("indiquez l'adresse du webhook " + name + " avant d'activer ce canal")
		}
		return nil
	}
	u, err := url.Parse(w.URL)
	if err == nil && u.Scheme == "https" && u.User == nil && strings.HasPrefix(u.Path, path) {
		for _, h := range hosts {
			if u.Host == h {
				return nil
			}
		}
	}
	return errors.New("l'adresse du webhook " + name + " n'est pas valide (elle commence par https://" + hosts[0] + path + ")")
}

func (m *Mail) validate() error {
	if m.Port == 0 {
		m.Port = 587
	}
	if m.Port < 1 || m.Port > 65535 {
		return errors.New("le port du serveur d'envoi n'est pas valide")
	}
	if strings.ContainsAny(m.Host, " /:\r\n") {
		return errors.New("le nom du serveur d'envoi n'est pas valide (exemple : smtp.exemple.fr)")
	}
	for _, p := range []*string{&m.From, &m.To} {
		if *p == "" {
			continue
		}
		addr, err := CleanEmail(*p)
		if err != nil {
			return err
		}
		*p = addr
	}
	if m.Enabled && (m.Host == "" || m.To == "") {
		return errors.New("indiquez le serveur d'envoi et l'adresse de destination avant d'activer les e-mails")
	}
	if m.From == "" {
		m.From = m.To
	}
	return nil
}

// CleanEmail valide une adresse e-mail et la met sous sa forme habituelle.
func CleanEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw || len(raw) > 254 {
		return "", errors.New("cette adresse e-mail n'est pas valide")
	}
	local, host, _ := strings.Cut(raw, "@")
	if local == "" || !strings.Contains(host, ".") {
		return "", errors.New("cette adresse e-mail n'est pas valide")
	}
	return local + "@" + strings.ToLower(host), nil
}
