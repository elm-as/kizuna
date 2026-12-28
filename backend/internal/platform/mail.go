package platform

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer sert uniquement en développement et en test : il écrit le message
// dans le journal. La configuration refuse de démarrer avec lui en production.
type LogMailer struct {
	Log  *slog.Logger
	mu   sync.Mutex
	last map[string]string
}

func (m *LogMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last == nil {
		m.last = map[string]string{}
	}
	m.last[to] = body
	if m.Log != nil {
		m.Log.Info("courriel (développement)", "to", to, "subject", subject, "body", body)
	}
	return nil
}

func (m *LogMailer) Last(to string) string { m.mu.Lock(); defer m.mu.Unlock(); return m.last[to] }

type SMTPMailer struct{ Addr, User, Password, From string }

func (m *SMTPMailer) Send(_ context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+m.From, "\r\n") {
		return fmt.Errorf("adresse invalide")
	}
	host, _, err := net.SplitHostPort(m.Addr)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s",
		m.From, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z), body)
	// smtp.PlainAuth refuse d'envoyer le mot de passe si la liaison n'est pas chiffrée.
	return smtp.SendMail(m.Addr, smtp.PlainAuth("", m.User, m.Password, host), m.From, []string{to}, []byte(msg))
}
