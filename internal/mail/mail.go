// Package mail sends the platform's email: Resend's API where it's deployed, and Mailpit's SMTP locally (compose.yml),
// where every message lands in its inbox at http://localhost:8025 and nothing leaves the machine.
//
// Every message has a plain-text part, and most an HTML part beside it, sent together as multipart/alternative so
// each client shows what it can best. A message's body can carry a secret, such as a sign-in code: it's never logged,
// and an error never quotes it.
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
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// Message is one email: its plain text, which every email has, and its HTML, which most have too. A sender sends both
// as multipart/alternative when there's HTML, and the text alone when there isn't; a message without text isn't sent.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// errNoText is a message without its plain-text part: refused, as every email has one.
var errNoText = errors.New("mail: a message needs its plain text")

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
	if m.Text == "" {
		return errNoText
	}
	payload := map[string]any{"from": r.From, "to": []string{m.To}, "subject": m.Subject, "text": m.Text}
	if m.HTML != "" {
		payload["html"] = m.HTML
	}
	body, err := json.Marshal(payload)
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
	for _, part := range []string{r.From, m.To, m.Subject, m.Text, m.HTML} {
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
	msg, err := s.mime(m)
	if err != nil {
		return err
	}
	from := s.From
	if _, addr, ok := strings.Cut(from, "<"); ok {
		from = strings.TrimSuffix(addr, ">")
	}
	return smtp.SendMail(s.Addr, nil, from, []string{m.To}, msg)
}

// mime is m as an RFC 5322 message: its text alone, or its text and HTML as multipart/alternative, the text first so
// a client that can show HTML picks it. Every part is UTF-8 and quoted-printable, so no line runs past SMTP's limit.
func (s SMTP) mime(m Message) ([]byte, error) {
	if m.Text == "" {
		return nil, errNoText
	}
	var b bytes.Buffer
	b.WriteString("From: " + s.From + "\r\nTo: " + m.To + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", m.Subject) +
		"\r\nMIME-Version: 1.0\r\n")
	if m.HTML == "" {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		err := quoted(&b, m.Text)
		return b.Bytes(), err
	}
	parts := multipart.NewWriter(&b)
	b.WriteString("Content-Type: multipart/alternative; boundary=" + parts.Boundary() + "\r\n\r\n")
	for _, p := range []struct{ kind, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		w, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {p.kind + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		if err := quoted(w, p.body); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// quoted writes body to w, quoted-printable, its lines ending in CRLF.
func quoted(w io.Writer, body string) error {
	q := quotedprintable.NewWriter(w)
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	if _, err := io.WriteString(q, body); err != nil {
		return err
	}
	return q.Close()
}
