package apps

import (
	"encoding/json/v2"
	"net/http"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/signing"
)

// AuthorizationServerMetadataPath is where the authorization server's metadata is.
//
// The metadata a client reads to find how to authorize (docs/engineering/apps.md#endpoints): the authorization
// server's (RFC 8414), and the REST API's as a protected resource (RFC 9728). Every URL in them is built from the
// API's public URL, never from a request's Host, so a request can't make them point elsewhere.
const AuthorizationServerMetadataPath = "/.well-known/oauth-authorization-server"

// The authorization server's endpoints on the API.
const (
	TokenPath  = "/oauth/token"
	RevokePath = "/oauth/revoke"
)

// WithPublicURL returns the service at the API's public URL (https://api.useharbinger.com), the issuer and the base
// of every URL its metadata names, with the MCP server at mcpURL (config.MCPPublicURL), the resource its tokens are
// issued for, and the rest of the install at sites: the app, whose consent page authorizes, and the docs, where it has
// them, which document it.
func (s *Service) WithPublicURL(publicURL, mcpURL string, sites config.Sites) *Service {
	s.publicURL, s.mcpURL, s.sites = publicURL, mcpURL, sites
	return s
}

// resourceURL is the URL a resource is named by (RFC 8707): the API's for the REST API, and the MCP server's own.
func (s *Service) resourceURL(r auth.Resource) string {
	if r == auth.ResourceMCP {
		return s.mcpURL
	}
	return s.publicURL
}

// Routes implements service.Router: the authorization server's metadata, and the REST API's, and the keys that
// check what Harbinger signs for apps (signing.JWKSPath). The MCP server serves its own, on its host (internal/mcp).
func (s *Service) Routes(mux service.Mux) {
	mux.HandleFunc("GET "+AuthorizationServerMetadataPath, s.authorizationServerMetadata)
	mux.HandleFunc("GET "+signing.JWKSPath, s.jwks)
	mux.HandleFunc("GET "+httpapi.ResourceMetadataPath(s.publicURL), s.resourceMetadata(auth.ResourceAPI))
	mux.HandleFunc("POST "+TokenPath, s.token)
	mux.HandleFunc("POST "+RevokePath, s.revoke)
}

// oauthScopes are the scopes an OAuth access token may hold, by name.
func oauthScopes() []string {
	var names []string
	for _, sc := range scope.All() {
		if scope.Holds(credential.OAuthAccessToken, sc.Name) {
			names = append(names, sc.Name)
		}
	}
	return names
}

func (s *Service) authorizationServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeMetadata(w, s.documented("service_documentation", map[string]any{
		"issuer":                                         s.publicURL,
		"authorization_endpoint":                         s.sites.AuthorizeURL(),
		"token_endpoint":                                 s.publicURL + TokenPath,
		"revocation_endpoint":                            s.publicURL + RevokePath,
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token", "client_credentials"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_basic"},
		"revocation_endpoint_auth_methods_supported":     []string{"none", "client_secret_basic"},
		"scopes_supported":                               oauthScopes(),
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	}))
}

// documented is doc with the API's reference as its field, where the install has docs: the field is optional (RFC
// 8414, RFC 9728), so without them it's left out rather than naming nowhere.
func (s *Service) documented(field string, doc map[string]any) map[string]any {
	if reference := s.sites.ReferenceURL(); reference != "" {
		doc[field] = reference
	}
	return doc
}

func (s *Service) resourceMetadata(r auth.Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeMetadata(w, s.documented("resource_documentation", map[string]any{
			"resource":                 s.resourceURL(r),
			"authorization_servers":    []string{s.publicURL},
			"scopes_supported":         oauthScopes(),
			"bearer_methods_supported": []string{"header"},
		}))
	}
}

// writeMetadata answers with a metadata document: public, the same for everyone, so any origin may read it and a
// cache may keep it an hour.
func writeMetadata(w http.ResponseWriter, doc map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.MarshalWrite(w, doc)
}
