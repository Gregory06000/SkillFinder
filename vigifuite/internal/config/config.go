// Package config lit les options de lancement : variables d'environnement et
// arguments de la ligne de commande.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"vigifuite/internal/model"
)

// DefaultPort est le port de l'interface.
const DefaultPort = 8787

// Config réunit les options de lancement.
type Config struct {
	Dir        string // dossier de données
	KeyFile    string
	Passphrase string

	Host         string
	Port         int
	AllowedHosts []string // noms acceptés en plus de la machine locale
	Password     string   // mot de passe d'accès à l'interface
	NoBrowser    bool

	Overrides Overrides
	// Source renvoie l'adresse de remplacement d'une source, ou une chaîne vide.
	Source func(id string) string
}

// Load lit l'environnement. lookup est os.Getenv, sauf dans les tests.
func Load(lookup func(string) string) (Config, error) {
	get := func(name string) string { return strings.TrimSpace(lookup("VIGIFUITE_" + name)) }
	c := Config{
		Dir: get("DATA"), KeyFile: get("KEY_FILE"), Passphrase: lookup("VIGIFUITE_PASSPHRASE"),
		Host: get("HOST"), Port: DefaultPort, Password: lookup("VIGIFUITE_PASSWORD"),
		NoBrowser: truthy(get("NO_BROWSER")),
		Source:    func(id string) string { return get("SOURCE_" + strings.ToUpper(id)) },
	}
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if p := get("PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 65535 {
			return c, fmt.Errorf("VIGIFUITE_PORT : %q n'est pas un numéro de port", p)
		}
		c.Port = n
	}
	for _, h := range strings.Split(get("ALLOWED_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			c.AllowedHosts = append(c.AllowedHosts, h)
		}
	}
	if c.Dir == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return c, errors.New("dossier de données introuvable : indiquez-le avec VIGIFUITE_DATA")
		}
		c.Dir = filepath.Join(dir, "VigiFuite")
	}
	var err error
	c.Overrides, err = loadOverrides(get)
	return c, err
}

// Validate refuse les combinaisons dangereuses.
func (c Config) Validate() error {
	if len(c.AllowedHosts) > 0 && c.Password == "" {
		return errors.New("VIGIFUITE_ALLOWED_HOSTS ouvre l'interface à d'autres appareils : définissez aussi un mot de passe d'accès avec VIGIFUITE_PASSWORD")
	}
	if c.Password != "" && len([]rune(c.Password)) < 8 {
		return errors.New("VIGIFUITE_PASSWORD doit contenir au moins 8 caractères")
	}
	return nil
}

// Addr est l'adresse d'écoute.
func (c Config) Addr() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes", "oui", "on":
		return true
	}
	return false
}

// Overrides contient les réglages fixés par l'environnement. Ils l'emportent sur
// ceux de l'interface et ne sont jamais écrits sur le disque.
type Overrides struct {
	apply  []func(*model.Settings)
	Locked []string // noms des réglages concernés, pour l'interface
}

// Apply renvoie les réglages effectifs.
func (o Overrides) Apply(s model.Settings) model.Settings {
	for _, f := range o.apply {
		f(&s)
	}
	return s
}

func loadOverrides(get func(string) string) (Overrides, error) {
	var o Overrides
	set := func(name, setting string, f func(*model.Settings, string)) {
		if v := get(name); v != "" {
			o.apply = append(o.apply, func(s *model.Settings) { f(s, v) })
			o.Locked = append(o.Locked, setting)
		}
	}
	set("HIBP_KEY", "hibpKey", func(s *model.Settings, v string) { s.HIBPKey = v })
	set("DISCORD_WEBHOOK", "discord", func(s *model.Settings, v string) { s.Discord = model.Webhook{Enabled: true, URL: v} })
	set("SLACK_WEBHOOK", "slack", func(s *model.Settings, v string) { s.Slack = model.Webhook{Enabled: true, URL: v} })
	set("TELEGRAM_TOKEN", "telegram", func(s *model.Settings, v string) {
		s.Telegram = model.Telegram{Enabled: get("TELEGRAM_CHAT_ID") != "", Token: v, ChatID: get("TELEGRAM_CHAT_ID")}
	})
	set("SMTP_HOST", "mail", func(s *model.Settings, v string) {
		port, _ := strconv.Atoi(get("SMTP_PORT"))
		s.Mail = model.Mail{Enabled: true, Host: v, Port: port, Username: get("SMTP_USER"), Password: get("SMTP_PASSWORD"), From: get("SMTP_FROM"), To: get("SMTP_TO")}
		_ = s.Validate() // complète le port et l'expéditeur ; l'erreur éventuelle est signalée ci-dessous
	})
	if len(o.apply) == 0 {
		return o, nil
	}
	check := o.Apply(model.DefaultSettings())
	if err := check.Validate(); err != nil {
		return o, fmt.Errorf("variables d'environnement : %w", err)
	}
	return o, nil
}
