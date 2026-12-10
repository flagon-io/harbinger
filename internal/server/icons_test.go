package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/brand"
)

// Each icon is served at the path a browser asks for, as its type, with the embedded file's bytes, kept a day and
// revalidated by its ETag: on the API's host, and on the MCP server's.
func TestServesTheIcons(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})
	for _, host := range []string{"https://api.example.test", "https://mcp.example.test"} {
		for path, want := range map[string]struct {
			contentType string
			body        []byte
		}{
			"/favicon.ico":                      {"image/x-icon", brand.FaviconICO},
			"/favicon.svg":                      {"image/svg+xml", brand.FaviconSVG},
			"/apple-touch-icon.png":             {"image/png", brand.AppleTouchIcon},
			"/apple-touch-icon-precomposed.png": {"image/png", brand.AppleTouchIcon},
		} {
			rec := serve(h, http.MethodGet, host+path, "", nil)
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != want.contentType ||
				!bytes.Equal(rec.Body.Bytes(), want.body) {
				t.Errorf("GET %s%s: %d %s, %d bytes", host, path, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
				continue
			}
			etag := rec.Header().Get("ETag")
			if rec.Header().Get("Cache-Control") != CacheIcon || etag == "" {
				t.Errorf("GET %s%s: Cache-Control %q, ETag %q", host, path, rec.Header().Get("Cache-Control"), etag)
			}
			if rec.Header().Get(RequestIDHeader) == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("GET %s%s lacks the headers every response has: %v", host, path, rec.Header())
			}
			if again := serve(h, http.MethodGet, host+path, "", http.Header{"If-None-Match": {etag}}); again.Code !=
				http.StatusNotModified || again.Body.Len() != 0 {
				t.Errorf("GET %s%s by its ETag: %d, %d bytes, want 304 and none", host, path, again.Code, again.Body.Len())
			}
			if head := serve(h, http.MethodHead, host+path, "", nil); head.Code != http.StatusOK || head.Body.Len() != 0 {
				t.Errorf("HEAD %s%s: %d, %d bytes", host, path, head.Code, head.Body.Len())
			}
		}
	}
	if rec := serve(h, http.MethodPost, "https://api.example.test/favicon.ico", "", nil); rec.Code !=
		http.StatusMethodNotAllowed {
		t.Errorf("POST /favicon.ico: %d, want 405", rec.Code)
	}
}

// A browser asks for the icons by itself, so they're left out of the access log, as the probes are.
func TestIconsArentLogged(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := New(slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))), testConfig, Edge{})
	for path := range icons {
		get(h, path, nil)
	}
	if buf.Len() != 0 {
		t.Errorf("icons were logged: %s", buf.String())
	}
}

// Coming soon, the icons are served too, on either host: a tab on the API looks like the sites' before launch as well.
func TestComingSoonServesTheIcons(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.ComingSoon = true
	h := New(discard(), cfg, Edge{})
	for _, url := range []string{"https://api.example.test/favicon.ico", "https://mcp.example.test/favicon.ico"} {
		if rec := serve(h, http.MethodGet, url, "", nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s while coming soon: %d", url, rec.Code)
		}
	}
}
