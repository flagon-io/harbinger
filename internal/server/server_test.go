package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
)

var testConfig = config.Config{Env: config.EnvTest, PublicURL: "https://api.example.test",
	MCPPublicURL: "https://mcp.example.test", Sites: config.Sites{App: "https://app.example.test",
		Docs: "https://docs.example.test"}}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func get(h http.Handler, path string, header http.Header) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	maps.Copy(req.Header, header)
	h.ServeHTTP(rec, req)
	return rec
}

// A hosted service's routes are served, behind the request ID and the access log like every other.
func TestHostsServices(t *testing.T) {
	t.Parallel()
	rec := get(New(discard(), testConfig, Edge{}, fakeService{}), "/fakes", nil)
	if rec.Code != http.StatusTeapot || rec.Header().Get(RequestIDHeader) == "" {
		t.Errorf("GET /fakes: %d %v", rec.Code, rec.Header())
	}
}

// Two services can't claim one route: the API refuses to start.
func TestServicesSharingARoutePanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("two services registered GET /fakes")
		}
	}()
	New(discard(), testConfig, Edge{}, fakeService{}, fakeService{})
}

type fakeService struct{}

func (fakeService) Name() string      { return "fakes" }
func (fakeService) Migrations() fs.FS { return nil }
func (fakeService) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-fakes", Method: http.MethodGet, Path: "/fakes", Summary: "List fakes", Description: "For a test.",
	},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, huma.Error418Teapot("I'm a teapot.") })
}

// Every response, an error's included, carries the security headers and noindex, in every environment.
func TestResponseHeaders(t *testing.T) {
	t.Parallel()
	for _, env := range []config.Env{config.EnvLocal, config.EnvTest, config.EnvStaging, config.EnvProduction} {
		rec := get(New(discard(), config.Config{Env: env}, Edge{}), "/nope", nil)
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Strict-Transport-Security") == "" {
			t.Errorf("%s: %v", env, rec.Header())
		}
		if rec.Header().Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s: X-Robots-Tag %q", env, rec.Header().Get("X-Robots-Tag"))
		}
	}
}

// Every response says how it may be cached: private, no-cache by default, no-store for an error or where an operation
// says so, and the probes keep their own.
func TestCacheControl(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{}}, whoService{}, fakeService{}, secretService{})
	for path, want := range map[string]string{
		"/who":          "private, no-cache",
		"/":             "private, no-cache",
		"/openapi.json": "private, no-cache",
		"/secret":       "no-store",
		"/fakes":        "no-store", // a 418
		"/me/who":       "no-store", // a 401
		"/nope":         "no-store",
		LivePath:        "no-store",
	} {
		if got := get(h, path, nil).Header().Values("Cache-Control"); len(got) != 1 || got[0] != want {
			t.Errorf("GET %s: Cache-Control %q, want %q", path, got, want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/who", nil))
	if got := rec.Header().Get("Cache-Control"); rec.Code != http.StatusMethodNotAllowed || got != "no-store" {
		t.Errorf("DELETE /who: %d, Cache-Control %q", rec.Code, got)
	}
}

// secretService's one operation answers what no cache may keep.
type secretService struct{}

func (secretService) Name() string      { return "secret" }
func (secretService) Migrations() fs.FS { return nil }
func (secretService) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-secret", Method: http.MethodGet, Path: "/secret",
		Middlewares: httpapi.NoStore(), Summary: "A secret", Description: "For a test."},
		func(context.Context, *struct{}) (*whoOutput, error) { return &whoOutput{}, nil })
}

// A path the API doesn't have is 404, and a method a path doesn't take is 405 with Allow, each in the error shape
// with its request ID, like every other error.
func TestUnmatchedRequests(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{}, fakeService{})
	for _, c := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{http.MethodGet, "/nope", http.StatusNotFound, ""},
		{http.MethodPost, "/nope/deeper?x=1", http.StatusNotFound, ""},
		{http.MethodDelete, "/fakes", http.StatusMethodNotAllowed, "GET, HEAD"},
		{http.MethodPost, "/", http.StatusMethodNotAllowed, "GET, HEAD"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		var e struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Message == "" {
			t.Errorf("%s %s: not the error shape: %q", c.method, c.path, rec.Body)
		}
		if rec.Code != c.status || rec.Header().Get("Allow") != c.allow ||
			rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get(RequestIDHeader) == "" {
			t.Errorf("%s %s: %d %v, want %d with Allow %q", c.method, c.path, rec.Code, rec.Header(), c.status, c.allow)
		}
	}
}

// The root lists the hosted services' routes; the document is served, and no reference: that's the docs site's.
func TestRootAndDocument(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{}, fakeService{})
	var links map[string]string
	rec := get(h, "/", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &links); err != nil || links["fakes_url"] != "https://api.example.test/fakes" {
		t.Errorf("GET /: %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/openapi.json", "/openapi.yaml"} {
		if rec := get(h, path, nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	if rec := get(h, "/docs", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET /docs: %d, want 404", rec.Code)
	}
}

func TestRequestID(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})

	// Every response has one, a UUIDv7 when the caller sent none, a new one each time.
	a, b := get(h, "/nope", nil).Header().Get(RequestIDHeader), get(h, LivePath, nil).Header().Get(RequestIDHeader)
	for _, id := range []string{a, b} {
		u, err := uuid.Parse(id)
		if err != nil || u[6]>>4 != 7 { // the version is the high nibble of byte 6 (RFC 9562)
			t.Errorf("%s %q: want a UUIDv7", RequestIDHeader, id)
		}
	}
	if a == b {
		t.Errorf("two requests shared %s %q", RequestIDHeader, a)
	}

	// One a caller sends is never taken, valid or not: the API issues its own.
	for _, sent := range []string{"0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", "<script>\r\nforged"} {
		got := get(h, LivePath, http.Header{RequestIDHeader: {sent}}).Header().Get(RequestIDHeader)
		if got == sent || got == "" {
			t.Errorf("sent %q, got %q: want a new ID", sent, got)
		}
	}
}

// Each request is one JSON line with its request ID and route pattern, never its raw path or query string; the
// probes aren't logged.
func TestAccessLog(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := New(slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))), testConfig, Edge{})
	get(h, LivePath, nil)
	get(h, ReadyPath, nil)
	if buf.Len() != 0 {
		t.Fatalf("probes were logged: %s", buf.String())
	}

	rec := get(h, "/nope?email=someone@example.com", nil)
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %q", buf.String())
	}
	want := map[string]any{
		"msg": "request", "method": "GET", "route": "unmatched", "status": float64(404),
		"request_id": rec.Header().Get(RequestIDHeader),
	}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("%s = %v, want %v", k, line[k], v)
		}
	}
	if bytes.Contains(buf.Bytes(), []byte("someone@example.com")) {
		t.Errorf("the query string was logged: %s", buf.String())
	}
}

// A request answered 5xx is logged at ERROR, so it's found; any other, a 4xx included, at INFO.
func TestAccessLogLevel(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{"/broken": "ERROR", "/fakes": "INFO", "/nope": "INFO", "/": "INFO"} {
		var buf bytes.Buffer
		h := New(slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))), testConfig, Edge{}, fakeService{}, brokenService{})
		get(h, path, nil)
		var level string
		for line := range bytes.Lines(buf.Bytes()) {
			var entry struct {
				Level string `json:"level"`
				Msg   string `json:"msg"`
			}
			if err := json.Unmarshal(line, &entry); err == nil && entry.Msg == "request" {
				level = entry.Level
			}
		}
		if level != want {
			t.Errorf("GET %s logged at %q, want %s: %s", path, level, want, buf.String())
		}
	}
}

// brokenService's one operation fails as a lost database would.
type brokenService struct{}

func (brokenService) Name() string      { return "broken" }
func (brokenService) Migrations() fs.FS { return nil }
func (brokenService) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-broken", Method: http.MethodGet, Path: "/broken",
		Summary: "Broken", Description: "For a test."},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, errors.New("connection refused") })
}

func TestLogHandlerOutsideARequest(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))).With("env", "test").InfoContext(context.Background(), "hi")
	if bytes.Contains(buf.Bytes(), []byte("request_id")) || !bytes.Contains(buf.Bytes(), []byte(`"env":"test"`)) {
		t.Errorf("got %s", buf.String())
	}
}

// Run serves until its context ends, then returns nil once it has shut down.
func TestRunShutsDownGracefully(t *testing.T) {
	t.Parallel()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	h := New(discard(), testConfig, Edge{})
	go func() { done <- Run(ctx, discard(), addr, h) }()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+ReadyPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	var res *http.Response
	for range 50 {
		if res, err = http.DefaultClient.Do(req); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ReadyPath, res.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't return after its context ended")
	}
}

// Coming soon, the probes answer, and the icons (TestComingSoonServesTheIcons); nothing else does: not a service's
// routes, the root or the document.
func TestComingSoonServesTheProbesAlone(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.ComingSoon = true
	h := New(discard(), cfg, Edge{}, fakeService{})
	for _, path := range []string{"/healthz", "/livez", "/readyz", "/readyz/ping"} {
		if rec := get(h, path, nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d, want 200", path, rec.Code)
		}
	}
	for _, path := range []string{"/", "/fakes", "/openapi.json", "/docs", "/nothing"} {
		rec := get(h, path, nil)
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusNotFound || body.Message != "Harbinger isn't open yet." {
			t.Errorf("GET %s: %d %q, want 404 and the coming-soon message", path, rec.Code, body.Message)
		}
	}
}
