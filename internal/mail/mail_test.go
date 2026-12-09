package mail

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

func TestFromEnvFailsClosed(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	if _, err := FromEnv(env(nil), config.EnvLocal); err != nil {
		t.Errorf("local needs nothing: %v", err)
	}
	if _, err := FromEnv(env(map[string]string{"RESEND_API_KEY": "k"}), config.EnvStaging); err == nil {
		t.Error("staging without MAIL_FROM: want an error")
	}
	_, err := FromEnv(env(map[string]string{"MAIL_FROM": "a@b.test"}), config.EnvProduction)
	if err == nil || !strings.Contains(err.Error(), "RESEND_API_KEY") {
		t.Errorf("production without RESEND_API_KEY: %v", err)
	}
	s, err := FromEnv(env(map[string]string{"MAIL_FROM": "a@b.test", "RESEND_API_KEY": "k"}), config.EnvStaging)
	if _, ok := s.(Resend); err != nil || !ok {
		t.Errorf("staging: %T %v, want Resend", s, err)
	}
}

// Resend gets the message as its API takes it; a failure names the status, never the body, which could quote the
// message.
func TestResend(t *testing.T) {
	t.Parallel()
	var got struct {
		From, Subject, Text string
		To                  []string
	}
	var auth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"Your code is 123456"}`))
	}))
	defer srv.Close()
	r := Resend{Key: "re_test", From: "Harbinger <hello@x.test>", Client: srv.Client(), Endpoint: srv.URL}
	m := Message{To: "a@x.test", Subject: "Your code", Text: "123456"}
	if err := r.Send(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_test" || got.From != r.From || len(got.To) != 1 || got.To[0] != m.To || got.Text != m.Text {
		t.Errorf("sent %q %+v", auth, got)
	}
	status = http.StatusUnprocessableEntity
	err := r.Send(t.Context(), m)
	if err == nil || strings.Contains(err.Error(), "123456") {
		t.Errorf("failure: %v, want an error without the body", err)
	}
}

// Each message carries an Idempotency-Key: a retry's the same, any other message's different, and none says anything
// of the message or the API key.
func TestResendIdempotencyKey(t *testing.T) {
	t.Parallel()
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
	}))
	defer srv.Close()
	r := Resend{Key: "re_test", From: "Harbinger <hello@x.test>", Client: srv.Client(), Endpoint: srv.URL}
	first := Message{To: "a@x.test", Subject: "Your code", Text: "123456"}
	for _, m := range []Message{first, first, {To: "a@x.test", Subject: "Your code", Text: "654321"},
		{To: "b@x.test", Subject: "Your code", Text: "123456"}} {
		if err := r.Send(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 4 || keys[0] == "" || len(keys[0]) > 256 || keys[0] != keys[1] {
		t.Fatalf("a retry's key: %q, want the first's", keys)
	}
	if keys[2] == keys[0] || keys[3] == keys[0] || keys[2] == keys[3] {
		t.Errorf("another message's key: %q, want its own", keys)
	}
	for _, k := range keys {
		for _, secret := range []string{"123456", "a@x.test", "re_test"} {
			if strings.Contains(k, secret) {
				t.Errorf("a key carries %q", secret)
			}
		}
	}
}

// A message with HTML goes as multipart/alternative, its text first and its HTML second, each UTF-8 and
// quoted-printable; one without goes as its text alone; one without text isn't sent at all.
func TestSMTPMIME(t *testing.T) {
	t.Parallel()
	s := SMTP{From: "Harbinger <hello@x.test>"}
	m := Message{To: "a@x.test", Subject: "Your code: 123456 — \r\nBcc: b@x.test", Text: "Your code is 123456.\n",
		HTML: "<p>Your code is <b>123456</b>.</p>" + strings.Repeat("<span>long</span>", 100)}
	raw, err := s.mime(m)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil ||
		subject != m.Subject || msg.Header.Get("Bcc") != "" {
		t.Errorf("subject %q (%v), Bcc %q: want it encoded whole, injecting nothing", subject, err,
			msg.Header.Get("Bcc"))
	}
	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		t.Fatalf("content type %q: want multipart/alternative", kind)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])
	for _, want := range []struct{ kind, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		p, err := r.NextRawPart()
		if err != nil {
			t.Fatalf("%s: %v", want.kind, err)
		}
		if p.Header.Get("Content-Type") != want.kind+"; charset=utf-8" ||
			p.Header.Get("Content-Transfer-Encoding") != "quoted-printable" {
			t.Errorf("%s part's headers: %v", want.kind, p.Header)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil || strings.ReplaceAll(string(body), "\r\n", "\n") != want.body {
			t.Errorf("%s part: %q (%v)", want.kind, body, err)
		}
	}
	if _, err := r.NextPart(); err != io.EOF {
		t.Errorf("a third part: %v", err)
	}
	for line := range strings.SplitSeq(string(raw), "\r\n") {
		if len(line) > 998 {
			t.Fatalf("a line of %d bytes: SMTP allows 998", len(line))
		}
	}

	raw, err = s.mime(Message{To: "a@x.test", Subject: "Hi", Text: "Just text.\n"})
	if err != nil || !strings.Contains(string(raw), "Content-Type: text/plain; charset=utf-8\r\n") ||
		strings.Contains(string(raw), "multipart") {
		t.Errorf("text alone: %q %v", raw, err)
	}
	if _, err := s.mime(Message{To: "a@x.test", Subject: "Hi", HTML: "<p>Hi</p>"}); err == nil {
		t.Error("HTML without text: want it refused")
	}
}

// Resend gets the HTML beside the text when there is some, and no html when there isn't; a message without text
// isn't sent.
func TestResendHTML(t *testing.T) {
	t.Parallel()
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, body)
	}))
	defer srv.Close()
	r := Resend{Key: "re_test", From: "Harbinger <hello@x.test>", Client: srv.Client(), Endpoint: srv.URL}
	for _, m := range []Message{{To: "a@x.test", Subject: "s", Text: "t", HTML: "<p>t</p>"},
		{To: "a@x.test", Subject: "s", Text: "t"}} {
		if err := r.Send(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Send(t.Context(), Message{To: "a@x.test", Subject: "s", HTML: "<p>t</p>"}); err == nil {
		t.Error("HTML without text: want it refused")
	}
	if len(got) != 2 || got[0]["html"] != "<p>t</p>" || got[0]["text"] != "t" {
		t.Fatalf("sent %v", got)
	}
	if _, ok := got[1]["html"]; ok {
		t.Errorf("text alone sent html: %v", got[1])
	}
}
