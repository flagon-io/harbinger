package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The MCP server is at POST /mcp, behind the request ID like every route: GET and DELETE are 405, a request without
// a token is 401 with the MCP server's resource metadata, built from PUBLIC_URL, and a session's token is refused.
func TestMCPEndpoint(t *testing.T) {
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}})
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/mcp", nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
			t.Errorf("%s /mcp: %d %v, want 405 allowing POST", method, rec.Code, rec.Header())
		}
	}
	send := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	metadata := `resource_metadata="https://api.example.test/.well-known/oauth-protected-resource/mcp"`
	want := `Bearer realm="harbinger", ` + metadata + `, scope="user:read workspaces:read"`
	if rec := send(""); rec.Code != 401 || rec.Header().Get("WWW-Authenticate") != want ||
		rec.Header().Get(RequestIDHeader) == "" {
		t.Errorf("no token: %d %v, want 401 with %s", rec.Code, rec.Header(), want)
	}
	for _, token := range []string{"alice-token", "hbp_reader", "hba_acme"} {
		if rec := send(token); rec.Code != 401 || !strings.Contains(rec.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
			t.Errorf("by %s: %d %v, want 401 invalid_token", token, rec.Code, rec.Header())
		}
	}
	if rec := send("hba_mcp"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"result":{}`) {
		t.Errorf("by an MCP token: %d %s, want 200", rec.Code, rec.Body)
	}
}
