// VigiFuite surveille les fuites de données qui touchent les services de
// l'utilisateur, et l'aide à réagir. Tout fonctionne sur sa machine.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/config"
	"vigifuite/internal/desktop"
	"vigifuite/internal/fetch"
	"vigifuite/internal/hibp"
	"vigifuite/internal/links"
	"vigifuite/internal/logs"
	"vigifuite/internal/monitor"
	"vigifuite/internal/notify"
	"vigifuite/internal/server"
	"vigifuite/internal/sources"
	"vigifuite/internal/store"
	"vigifuite/internal/vault"
	"vigifuite/web"
)

// version est remplacée lors de la publication (-ldflags "-X main.version=…").
var version = "dev"

const usage = `VigiFuite surveille les fuites de données qui touchent vos services.

Utilisation : vigifuite [options]
              vigifuite sources       interroge chaque source et affiche le résultat
              vigifuite healthcheck   vérifie que l'application fonctionne
              vigifuite version

Options :
`

func main() {
	desktop.Console()
	if desktop.Detach() {
		return
	}
	err := run(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "VigiFuite :", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	conf, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	command := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	f := flag.NewFlagSet("vigifuite", flag.ContinueOnError)
	conf.Flags(f)
	show := f.Bool("version", false, "affiche la version")
	f.Usage = func() {
		fmt.Fprint(f.Output(), usage)
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errors.New("option inconnue ou incomplète (voir ci-dessus)")
	}
	if *show {
		command = "version"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch command {
	case "":
		return launch(ctx, conf)
	case "version":
		fmt.Println("VigiFuite", versionName())
		return nil
	case "healthcheck":
		return healthy(ctx, conf.URL(conf.Port))
	case "sources":
		return checkSources(ctx, conf, os.Stdout)
	}
	return fmt.Errorf("commande inconnue : %s (voir vigifuite --help)", command)
}

func versionName() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return version
}

// agent identifie l'application auprès des sites interrogés, jamais l'utilisateur.
func agent() string { return "VigiFuite/" + versionName() }

// launch démarre l'application et ne rend la main qu'à son arrêt.
func launch(ctx context.Context, conf config.Config) (err error) {
	defer func() {
		// Lancée d'un double-clic, l'application n'a pas d'autre moyen de se faire entendre.
		if err != nil && !conf.Managed && !conf.NoBrowser {
			desktop.Alert(err.Error())
		}
	}()
	if err := conf.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(conf.Dir, 0o700); err != nil {
		return fmt.Errorf("le dossier de données %s ne peut pas être créé : %w", conf.Dir, err)
	}

	instance, err := desktop.Acquire(conf.Dir)
	if errors.Is(err, desktop.ErrRunning) {
		return join(ctx, conf, err)
	}
	if err != nil {
		return fmt.Errorf("le dossier de données %s n'est pas accessible en écriture : %w", conf.Dir, err)
	}
	defer instance.Release()

	journal, err := logs.Open(filepath.Join(conf.Dir, "journal.txt"), os.Stderr)
	if err != nil {
		return fmt.Errorf("journal inaccessible : %w", err)
	}
	defer journal.Close()
	level := slog.LevelInfo
	if conf.Verbose {
		level = slog.LevelDebug
	}
	journal.Setup(level)

	safe, err := vault.Open(vault.Options{Dir: conf.Dir, KeyFile: conf.KeyFile, Passphrase: conf.Passphrase})
	if err != nil {
		return err
	}
	data, err := store.Open(safe)
	if err != nil {
		return err
	}
	known, err := catalog.Open()
	if err != nil {
		return err
	}
	client := fetch.New(agent(), fetch.DefaultGap)
	watched, err := sources.NewManager(filepath.Join(conf.Dir, "cache"), client, sources.All(conf.Source))
	if err != nil {
		return fmt.Errorf("cache inaccessible : %w", err)
	}

	listener, err := listen(conf)
	if err != nil {
		return err
	}
	url := conf.URL(listener.Addr().(*net.TCPAddr).Port)
	engine := &monitor.Engine{
		Store: data, Sources: watched, Catalog: known, Effective: conf.Overrides.Apply,
		HIBP:   &hibp.Client{HTTP: client, API: hibp.DefaultAPI, Passwords: hibp.DefaultPasswords},
		Sender: &notify.Sender{HTTP: client, AppURL: url},
	}
	engine.Init()

	pages := fs.FS(web.Files)
	if conf.Web != "" {
		pages = os.DirFS(conf.Web)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ui := &server.Server{
		Store: data, Engine: engine, Catalog: known, Links: links.NewChecker(agent(), false), Web: pages,
		Version: versionName(), Protection: safe.Protection(), Locked: conf.Overrides.Locked,
		Hosts: conf.Hosts(), Password: conf.Password, PhoneAccess: conf.PhoneAccess(), Log: journal.Content,
	}
	if !conf.Managed {
		ui.Quit = cancel
		ui.Autostart = desktop.Autostart{Args: autostartArgs(conf)}
	}
	srv := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	ui.Resume()
	defer ui.Close()

	slog.Info("VigiFuite est prêt", "version", versionName(), "adresse", url, "protection", safe.Protection())
	if conf.Managed && conf.Password == "" && conf.Host != "127.0.0.1" {
		slog.Info("interface sans mot de passe : ne publiez le port que sur 127.0.0.1")
	}
	if err := instance.Announce(url); err != nil {
		slog.Warn("adresse non enregistrée", "erreur", err)
	}
	if !conf.NoBrowser && !conf.Managed {
		if err := desktop.Open(url); err != nil {
			slog.Warn("navigateur non ouvert : ouvrez vous-même l'adresse ci-dessus", "erreur", err)
		}
	}

	finished := make(chan struct{})
	go func() { engine.Run(ctx); close(finished) }()

	select {
	case <-ctx.Done():
	case err := <-failed:
		cancel()
		<-finished
		return fmt.Errorf("l'interface s'est arrêtée : %w", err)
	}
	slog.Info("arrêt de VigiFuite")
	end, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	_ = srv.Shutdown(end)
	<-finished
	return nil
}

// autostartArgs reprend les options choisies par l'utilisateur, pour que le
// lancement automatique utilise les mêmes données.
func autostartArgs(conf config.Config) []string {
	args := []string{"--background"}
	defaults, _ := config.Load(func(string) string { return "" })
	if conf.Dir != defaults.Dir {
		if abs, err := filepath.Abs(conf.Dir); err == nil {
			args = append(args, "--data", abs)
		}
	}
	if conf.FixedPort && conf.Port != 0 {
		args = append(args, "--port", fmt.Sprint(conf.Port))
	}
	return args
}

// join ouvre l'interface de l'application déjà lancée.
func join(ctx context.Context, conf config.Config, running error) error {
	url := desktop.Address(conf.Dir)
	if url == "" || healthy(ctx, url) != nil {
		return running
	}
	fmt.Fprintln(os.Stderr, "VigiFuite est déjà lancé :", url)
	if conf.NoBrowser {
		return nil
	}
	return desktop.Open(url)
}

// listen réserve un port. Si le port habituel est pris par un autre programme, les
// suivants sont essayés, sauf si l'utilisateur en a choisi un.
func listen(conf config.Config) (net.Listener, error) {
	tries := 10
	if conf.FixedPort {
		tries = 1
	}
	var err error
	for i := range tries {
		var l net.Listener
		if l, err = net.Listen("tcp", conf.Addr(conf.Port+i)); err == nil {
			return l, nil
		}
	}
	return nil, fmt.Errorf("aucun port disponible pour l'interface (choisissez-en un autre avec --port) : %w", err)
}

// healthy vérifie que VigiFuite répond à une adresse.
func healthy(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(url, "/")+"/api/health", nil)
	if err != nil {
		return err
	}
	// L'adresse est locale : aucun proxy ne doit s'interposer.
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		return errors.New("VigiFuite ne répond pas")
	}
	defer res.Body.Close()
	var body struct{ App string }
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&body); err != nil || body.App != server.App {
		return errors.New("un autre programme répond à cette adresse")
	}
	return nil
}
