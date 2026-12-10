package mail

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

func TestFromEnvFailsClosed(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	s, err := FromEnv(env(nil), config.EnvLocal)
	if smtp, ok := s.(SMTP); err != nil || !ok || smtp.Addr != "127.0.0.1:1025" {
		t.Errorf("local needs nothing, and sends to Mailpit: %v %v", s, err)
	}
	s, err = FromEnv(env(map[string]string{"SMTP_URL": "smtp://mail.test:2525"}), config.EnvLocal)
	if smtp, ok := s.(SMTP); err != nil || !ok || smtp.Addr != "mail.test:2525" {
		t.Errorf("local with SMTP_URL: %v %v", s, err)
	}
	if _, err := FromEnv(env(map[string]string{"RESEND_API_KEY": "k"}), config.EnvStaging); err == nil {
		t.Error("staging without MAIL_FROM: want an error")
	}
	_, err = FromEnv(env(map[string]string{"MAIL_FROM": "a@b.test"}), config.EnvProduction)
	if err == nil || !strings.Contains(err.Error(), "RESEND_API_KEY") || !strings.Contains(err.Error(), "SMTP_URL") {
		t.Errorf("production with neither RESEND_API_KEY nor SMTP_URL: %v", err)
	}
	both := map[string]string{"MAIL_FROM": "a@b.test", "RESEND_API_KEY": "k", "SMTP_URL": "smtp://mail.test"}
	if _, err := FromEnv(env(both), config.EnvProduction); err == nil {
		t.Error("both: want an error, as it can't say which was meant")
	}
	_, err = FromEnv(env(map[string]string{"MAIL_FROM": "not an address", "RESEND_API_KEY": "k"}), config.EnvProduction)
	if err == nil || !strings.Contains(err.Error(), "MAIL_FROM") {
		t.Errorf("a MAIL_FROM that isn't an address: %v", err)
	}
	s, err = FromEnv(env(map[string]string{"MAIL_FROM": "a@b.test", "RESEND_API_KEY": "k"}), config.EnvStaging)
	if _, ok := s.(Resend); err != nil || !ok {
		t.Errorf("staging: %T %v, want Resend", s, err)
	}
	s, err = FromEnv(env(map[string]string{"MAIL_FROM": "a@b.test", "SMTP_URL": "smtps://mail.test"}), config.EnvProduction)
	if smtp, ok := s.(SMTP); err != nil || !ok || smtp.Addr != "mail.test:465" || !smtp.TLS {
		t.Errorf("production with SMTP_URL: %#v %v, want SMTP over TLS", s, err)
	}
}

// SMTP_URL takes smtp:// or smtps://, a host, a port that defaults by scheme, and a user and password; anything else is
// refused by an error that names the setting and what it takes, never the value, which can hold a password.
func TestParseSMTPURL(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		raw, addr string
		tls, auth bool
	}{
		{"smtp://mail.test", "mail.test:587", false, false},
		{"smtp://mail.test:2525", "mail.test:2525", false, false},
		{"smtps://mail.test", "mail.test:465", true, false},
		{"smtp://user%40x.test:p%40ss@mail.test/", "mail.test:587", false, true},
		{"smtp://[::1]:1025", "[::1]:1025", false, false},
	} {
		s, err := ParseSMTPURL(c.raw, "a@x.test")
		if err != nil || s.Addr != c.addr || s.TLS != c.tls || (s.Auth != nil) != c.auth {
			t.Errorf("%s: %#v %v", c.raw, s, err)
		}
	}
	for _, raw := range []string{"mail.test", "http://hunter2@mail.test", "smtp://hunter2@", "smtp://u:hunter2@mail.test/x",
		"smtp://u:hunter2@mail.test?x=1", "smtp://u:hunter2@mail.test:%zz", ":hunter2"} {
		_, err := ParseSMTPURL(raw, "a@x.test")
		if err == nil || !strings.HasPrefix(err.Error(), "SMTP_URL ") || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: %v, want an error naming SMTP_URL alone", raw, err)
		}
	}
}

// An SMTP server that takes one message: no TLS, and AUTH PLAIN when auth is true. It returns its address and what
// it was sent, once the client has quit.
func fakeSMTP(t *testing.T, auth bool) (string, <-chan string) {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		tp := textproto.NewConn(conn)
		var log strings.Builder
		_ = tp.PrintfLine("220 fake ESMTP")
		for {
			line, err := tp.ReadLine()
			if err != nil {
				got <- log.String()
				return
			}
			log.WriteString(line + "\n")
			switch verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); verb {
			case "EHLO":
				if auth {
					_ = tp.PrintfLine("250-fake\r\n250 AUTH PLAIN")
				} else {
					_ = tp.PrintfLine("250 fake")
				}
			case "AUTH":
				_ = tp.PrintfLine("235 ok")
			case "DATA":
				_ = tp.PrintfLine("354 go on")
				data, _ := tp.ReadDotBytes()
				log.Write(data)
				_ = tp.PrintfLine("250 queued")
			case "QUIT":
				_ = tp.PrintfLine("221 bye")
				got <- log.String()
				return
			default:
				_ = tp.PrintfLine("250 ok")
			}
		}
	}()
	return l.Addr().String(), got
}

// A message goes to the server from MAIL_FROM's address to its recipient, with a Date and a Message-ID on the
// sender's domain; with a user, it signs in first.
func TestSMTPSend(t *testing.T) {
	t.Parallel()
	for _, auth := range []bool{false, true} {
		addr, got := fakeSMTP(t, auth)
		raw := "smtp://" + addr
		if auth {
			raw = "smtp://user:secret@" + addr
		}
		s, err := ParseSMTPURL(raw, "Harbinger <hello@x.test>")
		if err != nil {
			t.Fatal(err)
		}
		// PLAIN, over a connection without TLS, only to this machine: the fake server's 127.0.0.1.
		if err := s.Send(t.Context(), Message{To: "a@x.test", Subject: "Hi", Text: "Hello.\n"}); err != nil {
			t.Fatalf("auth %v: %v", auth, err)
		}
		log := <-got
		for _, want := range []string{"MAIL FROM:<hello@x.test>", "RCPT TO:<a@x.test>", "Message-ID: <", "@x.test>",
			"Date: ", "Hello."} {
			if !strings.Contains(log, want) {
				t.Errorf("auth %v: sent %q, want %q in it", auth, log, want)
			}
		}
		if strings.Contains(log, "AUTH PLAIN") != auth {
			t.Errorf("auth %v: sent %q", auth, log)
		}
	}
}

// With a user, a server that doesn't offer AUTH is refused rather than sent to unsigned; the error never quotes the
// password.
func TestSMTPAuthMissing(t *testing.T) {
	t.Parallel()
	addr, _ := fakeSMTP(t, false)
	s, err := ParseSMTPURL("smtp://user:hunter2@"+addr, "hello@x.test")
	if err != nil {
		t.Fatal(err)
	}
	err = s.Send(t.Context(), Message{To: "a@x.test", Subject: "Hi", Text: "Hello."})
	if err == nil || !strings.Contains(err.Error(), "AUTH") || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("%v, want a refusal without the password", err)
	}
}

// Resend gets the message as its API takes it; a failure names the status, never the body, which could quote the
// message.
func TestResend(t *testing.T) {
	t.Parallel()
	var got struct {
		From    string   `json:"from"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
		To      []string `json:"to"`
	}
	var auth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.UnmarshalRead(r.Body, &got)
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
		_ = json.UnmarshalRead(r.Body, &body)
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
