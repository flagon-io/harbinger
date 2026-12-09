package server

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/ratelimit"
)

// registerMCP serves the MCP server at POST /mcp (internal/mcp), proving its callers with the edge's credentials and
// counting each request against the same rate limit, once. Its tools are the operations that opted in, each call
// dispatched through the API's own router. GET and DELETE are 405, as for any method a route doesn't take
// (unmatched).
func (h *Handler) registerMCP(cfg config.Config, edge Edge) {
	s := &mcp.Server{ResourceMetadata: httpapi.ResourceMetadataURL(cfg.PublicURL, auth.ResourceMCP),
		Tools: mcp.ToolsFrom(h.api.OpenAPI()), Dispatch: h.dispatch}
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

// dispatchedKey carries a tool call's principal to the edge. Unexported, and set only by dispatch: nothing from
// outside can put a principal there.
type dispatchedKey struct{}

// dispatch serves a tool call's request through the API's router, edge included, as p: the request's context is the
// MCP request's, so its log line, which names the tool, carries the same request_id.
func (h *Handler) dispatch(ctx context.Context, p auth.Principal, tool string, r *http.Request) mcp.Response {
	start := time.Now()
	r = r.WithContext(context.WithValue(ctx, dispatchedKey{}, p))
	rec := &capture{header: http.Header{}, status: http.StatusOK}
	h.mux.ServeHTTP(rec, r)
	h.logRequest(r, rec.status, start, "tool", tool)
	return mcp.Response{Status: rec.status, Header: rec.header, Body: rec.body.Bytes()}
}

// capture keeps a response whole.
type capture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *capture) Header() http.Header         { return c.header }
func (c *capture) Write(b []byte) (int, error) { return c.body.Write(b) }
func (c *capture) WriteHeader(code int)        { c.status = code }
