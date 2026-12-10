package server

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
)

// The probes, as the Kubernetes API server answers them, so anything that reads one reads ours: a plain request
// gets 200 and "ok" while every check passes, and 500 with each check's line once one fails. ?verbose lists the
// checks when they pass too, ?exclude=<check> (repeatable) skips one, and /<probe>/<check> asks one check alone.
// Machines read the status code; the body is for people.
//
//	GET /readyz?verbose
//	[+]ping ok
//	[+]shutdown ok
//	readyz check passed
//
// Liveness checks only the process, so a dependency's outage never restarts it. Readiness says whether this instance
// should get traffic, and stops saying so the moment it's told to shut down. Neither checks a shared dependency: if
// every instance failed together, callers would get connection errors instead of a clean answer. /healthz, which
// Kubernetes deprecated for the other two, answers as liveness does.
const (
	HealthPath = "/healthz"
	LivePath   = "/livez"
	ReadyPath  = "/readyz"
)

// healthCheck is one named check: nil while it passes.
type healthCheck struct {
	name  string
	check func() error
}

// registerProbes serves the probes on mux, readiness failing once draining is set.
func registerProbes(mux *http.ServeMux, draining *atomic.Bool) {
	ping := healthCheck{"ping", func() error { return nil }}
	shutdown := healthCheck{"shutdown", func() error {
		if draining.Load() {
			return errors.New("process is shutting down")
		}
		return nil
	}}
	for path, checks := range map[string][]healthCheck{
		HealthPath: {ping},
		LivePath:   {ping},
		ReadyPath:  {ping, shutdown},
	} {
		mux.HandleFunc("GET "+path, probe(strings.TrimPrefix(path, "/"), checks))
		for _, c := range checks {
			mux.HandleFunc("GET "+path+"/"+c.name, probeOne(c))
		}
	}
}

// isProbe reports whether path is a probe's, which the access log leaves out: they're asked every few seconds and
// would bury everything else.
func isProbe(path string) bool {
	for _, p := range []string{HealthPath, LivePath, ReadyPath} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

func probe(name string, checks []healthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		excluded := map[string]bool{}
		for _, c := range query["exclude"] {
			excluded[c] = true
		}
		var out bytes.Buffer
		failed := false
		for _, c := range checks {
			switch {
			case excluded[c.name]:
				delete(excluded, c.name)
				fmt.Fprintf(&out, "[+]%s excluded: ok\n", c.name)
			case c.check() != nil:
				failed = true
				fmt.Fprintf(&out, "[-]%s failed: reason withheld\n", c.name)
			default:
				fmt.Fprintf(&out, "[+]%s ok\n", c.name)
			}
		}
		if len(excluded) > 0 {
			unknown := make([]string, 0, len(excluded))
			for _, c := range query["exclude"] { // in the order asked, each once
				if excluded[c] {
					unknown = append(unknown, fmt.Sprintf("%q", c))
					delete(excluded, c)
				}
			}
			fmt.Fprintf(&out, "warn: some health checks cannot be excluded: no matches for %s\n", strings.Join(unknown, ", "))
		}
		w.Header().Set("Cache-Control", "no-store")
		if failed { // always verbose on failure
			http.Error(w, out.String()+name+" check failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, verbose := query["verbose"]; !verbose {
			_, _ = fmt.Fprint(w, "ok")
			return
		}
		_, _ = out.WriteTo(w)
		_, _ = fmt.Fprintf(w, "%s check passed\n", name)
	}
}

// probeOne answers for one check alone: "ok", or 500 with why.
func probeOne(c healthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := c.check(); err != nil {
			http.Error(w, "internal server error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprint(w, "ok")
	}
}
