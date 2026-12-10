package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/requestid"
	internalrpc "github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// PublicPrefix is where a service's process serves its public operations on its internal listener, for the API alone:
// a forwarded GET /workspaces/{workspaceId} is GET /public/workspaces/{workspaceId} there.
const PublicPrefix = "/public"

// Remote is where a service that isn't in this process runs: its process's internal listener (Origin, the service's
// <NAME>_URL), and the key this process signs its service tokens with.
type Remote struct {
	Origin string
	Signer *servicetoken.Signer
	// Transport carries the forwarded requests: nil for the default, a test's to reach a server of its own.
	Transport http.RoundTripper
}

// forwarder forwards one remote service's operations to its process.
type forwarder struct {
	service string
	remote  Remote
	client  *http.Client
	log     *slog.Logger
}

func newForwarder(name string, remote Remote, log *slog.Logger) *forwarder {
	transport := remote.Transport
	if transport == nil {
		// HTTP/2 without TLS, on the private network, as internal calls are (internalrpc.H2C): requests share a few
		// connections kept open, rather than each opening its own.
		t := internalrpc.H2C()
		t.ResponseHeaderTimeout = forwardTimeout
		transport = t
	}
	return &forwarder{service: name, remote: remote, client: &http.Client{Transport: transport}, log: log}
}

// forwardTimeout bounds how long the API waits for a service's answer to begin: longer than any operation should
// take, so it only ever ends one that's stuck.
const forwardTimeout = 30 * time.Second

// register registers svc's operations on api as forwarded: each is in the document as if it ran here, and runs the
// edge as any other (who, how much, what, where), then, instead of the operation, forward. Its plain routes
// (service.Router), which never pass the edge, are forwarded as they come.
func (f *forwarder) register(api huma.API, mux *http.ServeMux, svc service.Service) {
	svc.Register(forwardingAPI{API: api, middlewares: append(slices.Clone(api.Middlewares()), f.operation)})
	if r, ok := svc.(service.Router); ok {
		r.Routes(forwardingMux{mux: mux, f: f})
	}
}

// forwardingAPI is the API with one middleware more, after the edge: the forward, which never calls the operation.
type forwardingAPI struct {
	huma.API
	middlewares huma.Middlewares
}

func (a forwardingAPI) Middlewares() huma.Middlewares { return a.middlewares }

// forwardingMux registers a service's plain routes as forwarded.
type forwardingMux struct {
	mux *http.ServeMux
	f   *forwarder
}

func (m forwardingMux) Handle(pattern string, _ http.Handler) {
	m.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { m.f.forward(r.Context(), w, r, true) })
}

func (m forwardingMux) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, nil)
}

// operation forwards an operation's request, its edge passed, and writes the answer through Huma's context, so what
// wraps the operation here (the ETag) sees it as it would the operation's own.
func (f *forwarder) operation(hctx huma.Context, _ func(huma.Context)) {
	r, _ := humago.Unwrap(hctx)
	f.forward(hctx.Context(), &humaWriter{hctx: hctx, header: http.Header{}}, r, false)
}

// Headers never forwarded: those of the hop alone (RFC 9110, section 7.6.1), the caller's credentials (an operation's
// caller is in the service token: never the credential they proved it with), and what only the API may say (the
// client's address, in the token too; a service token, signed here).
var unforwarded = []string{"Connection", "Keep-Alive", "Proxy-Connection", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Cookie", ClientIPHeader,
	InternalTokenHeader, "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Forwarded",
	servicetoken.Header}

// Headers of a service's answer never passed back: the hop's, and what the API itself says of every answer.
var unreturned = []string{"Connection", "Keep-Alive", "Proxy-Connection", "Te", "Trailer", "Transfer-Encoding",
	"Upgrade", "Content-Length", RequestIDHeader}

// forward sends r to the service's process: its method, path and query, its body as it streams in, and its headers
// but those unforwarded, Authorization only for a plain route, which proves its own caller. It carries a service token
// asserting what ctx's request proved, and the request's ID. The answer comes back as the service gave it: its
// status, its headers and its body. A request with no body (GET, HEAD) is sent again when the process can't be
// reached, as an internal call is (rpc); any other never is, since its body is spent. Unreachable, it's 503.
func (f *forwarder) forward(ctx context.Context, w http.ResponseWriter, r *http.Request, keepAuthorization bool) {
	target := f.remote.Origin + PublicPrefix + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	// Signed once for every attempt: a token is the request's, not the attempt's. One that can't be signed is a
	// fault here (an assertion that isn't one), never the service's process being away.
	token, err := f.remote.Signer.Token(ctx, f.service)
	if err != nil {
		f.log.ErrorContext(ctx, "signing a forward's service token", "service", f.service, "error", err.Error())
		httpapi.WriteError(w, http.StatusInternalServerError, "Something went wrong on our side. Try again in a moment.")
		return
	}
	attempts := 1
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		attempts = internalrpc.Attempts
	}
	var res *http.Response
	wait := internalrpc.RetryWait
	for attempt := range attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done(): // send fails at once, and the loop ends
			case <-time.After(wait):
			}
			wait *= 2
		}
		if res, err = f.send(ctx, r, target, token, keepAuthorization); err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		if ctx.Err() == nil {
			f.log.ErrorContext(ctx, "forwarding", "service", f.service, "error", err.Error())
		}
		w.Header().Set("Retry-After", "1")
		httpapi.WriteError(w, http.StatusServiceUnavailable, "That part of Harbinger can't be reached just now. "+
			"Try again in a moment.")
		return
	}
	defer func() { _ = res.Body.Close() }()
	for name, values := range res.Header {
		if !listed(unreturned, name) {
			w.Header()[name] = values
		}
	}
	w.WriteHeader(res.StatusCode)
	if err := relay(w, res); err != nil && !errors.Is(err, context.Canceled) {
		f.log.WarnContext(ctx, "forwarding the answer", "service", f.service, "error", err.Error())
	}
}

func (f *forwarder) send(ctx context.Context, r *http.Request, target, token string, keepAuthorization bool) (
	*http.Response, error) {
	// target is the configured origin with the request's path under /public: the path can't change the host.
	out, err := http.NewRequestWithContext(ctx, r.Method, target, r.Body) //nolint:gosec // the configured origin
	if err != nil {
		return nil, err
	}
	out.ContentLength = r.ContentLength
	for name, values := range r.Header {
		if !listed(unforwarded, name) {
			out.Header[name] = slices.Clone(values)
		}
	}
	if !keepAuthorization {
		out.Header.Del("Authorization")
	}
	out.Header.Set(servicetoken.Header, token)
	out.Header.Set(requestid.Header, requestid.From(ctx))
	return f.client.Do(out) //nolint:gosec // the configured origin, as above
}

// listed reports whether names holds name, compared as header names are: whatever the case.
func listed(names []string, name string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) })
}

// humaWriter is an http.ResponseWriter writing through Huma's context: the forward's answer, as the operation's.
type humaWriter struct {
	hctx   huma.Context
	header http.Header
	wrote  bool
}

func (w *humaWriter) Header() http.Header { return w.header }

func (w *humaWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	for name, values := range w.header {
		for i, v := range values {
			if i == 0 {
				w.hctx.SetHeader(name, v)
			} else {
				w.hctx.AppendHeader(name, v)
			}
		}
	}
	w.hctx.SetStatus(status)
}

func (w *humaWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.hctx.BodyWriter().Write(b)
}

// relay copies a service's answer to the caller: whole, or, for a stream of server-sent events (text/event-stream, the
// assistant's reply), each piece as it comes, flushed at once, so the caller reads the reply as it's written rather
// than when it ends.
func relay(w http.ResponseWriter, res *http.Response) error {
	media, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	if !strings.EqualFold(strings.TrimSpace(media), "text/event-stream") {
		_, err := io.Copy(w, res.Body)
		return err
	}
	flush := http.NewResponseController(w)
	buf := make([]byte, 4<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			_ = flush.Flush()
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
