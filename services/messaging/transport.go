package messaging

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Outgoing is a message as a transport sends it: rendered, checked and addressed.
type Outgoing struct {
	// ID is the message's, and the idempotency key the transport passes on, so a send tried twice sends once.
	ID        uuid.UUID
	Workspace uuid.UUID
	Channel   string
	// From is the sender's address or number, FromName its name; ReplyTo, for email, where replies go.
	From, FromName, ReplyTo string
	To                      string
	Subject, Body           string
	// Headers are an email's extra headers: List-Unsubscribe and List-Unsubscribe-Post on marketing.
	Headers map[string]string
	// StatusCallback is where the provider reports what became of it, when it reports per message.
	StatusCallback string
}

// Receipt is what a transport says of a message it took.
type Receipt struct {
	// Provider is the transport's name; ID the provider's own ID for the message, which its reports name.
	Provider, ID string
	// Delivered is a transport that knows it delivered it already: the log transport.
	Delivered bool
}

// Transport sends one channel's messages through a provider.
type Transport interface {
	// Name is the provider's: resend, twilio, log.
	Name() string
	// Carrier is whether it reaches real phones or mailboxes: a sender's registration matters only then.
	Carrier() bool
	Send(ctx context.Context, m Outgoing) (Receipt, error)
}

// ProviderError is a provider's refusal: Code its own code, Permanent whether sending again could ever work.
type ProviderError struct {
	Code      string
	Permanent bool
	Message   string
}

func (e *ProviderError) Error() string {
	return "provider refused the message: " + e.Code + ": " + e.Message
}

// LogTransport records each message it's given and marks it delivered, sending nothing: for local, tests, and staging
// without a provider's credentials. It logs only the message's ID and channel, never its address or words, and keeps
// the latest it took in memory, for tests.
type LogTransport struct {
	mu   sync.Mutex
	sent []Outgoing
}

// NewLogTransport returns a log transport.
func NewLogTransport() *LogTransport { return &LogTransport{} }

// Name implements Transport.
func (t *LogTransport) Name() string { return "log" }

// Carrier implements Transport: it reaches no one.
func (t *LogTransport) Carrier() bool { return false }

// Send implements Transport.
func (t *LogTransport) Send(ctx context.Context, m Outgoing) (Receipt, error) {
	t.mu.Lock()
	t.sent = append(t.sent, m)
	if len(t.sent) > 1000 {
		t.sent = t.sent[len(t.sent)-1000:]
	}
	t.mu.Unlock()
	slog.InfoContext(ctx, "message recorded by the log transport", "message_id",
		typeid.OutboundMessageID(m.ID).String(), "channel", m.Channel)
	return Receipt{Provider: "log", ID: "log_" + m.ID.String(), Delivered: true}, nil
}

// Sent is what it has taken, oldest first.
func (t *LogTransport) Sent() []Outgoing {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Outgoing(nil), t.sent...)
}

// httpClient is the transports' client: a provider that doesn't answer in 20 seconds is tried again later.
var httpClient = &http.Client{Timeout: 20 * time.Second}

// Resend sends email through Resend's API.
type Resend struct {
	key, base string
}

// NewResend returns Resend's transport, authenticating with its API key, at base (https://api.resend.com unless
// it's set, for tests).
func NewResend(apiKey, base string) *Resend {
	if base == "" {
		base = "https://api.resend.com"
	}
	return &Resend{key: apiKey, base: strings.TrimRight(base, "/")}
}

// Name implements Transport.
func (t *Resend) Name() string { return "resend" }

// Carrier implements Transport.
func (t *Resend) Carrier() bool { return true }

type resendTag struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type resendEmail struct {
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	ReplyTo []string          `json:"reply_to,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Tags    []resendTag       `json:"tags"`
}

// Send implements Transport. The message's workspace and ID ride along as tags, which Resend's events carry back.
func (t *Resend) Send(ctx context.Context, m Outgoing) (Receipt, error) {
	from := m.From
	if m.FromName != "" {
		from = mimeName(m.FromName) + " <" + m.From + ">"
	}
	body := resendEmail{From: from, To: []string{m.To}, Subject: m.Subject, Text: m.Body, Headers: m.Headers,
		Tags: []resendTag{{Name: "workspace", Value: typeid.WorkspaceID(m.Workspace).String()},
			{Name: "message", Value: typeid.OutboundMessageID(m.ID).String()}}}
	if m.ReplyTo != "" {
		body.ReplyTo = []string{m.ReplyTo}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Receipt{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/emails", bytes.NewReader(raw))
	if err != nil {
		return Receipt{}, err
	}
	req.Header.Set("Authorization", "Bearer "+t.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", m.ID.String())
	res, err := httpClient.Do(req)
	if err != nil {
		return Receipt{}, fmt.Errorf("resend: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 == 2 {
		var out struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &out); err != nil || out.ID == "" {
			return Receipt{}, errors.New("resend: an answer without the email's ID")
		}
		return Receipt{Provider: t.Name(), ID: out.ID}, nil
	}
	var problem struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &problem)
	return Receipt{}, &ProviderError{Code: or(problem.Name, strconv.Itoa(res.StatusCode)),
		Permanent: permanentStatus(res.StatusCode), Message: problem.Message}
}

// permanentStatus is whether an HTTP status says trying again won't help: a 4xx other than a timeout, a conflict
// or too many requests.
func permanentStatus(code int) bool {
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusConflict &&
		code != http.StatusTooManyRequests
}

// mimeName quotes a display name when it has what an address's syntax gives a meaning to.
func mimeName(name string) string {
	if strings.ContainsAny(name, `"(),.:;<>@[\]`) {
		return strconv.Quote(name)
	}
	return name
}

// Twilio sends texts through Twilio's Messages API.
type Twilio struct {
	sid, token, base string
}

// NewTwilio returns Twilio's transport, authenticating as the account sid with its auth token, at base
// (https://api.twilio.com unless it's set, for tests).
func NewTwilio(accountSID, authToken, base string) *Twilio {
	if base == "" {
		base = "https://api.twilio.com"
	}
	return &Twilio{sid: accountSID, token: authToken, base: strings.TrimRight(base, "/")}
}

// Name implements Transport.
func (t *Twilio) Name() string { return "twilio" }

// Carrier implements Transport.
func (t *Twilio) Carrier() bool { return true }

// twilioPermanent are Twilio's error codes that sending again won't cure, beyond its 4xx answers: the number
// unsubscribed (21610), isn't valid (21211), can't take texts (21614), or is unreachable (30003, 30005, 30006).
var twilioPermanent = map[string]bool{"21610": true, "21211": true, "21614": true, "30003": true, "30005": true,
	"30006": true}

// Send implements Transport.
func (t *Twilio) Send(ctx context.Context, m Outgoing) (Receipt, error) {
	form := url.Values{"To": {m.To}, "From": {m.From}, "Body": {m.Body}}
	if m.StatusCallback != "" {
		form.Set("StatusCallback", m.StatusCallback)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		t.base+"/2010-04-01/Accounts/"+url.PathEscape(t.sid)+"/Messages.json", strings.NewReader(form.Encode()))
	if err != nil {
		return Receipt{}, err
	}
	req.SetBasicAuth(t.sid, t.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("I-Twilio-Idempotency-Token", m.ID.String())
	res, err := httpClient.Do(req)
	if err != nil {
		return Receipt{}, fmt.Errorf("twilio: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 == 2 {
		var out struct {
			SID string `json:"sid"`
		}
		if err := json.Unmarshal(data, &out); err != nil || out.SID == "" {
			return Receipt{}, errors.New("twilio: an answer without the message's sid")
		}
		return Receipt{Provider: t.Name(), ID: out.SID}, nil
	}
	var problem struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &problem)
	code := strconv.Itoa(res.StatusCode)
	if problem.Code != 0 {
		code = strconv.Itoa(problem.Code)
	}
	return Receipt{}, &ProviderError{Code: code,
		Permanent: twilioPermanent[code] || permanentStatus(res.StatusCode), Message: problem.Message}
}
