package apps_test

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/apps"
)

// The metadata documents are built from the API's public URL, whatever Host a request names: the authorization
// server's, and each resource's, its resource exactly the URL a token is issued for.
func TestMetadata(t *testing.T) {
	t.Parallel()
	const api = "https://api.example.test"
	sites := config.Sites{App: "https://app.example.test", Docs: "https://docs.example.test"}
	svc := apps.New(nil).WithPublicURL(api, "https://mcp.example.test", sites)
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest, PublicURL: api, Sites: sites},
		server.Edge{}, svc)
	get := func(path string) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "evil.example"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var doc map[string]any
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" ||
			json.Unmarshal(rec.Body.Bytes(), &doc) != nil {
			t.Fatalf("GET %s: %d %v %s", path, rec.Code, rec.Header(), rec.Body)
		}
		return doc
	}
	has := func(doc map[string]any, field, value string) bool {
		list, _ := doc[field].([]any)
		return slices.Contains(list, any(value))
	}

	as := get("/.well-known/oauth-authorization-server")
	for field, want := range map[string]any{
		"issuer":                                         api,
		"authorization_endpoint":                         "https://app.example.test/oauth/authorize",
		"token_endpoint":                                 api + "/oauth/token",
		"revocation_endpoint":                            api + "/oauth/revoke",
		"client_id_metadata_document_supported":          true,
		"service_documentation":                          "https://docs.example.test/api/reference",
		"authorization_response_iss_parameter_supported": true,
	} {
		if as[field] != want {
			t.Errorf("authorization server's %s: %v, want %v", field, as[field], want)
		}
	}
	if !has(as, "code_challenge_methods_supported", "S256") || !has(as, "token_endpoint_auth_methods_supported", "none") ||
		!has(as, "token_endpoint_auth_methods_supported", "client_secret_basic") ||
		!has(as, "response_types_supported", "code") || !has(as, "grant_types_supported", "refresh_token") ||
		!has(as, "scopes_supported", "workspaces:read") || as["registration_endpoint"] != nil {
		t.Errorf("authorization server: %v", as)
	}
	doc := get("/.well-known/oauth-protected-resource")
	if doc["resource"] != api || !has(doc, "authorization_servers", api) ||
		!has(doc, "bearer_methods_supported", "header") {
		t.Errorf("the REST API's: %v, want the resource %s", doc, api)
	}
	if doc["resource_documentation"] != "https://docs.example.test/api/reference" {
		t.Errorf("the REST API's documentation: %v", doc["resource_documentation"])
	}
}

// An install without docs names no documentation: both fields are optional, and none is better than nowhere.
func TestMetadataWithoutDocs(t *testing.T) {
	t.Parallel()
	const api = "https://api.example.test"
	sites := config.Sites{App: "https://harbinger.example.test"}
	svc := apps.New(nil).WithPublicURL(api, "https://mcp.example.test", sites)
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest, PublicURL: api, Sites: sites},
		server.Edge{}, svc)
	for path, field := range map[string]string{
		"/.well-known/oauth-authorization-server": "service_documentation",
		"/.well-known/oauth-protected-resource":   "resource_documentation",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var doc map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
		if _, ok := doc[field]; ok {
			t.Errorf("GET %s names %s without docs", path, field)
		}
		if path == "/.well-known/oauth-authorization-server" &&
			doc["authorization_endpoint"] != "https://harbinger.example.test/oauth/authorize" {
			t.Errorf("consent: %v, want the configured app's", doc["authorization_endpoint"])
		}
	}
}
