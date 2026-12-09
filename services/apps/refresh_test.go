package apps

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/securitylog"
)

// pair is an access token and a refresh token.
type pair struct{ access, refresh string }

func (c *consent) pair(status int, out map[string]any) pair {
	c.t.Helper()
	access, _ := out["access_token"].(string)
	refresh, _ := out["refresh_token"].(string)
	if status != http.StatusOK || access == "" || refresh == "" {
		c.t.Fatalf("tokens: %d %v", status, out)
	}
	return pair{access, refresh}
}

func refreshing(token string, with map[string]string) url.Values {
	f := url.Values{"grant_type": {"refresh_token"}, "client_id": {agentCLI}, "refresh_token": {token}}
	for k, v := range with {
		f.Set(k, v)
	}
	return f
}

// live reports whether an access token still proves someone.
func (c *consent) live(token string) bool {
	c.t.Helper()
	_, err := c.svc.authenticate(c.t.Context(), token)
	if err != nil && !errors.Is(err, auth.ErrNoCredential) {
		c.t.Fatal(err)
	}
	return err == nil
}

func (c *consent) logged(user uuid.UUID, action string) int {
	c.t.Helper()
	var n int
	if err := database.AsUser(c.t.Context(), c.pool, user, func(tx pgx.Tx) error {
		return tx.QueryRow(c.t.Context(), `SELECT count(*) FROM securitylog.user_events WHERE action = $1`, action).
			Scan(&n)
	}); err != nil {
		c.t.Fatal(err)
	}
	return n
}

// Every refresh rotates; a retired refresh token presented again revokes its family, and leaves the grant's other
// family, the same app on another device, working. A refresh only narrows, keeps its resource and its client, and
// stops working unused.
func TestRefresh(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	alice := uuid.NewV7()
	acme := databasetest.NewTenant()
	laptop := c.pair(c.token(exchange(c.code(alice, nil, acme), nil)))
	desktop := c.pair(c.token(exchange(c.code(alice, nil), nil)))

	rotated := c.pair(c.token(refreshing(laptop.refresh, nil)))
	if rotated.refresh == laptop.refresh || !c.live(rotated.access) {
		t.Fatalf("a refresh that didn't rotate")
	}
	if status, out := c.token(refreshing(laptop.refresh, nil)); status != 400 || out["error"] != "invalid_grant" {
		t.Errorf("a retired refresh token: %d %v", status, out)
	}
	if c.live(rotated.access) || c.live(laptop.access) {
		t.Errorf("reuse left the family's access tokens working")
	}
	if status, _ := c.token(refreshing(rotated.refresh, nil)); status != 400 {
		t.Errorf("reuse left the family's newest refresh token working: %d", status)
	}
	if c.logged(alice, securitylog.RefreshTokenReused) != 1 {
		t.Errorf("the reuse isn't in alice's security log")
	}
	if told := c.letters.to(alice); len(told) == 0 || told[len(told)-1] != "An app was signed out of your Harbinger account" {
		t.Errorf("alice wasn't told of the reuse: %v", told)
	}
	if !c.live(desktop.access) {
		t.Errorf("reuse on the laptop revoked the desktop's family")
	}

	for _, tc := range []struct {
		name  string
		with  map[string]string
		error string
	}{
		{"a wider scope", map[string]string{"scope": "user:write"}, "invalid_scope"},
		{"another resource", map[string]string{"resource": testMCP}, "invalid_grant"},
		{"a resource not ours", map[string]string{"resource": "https://other.example"}, "invalid_target"},
		{"another client", map[string]string{"client_id": hostedAgent}, "invalid_grant"},
		{"a secret", map[string]string{"client_secret": "s"}, "invalid_client"},
	} {
		if _, out := c.token(refreshing(desktop.refresh, tc.with)); out["error"] != tc.error {
			t.Errorf("%s: %v, want %s", tc.name, out, tc.error)
		}
	}
	status, out := c.token(refreshing(desktop.refresh, map[string]string{"scope": "workspaces:read",
		"resource": testAPI}))
	narrowed := c.pair(status, out)
	if out["scope"] != "workspaces:read" {
		t.Errorf("narrowing: %v", out)
	}
	if _, out := c.token(refreshing(narrowed.refresh, map[string]string{"scope": "user:read"})); out["error"] !=
		"invalid_scope" {
		t.Errorf("widening back after narrowing: %v", out)
	}

	if _, err := c.pool.Exec(t.Context(), `UPDATE apps.refresh_tokens SET expires_at = now() - interval '1 second'
		WHERE token_hash = $1`, hash(narrowed.refresh)); err != nil {
		t.Fatal(err)
	}
	if _, out := c.token(refreshing(narrowed.refresh, nil)); out["error"] != "invalid_grant" {
		t.Errorf("a refresh token unused for 30 days: %v", out)
	}
}

// Revocation is 200 whatever the token; it revokes an access token alone, or a refresh token's whole family, and only
// the client's own.
func TestRevoke(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	alice := uuid.NewV7()
	tokens := c.pair(c.token(exchange(c.code(alice, nil, databasetest.NewTenant()), nil)))
	revoke := func(token, client string) {
		t.Helper()
		form := url.Values{"token": {token}, "client_id": {client}}
		req := httptest.NewRequest(http.MethodPost, "/oauth/revoke", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("revoking: %d %s", rec.Code, rec.Body)
		}
	}

	revoke("hba_unknown", agentCLI)
	revoke(tokens.access, hostedAgent)
	if !c.live(tokens.access) {
		t.Errorf("another client revoked the token")
	}
	revoke(tokens.access, agentCLI)
	if c.live(tokens.access) {
		t.Errorf("a revoked access token still works")
	}
	fresh := c.pair(c.token(refreshing(tokens.refresh, nil)))
	if !c.live(fresh.access) {
		t.Errorf("revoking an access token revoked its family")
	}
	revoke(fresh.refresh, agentCLI)
	if c.live(fresh.access) {
		t.Errorf("revoking a refresh token left its family's access token working")
	}
	if _, out := c.token(refreshing(fresh.refresh, nil)); out["error"] != "invalid_grant" {
		t.Errorf("a revoked refresh token: %v", out)
	}
	if n := c.logged(alice, securitylog.TokenRevoked); n != 2 {
		t.Errorf("%d revocations in alice's security log, want 2", n)
	}
}
