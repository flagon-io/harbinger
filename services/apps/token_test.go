package apps

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// code is a code from user's approval of a request params(with) makes, reaching workspaces.
func (c *consent) code(user uuid.UUID, with map[string]any, workspaces ...uuid.UUID) string {
	c.t.Helper()
	p := session(user, time.Minute)
	var req AuthorizationRequest
	if rec := c.post(p, "/authorization-requests", params(with), &req); rec.Code != http.StatusCreated {
		c.t.Fatalf("POST /authorization-requests: %d %s", rec.Code, rec.Body)
	}
	ids := make([]string, len(workspaces))
	for i, w := range workspaces {
		ids[i] = typeid.WorkspaceID(w).String()
	}
	body := map[string]any{"decision": "approve", "workspace_mode": "selected", "workspaces": ids}
	var out Decision
	rec := c.post(p, "/authorization-requests/"+req.ID.String()+"/decisions", body, &out)
	u, _ := url.Parse(out.RedirectTo)
	if rec.Code != http.StatusCreated || u.Query().Get("code") == "" {
		c.t.Fatalf("approving: %d %s", rec.Code, rec.Body)
	}
	return u.Query().Get("code")
}

// token posts form to /oauth/token, with headers in pairs, returning the status and the answer's fields.
func (c *consent) token(form url.Values, headers ...string) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" {
		c.t.Errorf("a token answer without no-store: %v", rec.Header())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// exchange is the form exchanging code as the coding agent would, changed by with (an empty value removes one).
func exchange(code string, with map[string]string) url.Values {
	f := url.Values{"grant_type": {"authorization_code"}, "client_id": {agentCLI}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {"http://127.0.0.1:53682/callback"}}
	for k, v := range with {
		if v == "" {
			f.Del(k)
		} else {
			f.Set(k, v)
		}
	}
	return f
}

// A code is exchanged once, by its client, with its redirect URI, verifier and resource: anything else is refused and
// leaves the code to the right request; a second exchange revokes what the first issued.
func TestCodeExchange(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	alice := uuid.NewV7()
	code := c.code(alice, nil, databasetest.NewTenant())

	for _, tc := range []struct {
		name    string
		form    url.Values
		headers []string
		status  int
		error   string
	}{
		{"a wrong verifier", exchange(code, map[string]string{"code_verifier": strings.Repeat("a", 43)}), nil, 400,
			"invalid_grant"},
		{"no verifier", exchange(code, map[string]string{"code_verifier": ""}), nil, 400, "invalid_request"},
		{"another redirect URI", exchange(code, map[string]string{"redirect_uri": "http://127.0.0.1:53683/callback"}),
			nil, 400, "invalid_grant"},
		{"another client", exchange(code, map[string]string{"client_id": hostedAgent}), nil, 400, "invalid_grant"},
		{"another resource", exchange(code, map[string]string{"resource": testMCP}), nil, 400,
			"invalid_grant"},
		{"a resource not ours", exchange(code, map[string]string{"resource": "https://other.example"}), nil, 400,
			"invalid_target"},
		{"an unknown code", exchange("hbc_x", nil), nil, 400, "invalid_grant"},
		{"a secret", exchange(code, map[string]string{"client_secret": "s"}), nil, 401, "invalid_client"},
		{"basic authentication", exchange(code, nil), []string{"Authorization", "Basic YTpi"}, 401, "invalid_client"},
		{"a password grant", exchange(code, map[string]string{"grant_type": "password"}), nil, 400,
			"unsupported_grant_type"},
	} {
		status, out := c.token(tc.form, tc.headers...)
		if status != tc.status || out["error"] != tc.error {
			t.Errorf("%s: %d %v, want %d %s", tc.name, status, out, tc.status, tc.error)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(`{"grant_type":"authorization_code"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "invalid_request") {
		t.Errorf("JSON: %d %s, want invalid_request", rec.Code, rec.Body)
	}

	status, out := c.token(exchange(code, map[string]string{"resource": testAPI}))
	access, _ := out["access_token"].(string)
	refresh, _ := out["refresh_token"].(string)
	if status != 200 || !credential.Valid(credential.AccessTokenPrefix, access) ||
		!credential.Valid(credential.RefreshTokenPrefix, refresh) || out["token_type"] != "Bearer" ||
		out["expires_in"] != float64(3600) || out["scope"] != "user:read workspaces:read" {
		t.Fatalf("exchanging: %d %v", status, out)
	}
	revoked := func() bool {
		t.Helper()
		var at *time.Time
		if err := c.pool.QueryRow(t.Context(), `SELECT f.revoked_at FROM apps.access_tokens t
			JOIN apps.token_families f ON f.id = t.family_id WHERE t.token_hash = $1`, hash(access)).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at != nil
	}
	if revoked() {
		t.Errorf("a fresh family, revoked")
	}
	if status, out := c.token(exchange(code, nil)); status != 400 || out["error"] != "invalid_grant" || !revoked() {
		t.Errorf("a replayed code: %d %v, revoking the first exchange's family: %v", status, out, revoked())
	}

	// A code for the MCP server is exchanged for it, and for nothing else.
	mcp := c.code(alice, map[string]any{"resource": []string{testMCP}})
	if status, out := c.token(exchange(mcp, nil)); status != 400 || out["error"] != "invalid_grant" {
		t.Errorf("an MCP code, for the API by default: %d %v", status, out)
	}
	if status, _ := c.token(exchange(mcp, map[string]string{"resource": testMCP})); status != 200 {
		t.Errorf("an MCP code, for the MCP server: %d", status)
	}
}
