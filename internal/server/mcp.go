package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// registerMCP serves the MCP server (internal/mcp) at cfg.MCPPublicURL: POST to it is the endpoint, GET the landing
// page, and its resource metadata is at the well-known path on its host. On a host of its own, as deployed, it gets a
// router of its own (h.mcp), which ServeHTTP picks by the request's Host, compared with the configured one, serving
// the icons (registerIcons) too: every other path there is 404, so the REST API can't be reached through it. On the
// API's host, as locally, its routes join the API's. Unset, as in tests that don't need it, there's no MCP server.
//
// Callers are proved with the edge's credentials, and each request counts once against the same rate limit. Its
// tools are the operations that opted in, each call dispatched through the API's own router. A method a route
// doesn't take is 405 (unmatched).
func (h *Handler) registerMCP(cfg config.Config, edge Edge) {
	if cfg.MCPPublicURL == "" {
		return
	}
	u, err := url.Parse(cfg.MCPPublicURL)
	if err != nil {
		panic("server: MCPPublicURL " + err.Error()) // config.Load checked it
	}
	mux := h.mux
	if api, _ := url.Parse(cfg.PublicURL); !strings.EqualFold(u.Host, api.Host) {
		h.mcp = &mcpHost{mux: http.NewServeMux(), host: strings.ToLower(u.Host), scheme: u.Scheme}
		mux = h.mcp.mux
		registerIcons(mux)
	}
	endpoint := u.Path
	if endpoint == "" {
		endpoint = "/{$}"
	}
	tools := mcp.ToolsFrom(h.api.OpenAPI())
	docs := cfg.Sites.DocsURL("/api/mcp")
	landing, err := mcp.NewLanding(mcp.Page{URL: cfg.MCPPublicURL, Docs: docs, Tools: tools,
		SignIn: cfg.Sites.AppURL("/login"), Settings: cfg.Sites.AppURL("/settings")})
	if err != nil {
		panic("server: the MCP server's landing page: " + err.Error())
	}
	s := &mcp.Server{ResourceMetadata: httpapi.ResourceMetadataURL(cfg.MCPPublicURL), Tools: tools,
		Dispatch: h.dispatch, Reach: edge.Reach}
	if caller, ok := mcp.AppToolsFrom(h.api.OpenAPI()); ok {
		s.AppTools = &caller
	}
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
	mux.Handle(http.MethodPost+" "+endpoint, s)
	mux.Handle(http.MethodGet+" "+endpoint, landing)
	mux.Handle(http.MethodGet+" "+httpapi.ResourceMetadataPath(cfg.MCPPublicURL),
		mcp.NewResourceMetadata(cfg.MCPPublicURL, cfg.PublicURL, docs))
}

// mcpHost is the MCP server's own host, and its router.
type mcpHost struct {
	mux          *http.ServeMux
	host, scheme string
}

// serves reports whether a request for host (its Host header) is the MCP server's: the configured host, in any case,
// with or without its scheme's default port. Any other host is the API's, Fly's checks and the private network's
// included.
func (m *mcpHost) serves(host string) bool {
	host = strings.ToLower(host)
	switch m.scheme {
	case "https":
		host = strings.TrimSuffix(host, ":443")
	case "http":
		host = strings.TrimSuffix(host, ":80")
	}
	return host == m.host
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

// Actions are the operations the assistant may call for a person (httpapi.ForAssistant), as tools: every one in the
// document, whichever service registered it, so what a service adds the assistant has, with nothing of its own.
func (h *Handler) Actions() []mcp.Tool {
	h.actionsOnce.Do(func() { h.actions = mcp.OperationsFrom(h.api.OpenAPI(), httpapi.ForAssistant) })
	return h.actions
}

// Act serves an action's request through the API's router, edge included, as p, the person asking, marked as through
// the assistant (auth.ViaAssistant): the edge takes it only for an operation the assistant may call, then checks it
// as any request of theirs, membership and role included, and what the operation records says it came through the
// assistant.
func (h *Handler) Act(ctx context.Context, p auth.Principal, t mcp.Tool, r *http.Request) mcp.Response {
	p.Via = auth.ViaAssistant
	return h.dispatch(ctx, p, t.Name, r)
}

// ErrNotAWorkflow is acting as a workflow with a principal that isn't one (auth.Principal.AsWorkflow).
var ErrNotAWorkflow = errors.New("server: the principal isn't a workflow acting")

// AsWorkflow serves a workflow's action through the API's router, edge included, as p, a workflow acting
// (auth.Principal.AsWorkflow), with no token: the edge takes it for any operation a workspace's own token may call
// (auth.Workspace), with p's scopes, and a role no more than its owner's in the workspace now, then checks it as any
// request, and what the operation records names the workflow, its owner and its run as who did it.
func (h *Handler) AsWorkflow(ctx context.Context, p auth.Principal, r *http.Request) (mcp.Response, error) {
	if !p.AsWorkflow() || p.Via != "" || p.Resource != "" {
		return mcp.Response{}, ErrNotAWorkflow
	}
	start := time.Now()
	r = r.WithContext(context.WithValue(ctx, dispatchedKey{}, p))
	rec := &capture{header: http.Header{}, status: http.StatusOK}
	h.mux.ServeHTTP(rec, r)
	h.logRequest(r, rec.status, start, "workflow_run_id", typeid.WorkflowRunID(p.Workflow.Run).String())
	return mcp.Response{Status: rec.status, Header: rec.header, Body: rec.body.Bytes()}, nil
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
