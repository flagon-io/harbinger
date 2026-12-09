package apps_test

import (
	"encoding/json"
	"io"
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
	const api = "https://api.example.test"
	svc := apps.New(nil).WithPublicURL(api, "https://mcp.example.test")
	h := server.New(slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{Env: config.EnvTest, PublicURL: api},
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
		"authorization_endpoint":                         "https://example.test/oauth/authorize",
		"token_endpoint":                                 api + "/oauth/token",
		"revocation_endpoint":                            api + "/oauth/revoke",
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	} {
		if as[field] != want {
			t.Errorf("authorization server's %s: %v, want %v", field, as[field], want)
		}
	}
	if !has(as, "code_challenge_methods_supported", "S256") || !has(as, "token_endpoint_auth_methods_supported", "none") ||
		!has(as, "response_types_supported", "code") || !has(as, "grant_types_supported", "refresh_token") ||
		!has(as, "scopes_supported", "workspaces:read") || as["registration_endpoint"] != nil {
		t.Errorf("authorization server: %v", as)
	}
	doc := get("/.well-known/oauth-protected-resource")
	if doc["resource"] != api || !has(doc, "authorization_servers", api) ||
		!has(doc, "bearer_methods_supported", "header") {
		t.Errorf("the REST API's: %v, want the resource %s", doc, api)
	}
}
