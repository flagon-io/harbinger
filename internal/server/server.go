// Package server is the API's HTTP surface: its routes, the request ID and access log every request gets, and serving
// them until the process is told to stop.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/errortracking"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// Handler is the API: its routes behind the request ID, the response headers and the access log.
type Handler struct {
	api     huma.API
	mux     *http.ServeMux
	log     *slog.Logger
	env     config.Env
	headers map[string]string
	mcp     *mcpHost // the MCP server's own host, when it has one (registerMCP)
	closed  bool     // coming soon: the probes alone are served
	origin  originLock
	clients clientSource
	// The metadata (RFC 9728) a 401's challenge names: the REST API's, and on the MCP server's host, its own.
	apiMetadata, mcpMetadata string
	draining                 atomic.Bool
	tracker                  *errortracking.Tracker // where a panic or a 5xx's cause is reported, or nil: nowhere
	// forwarded is a service's process (NewService): every request comes from the API, proved by its service token
	// (servicetoken.Guard), which says who the client is and gives the request its ID.
	forwarded bool
	// actions are the assistant's (Actions), derived once from the document.
	actions     []mcp.Tool
	actionsOnce sync.Once
}

// ReportTo sends each request's panic, and each 5xx's cause, to t (internal/errortracking), with its request's ID.
func (h *Handler) ReportTo(t *errortracking.Tracker) *Handler {
	h.tracker = t
	return h
}

// New returns the API's handler for cfg's environment and public URL, hosting services, logging each request to log.
// edge resolves each request's user and workspace before its operation runs. A service's operation under a name that
// isn't given to it (httpapi.Resources), or two services claiming the same route, is a mistake caught here, as the API
// starts, never at the first request.
func New(log *slog.Logger, cfg config.Config, edge Edge, services ...service.Service) *Handler {
	h := &Handler{mux: http.NewServeMux(), log: log, env: cfg.Env, headers: responseHeaders(), closed: cfg.ComingSoon,
		origin: newOriginLock(cfg.Origin), clients: clientSource{ClientIP: cfg.ClientIP, internalToken: []byte(cfg.InternalToken)},
		apiMetadata: httpapi.ResourceMetadataURL(cfg.PublicURL), mcpMetadata: httpapi.ResourceMetadataURL(cfg.MCPPublicURL)}
	edge.apiMetadata, edge.mcpMetadata = h.apiMetadata, h.mcpMetadata
	h.api = httpapi.New(h.mux, cfg.PublicURL, cfg.Sites)
	checkPermissions()
	as := httpapi.ClaimResources(h.api, httpapi.Resources)
	h.api.OpenAPI().OnAddOperation = append(h.api.OpenAPI().OnAddOperation, requireSecurity)
	h.api.UseMiddleware(edge.middleware(h.api))
	for _, svc := range services {
		if remote, ok := edge.Remotes[svc.Name()]; ok {
			as(svc.Name(), func() { newForwarder(svc.Name(), remote, log).register(h.api, h.mux, svc) })
			continue
		}
		as(svc.Name(), func() { svc.Register(h.api) })
		if r, ok := svc.(service.Router); ok {
			r.Routes(h.mux)
		}
	}
	registerProbes(h.mux, &h.draining)
	registerIcons(h.mux)
	registerLlms(h.mux, cfg)
	h.registerMCP(cfg, edge)
	return h
}

// NewService returns the handler of a process running services without the API: their operations and plain routes,
// for requests the API forwards (forward.go), each behind servicetoken.Guard (Internal mounts it so). The edge here
// takes each request as the API proved it: the principal and membership its token asserts, with no credential read
// and nothing counted again; the operation's own Security is checked again, against the token. There's no MCP server,
// no root's probes (Internal serves the process's), and no origin lock or coming-soon: the API is the only door, and
// says so for every request before forwarding it.
func NewService(log *slog.Logger, cfg config.Config, services ...service.Service) *Handler {
	h := &Handler{mux: http.NewServeMux(), log: log, env: cfg.Env, headers: responseHeaders(), forwarded: true,
		apiMetadata: httpapi.ResourceMetadataURL(cfg.PublicURL), mcpMetadata: httpapi.ResourceMetadataURL(cfg.MCPPublicURL)}
	edge := Edge{Workspaces: servicetoken.Memberships{}, apiMetadata: h.apiMetadata, mcpMetadata: h.mcpMetadata}
	h.api = httpapi.New(h.mux, cfg.PublicURL, cfg.Sites)
	checkPermissions()
	as := httpapi.ClaimResources(h.api, httpapi.Resources)
	h.api.OpenAPI().OnAddOperation = append(h.api.OpenAPI().OnAddOperation, requireSecurity)
	h.api.UseMiddleware(edge.middleware(h.api))
	for _, svc := range services {
		as(svc.Name(), func() { svc.Register(h.api) })
		if r, ok := svc.(service.Router); ok {
			r.Routes(h.mux)
		}
	}
	return h
}

// OpenAPI is the API's OpenAPI document, every hosted service's operations in it.
func (h *Handler) OpenAPI() *huma.OpenAPI { return h.api.OpenAPI() }

// Drain makes readiness fail, so no new traffic is sent here, while requests keep being served.
func (h *Handler) Drain() { h.draining.Store(true) }

// ServeHTTP gives the request its ID, finds its client's address (clientSource), checks it came through the proxy in
// front (originLock), serves it, and logs it: one line per request, except the probes, which are asked every few
// seconds and would bury everything else, and the icons (isIcon). A request the origin lock is about says so on its
// line (origin_lock), served or not.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.forwarded {
		h.serveForwarded(w, r)
		return
	}
	start := time.Now()
	id := newRequestID()
	for name, value := range h.headers {
		w.Header().Set(name, value)
	}
	w.Header().Set(RequestIDHeader, id)
	// Every response says how it may be cached. Most are someone's own data, which no shared cache may keep and the
	// client revalidates; an operation can say otherwise (httpapi.NoStore), as the probes do, and an error never is.
	w.Header().Set("Cache-Control", CacheDefault)
	rejected := new(bool) // set by the edge when the request's token isn't a live session's
	fromApp := h.clients.fromApp(r)
	unproven := h.origin.unproven(h.origin.proves(r)) && !fromApp
	ctx := context.WithValue(auth.WithClientIP(WithRequestID(r.Context(), id), h.clients.clientIP(r, fromApp)),
		rejectedTokenKey{}, rejected)
	ctx = errortracking.WithRequest(ctx, h.tracker, id, r.Method)
	r = r.WithContext(ctx)
	// The MCP server's host has its own routes, and nothing of the API's: chosen by the configured host, which a
	// request can only match, never name.
	mux, onMCP := h.mux, h.mcp != nil && h.mcp.serves(r.Host)
	if onMCP {
		mux = h.mcp.mux
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK, rejectedToken: rejected,
		resourceMetadata: h.apiMetadata}
	if onMCP {
		rec.resourceMetadata = h.mcpMetadata
	}
	probe, icon := !onMCP && isProbe(r.URL.Path), isIcon(r.URL.Path)
	unproven = unproven && !probe // a platform's health checks reach the process directly
	h.serve(rec, r, mux, onMCP, probe || icon, unproven && h.origin.refuses())
	if probe || icon {
		return
	}
	var attrs []any
	if onMCP {
		attrs = append(attrs, "host", "mcp")
	}
	if unproven {
		// Never the secret, or what was sent in its place: only that the request came without it.
		attrs = append(attrs, "origin_lock", string(h.origin.mode))
	}
	h.logRequest(r, rec.status, start, attrs...)
}

// serveForwarded answers a request the API forwarded, in a service's process: its ID, its client's address, who it's
// from and where it acts are all in its context already (servicetoken.Guard). A 401 here gets no challenge of its own:
// the API's statusRecorder gives it one, knowing what the caller sent, which this process never sees; one the
// operation wrote itself (a step-up's) goes back as it is.
func (h *Handler) serveForwarded(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := RequestID(r.Context())
	if id == "" {
		id = newRequestID()
		r = r.WithContext(WithRequestID(r.Context(), id))
	}
	for name, value := range h.headers {
		w.Header().Set(name, value)
	}
	w.Header().Set(RequestIDHeader, id)
	w.Header().Set("Cache-Control", CacheDefault)
	r = r.WithContext(errortracking.WithRequest(r.Context(), h.tracker, id, r.Method))
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK, noChallenge: true}
	h.serve(rec, r, h.mux, false, false, false)
	h.logRequest(r, rec.status, start, "forwarded", true)
}

// serve answers the request with mux; open is a path served before launch too (the probes and the icons). A panic is recovered here, not by net/http, which would drop the connection
// with no answer and no access log line: it's logged with its stack, reported (internal/errortracking) and, unless
// the response has begun, answered 500 in the API's error shape. http.ErrAbortHandler, a handler's deliberate abort,
// goes on to net/http as it's meant to.
func (h *Handler) serve(rec *statusRecorder, r *http.Request, mux *http.ServeMux, onMCP, open, refused bool) {
	ctx := r.Context()
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		if v == http.ErrAbortHandler { //nolint:errorlint // net/http matches the panic by identity, so this must too
			panic(v)
		}
		h.log.ErrorContext(ctx, "request panicked", "route", r.Pattern, "panic", fmt.Sprint(v),
			"stack", string(debug.Stack()))
		errortracking.Panic(ctx, r.Pattern, v)
		if !rec.wrote {
			httpapi.WriteError(rec, http.StatusInternalServerError, "Something went wrong on our side. Try again in a moment.")
		}
		rec.status = http.StatusInternalServerError
	}()
	if refused {
		// Came without the origin secret: around the proxy in front, its protections and the client's address missing.
		httpapi.WriteError(rec, http.StatusForbidden, "Reach Harbinger at its own address, not this one.")
	} else if h.closed && !open {
		// Before launch the API is there for the platform (Fly's checks, a deploy's smoke test), not for callers.
		httpapi.WriteError(rec, http.StatusNotFound, "Harbinger isn't open yet.")
	} else if !overridden(r) {
		httpapi.WriteError(rec, http.StatusBadRequest, "The only method X-HTTP-Method-Override takes is QUERY, on a POST.")
	} else if _, pattern := mux.Handler(r); pattern == "" {
		h.unmatched(rec, r, mux, onMCP)
	} else {
		mux.ServeHTTP(rec, r)
	}
}

// overridden turns a POST with X-HTTP-Method-Override: QUERY into the QUERY it stands for, for a client or a proxy
// that can't send one (httpapi.RegisterQuery), and reports whether r may go on: a request without the header may, and
// one with any other override may not, since an override that could turn a request into a DELETE would let a request
// do what it doesn't say. The header goes once it's done its work, so a forward to a service's process is the QUERY.
func overridden(r *http.Request) bool {
	values, ok := r.Header[http.CanonicalHeaderKey(httpapi.MethodOverrideHeader)]
	if !ok {
		return true
	}
	if r.Method != http.MethodPost || len(values) != 1 || !strings.EqualFold(strings.TrimSpace(values[0]), httpapi.QueryMethod) {
		return false
	}
	r.Method = httpapi.QueryMethod
	r.Header.Del(httpapi.MethodOverrideHeader)
	return true
}

// logRequest writes a request's access log line, with attrs after what every line has.
func (h *Handler) logRequest(r *http.Request, status int, start time.Time, attrs ...any) {
	// The route's pattern, never the raw path or its query string: those are data, and unbounded.
	route := r.Pattern
	if route == "" {
		route = "unmatched"
	}
	// A 5xx is ours to fix: it's logged as an error, so alerting on errors finds it. A 4xx is the caller's, and info.
	level := slog.LevelInfo
	if status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	h.log.Log(r.Context(), level, "request", append([]any{"method", r.Method, "route", route, "status", status,
		"duration_ms", time.Since(start).Milliseconds()}, attrs...)...)
}

// unmatched answers a request no route of mux takes, in the API's error shape: 405, with Allow, for a method the
// path doesn't take, and 404 for a path it doesn't have.
func (h *Handler) unmatched(w http.ResponseWriter, r *http.Request, mux *http.ServeMux, onMCP bool) {
	probe := &headerRecorder{header: http.Header{}, status: http.StatusNotFound}
	mux.ServeHTTP(probe, r) // the mux's own answer: 404, or 405 with Allow
	if probe.status == http.StatusMethodNotAllowed {
		w.Header().Set("Allow", probe.header.Get("Allow"))
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "This path doesn't take "+r.Method+". Allow lists the methods it does.")
		return
	}
	if onMCP {
		httpapi.WriteError(w, http.StatusNotFound, "There's nothing here. The MCP server is at POST /.")
		return
	}
	httpapi.WriteError(w, http.StatusNotFound, "There's nothing here. GET / lists the API's routes.")
}

// headerRecorder keeps a response's status and headers and drops its body.
type headerRecorder struct {
	header http.Header
	status int
}

func (r *headerRecorder) Header() http.Header         { return r.header }
func (r *headerRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (r *headerRecorder) WriteHeader(code int)        { r.status = code }

// CacheDefault is every response's Cache-Control unless its operation sets another: kept by the client alone, and
// revalidated before it's reused. Errors are CacheError.
const (
	CacheDefault = "private, no-cache"
	CacheError   = "no-store"
)

// responseHeaders are on every response. noindex keeps the API out of search in every environment, production's
// included: its JSON, its OpenAPI document and the MCP server's page are for clients and agents, and the docs site is
// where people find the API.
func responseHeaders() map[string]string {
	return map[string]string{
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains",
		"X-Content-Type-Options":    "nosniff",
		"X-Robots-Tag":              "noindex",
	}
}

// statusRecorder keeps a response's status, and gives every 401, whichever part of the API wrote it, its challenge
// (httpapi.Challenge): the one place a 401 gets WWW-Authenticate, so none can go without.
type statusRecorder struct {
	http.ResponseWriter
	status           int
	rejectedToken    *bool
	resourceMetadata string
	wrote            bool // whether the response has begun: a panic after it can't be answered 500
	noChallenge      bool // a service's process: the API challenges its 401s (serveForwarded)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status, r.wrote = code, true
	if code >= http.StatusBadRequest {
		r.Header().Set("Cache-Control", CacheError) // an error is about this request: never kept, never reused
	}
	if code == http.StatusUnauthorized && r.Header().Get("WWW-Authenticate") == "" && !r.noChallenge {
		r.Header().Set("WWW-Authenticate", httpapi.Challenge(r.resourceMetadata, r.rejectedToken != nil && *r.rejectedToken))
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// shutdownTimeout is how long requests in flight get to finish once the process is told to stop.
const shutdownTimeout = 10 * time.Second

// Drainer is a handler whose readiness can be failed: the API's (Handler) or a process's internal listener's
// (Internal).
type Drainer interface {
	http.Handler
	Drain()
}

// Run serves h at addr until ctx ends, then shuts down gracefully: readiness fails, the listener closes, and requests
// in flight get up to shutdownTimeout to finish. It speaks HTTP/1.1, and HTTP/2 over TLS where a proxy in front
// offers it; the internal listener, on the private network alone, speaks HTTP/2 without TLS too (internal/rpc).
func Run(ctx context.Context, log *slog.Logger, addr string, h Drainer) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	if _, ok := h.(*Internal); ok {
		srv.Protocols = new(http.Protocols)
		srv.Protocols.SetHTTP1(true)
		srv.Protocols.SetUnencryptedHTTP2(true)
		log = log.With("listener", "internal")
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "listening", "addr", ln.Addr().String())
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.InfoContext(ctx, "shutting down")
	h.Drain()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// checkPermissions refuses to start when a permission conflicts with one nobody declared: every permission an
// operation may name is declared by now, by each client package as it loads (internal/access).
func checkPermissions() {
	if err := access.Check(); err != nil {
		panic("server: " + err.Error())
	}
}
