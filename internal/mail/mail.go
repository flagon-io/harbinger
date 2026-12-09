// Package mail sends the platform's email: Resend's API where it's deployed, and Mailpit's SMTP locally (compose.yml),
// where every message lands in its inbox at http://localhost:8025 and nothing leaves the machine.
//
// A message's body can carry a secret, such as a sign-in code: it's never logged, and an error never quotes it.
package mail

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// Message is one email, as plain text.
type Message struct {
	To      string
	Subject string
	Text    string
}

// Sender sends email.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// localSMTP is compose.yml's Mailpit.
const localSMTP = "127.0.0.1:1025"

// FromEnv returns the environment's sender and the address it sends from (MAIL_FROM, such as
// "Harbinger <hello@useharbinger.com>"). Locally it's Mailpit; anywhere else Resend, with RESEND_API_KEY, which, like
// MAIL_FROM, has no default there.
func FromEnv(getenv func(string) string, env config.Env) (Sender, error) {
	from, err := config.LocalDefault(getenv, env, "MAIL_FROM", "Harbinger <hello@localhost>")
	if err != nil {
		return nil, err
	}
	if env == config.EnvLocal {
		return SMTP{Addr: localSMTP, From: from}, nil
	}
	key := getenv("RESEND_API_KEY")
	if key == "" {
		return nil, errors.New("RESEND_API_KEY is not set")
	}
	return Resend{Key: key, From: from, Client: &http.Client{Timeout: 10 * time.Second}}, nil
}

// Resend sends through Resend's API.
type Resend struct {
	Key    string
	From   string
	Client *http.Client
	// Endpoint is Resend's API, or a test's server.
	Endpoint string
}

// Send implements Sender.
func (r Resend) Send(ctx context.Context, m Message) error {
	endpoint := r.Endpoint
	if endpoint == "" {
		endpoint = "https://api.resend.com/emails"
	}
	body, err := json.Marshal(map[string]any{"from": r.From, "to": []string{m.To}, "subject": m.Subject, "text": m.Text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.Key)
	req.Header.Set("Idempotency-Key", r.idempotencyKey(m))
	req.Header.Set("Content-Type", "application/json")
	res, err := r.Client.Do(req)
	if err != nil {
		return fmt.Errorf("sending by Resend: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		// The status alone: Resend's body can quote the message, and the message can hold a code.
		return fmt.Errorf("sending by Resend: %s", res.Status)
	}
	return nil
}

// idempotencyKey is the message's key for Resend, which sends a message once however often its key is sent within a
// day: the same message, a retry's, gets the same key, and any other message another. It's an HMAC of the message
// keyed with the API key, so it says nothing of the message (a code, say) to anyone who sees it. Never logged.
func (r Resend) idempotencyKey(m Message) string {
	mac := hmac.New(sha256.New, []byte(r.Key))
	for _, part := range []string{r.From, m.To, m.Subject, m.Text} {
		mac.Write([]byte(part))
		mac.Write([]byte{0})
	}
	return "harbinger-" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SMTP sends to an SMTP server with no auth or TLS: Mailpit, on this machine.
type SMTP struct {
	Addr string
	From string
}

// Send implements Sender.
func (s SMTP) Send(_ context.Context, m Message) error {
	from := s.From
	if _, addr, ok := strings.Cut(from, "<"); ok {
		from = strings.TrimSuffix(addr, ">")
	}
	msg := "From: " + s.From + "\r\nTo: " + m.To + "\r\nSubject: " + m.Subject +
		"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + strings.ReplaceAll(m.Text, "\n", "\r\n")
	return smtp.SendMail(s.Addr, nil, from, []string{m.To}, []byte(msg))
}
