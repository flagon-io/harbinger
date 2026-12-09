package mail

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

func TestFromEnvFailsClosed(t *testing.T) {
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
