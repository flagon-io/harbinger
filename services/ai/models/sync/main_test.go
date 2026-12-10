package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/services/ai/models"
)

// A provider's list, through a stand-in server: the drift written as the issue's body, the key sent and never
// printed, and nothing at all when the registry matches.
func TestRun(t *testing.T) {
	t.Parallel()
	const key = "the-key-" + "never-printed"
	var listed atomic.Pointer[string] // what the stand-in lists: read on its goroutine
	listed.Store(new(`{"data": [{"id": "house-small"}, {"id": "house-new"}]}`))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(*listed.Load()))
	}))
	t.Cleanup(srv.Close)
	const caps = `"roles": ["fast"], "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none",
		"effort": false, "prompt_caching": false, "server_fallback": false}, "context_tokens": 1000,
		"max_output_tokens": 100`
	registry, err := models.Load([]byte(`{"provider": "openai-compatible", "list_url": "` + srv.URL + `", "models": [
		{"id": "house-small", "name": "Small", ` + caps + `, "status": "available"},
		{"id": "house-soon", "name": "Soon", ` + caps + `, "status": "deprecated", "retires_on": "2027-01-01"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"AI_API_KEY": key} // and no ANTHROPIC_API_KEY: skipped
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	var out strings.Builder
	if err := run(t.Context(), &out, registry, func(k string) string { return env[k] }, today, 60*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"services/ai/models/openai-compatible.json", "- `house-new`",
		"- `house-soon` (Soon, deprecated)", "retires on 2027-01-01"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the body lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), key) || strings.Contains(out.String(), "anthropic") {
		t.Errorf("the body printed the key, or a skipped provider:\n%s", out.String())
	}

	listed.Store(new(`{"data": [{"id": "house-small"}, {"id": "house-soon"}]}`))
	out.Reset()
	if err := run(t.Context(), &out, registry, func(k string) string { return env[k] }, today, 0); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("a registry that matches: %q, want nothing", out.String())
	}

	env["AI_API_KEY"] = "wrong"
	if err := run(t.Context(), &out, registry, func(k string) string { return env[k] }, today, 0); err == nil ||
		!strings.Contains(err.Error(), "status 401") {
		t.Errorf("a refused list: %v", err)
	}
}
