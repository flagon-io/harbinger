package mcp

import (
	"encoding/json"
	"net/http"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

// ResourceMetadata is the MCP server's protected resource metadata (RFC 9728): what it is, and which authorization
// server issues its tokens. Built from configuration, never from a request, and served at its well-known path on the
// MCP server's host (httpapi.ResourceMetadataPath), the URL a 401's challenge names.
type ResourceMetadata struct {
	// Resource is the MCP server's identifier, the resource a token must be issued for (config.MCPPublicURL).
	Resource string `json:"resource"`
	// AuthorizationServers is the API, the one issuer (config.PublicURL).
	AuthorizationServers []string `json:"authorization_servers"`
	// ScopesSupported are the scopes an OAuth access token may hold.
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
	ResourceName           string   `json:"resource_name"`
	// ResourceDocumentation is the docs site's page on connecting a client.
	ResourceDocumentation string `json:"resource_documentation"`
}

// NewResourceMetadata is the metadata of the MCP server at resource, whose tokens issuer issues, documented at docs.
func NewResourceMetadata(resource, issuer, docs string) ResourceMetadata {
	scopes := []string{}
	for _, s := range scope.All() {
		if scope.Holds(credential.OAuthAccessToken, s.Name) {
			scopes = append(scopes, s.Name)
		}
	}
	return ResourceMetadata{Resource: resource, AuthorizationServers: []string{issuer}, ScopesSupported: scopes,
		BearerMethodsSupported: []string{"header"}, ResourceName: "Harbinger's MCP server",
		ResourceDocumentation: docs}
}

// ServeHTTP serves the document. It's public and the same for everyone, so any shared cache may keep it a while, and
// any page may read it: a client running in a browser discovers the authorization server from it too.
func (m ResourceMetadata) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(m)
}
