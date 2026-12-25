package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"vigifuite/internal/model"
)

// rootCAs n'est modifié que par les tests.
var rootCAs *x509.CertPool

// sendMail envoie un e-mail. La connexion est toujours chiffrée, sauf vers un
// serveur installé sur la même machine.
func sendMail(ctx context.Context, m model.Mail, msg model.Message) error {
	conn, err := (&net.Dialer{Timeout: 20 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(m.Host, strconv.Itoa(m.Port)))
	if err != nil {
		return fmt.Errorf("E-mail : serveur %s injoignable sur le port %d", m.Host, m.Port)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	conf := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12, RootCAs: rootCAs}
	encrypted := m.Port == 465 // TLS dès la connexion ; ailleurs, STARTTLS
	if encrypted {
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return mailError("connexion", err)
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok && !encrypted {
		if err := c.StartTLS(conf); err != nil {
			return mailError("chiffrement", err)
		}
		encrypted = true
	}
	if !encrypted && !isLocal(m.Host) {
		return fmt.Errorf("%w : E-mail : ce serveur ne propose pas de connexion chiffrée, l'envoi est annulé", errRefused)
	}

	if m.Username != "" {
		if err := c.Auth(mailAuth(c, m)); err != nil {
			return mailError("identification", err)
		}
	}
	if err := c.Mail(m.From); err != nil {
		return mailError("expéditeur", err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return mailError("destinataire", err)
	}
	w, err := c.Data()
	if err != nil {
		return mailError("envoi", err)
	}
	if _, err := w.Write(mailBody(m, msg, time.Now())); err != nil {
		return mailError("envoi", err)
	}
	if err := w.Close(); err != nil {
		return mailError("envoi", err)
	}
	_ = c.Quit()
	return nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// mailBody écrit le message complet. Les adresses ont été validées à la saisie :
// elles ne peuvent pas contenir de retour à la ligne.
func mailBody(m model.Mail, msg model.Message, now time.Time) []byte {
	_, host, _ := strings.Cut(m.From, "@")
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", "VigiFuite <" + m.From + ">"},
		{"To", "<" + m.To + ">"},
		{"Subject", mime.QEncoding.Encode("utf-8", badge(msg.Level)+" "+oneLine(msg.Title))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + model.NewID() + "@" + host + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
		{"Auto-Submitted", "auto-generated"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	_, _ = q.Write([]byte(strings.ReplaceAll(Plain(msg)+"\n\n-- \nMessage envoyé par VigiFuite depuis votre ordinateur.\n", "\n", "\r\n")))
	_ = q.Close()
	return b.Bytes()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// mailAuth choisit la méthode d'identification acceptée par le serveur.
func mailAuth(c *smtp.Client, m model.Mail) smtp.Auth {
	_, methods := c.Extension("AUTH")
	if !strings.Contains(methods, "PLAIN") && strings.Contains(methods, "LOGIN") {
		return &loginAuth{m.Username, m.Password}
	}
	return smtp.PlainAuth("", m.Username, m.Password, m.Host)
}

// loginAuth gère la méthode LOGIN, que la bibliothèque standard ne propose pas
// et que certains serveurs exigent encore.
type loginAuth struct{ user, password string }

func (a *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS && !isLocal(s.Name) {
		return "", nil, errors.New("connexion non chiffrée")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(prompt []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if p := strings.ToLower(string(prompt)); strings.Contains(p, "user") {
		return []byte(a.user), nil
	} else if strings.Contains(p, "pass") {
		return []byte(a.password), nil
	}
	return nil, errors.New("question inattendue du serveur")
}

func mailError(step string, err error) error {
	var te *textproto.Error
	var cert *tls.CertificateVerificationError
	switch {
	case errors.As(err, &cert):
		return errors.New("E-mail : le certificat du serveur n'est pas valide")
	case errors.As(err, &te) && step == "identification":
		return fmt.Errorf("%w : E-mail : identifiant ou mot de passe refusé (certains fournisseurs exigent un mot de passe d'application)", errRefused)
	case errors.As(err, &te) && te.Code >= 500:
		return fmt.Errorf("%w : E-mail : le serveur a refusé le message (%s, code %d)", errRefused, step, te.Code)
	}
	return fmt.Errorf("E-mail : échec de l'envoi (%s)", step)
}
