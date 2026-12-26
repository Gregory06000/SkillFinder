// Package config lit les options de lancement : variables d'environnement et
// arguments de la ligne de commande.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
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
	FixedPort    bool     // port choisi par l'utilisateur : ne pas en essayer d'autres
	AllowedHosts []string // noms acceptés en plus de la machine locale
	Password     string   // mot de passe d'accès à l'interface

	NoBrowser bool
	Managed   bool // lancé par un autre outil (Docker, systemd) qui décide de son arrêt
	Verbose   bool
	Web       string // dossier de l'interface, pour la modifier sans recompiler

	Overrides Overrides
	// Source renvoie l'adresse de remplacement d'une source, ou une chaîne vide.
	Source func(id string) string
}

// secrets liste les variables qui peuvent aussi être lues dans un fichier, grâce
// au suffixe _FILE. C'est la convention des « secrets » Docker.
var secrets = map[string]bool{
	"PASSPHRASE": true, "PASSWORD": true, "HIBP_KEY": true, "DISCORD_WEBHOOK": true, "SLACK_WEBHOOK": true, "TELEGRAM_TOKEN": true, "SMTP_PASSWORD": true,
}

// Load lit l'environnement. lookup est os.Getenv, sauf dans les tests.
func Load(lookup func(string) string) (Config, error) {
	var failed error
	get := func(name string) string {
		v := lookup("VIGIFUITE_" + name)
		if path := lookup("VIGIFUITE_" + name + "_FILE"); v == "" && path != "" && secrets[name] {
			raw, err := os.ReadFile(path)
			if err != nil && failed == nil {
				failed = fmt.Errorf("VIGIFUITE_%s_FILE : le fichier %s est illisible", name, path)
			}
			v = string(raw)
		}
		return strings.TrimSpace(v)
	}
	c := Config{
		Dir: get("DATA"), KeyFile: get("KEY_FILE"), Passphrase: get("PASSPHRASE"),
		Host: get("HOST"), Port: DefaultPort, Password: get("PASSWORD"),
		NoBrowser: truthy(get("NO_BROWSER")), Managed: truthy(get("MANAGED")), Verbose: truthy(get("VERBOSE")), Web: get("WEB"),
		Source: func(id string) string { return get("SOURCE_" + strings.ToUpper(id)) },
	}
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if p := get("PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 65535 {
			return c, fmt.Errorf("VIGIFUITE_PORT : %q n'est pas un numéro de port", p)
		}
		c.Port, c.FixedPort = n, true
	}
	for _, h := range strings.Split(get("ALLOWED_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			c.AllowedHosts = append(c.AllowedHosts, h)
		}
	}
	if c.Dir == "" {
		// Sans dossier personnel, l'utilisateur devra indiquer --data.
		if dir, err := os.UserConfigDir(); err == nil {
			c.Dir = filepath.Join(dir, "VigiFuite")
		}
	}
	var err error
	c.Overrides, err = loadOverrides(get)
	return c, errors.Join(failed, err)
}

// Flags déclare les options de la ligne de commande, qui l'emportent sur
// l'environnement.
func (c *Config) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Dir, "data", c.Dir, "`dossier` où sont enregistrées les données")
	f.StringVar(&c.Host, "host", c.Host, "`adresse` d'écoute de l'interface")
	f.Func("port", fmt.Sprintf("`port` de l'interface (%d par défaut)", c.Port), func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 65535 {
			return errors.New("numéro de port attendu, entre 0 et 65535")
		}
		c.Port, c.FixedPort = n, true
		return nil
	})
	f.BoolVar(&c.NoBrowser, "no-browser", c.NoBrowser, "ne pas ouvrir le navigateur")
	f.BoolVar(&c.NoBrowser, "background", c.NoBrowser, "synonyme de --no-browser, utilisé au démarrage de l'ordinateur")
	f.BoolVar(&c.Verbose, "verbose", c.Verbose, "journal détaillé")
}

// Validate refuse les combinaisons dangereuses.
func (c Config) Validate() error {
	if c.Dir == "" {
		return errors.New("dossier de données introuvable : indiquez-le avec --data ou VIGIFUITE_DATA")
	}
	if c.Password == "" {
		// Dans un conteneur, c'est la publication du port qui décide de l'accès.
		if !loopback(c.Host) && !c.Managed {
			return errors.New("écouter sur " + c.Host + " ouvre l'interface aux autres appareils du réseau : définissez aussi un mot de passe d'accès avec VIGIFUITE_PASSWORD")
		}
		if len(c.AllowedHosts) > 0 {
			return errors.New("VIGIFUITE_ALLOWED_HOSTS ouvre l'interface à d'autres appareils : définissez aussi un mot de passe d'accès avec VIGIFUITE_PASSWORD")
		}
	} else if len([]rune(c.Password)) < 8 {
		return errors.New("VIGIFUITE_PASSWORD doit contenir au moins 8 caractères")
	}
	return nil
}

// Hosts liste les noms sous lesquels l'interface peut être ouverte, en plus de
// ceux de la machine locale. L'adresse d'écoute en fait partie.
func (c Config) Hosts() []string {
	if ip, err := netip.ParseAddr(c.Host); err == nil && ip.IsUnspecified() {
		return c.AllowedHosts
	}
	return append([]string{strings.ToLower(c.Host)}, c.AllowedHosts...)
}

// PhoneAccess indique si l'accès depuis un téléphone se règle dans l'interface. Un
// conteneur, ou un serveur déjà ouvert au réseau, dépend de sa configuration.
func (c Config) PhoneAccess() bool {
	return !c.Managed && c.Password == "" && loopback(c.Host)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// Addr est l'adresse d'écoute pour un port donné.
func (c Config) Addr(port int) string { return net.JoinHostPort(c.Host, strconv.Itoa(port)) }

// URL est l'adresse à ouvrir dans le navigateur de cette machine.
func (c Config) URL(port int) string {
	host := c.Host
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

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
	chat := get("TELEGRAM_CHAT_ID")
	set("TELEGRAM_TOKEN", "telegram", func(s *model.Settings, v string) {
		s.Telegram = model.Telegram{Enabled: chat != "", Token: v, ChatID: chat}
	})
	port, _ := strconv.Atoi(get("SMTP_PORT"))
	mail := model.Mail{Enabled: true, Port: port, Username: get("SMTP_USER"), Password: get("SMTP_PASSWORD"), From: get("SMTP_FROM"), To: get("SMTP_TO")}
	set("SMTP_HOST", "mail", func(s *model.Settings, v string) {
		s.Mail = mail
		s.Mail.Host = v
		_ = s.Validate() // complète le port et l'expéditeur ; une erreur est signalée ci-dessous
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
