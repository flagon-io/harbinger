// Package mail sends the platform's email: through Resend's API, or any SMTP server (SMTP_URL). Locally, unless
// SMTP_URL says otherwise, it's compose.yml's Mailpit, where every message lands in its inbox at http://localhost:8025
// and nothing leaves the machine.
//
// Every message has a plain-text part, and most an HTML part beside it, sent together as multipart/alternative so
// each client shows what it can best. A message's body can carry a secret, such as a sign-in code: it's never logged,
// and an error never quotes it.
package mail

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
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
const localSMTP = "smtp://127.0.0.1:1025"

// smtpURLTakes is what SMTP_URL takes, for an error that names it.
const smtpURLTakes = "smtp://[user:password@]host[:port] (STARTTLS when the server offers it, port 587 unless given) " +
	"or smtps://[user:password@]host[:port] (TLS from the start, port 465 unless given)"

// FromEnv returns the install's sender and the address it sends from (MAIL_FROM, such as
// "Harbinger <hey@useharbinger.com>"). Outside local it's Resend (RESEND_API_KEY) or an SMTP server (SMTP_URL):
// exactly one, as neither has a default there, and with both it couldn't say which was meant. Locally it's SMTP_URL,
// or compose.yml's Mailpit. An error names the setting, never its value: SMTP_URL can hold a password.
func FromEnv(getenv func(string) string, env config.Env) (Sender, error) {
	from, err := config.LocalDefault(getenv, env, "MAIL_FROM", "Harbinger <hello@localhost>")
	if err != nil {
		return nil, err
	}
	if _, err := netmail.ParseAddress(from); err != nil {
		return nil, errors.New("MAIL_FROM is not an email address: it takes one such as \"Harbinger <hello@example.com>\"")
	}
	key, smtpURL := getenv("RESEND_API_KEY"), getenv("SMTP_URL")
	if env == config.EnvLocal {
		if smtpURL == "" {
			smtpURL = localSMTP
		}
		return ParseSMTPURL(smtpURL, from)
	}
	switch {
	case key != "" && smtpURL != "":
		return nil, errors.New("RESEND_API_KEY and SMTP_URL are both set: email goes one way, so set only one")
	case smtpURL != "":
		return ParseSMTPURL(smtpURL, from)
	case key != "":
		return Resend{Key: key, From: from, Client: &http.Client{Timeout: 10 * time.Second}}, nil
	}
	return nil, fmt.Errorf("neither RESEND_API_KEY nor SMTP_URL is set in %s: email needs one, Resend's API key or %s",
		env, smtpURLTakes)
}

// ParseSMTPURL is the sender SMTP_URL names, sending from from. Its errors never quote it.
func ParseSMTPURL(raw, from string) (SMTP, error) {
	invalid := func(why string) (SMTP, error) {
		return SMTP{}, fmt.Errorf("SMTP_URL %s: it takes %s", why, smtpURLTakes)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return invalid("is not a URL")
	}
	var port string
	switch u.Scheme {
	case "smtp":
		port = "587"
	case "smtps":
		port = "465"
	default:
		return invalid("has neither smtp:// nor smtps://")
	}
	if u.Hostname() == "" {
		return invalid("has no host")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return invalid("has more than a host and a port")
	}
	if u.Port() != "" {
		port = u.Port()
	}
	s := SMTP{Addr: net.JoinHostPort(u.Hostname(), port), From: from, TLS: u.Scheme == "smtps"}
	if u.User != nil && u.User.Username() != "" {
		password, _ := u.User.Password()
		// Go's PLAIN refuses to send the password over a connection without TLS, but to this machine.
		s.Auth = smtp.PlainAuth("", u.User.Username(), password, u.Hostname())
	}
	return s, nil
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

// SMTP sends to an SMTP server: over TLS from the start (TLS), or upgraded with STARTTLS when the server offers it,
// and signed in with Auth where it has one. Mailpit, locally.
type SMTP struct {
	Addr string
	From string
	TLS  bool
	Auth smtp.Auth
}

// smtpTimeout is how long one message may take, where the context sets no deadline of its own.
const smtpTimeout = 30 * time.Second

// Send implements Sender.
func (s SMTP) Send(ctx context.Context, m Message) error {
	msg, err := s.mime(m)
	if err != nil {
		return err
	}
	if err := s.send(ctx, m.To, msg); err != nil {
		// Never the message: an error here can't quote it, and the server's replies don't either.
		return fmt.Errorf("sending by SMTP: %w", err)
	}
	return nil
}

func (s SMTP) send(ctx context.Context, to string, msg []byte) error {
	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	secure := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{}
	var conn net.Conn
	if s.TLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: secure}).DialContext(ctx, "tcp", s.Addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.Addr)
	}
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()
	if !s.TLS {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(secure); err != nil {
				return err
			}
		}
	}
	if s.Auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return errors.New("the server doesn't offer AUTH, and SMTP_URL has a user")
		}
		if err := c.Auth(s.Auth); err != nil {
			return err
		}
	}
	if err := c.Mail(address(s.From)); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// address is the bare address in from, such as hello@x.test in "Harbinger <hello@x.test>".
func address(from string) string {
	if a, err := netmail.ParseAddress(from); err == nil {
		return a.Address
	}
	return from
}

// mime is m as an RFC 5322 message: its text alone, or its text and HTML as multipart/alternative, the text first so
// a client that can show HTML picks it. Every part is UTF-8 and quoted-printable, so no line runs past SMTP's limit.
func (s SMTP) mime(m Message) ([]byte, error) {
	if m.Text == "" {
		return nil, errNoText
	}
	id, err := messageID(s.From)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("From: " + s.From + "\r\nTo: " + m.To + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", m.Subject) +
		"\r\nDate: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\nMessage-ID: " + id + "\r\nMIME-Version: 1.0\r\n")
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

// messageID is a new message's Message-ID, unique and on the sender's domain, as RFC 5322 asks: some servers and
// filters mark a message without one as spam.
func messageID(from string) (string, error) {
	_, domain, ok := strings.Cut(address(from), "@")
	if !ok || domain == "" {
		domain = "localhost"
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "<" + base64.RawURLEncoding.EncodeToString(random) + "@" + domain + ">", nil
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
