package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
)

type madeToken struct {
	identity.PersonalAccessToken
	Token string `json:"token"`
}

// makeToken makes a token by session, and returns the answer and the token it made.
func (a *api) makeToken(sessionToken, body string, header http.Header) (*httptest.ResponseRecorder, madeToken) {
	a.t.Helper()
	rec := a.doWith(header, sessionToken, http.MethodPost, "/personal-access-tokens", body)
	var made madeToken
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec, made
}

func (a *api) tokens(sessionToken string) []identity.PersonalAccessToken {
	a.t.Helper()
	rec := a.do(sessionToken, http.MethodGet, "/personal-access-tokens", "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "[") {
		a.t.Fatalf("listing tokens: %d %s, want 200 and a bare list", rec.Code, rec.Body)
	}
	var list []identity.PersonalAccessToken
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		a.t.Fatal(err)
	}
	return list
}

// A token is made, shown once, works for what it holds and nothing else, is listed by its hint alone, and once
// revoked is 401 from the next request on; each person sees only their own.
func TestMakeUseRevokeAToken(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")

	rec, made := a.makeToken(ada.Token, `{"name":" Deploy script ","scopes":["user:read"],"expires_at":null}`, nil)
	if rec.Code != http.StatusCreated || !credential.Valid(credential.TokenPrefix, made.Token) ||
		rec.Header().Get("Location") != "/personal-access-tokens/"+made.ID.String() ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("making a token: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if made.Name != "Deploy script" || made.Hint != "hbp_…"+made.Token[len(made.Token)-4:] ||
		len(made.Scopes) != 1 || made.ExpiresAt != nil || made.LastUsedAt != nil || made.CreatedAt.IsZero() {
		t.Errorf("the token made: %+v", made.PersonalAccessToken)
	}
	if !strings.Contains(rec.Body.String(), `"expires_at":null`) || !strings.Contains(rec.Body.String(), `"last_used_at":null`) {
		t.Errorf("a token's empty times are null: %s", rec.Body)
	}

	if me := a.do(made.Token, http.MethodGet, "/users/me", ""); me.Code != http.StatusOK ||
		!strings.Contains(me.Body.String(), ada.User.ID.String()) {
		t.Errorf("/users/me by the token: %d %s", me.Code, me.Body)
	}
	for _, path := range []string{"/personal-access-tokens", "/sessions"} {
		if rec := a.do(made.Token, http.MethodGet, path, ""); rec.Code != http.StatusForbidden ||
			!strings.Contains(rec.Header().Get("WWW-Authenticate"), `error="insufficient_scope"`) {
			t.Errorf("GET %s by a token: %d %q, want 403 insufficient_scope", path, rec.Code,
				rec.Header().Get("WWW-Authenticate"))
		}
	}

	list := a.tokens(ada.Token)
	if len(list) != 1 || list[0].ID != made.ID || list[0].LastUsedAt == nil ||
		strings.Contains(a.do(ada.Token, http.MethodGet, "/personal-access-tokens", "").Body.String(),
			made.Token[4:20]) {
		t.Errorf("ada's tokens: %+v, want hers, used, with no secret", list)
	}
	if got := a.do(ada.Token, http.MethodGet, "/personal-access-tokens/"+made.ID.String(), ""); got.Code != http.StatusOK ||
		strings.Contains(got.Body.String(), `"token"`) {
		t.Errorf("getting her token: %d %s", got.Code, got.Body)
	}
	if len(a.tokens(bob.Token)) != 0 {
		t.Error("bob sees ada's token")
	}
	for _, path := range []string{"/personal-access-tokens/" + made.ID.String(),
		"/personal-access-tokens/" + typeid.PersonalAccessTokenID(uuid.NewV7()).String()} {
		if rec := a.do(bob.Token, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s as bob: %d, want 404", path, rec.Code)
		}
	}
	if rec := a.do(bob.Token, http.MethodGet, "/personal-access-tokens/"+made.ID.UUID().String(), ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("GET a token by its bare UUID: %d, want 422", rec.Code)
	}
	if rec := a.do(bob.Token, http.MethodDelete, "/personal-access-tokens/"+made.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("bob revoking ada's token: %d, want 204", rec.Code)
	}
	if rec := a.do(made.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("ada's token after bob tried to revoke it: %d, want 200", rec.Code)
	}

	for range 2 {
		if rec := a.do(ada.Token, http.MethodDelete, "/personal-access-tokens/"+made.ID.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("revoking her token: %d %s, want 204", rec.Code, rec.Body)
		}
	}
	if rec := a.do(made.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized ||
		rec.Header().Get("WWW-Authenticate") != `Bearer realm="harbinger", error="invalid_token"` {
		t.Errorf("the revoked token: %d %q, want 401 invalid_token", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if len(a.tokens(ada.Token)) != 0 {
		t.Error("a revoked token is still listed")
	}
	if rec := a.do(ada.Token, http.MethodGet, "/personal-access-tokens/"+made.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("getting a revoked token: %d, want 404", rec.Code)
	}
}

// What's wrong with a new token is 422, field by field, and nothing is made.
func TestTokenFieldsAreChecked(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	soon := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	for body, field := range map[string]string{
		`{"name":"   ","scopes":["user:read"],"expires_at":null}`:                              "name",
		`{"name":"","scopes":["user:read"],"expires_at":null}`:                                 "name",
		`{"name":"` + strings.Repeat("x", 101) + `","scopes":["user:read"],"expires_at":null}`: "name",
		`{"name":"x","scopes":[],"expires_at":null}`:                                           "scopes",
		`{"name":"x","scopes":["user:read"]}`:                                                  "expires_at",
		`{"name":"x"}`:                                                                         "scopes",
		`{"name":"x","scopes":["user:read","user:read"],"expires_at":null}`:                    "scopes",
		`{"name":"x","scopes":["user:read","users:delete"],"expires_at":null}`:                 "scopes.1",
		`{"name":"x","scopes":["user:read"],"expires_at":"` + soon(-time.Minute) + `"}`:        "expires_at",
		`{"name":"x","scopes":["user:read"],"expires_at":"` + soon(367*24*time.Hour) + `"}`:    "expires_at",
	} {
		rec, _ := a.makeToken(ada.Token, body, nil)
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors[field]) == 0 {
			t.Errorf("%s: %d %s, want 422 naming %s", body, rec.Code, rec.Body, field)
		}
	}
	if rec, made := a.makeToken(ada.Token, `{"name":"x","scopes":["user:read"],"expires_at":"`+
		soon(365*24*time.Hour)+`"}`, nil); rec.Code != http.StatusCreated || made.ExpiresAt == nil {
		t.Errorf("expiring in 365 days: %d %s", rec.Code, rec.Body)
	}
	if n := len(a.tokens(ada.Token)); n != 1 {
		t.Errorf("%d tokens made, want the one valid", n)
	}
}

// An expired token is 401, and still listed, its expiry in the past.
func TestExpiredTokens(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	_, made := a.makeToken(ada.Token, `{"name":"x","scopes":["user:read"],"expires_at":"`+
		time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`"}`, nil)
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.personal_access_tokens
		SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 second' WHERE id = $1`,
		made.ID); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(made.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("an expired token: %d, want 401", rec.Code)
	}
	if list := a.tokens(ada.Token); len(list) != 1 || list[0].ExpiresAt == nil || list[0].ExpiresAt.After(time.Now()) {
		t.Errorf("an expired token is listed, expired: %+v", list)
	}
}

// At most TokensPerUser of a person's work at once; one revoked, or expired, makes room. Another person's count is
// their own.
func TestTokensAreLimited(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	var last madeToken
	for i := range identity.TokensPerUser {
		var rec *httptest.ResponseRecorder
		if rec, last = a.makeToken(ada.Token, `{"name":"t`+strconv.Itoa(i)+`","scopes":["user:read"],"expires_at":null}`, nil); rec.Code != http.StatusCreated {
			t.Fatalf("token %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	rec, _ := a.makeToken(ada.Token, `{"name":"one more","scopes":["user:read"],"expires_at":null}`, nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Revoke one") {
		t.Errorf("one past the limit: %d %s, want 422", rec.Code, rec.Body)
	}
	if rec, _ := a.makeToken(bob.Token, `{"name":"bob's","scopes":["user:read"],"expires_at":null}`, nil); rec.Code != http.StatusCreated {
		t.Errorf("bob's first, with ada at her limit: %d", rec.Code)
	}
	a.do(ada.Token, http.MethodDelete, "/personal-access-tokens/"+last.ID.String(), "")
	if rec, _ := a.makeToken(ada.Token, `{"name":"after revoking","scopes":["user:read"],"expires_at":null}`, nil); rec.Code != http.StatusCreated {
		t.Errorf("after revoking one: %d %s, want 201", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/personal-access-tokens?limit=101", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("limit=101: %d, want 422", rec.Code)
	}
	page := a.do(ada.Token, http.MethodGet, "/personal-access-tokens?limit=20", "")
	if page.Code != http.StatusOK || !strings.Contains(page.Header().Get("Link"), `rel="next"`) {
		t.Errorf("a page of 20 of 50: %d, Link %q", page.Code, page.Header().Get("Link"))
	}
}

// Making a token asks for a recent sign-in: an older session is 401 with the step-up challenge and makes nothing,
// and signing in again passes.
func TestMakingATokenAsksForARecentSignIn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.sessions SET created_at = now() - interval '11 minutes'
		WHERE user_id = $1`, ada.User.ID); err != nil {
		t.Fatal(err)
	}
	rec, _ := a.makeToken(ada.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Confirm it's you to continue.") ||
		rec.Header().Get("WWW-Authenticate") != `Bearer realm="harbinger", error="insufficient_user_authentication", `+
			`error_description="Sign in again to continue.", max_age=600` {
		t.Errorf("by an 11-minute-old session: %d %q %s", rec.Code, rec.Header().Get("WWW-Authenticate"), rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("the older session, after: %d, want still signed in", rec.Code)
	}
	if len(a.tokens(ada.Token)) != 0 {
		t.Error("a token was made")
	}
	a.askCode(ada.User.Email)
	_, fresh := a.signIn(ada.User.Email, a.inbox.code(t, ada.User.Email))
	if rec, _ := a.makeToken(fresh.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil); rec.Code != http.StatusCreated {
		t.Errorf("by a new session: %d %s, want 201", rec.Code, rec.Body)
	}
}

// A retried make, with its Idempotency-Key, gets the first answer again but never the token: it's shown once.
func TestRetriedTokenNeverShowsTheSecretAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	key := http.Header{"Idempotency-Key": {uuid.NewV4().String()}}
	body := `{"name":"x","scopes":["user:read"],"expires_at":null}`
	first, made := a.makeToken(ada.Token, body, key)
	retry := a.doWith(key, ada.Token, http.MethodPost, "/personal-access-tokens", body)
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated ||
		retry.Header().Get("Idempotent-Replayed") != "true" || retry.Header().Get("Location") != first.Header().Get("Location") {
		t.Fatalf("the retry: %d %v %s", retry.Code, retry.Header(), retry.Body)
	}
	if strings.Contains(retry.Body.String(), `"token"`) || strings.Contains(retry.Body.String(), made.Token) ||
		!strings.Contains(retry.Body.String(), made.ID.String()) || retry.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("the replay: %s, Cache-Control %q; want the token's details, without the token", retry.Body,
			retry.Header().Get("Cache-Control"))
	}
	var stored []byte
	if err := a.pool.QueryRow(t.Context(), `SELECT body FROM identity.idempotency_keys WHERE completed_at IS NOT NULL
		AND position($1::bytea in body) > 0`, []byte(made.ID.String())).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), made.Token) || strings.Contains(string(stored), made.Token[4:34]) {
		t.Error("the kept answer holds the token")
	}
	if n := len(a.tokens(ada.Token)); n != 1 {
		t.Errorf("%d tokens made, want 1", n)
	}
}

// The scopes are anyone's to read, with how long a cache may keep them.
func TestListScopes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	rec := a.do("", http.MethodGet, "/scopes?limit=100", "")
	var list []identity.Scope
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list) < 3 ||
		rec.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("GET /scopes: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	names := map[string]bool{}
	for _, s := range list {
		names[s.Name] = s.Description != "" && len(s.Credentials) > 0 && s.Level != ""
	}
	if !slices.Contains(list[0].Credentials, "oauth_access_token") {
		t.Errorf("%s: an app's OAuth access token may hold what a person's own token may", list[0].Name)
	}
	for _, want := range []string{"user:read", "workspaces:read", "workspaces:write"} {
		if !names[want] {
			t.Errorf("%s isn't listed, described, with its level and who may hold it: %s", want, rec.Body)
		}
	}
	first := a.do("", http.MethodGet, "/scopes?limit=1", "")
	next, _ := strings.CutPrefix(first.Header().Get("Link"), "<")
	next, _, _ = strings.Cut(next, ">")
	if next == "" {
		t.Fatalf("a page of one has no next: %v", first.Header())
	}
	var page []identity.Scope
	if rec := a.do("", http.MethodGet, next, ""); json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page) != 1 ||
		page[0].Name != list[1].Name {
		t.Errorf("the second page: %s, want %s", rec.Body, list[1].Name)
	}
}
