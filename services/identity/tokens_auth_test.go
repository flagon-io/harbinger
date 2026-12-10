package identity_test

import (
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// person signs up someone new by a code, and returns their session.
func (a *api) person(name string) session {
	a.t.Helper()
	email := address(name)
	a.askCode(email)
	rec, s := a.signIn(email, a.inbox.code(a.t, email))
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("signing in %s: %d %s", email, rec.Code, rec.Body)
	}
	return s
}

// plantToken keeps a personal access token for user straight in the table, as making one would, and returns it and
// its ID: for testing how the edge takes tokens apart from the operation that makes them.
func (a *api) plantToken(user string, scopes []string, expiresAt *time.Time) (secret, id string) {
	a.t.Helper()
	secret, err := credential.New(credential.TokenPrefix)
	if err != nil {
		a.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(secret))
	if err := a.pool.QueryRow(a.t.Context(), `INSERT INTO identity.personal_access_tokens
		(user_id, name, token_hash, token_hint, scopes, expires_at, created_at)
		VALUES ($1, 'planted', $2, $3, $4, $5, now() - interval '1 day') RETURNING id::text`,
		stored(user), sum[:], credential.Hint(secret), scopes, expiresAt).Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return secret, id
}

// stored is an ID as a query takes it: the UUID in a TypeID, or a UUID's text as it is.
func stored(id string) string {
	if _, u, err := typeid.Split(id); err == nil {
		return u.String()
	}
	return id
}

// lastUsed is when a token was last used, or the zero time.
func (a *api) lastUsed(id string) time.Time {
	a.t.Helper()
	var at *time.Time
	if err := a.pool.QueryRow(a.t.Context(), `SELECT last_used_at FROM identity.personal_access_tokens WHERE id = $1`,
		id).Scan(&at); err != nil {
		a.t.Fatal(err)
	}
	if at == nil {
		return time.Time{}
	}
	return *at
}

// A working token acts for its person, within its scopes; a mistyped, revoked or expired one is 401 everywhere, a
// public operation's included, and never anyone.
func TestTokensAuthenticate(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	reader, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	bobs, _ := a.plantToken(bob.User.ID.String(), []string{"user:read"}, nil)

	for token, want := range map[string]string{reader: ada.User.ID.String(), bobs: bob.User.ID.String()} {
		rec := a.do(token, http.MethodGet, "/users/me", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"`+want+`"`) {
			t.Errorf("/users/me by a token: %d %s, want its person's", rec.Code, rec.Body)
		}
	}
	if rec := a.do(reader, http.MethodGet, "/sessions", ""); rec.Code != http.StatusForbidden ||
		rec.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("a session's operation by a token: %d %v, want 403 with a challenge", rec.Code, rec.Header())
	}

	mistyped := reader[:len(reader)-1] + string(rune(reader[len(reader)-1])^1)
	revoked, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.personal_access_tokens SET revoked_at = now()
		WHERE token_hash = sha256($1::bytea)`, []byte(revoked)); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	expired, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, &past)
	for name, token := range map[string]string{"mistyped": mistyped, "revoked": revoked, "expired": expired,
		"unknown": mustToken(t)} {
		for _, path := range []string{"/users/me", "/sign-in-codes"} {
			method := http.MethodGet
			if path == "/sign-in-codes" {
				method = http.MethodPost
			}
			rec := a.do(token, method, path, `{"email":"`+address("x")+`"}`)
			if rec.Code != http.StatusUnauthorized ||
				rec.Header().Get("WWW-Authenticate") != `Bearer realm="harbinger", error="invalid_token"` {
				t.Errorf("%s token, %s %s: %d %q, want 401 invalid_token", name, method, path, rec.Code,
					rec.Header().Get("WWW-Authenticate"))
			}
		}
	}
}

// A token's last use is marked as it's used, at most once a minute.
func TestTokensMarkTheirLastUse(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	token, id := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	if !a.lastUsed(id).IsZero() {
		t.Fatal("a token never used has a last use")
	}
	a.do(token, http.MethodGet, "/users/me", "")
	first := a.lastUsed(id)
	if time.Since(first).Abs() > 5*time.Second {
		t.Fatalf("used just now: last used %v", first)
	}
	a.do(token, http.MethodGet, "/users/me", "")
	if again := a.lastUsed(id); !again.Equal(first) {
		t.Errorf("used again within the minute: last used %v, want %v unmoved", again, first)
	}
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.personal_access_tokens
		SET last_used_at = now() - interval '2 minutes' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	a.do(token, http.MethodGet, "/users/me", "")
	if moved := a.lastUsed(id); time.Since(moved).Abs() > 5*time.Second {
		t.Errorf("used two minutes after its last use: last used %v, want now", moved)
	}
}

func mustToken(t *testing.T) string {
	t.Helper()
	s, err := credential.New(credential.TokenPrefix)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
