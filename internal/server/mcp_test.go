package server

import (
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

// serve sends a request to h for url (its host the request's Host), with header, and returns the response.
func serve(h http.Handler, method, url, body string, header http.Header) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, url, r)
	maps.Copy(req.Header, header)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}`

func pingBy(token string) http.Header {
	header := http.Header{"Mcp-Protocol-Version": {"2025-11-25"}}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	return header
}

// The MCP server is POST / on its own host, behind the request ID like every route: a request without a token is
// 401 with the MCP server's resource metadata, built from MCP_PUBLIC_URL, and only an MCP token is let through. The
// host matches in any case, with or without its default port.
func TestMCPEndpoint(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}})
	want := `Bearer realm="harbinger", resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource"` +
		`, scope="user:read workspaces:read"`
	for _, url := range []string{"https://mcp.example.test/", "https://MCP.Example.test:443/"} {
		if rec := serve(h, http.MethodPost, url, ping, pingBy("")); rec.Code != 401 ||
			rec.Header().Get("WWW-Authenticate") != want || rec.Header().Get(RequestIDHeader) == "" {
			t.Errorf("%s, no token: %d %v, want 401 with %s", url, rec.Code, rec.Header(), want)
		}
	}
	for _, token := range []string{"alice-token", "hbp_reader", "hba_acme"} {
		rec := serve(h, http.MethodPost, "https://mcp.example.test/", ping, pingBy(token))
		if rec.Code != 401 || !strings.Contains(rec.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
			t.Errorf("by %s: %d %v, want 401 invalid_token", token, rec.Code, rec.Header())
		}
	}
	if rec := serve(h, http.MethodPost, "https://mcp.example.test/", ping, pingBy("hba_mcp")); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"result":{}`) {
		t.Errorf("by an MCP token: %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := serve(h, http.MethodDelete, "https://mcp.example.test/", "", nil); rec.Code != 405 ||
		rec.Header().Get("Allow") != "GET, HEAD, POST" {
		t.Errorf("DELETE /: %d %v, want 405 allowing GET and POST", rec.Code, rec.Header())
	}
}

// On the MCP server's host there's the endpoint, the landing page and the resource metadata, and nothing else: the
// API's routes, its probes included, are 404 there. On the API's host, /mcp is nothing, and neither is the MCP
// server's metadata; a host that's neither is the API's.
func TestMCPHostServesNothingElse(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}},
		fakeService{})
	for _, path := range []string{"/fakes", "/healthz", "/readyz", "/openapi.json", "/mcp", "/docs", "/nope",
		"/.well-known/oauth-protected-resource/mcp"} {
		rec := serve(h, http.MethodGet, "https://mcp.example.test"+path, "", nil)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "The MCP server is at POST /.") {
			t.Errorf("GET %s on the MCP host: %d %s, want 404", path, rec.Code, rec.Body)
		}
	}
	if rec := serve(h, http.MethodPost, "https://mcp.example.test/fakes", ping, pingBy("hba_mcp")); rec.Code != 404 {
		t.Errorf("POST /fakes on the MCP host: %d, want 404", rec.Code)
	}
	for _, path := range []string{"/mcp", "/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp"} {
		if rec := serve(h, http.MethodPost, "https://api.example.test"+path, ping, pingBy("hba_mcp")); rec.Code != 404 {
			t.Errorf("POST %s on the API: %d, want 404", path, rec.Code)
		}
		if rec := serve(h, http.MethodGet, "https://api.example.test"+path, "", nil); rec.Code != 404 {
			t.Errorf("GET %s on the API: %d, want 404", path, rec.Code)
		}
	}
	for _, host := range []string{"api.example.test", "harbinger.internal:8080", "mcp.example.test.evil.test",
		"evil.test"} {
		if rec := serve(h, http.MethodGet, "http://"+host+"/fakes", "", nil); rec.Code != http.StatusTeapot {
			t.Errorf("GET /fakes at %s: %d, want the API's 418", host, rec.Code)
		}
		if rec := serve(h, http.MethodPost, "http://"+host+"/", ping, pingBy("hba_mcp")); rec.Code == 200 {
			t.Errorf("POST / at %s: 200, want it not the MCP server", host)
		}
	}
}

// A browser at the MCP server's address gets the landing page, under a CSP allowing its own style and script
// alone; a client of the earlier revision looking for an event stream gets 405.
func TestMCPLanding(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{}, whoService{})
	rec := serve(h, http.MethodGet, "https://mcp.example.test/", "", http.Header{"Accept": {"text/html"}})
	csp := rec.Header().Get("Content-Security-Policy")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "script-src 'sha256-") {
		t.Fatalf("GET /: %d %v", rec.Code, rec.Header())
	}
	for _, text := range []string{"<code id=\"url\">https://mcp.example.test</code>", "<main",
		`href="https://docs.example.test/api/mcp"`, `href="https://app.example.test/login"`, "get-scoped-who"} {
		if !strings.Contains(rec.Body.String(), text) {
			t.Errorf("the landing page lacks %s", text)
		}
	}
	rec = serve(h, http.MethodGet, "https://mcp.example.test/", "", http.Header{"Accept": {"text/event-stream"}})
	if rec.Code != 405 || rec.Header().Get("Allow") != "POST" {
		t.Errorf("GET / for an event stream: %d %v, want 405 allowing POST", rec.Code, rec.Header())
	}
}

// The MCP server's resource metadata is built from configuration: its resource is MCP_PUBLIC_URL and its
// authorization server PUBLIC_URL, whatever the request says its host is.
func TestMCPResourceMetadata(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})
	for _, url := range []string{"https://mcp.example.test", "https://MCP.EXAMPLE.TEST:443"} {
		rec := serve(h, http.MethodGet, url+"/.well-known/oauth-protected-resource", "",
			http.Header{"X-Forwarded-Host": {"evil.test"}, "Forwarded": {"host=evil.test"}})
		var doc struct {
			Resource             string   `json:"resource"`
			AuthorizationServers []string `json:"authorization_servers"`
			ScopesSupported      []string `json:"scopes_supported"`
			Bearer               []string `json:"bearer_methods_supported"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", url, rec.Code, rec.Body)
		}
		if doc.Resource != "https://mcp.example.test" || len(doc.AuthorizationServers) != 1 ||
			doc.AuthorizationServers[0] != "https://api.example.test" || len(doc.Bearer) != 1 ||
			!strings.Contains(strings.Join(doc.ScopesSupported, " "), "workspaces:read") {
			t.Errorf("%s: %+v", url, doc)
		}
	}
}

// With a path of its own, the MCP server can share the API's host, as it does locally: its routes join the API's,
// its metadata is at the well-known path followed by its own, and the challenge says so.
func TestMCPOnTheAPIsHost(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.MCPPublicURL = "https://api.example.test/mcp"
	h := New(discard(), cfg, Edge{Credentials: fakeSessions{}}, fakeService{})
	rec := serve(h, http.MethodPost, "https://api.example.test/mcp", ping, pingBy(""))
	if rec.Code != 401 || !strings.Contains(rec.Header().Get("WWW-Authenticate"),
		`resource_metadata="https://api.example.test/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("POST /mcp: %d %v", rec.Code, rec.Header())
	}
	if rec := serve(h, http.MethodPost, "https://api.example.test/mcp", ping, pingBy("hba_mcp")); rec.Code != 200 {
		t.Errorf("POST /mcp by an MCP token: %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, http.MethodGet, "https://api.example.test/.well-known/oauth-protected-resource/mcp", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"resource":"https://api.example.test/mcp"`) {
		t.Errorf("the metadata: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, http.MethodGet, "https://api.example.test/mcp", "", nil); rec.Code != 200 {
		t.Errorf("GET /mcp: %d, want the landing page", rec.Code)
	}
	if rec := serve(h, http.MethodGet, "https://api.example.test/fakes", "", nil); rec.Code != http.StatusTeapot {
		t.Errorf("GET /fakes: %d, want the API's 418", rec.Code)
	}
}

// Coming soon closes the MCP server's host too: everything there but the icons is 404, with nothing about the probes.
func TestMCPHostComingSoon(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.ComingSoon = true
	h := New(discard(), cfg, Edge{})
	for _, path := range []string{"/", "/.well-known/oauth-protected-resource", "/healthz"} {
		rec := serve(h, http.MethodGet, "https://mcp.example.test"+path, "", nil)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "isn't open yet") {
			t.Errorf("GET %s while coming soon: %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := get(h, "/healthz", nil); rec.Code != 200 {
		t.Errorf("the API's probe while coming soon: %d", rec.Code)
	}
}

// Without an MCP_PUBLIC_URL, as in a test that doesn't need one, there's no MCP server at all.
func TestNoMCPServer(t *testing.T) {
	t.Parallel()
	h := New(discard(), config.Config{Env: config.EnvTest, PublicURL: "https://api.example.test"}, Edge{})
	if rec := serve(h, http.MethodPost, "https://mcp.example.test/", ping, pingBy("hba_mcp")); rec.Code != 405 {
		t.Errorf("POST /: %d, want the API's 405: its root takes GET alone", rec.Code)
	}
}
