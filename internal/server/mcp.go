package server

import (
	"context"
	"net/http"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/ratelimit"
)

// registerMCP serves the MCP server at POST /mcp (internal/mcp), proving its callers with the edge's credentials and
// counting each request against the same rate limit, once. GET and DELETE are 405, as for any method a route doesn't
// take (unmatched).
func (h *Handler) registerMCP(cfg config.Config, edge Edge) {
	s := &mcp.Server{ResourceMetadata: httpapi.ResourceMetadataURL(cfg.PublicURL, auth.ResourceMCP)}
	if edge.Credentials != nil {
		s.Authenticate = edge.Credentials.Authenticate
	}
	if edge.Limits != nil {
		s.Limit = func(ctx context.Context, header http.Header) bool {
			r := edge.Limits.Take(ctx, ratelimit.Caller(ctx))
			for name, value := range edge.Limits.Headers(r) {
				header.Set(name, value)
			}
			return r.Allowed
		}
	}
	h.mux.Handle(http.MethodPost+" "+mcp.Path, s)
}
