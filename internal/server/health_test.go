package server

import (
	"net/http"
	"testing"
)

// Each probe answers as the Kubernetes API server's do: "ok" while healthy, its checks with ?verbose, excluded ones
// marked, and its checks alone at /<probe>/<check>.
func TestProbesAnswerAsKubernetesDoes(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})
	for _, c := range []struct {
		path, body string
	}{
		{"/healthz", "ok"},
		{"/livez", "ok"},
		{"/readyz", "ok"},
		{"/livez?verbose", "[+]ping ok\nlivez check passed\n"},
		{"/healthz?verbose", "[+]ping ok\nhealthz check passed\n"},
		{"/readyz?verbose", "[+]ping ok\n[+]shutdown ok\nreadyz check passed\n"},
		{"/readyz?verbose&exclude=shutdown", "[+]ping ok\n[+]shutdown excluded: ok\nreadyz check passed\n"},
		{"/readyz?verbose&exclude=nope&exclude=ping&exclude=other",
			"[+]ping excluded: ok\n[+]shutdown ok\n" +
				`warn: some health checks cannot be excluded: no matches for "nope", "other"` + "\nreadyz check passed\n"},
		{"/livez/ping", "ok"},
		{"/readyz/shutdown", "ok"},
	} {
		rec := get(h, c.path, nil)
		if rec.Code != http.StatusOK || rec.Body.String() != c.body {
			t.Errorf("GET %s: %d %q, want 200 %q", c.path, rec.Code, rec.Body, c.body)
		}
		if rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s: %v", c.path, rec.Header())
		}
	}
	if rec := get(h, "/livez/nope", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET /livez/nope: %d, want 404", rec.Code)
	}
}

// Draining fails readiness, so no new traffic arrives, and leaves liveness alone, so the process isn't restarted. A
// failing probe is verbose whether asked or not, and never says why but at the check's own path.
func TestDrainFailsReadinessOnly(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})
	h.Drain()
	for _, c := range []struct {
		path   string
		status int
		body   string
	}{
		{"/readyz", 500, "[+]ping ok\n[-]shutdown failed: reason withheld\nreadyz check failed\n"},
		{"/readyz?verbose", 500, "[+]ping ok\n[-]shutdown failed: reason withheld\nreadyz check failed\n"},
		{"/readyz/shutdown", 500, "internal server error: process is shutting down\n"},
		{"/readyz?exclude=shutdown", 200, "ok"},
		{"/livez", 200, "ok"},
		{"/healthz", 200, "ok"},
	} {
		if rec := get(h, c.path, nil); rec.Code != c.status || rec.Body.String() != c.body {
			t.Errorf("GET %s while draining: %d %q, want %d %q", c.path, rec.Code, rec.Body, c.status, c.body)
		}
	}
}
