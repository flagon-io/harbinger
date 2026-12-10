package identity_test

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/identity"
)

const firstPassword = "correct horse battery staple"

// passwordPerson signs up someone new with a password, and returns their first session.
func (a *api) passwordPerson(name string) session {
	a.t.Helper()
	email := address(name)
	if rec := a.signUp(email, firstPassword, name); rec.Code != http.StatusAccepted {
		a.t.Fatalf("signing up %s: %d %s", email, rec.Code, rec.Body)
	}
	rec, s := a.signIn(email, a.inbox.code(a.t, email))
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("signing in %s: %d %s", email, rec.Code, rec.Body)
	}
	return s
}

// stale makes a session's sign-in an hour old: past what an operation asking for a recent sign-in takes.
func (a *api) stale(token string) {
	a.t.Helper()
	sum := sha256.Sum256([]byte(token))
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE identity.sessions SET created_at = now() - interval '1 hour'
		WHERE token_hash = $1`, sum[:]); err != nil {
		a.t.Fatal(err)
	}
}

func (a *api) putPassword(token, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do(token, http.MethodPut, "/users/me/password", body)
}

// Changing a password takes the current one, signs out every other session of the person's and keeps this one,
// revokes their tokens, and emails their primary address; nobody else's sessions or tokens change.
func TestChangeYourPassword(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.passwordPerson("ada"), a.passwordPerson("bob")
	if !ada.User.HasPassword {
		t.Fatalf("a person who signed up with a password: has_password %v", ada.User.HasPassword)
	}
	_, elsewhere := a.passwordSignIn(ada.User.Email, firstPassword)
	_, token := a.makeToken(ada.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)
	_, bobs := a.makeToken(bob.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)

	for body, field := range map[string]string{
		`{"password":"plum kettle orbit lantern meadow"}`:                                        "current_password",
		`{"current_password":"not it at all, no","password":"plum kettle orbit lantern meadow"}`: "current_password",
		`{"current_password":"` + firstPassword + `","password":"short"}`:                        "password",
		`{"current_password":"` + firstPassword + `","password":"` + breachedPassword + `"}`:     "password",
	} {
		rec := a.putPassword(ada.Token, body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("%s: %d %s, want 422 on %s", body, rec.Code, rec.Body, field)
		}
	}

	before := a.inbox.count(ada.User.Email)
	rec := a.putPassword(ada.Token, `{"current_password":"`+firstPassword+`","password":"plum kettle orbit lantern meadow"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("changing her password: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/sessions/current", ""); rec.Code != http.StatusOK {
		t.Errorf("the session that changed it: %d, want 200", rec.Code)
	}
	if rec := a.do(elsewhere.Token, http.MethodGet, "/sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("her other session: %d, want 401", rec.Code)
	}
	if rec := a.do(token.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("her token: %d, want 401", rec.Code)
	}
	if rec := a.do(bob.Token, http.MethodGet, "/sessions/current", ""); rec.Code != http.StatusOK {
		t.Errorf("bob's session: %d, want 200", rec.Code)
	}
	if rec := a.do(bobs.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob's token: %d, want 200", rec.Code)
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, firstPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("her old password: %d, want 401", rec.Code)
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, "plum kettle orbit lantern meadow"); rec.Code != http.StatusCreated {
		t.Errorf("her new password: %d, want 201", rec.Code)
	}
	if a.inbox.count(ada.User.Email) != before+1 {
		t.Fatalf("%d emails, want 1", a.inbox.count(ada.User.Email)-before)
	}
	m := a.inbox.last(t, ada.User.Email)
	if !strings.Contains(m.Subject, "password was changed") || strings.Contains(m.Text, "plum kettle") {
		t.Errorf("the email: %s\n%s", m.Subject, m.Text)
	}
}

// Changing a password asks for a recent sign-in, and only a session may: never a token.
func TestChangingAPasswordNeedsARecentSignIn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.passwordPerson("ada")
	writer, _ := a.plantToken(ada.User.ID.String(), []string{"user:read", "user:write"}, nil)
	body := `{"current_password":"` + firstPassword + `","password":"plum kettle orbit lantern meadow"}`
	if rec := a.putPassword(writer, body); rec.Code != http.StatusForbidden {
		t.Errorf("by a token: %d, want 403", rec.Code)
	}
	a.stale(ada.Token)
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		rec := a.do(ada.Token, method, "/users/me/password", body)
		if rec.Code != http.StatusUnauthorized ||
			rec.Header().Get("WWW-Authenticate") != httpapi.RecentSignInChallenge {
			t.Errorf("%s by a session an hour old: %d %q, want 401 asking for a sign-in", method, rec.Code,
				rec.Header().Get("WWW-Authenticate"))
		}
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, firstPassword); rec.Code != http.StatusCreated {
		t.Errorf("her password, unchanged: %d, want 201", rec.Code)
	}
}

// Wrong current passwords count against the address's limit on passwords, as signing in does: past it, 429.
func TestCurrentPasswordsAreLimited(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.passwordPerson("ada")
	wrong := `{"current_password":"wrong wrong wrong wrong","password":"plum kettle orbit lantern meadow"}`
	for i := range identity.PasswordsPerAddress {
		if rec := a.putPassword(ada.Token, wrong); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("wrong password %d: %d %s, want 422", i+1, rec.Code, rec.Body)
		}
	}
	rec := a.putPassword(ada.Token, `{"current_password":"`+firstPassword+`","password":"plum kettle orbit lantern meadow"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("past the limit: %d %s, want 429 with Retry-After", rec.Code, rec.Body)
	}
}

// Someone who signs in by codes alone sets a password without a current one, and can remove it again: then their
// password signs nobody in, and a code still does.
func TestSetAndRemoveAPassword(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	if ada.User.HasPassword {
		t.Fatal("a person who signed in by a code has a password")
	}
	a.pwned.setDown(true) // fails open, as at sign-up
	if rec := a.putPassword(ada.Token, `{"password":"`+breachedPassword+`"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("setting a first password, the breach check down: %d %s", rec.Code, rec.Body)
	}
	a.pwned.setDown(false)
	if m := a.inbox.last(t, ada.User.Email); !strings.Contains(m.Subject, "password was set") {
		t.Errorf("the email: %s", m.Subject)
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, breachedPassword); rec.Code != http.StatusCreated {
		t.Errorf("her new password: %d, want 201", rec.Code)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/users/me", ""); !strings.Contains(rec.Body.String(), `"has_password":true`) {
		t.Errorf("after setting one: %s", rec.Body)
	}

	for range 2 {
		if rec := a.do(ada.Token, http.MethodDelete, "/users/me/password", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("removing it: %d %s", rec.Code, rec.Body)
		}
	}
	if m := a.inbox.last(t, ada.User.Email); !strings.Contains(m.Subject, "password was removed") {
		t.Errorf("the email: %s", m.Subject)
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, breachedPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("the removed password: %d, want 401", rec.Code)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/users/me", ""); !strings.Contains(rec.Body.String(), `"has_password":false`) {
		t.Errorf("after removing it: %s", rec.Body)
	}
	a.askCode(ada.User.Email)
	if rec, _ := a.signIn(ada.User.Email, a.inbox.code(t, ada.User.Email)); rec.Code != http.StatusCreated {
		t.Errorf("a code, without a password: %d, want 201", rec.Code)
	}
}
