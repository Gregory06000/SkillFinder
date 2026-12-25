package notify

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vigifuite/internal/fetch"
	"vigifuite/internal/model"
)

func alert(name string, data ...string) model.Alert {
	return model.Alert{Subject: name, Email: "alice@exemple.fr", Reports: []model.Report{{Incident: model.Incident{
		Data: data, Trust: model.TrustListed, Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}}}}
}

func noLink(model.Alert) string { return "" }

func TestComposer(t *testing.T) {
	one := Compose([]model.Alert{alert("SFR", "Passwords", "Email addresses")}, false, func(model.Alert) string { return "https://exemple.fr/mdp" })
	if one.Title != "Nouvelle fuite de données : SFR" || one.Level != model.LevelCritical {
		t.Errorf("titre ou gravité : %+v", one)
	}
	body := Plain(one)
	for _, want := range []string{"mots de passe, adresses e-mail", "Gravité critique", "1er décembre 2026", "https://exemple.fr/mdp"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q absent de :\n%s", want, body)
		}
	}
	if strings.Contains(body, "alice") {
		t.Error("l'adresse e-mail de l'utilisateur ne doit jamais figurer dans un message")
	}

	var many []model.Alert
	for i := range 12 {
		many = append(many, alert(fmt.Sprint("Service ", i)))
	}
	if m := Compose(many, false, noLink); len(m.Items) != maxItems || !strings.Contains(m.Text, "4 autres") || !strings.HasPrefix(m.Title, "12 ") {
		t.Errorf("messages groupés : %+v", m)
	}
	if d := Compose(many[:2], true, noLink); len(d.Items) != 0 || strings.Contains(Plain(d)+d.Title, "Service") {
		t.Errorf("le mode discret ne doit nommer aucun service : %+v", d)
	}
}

// capture enregistre la dernière requête reçue.
func capture(t *testing.T, status int, reply string) (*httptest.Server, *map[string]any) {
	t.Helper()
	got := &map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*got = map[string]any{"path": r.URL.Path}
		_ = json.Unmarshal(raw, got)
		w.WriteHeader(status)
		fmt.Fprint(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

var hostile = model.Message{
	Title: "Fuite : <!channel> @everyone *Boutique*", Level: model.LevelCritical, Text: "Fin",
	Items: []model.MessageItem{{Name: "<b>Boutique</b> & Cie", Level: model.LevelCritical, Lines: []string{"Ligne <i>1</i>"}, Link: "https://exemple.fr/?a=1&b=2"}},
}

func TestDiscord(t *testing.T) {
	srv, got := capture(t, http.StatusNoContent, "")
	s := &Sender{HTTP: fetch.New("Test/1", 0)}
	if err := s.Send(context.Background(), Discord, &model.Settings{Discord: model.Webhook{URL: srv.URL}}, hostile); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(*got)
	if !strings.Contains(string(raw), `"allowed_mentions":{"parse":[]}`) || len((*got)["embeds"].([]any)) != 2 {
		t.Errorf("message inattendu : %s", raw)
	}
}

func TestSlack(t *testing.T) {
	srv, got := capture(t, http.StatusOK, "ok")
	s := &Sender{HTTP: fetch.New("Test/1", 0)}
	if err := s.Send(context.Background(), Slack, &model.Settings{Slack: model.Webhook{URL: srv.URL}}, hostile); err != nil {
		t.Fatal(err)
	}
	if txt := (*got)["text"].(string); strings.Contains(txt, "<!channel>") || !strings.Contains(txt, "<https://exemple.fr/?a=1&b=2|Changer le mot de passe>") {
		t.Errorf("message mal échappé :\n%s", txt)
	}
}

func TestTelegram(t *testing.T) {
	srv, got := capture(t, http.StatusOK, `{"ok":true,"result":[{"message":{"chat":{"id":42,"first_name":"Alice"}}},{"message":{"chat":{"id":42,"first_name":"Alice"}}},{"channel_post":{"chat":{"id":-100123,"title":"Famille"}}}]}`)
	s := &Sender{HTTP: fetch.New("Test/1", 0), TelegramAPI: srv.URL}
	set := &model.Settings{Telegram: model.Telegram{Token: "123:abc", ChatID: "42"}}
	long := hostile
	for range 40 {
		long.Items = append(long.Items, model.MessageItem{Name: "Service", Lines: []string{strings.Repeat("é", 200)}})
	}
	if err := s.Send(context.Background(), Telegram, set, long); err != nil {
		t.Fatal(err)
	}
	txt := (*got)["text"].(string)
	if (*got)["path"] != "/bot123:abc/sendMessage" || utf8.RuneCountInString(txt) > telegramLimit || strings.Contains(txt, "<i>") || strings.Count(txt, "<b>") != strings.Count(txt, "</b>") {
		t.Errorf("message invalide (%d caractères)", utf8.RuneCountInString(txt))
	}
	chats, err := s.TelegramChats(context.Background(), "123:abc")
	if err != nil || len(chats) != 2 || chats[0] != (Chat{"42", "Alice"}) || chats[1].ID != "-100123" {
		t.Errorf("conversations : %+v, %v", chats, err)
	}
	set.Telegram.ChatID = ""
	if err := s.Send(context.Background(), Telegram, set, hostile); err == nil || !Permanent(err) {
		t.Errorf("sans conversation, l'envoi est inutile : %v", err)
	}
}

// Un message d'erreur est affiché et journalisé : il ne doit révéler ni jeton ni
// adresse de webhook.
func TestErreursSansSecret(t *testing.T) {
	for status, permanent := range map[int]bool{401: true, 404: true, 400: true, 429: false, 500: false} {
		srv, _ := capture(t, status, "")
		s := &Sender{HTTP: fetch.New("Test/1", 0), TelegramAPI: srv.URL}
		set := &model.Settings{Telegram: model.Telegram{Token: "123:SECRET", ChatID: "42"}, Discord: model.Webhook{URL: srv.URL + "/api/webhooks/SECRET"}}
		for _, ch := range []string{Telegram, Discord} {
			err := s.Send(context.Background(), ch, set, hostile)
			if err == nil || strings.Contains(err.Error(), "SECRET") || Permanent(err) != permanent {
				t.Errorf("%s, code %d : %v (définitif : %v)", ch, status, err, Permanent(err))
			}
		}
		srv.Close()
		if err := s.Send(context.Background(), Telegram, set, hostile); err == nil || strings.Contains(err.Error(), "SECRET") || Permanent(err) {
			t.Errorf("panne réseau : %v", err)
		}
	}
}

// smtpServer imite un serveur d'envoi.
type smtpServer struct {
	port    int
	auth    string // méthodes proposées
	refuse  bool
	message string
	user    string
}

func (s *smtpServer) start(t *testing.T, conf *tls.Config, startTLS bool) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s.port = l.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			s.serve(conn, conf, startTLS)
		}
	}()
}

func (s *smtpServer) serve(conn net.Conn, conf *tls.Config, startTLS bool) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	say := func(line string) { fmt.Fprint(conn, line+"\r\n") }
	say("220 essai")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch cmd := strings.ToUpper(strings.Fields(line + " x")[0]); cmd {
		case "EHLO", "HELO":
			say("250-essai")
			if startTLS {
				say("250-STARTTLS")
			}
			say("250 AUTH " + s.auth)
		case "STARTTLS":
			say("220 prêt")
			tc := tls.Server(conn, conf)
			conn, r, startTLS = tc, bufio.NewReader(tc), false
		case "AUTH":
			parts := strings.Fields(line)
			if parts[1] == "LOGIN" {
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				u, _ := r.ReadString('\n')
				raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(u))
				s.user = string(raw)
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				_, _ = r.ReadString('\n')
			} else {
				raw, _ := base64.StdEncoding.DecodeString(parts[2])
				s.user = strings.Split(string(raw), "\x00")[1]
			}
			if s.refuse {
				say("535 refusé")
			} else {
				say("235 accepté")
			}
		case "DATA":
			say("354 allez-y")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.message = b.String()
			say("250 reçu")
		case "QUIT":
			say("221 au revoir")
			return
		default:
			say("250 ok")
		}
	}
}

func TestEmail(t *testing.T) {
	web := httptest.NewTLSServer(nil) // fournit un certificat d'essai pour 127.0.0.1
	defer web.Close()
	conf := &tls.Config{Certificates: web.TLS.Certificates}
	rootCAs = x509.NewCertPool()
	rootCAs.AddCert(web.Certificate())
	defer func() { rootCAs = nil }()

	send := func(srv *smtpServer) error {
		return (&Sender{}).Send(context.Background(), Mail, &model.Settings{Mail: model.Mail{
			Host: "127.0.0.1", Port: srv.port, Username: "alice", Password: "SECRET", From: "alice@exemple.fr", To: "bob@exemple.fr",
		}}, hostile)
	}

	for _, method := range []string{"PLAIN LOGIN", "LOGIN"} {
		srv := &smtpServer{auth: method}
		srv.start(t, conf, true)
		if err := send(srv); err != nil {
			t.Fatalf("%s : %v", method, err)
		}
		msg, err := mail.ReadMessage(strings.NewReader(srv.message))
		if err != nil {
			t.Fatal(err)
		}
		subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
		body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
		if srv.user != "alice" || !strings.Contains(subject, "Boutique") || !strings.Contains(string(body), "Ligne <i>1</i>") || msg.Header.Get("Date") == "" {
			t.Errorf("%s : utilisateur %q, sujet %q, corps :\n%s", method, srv.user, subject, body)
		}
	}

	refused := &smtpServer{auth: "PLAIN", refuse: true}
	refused.start(t, conf, true)
	if err := send(refused); err == nil || !Permanent(err) || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("mot de passe refusé : %v", err)
	}
}

func TestEmailToujoursChiffre(t *testing.T) {
	srv := &smtpServer{auth: "PLAIN"}
	srv.start(t, nil, false)
	conn := model.Mail{Host: "127.0.0.1", Port: srv.port, From: "a@exemple.fr", To: "b@exemple.fr"}
	if err := sendMail(context.Background(), conn, hostile); err != nil {
		t.Fatalf("un serveur local sans chiffrement est accepté : %v", err)
	}
	if isLocal("smtp.exemple.fr") || isLocal("192.168.1.10") || !isLocal("localhost") {
		t.Error("seule la machine elle-même est considérée comme locale")
	}
}

func TestNotificationDuSysteme(t *testing.T) {
	if got := desktopBody(hostile); got != "Ligne <i>1</i>" {
		t.Errorf("résumé inattendu : %q", got)
	}
	two := model.Message{Items: []model.MessageItem{{Name: "SFR", Lines: []string{"x"}}, {Name: "Free", Lines: []string{"y"}}}}
	if got := desktopBody(two); got != "SFR, Free" {
		t.Errorf("résumé inattendu : %q", got)
	}
	if !DesktopAvailable() {
		if err := (&Sender{}).Send(context.Background(), Desktop, &model.Settings{}, hostile); err == nil {
			t.Error("l'absence de notifications doit être signalée")
		}
	}
	if err := (&Sender{}).Send(context.Background(), "pigeon", &model.Settings{}, hostile); err == nil {
		t.Error("canal inconnu accepté")
	}
	if errors.Is(nil, errRefused) || Permanent(errors.New("panne")) {
		t.Error("une panne quelconque n'est pas définitive")
	}
}
