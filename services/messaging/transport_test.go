package messaging_test

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/services/messaging"
)

// Twilio's transport posts the text as Twilio's Messages API takes it, with the account's credentials, the message's
// ID as its idempotency token and where to report; a refusal is permanent or not as its code says.
func TestTwilioTransport(t *testing.T) {
	t.Parallel()
	var got url.Values
	var user, pass, token, path string
	status, answer := http.StatusCreated, `{"sid":"SM123"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got, path, token = r.PostForm, r.URL.Path, r.Header.Get("I-Twilio-Idempotency-Token")
		user, pass, _ = r.BasicAuth()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	tw := messaging.NewTwilio("AC1", "secret-token", srv.URL)
	m := messaging.Outgoing{ID: uuid.NewV7(), Channel: "sms", From: "+15005550006", To: "+14155550123", Body: "Hi.",
		StatusCallback: "https://api.example.test/messaging-callbacks/twilio/w/status"}
	r, err := tw.Send(t.Context(), m)
	if err != nil || r.ID != "SM123" || r.Provider != "twilio" || r.Delivered {
		t.Fatalf("send: %+v %v", r, err)
	}
	if path != "/2010-04-01/Accounts/AC1/Messages.json" || user != "AC1" || pass != "secret-token" ||
		token != m.ID.String() || got.Get("To") != m.To || got.Get("From") != m.From || got.Get("Body") != "Hi." ||
		got.Get("StatusCallback") != m.StatusCallback {
		t.Errorf("posted %s %v as %s", path, got, user)
	}
	for _, tc := range []struct {
		status    int
		answer    string
		permanent bool
	}{
		{http.StatusBadRequest, `{"code":21610,"message":"unsubscribed"}`, true},
		{http.StatusTooManyRequests, `{"code":20429,"message":"too many"}`, false},
		{http.StatusInternalServerError, `oops`, false},
	} {
		status, answer = tc.status, tc.answer
		_, err := tw.Send(t.Context(), m)
		var pe *messaging.ProviderError
		if !errors.As(err, &pe) || pe.Permanent != tc.permanent {
			t.Errorf("%d %s: %v, want permanent %v", tc.status, tc.answer, err, tc.permanent)
		}
	}
}

// Resend's transport posts the email as Resend's API takes it, with the message's ID as its idempotency key and the
// workspace and message as tags, which its events carry back.
func TestResendTransport(t *testing.T) {
	t.Parallel()
	var body map[string]any
	var auth, key string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		auth, key = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"id":"re_1","name":"validation_error","message":"bad"}`)
	}))
	defer srv.Close()
	rs := messaging.NewResend("re_key", srv.URL)
	m := messaging.Outgoing{ID: uuid.NewV7(), Workspace: uuid.NewV7(), Channel: "email", From: "hello@acme.example",
		FromName: "Acme, Inc.", ReplyTo: "office@acme.example", To: "ada@example.com", Subject: "Hi", Body: "Hello.",
		Headers: map[string]string{"List-Unsubscribe": "<https://x>"}}
	r, err := rs.Send(t.Context(), m)
	if err != nil || r.ID != "re_1" {
		t.Fatalf("send: %+v %v", r, err)
	}
	tags, _ := body["tags"].([]any)
	if auth != "Bearer re_key" || key != m.ID.String() || body["from"] != `"Acme, Inc." <hello@acme.example>` ||
		body["text"] != "Hello." || len(tags) != 2 {
		t.Errorf("posted %v", body)
	}
	status = http.StatusUnprocessableEntity
	var pe *messaging.ProviderError
	if _, err := rs.Send(t.Context(), m); !errors.As(err, &pe) || !pe.Permanent || pe.Code != "validation_error" {
		t.Errorf("a refusal: %v", err)
	}
}
