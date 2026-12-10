package server

import (
	"net/http"
	"strings"
	"sync/atomic"

	internalrpc "github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// Internal is a process's internal listener (INTERNAL_PORT), on the private network alone, never public:
//
//   - the probes, at the root as on the API (/livez, /readyz, /healthz), with no token, so the platform checks a
//     process that has no public listener;
//   - each hosted service's internal endpoints under its name (/tenants/memberships), for the other services' clients
//     (rpc.Handler);
//   - in a process without the API, its services' public operations under /public (PublicPrefix), for the API to
//     forward to (NewService).
//
// Everything but the probes is behind servicetoken.Guard: a request without a valid token for the service it reaches
// is 403, before anything else reads it.
type Internal struct {
	mux      *http.ServeMux
	draining atomic.Bool
}

// NewInternal returns the internal listener's handler: the internal endpoints of internals (by service name), checked
// with v, and public (NewService's, for those services), or nil in the API's process, where nothing is forwarded to.
func NewInternal(v *servicetoken.Verifier, internals map[string]http.Handler, public http.Handler,
	services []string) *Internal {
	in := &Internal{mux: http.NewServeMux()}
	registerProbes(in.mux, &in.draining)
	endpoints := internalrpc.Handler(v, internals)
	for name := range internals {
		in.mux.Handle("/"+name+"/", endpoints)
	}
	if public != nil {
		in.mux.Handle(PublicPrefix+"/", http.StripPrefix(PublicPrefix, servicetoken.Guard(v, public, services...)))
	}
	return in
}

// ServeHTTP answers a path it doesn't have 404, with nothing about what it does have.
func (in *Internal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, pattern := in.mux.Handler(r); pattern == "" || strings.Contains(r.URL.Path, "..") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	in.mux.ServeHTTP(w, r)
}

// Drain makes readiness fail, so no new calls are sent here, while those in flight are served.
func (in *Internal) Drain() { in.draining.Store(true) }
