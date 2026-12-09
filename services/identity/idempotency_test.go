package identity_test

import (
	"net/http"
	"testing"
	"uuid"
)

// A sign-up retried with its Idempotency-Key gets the first answer again, and sends one email; the same key from
// another network is that caller's own.
func TestRetriedSignUpIsReplayed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	email := address("retry")
	key := http.Header{"Idempotency-Key": {uuid.NewV4().String()}}
	body := `{"email":"` + email + `","password":"correct horse battery staple","name":"Ada"}`

	first := a.doWith(key, "", http.MethodPost, "/sign-ups", body)
	retry := a.doWith(key, "", http.MethodPost, "/sign-ups", body)
	if first.Code != http.StatusAccepted || retry.Code != http.StatusAccepted ||
		retry.Body.String() != first.Body.String() || retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("retry: %d %v %s, want the first answer replayed", retry.Code, retry.Header(), retry.Body)
	}
	if retry.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("replay's Cache-Control %q, want no-store", retry.Header().Get("Cache-Control"))
	}
	if n := a.inbox.count(email); n != 1 {
		t.Errorf("sent %d emails, want 1", n)
	}
	if rec := a.doWith(key, "", http.MethodPost, "/sign-ups", `{"email":"`+address("other")+
		`","password":"correct horse battery staple","name":"Ada"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("the same key, another body: %d, want 400", rec.Code)
	}
	a.client = newClient()
	if rec := a.doWith(key, "", http.MethodPost, "/sign-ups", body); rec.Code != http.StatusAccepted ||
		rec.Header().Get("Idempotent-Replayed") != "" {
		t.Errorf("another network's same key: %d %v, want its own 202", rec.Code, rec.Header())
	}
}
