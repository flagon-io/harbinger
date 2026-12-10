package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	"github.com/flagon-io/harbinger/internal/service"
)

const (
	originSecret = "the-proxy's-secret-0123456789abcdefghij"
	secretHeader = "X-Origin-Secret"
	namedHeader  = "X-Real-Ip" // the header the proxy in front names the client in
	visitor      = "203.0.113.7"
	forgedAddr   = "198.51.100.9"
	frontAddr    = "192.0.2.1" // the proxy in front, as the process sees it: httptest's connection
)

// lockedConfig is production's, loaded as the process loads it, with the origin lock in mode, behind a proxy that
// names the client in X-Real-IP.
func lockedConfig(t *testing.T, mode config.OriginMode) config.Config {
	t.Helper()
	vars := map[string]string{"ORIGIN_LOCK": string(mode), "ORIGIN_SECRET": originSecret,
		"ORIGIN_SECRET_HEADER": secretHeader, "CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "0.0.0.0/0,::/0"}
	getenv := func(k string) string { return vars[k] }
	origin, err := config.LoadOrigin(getenv, config.EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	ip, err := config.LoadClientIP(getenv, config.EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	return config.Config{Env: config.EnvProduction, PublicURL: "https://api.example.test",
		MCPPublicURL: "https://mcp.example.test", Origin: origin, ClientIP: ip, InternalToken: token}
}

// throughProxy is a request as the proxy in front passes it on: its secret, and its client's address.
func throughProxy(client string) http.Header {
	return http.Header{secretHeader: {originSecret}, namedHeader: {client}}
}

// echoService answers with the client's address as the edge found it, and whether the origin secret or the internal
// token reached it.
type echoService struct{}

func (echoService) Name() string         { return "echo" }
func (echoService) Migrations() fs.FS    { return nil }
func (echoService) Register(huma.API)    {}
func (echoService) Routes(m service.Mux) { m.HandleFunc("GET /echo", echo) }

func echo(w http.ResponseWriter, r *http.Request) {
	addr, _ := auth.ClientIPFrom(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{"addr": addr.String(),
		"secret_seen": r.Header.Get(secretHeader) != "" || r.Header.Get(InternalTokenHeader) != ""})
}

type echoed struct {
	Addr       string `json:"addr"`
	SecretSeen bool   `json:"secret_seen"`
}

func echoes(t *testing.T, rec *httptest.ResponseRecorder) echoed {
	t.Helper()
	var e echoed
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &e) != nil {
		t.Fatalf("GET /echo: %d %s", rec.Code, rec.Body)
	}
	return e
}

// Enforced, only a request through the proxy in front is served: around it, it's 403 in the error shape. The probes,
// which a platform's health checks ask the process directly, and the app's calls, with the internal token, are let
// through, and the MCP server's host is locked as the API's is.
func TestOriginLockEnforced(t *testing.T) {
	t.Parallel()
	h := New(discard(), lockedConfig(t, config.OriginEnforce), Edge{}, echoService{})
	for _, tc := range []struct {
		name   string
		path   string
		header http.Header
		want   int
	}{
		{"through the proxy", "/echo", throughProxy(visitor), http.StatusOK},
		{"around it", "/echo", nil, http.StatusForbidden},
		{"around it, naming a client", "/echo", http.Header{namedHeader: {forgedAddr}}, http.StatusForbidden},
		{"a wrong secret", "/echo", http.Header{secretHeader: {originSecret + "x"}}, http.StatusForbidden},
		{"the secret twice", "/echo", http.Header{secretHeader: {originSecret, originSecret}}, http.StatusForbidden},
		{"an empty secret", "/echo", http.Header{secretHeader: {""}}, http.StatusForbidden},
		{"the secret in another header", "/echo", http.Header{"X-Secret": {originSecret}}, http.StatusForbidden},
		{"the liveness probe", LivePath, nil, http.StatusOK},
		{"the readiness probe", ReadyPath, nil, http.StatusOK},
		{"the app, with the internal token", "/echo", http.Header{InternalTokenHeader: {token}}, http.StatusOK},
		{"a wrong internal token", "/echo", http.Header{InternalTokenHeader: {"guess"}}, http.StatusForbidden},
		{"the MCP server's host, around the proxy", "https://mcp.example.test/", nil, http.StatusForbidden},
	} {
		rec := getAt(h, tc.path, tc.header)
		if rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, rec.Code, tc.want)
			continue
		}
		var e httpapi.Error
		if tc.want == http.StatusForbidden && (json.Unmarshal(rec.Body.Bytes(), &e) != nil || e.Message == "" ||
			rec.Header().Get("Cache-Control") != CacheError) {
			t.Errorf("%s: %v %s, want the error shape, never kept", tc.name, rec.Header(), rec.Body)
		}
	}
}

// Off, nothing is checked: every request is served, and a header that happens to be called the secret's means nothing.
func TestOriginLockOff(t *testing.T) {
	t.Parallel()
	h := New(discard(), lockedConfig(t, config.OriginOff), Edge{}, echoService{})
	if rec := getAt(h, "/echo", nil); rec.Code != http.StatusOK {
		t.Errorf("off, without a secret: %d, want 200", rec.Code)
	}
}

// In report mode everything is served, and a request around the proxy says so on its access log line, never with the
// secret or what was sent in its place; through the proxy, or from the app, nothing is said.
func TestOriginLockReports(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := New(slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))), lockedConfig(t, config.OriginReport), Edge{},
		echoService{})
	line := func(header http.Header) map[string]any {
		t.Helper()
		buf.Reset()
		echoes(t, getAt(h, "/echo", header))
		var l map[string]any
		if err := json.Unmarshal(buf.Bytes(), &l); err != nil {
			t.Fatalf("not one JSON line: %q", buf.String())
		}
		return l
	}
	if l := line(http.Header{secretHeader: {"a-guess"}}); l["origin_lock"] != "report" {
		t.Errorf("around the proxy: %v, want origin_lock report", l)
	}
	if strings.Contains(buf.String(), "a-guess") {
		t.Errorf("the log shows what was sent as the secret: %s", buf.String())
	}
	if l := line(throughProxy(visitor)); l["origin_lock"] != nil {
		t.Errorf("through the proxy: %v, want nothing said", l)
	}
	if strings.Contains(buf.String(), originSecret) {
		t.Errorf("the log shows the secret: %s", buf.String())
	}
	if l := line(http.Header{InternalTokenHeader: {token}}); l["origin_lock"] != nil {
		t.Errorf("from the app: %v, want nothing said", l)
	}
	if strings.Contains(buf.String(), token) {
		t.Errorf("the log shows the internal token: %s", buf.String())
	}
}

// The lock and the client's address are separate: the header is believed from a trusted proxy, whatever the lock
// says (TRUSTED_PROXIES, not the secret, decides who may name a client). The secret and the token go no further than
// the check.
func TestOriginLockAndTheClient(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mode   config.OriginMode
		header http.Header
		want   string
	}{
		{"through the proxy: the client it names", config.OriginEnforce, throughProxy(visitor), visitor},
		{"through the proxy, IPv6", config.OriginEnforce, throughProxy("2001:db8::7"), "2001:db8::7"},
		{"reported, through the proxy", config.OriginReport, throughProxy(visitor), visitor},
		{"reported, without the secret: still the trusted proxy's client", config.OriginReport,
			http.Header{namedHeader: {visitor}}, visitor},
		{"through the proxy, naming none: the proxy's", config.OriginEnforce,
			http.Header{secretHeader: {originSecret}}, frontAddr},
		{"through the proxy, naming two: the proxy's", config.OriginEnforce,
			http.Header{secretHeader: {originSecret}, namedHeader: {visitor, forgedAddr}}, frontAddr},
		{"off: the header alone, from a trusted proxy", config.OriginOff, http.Header{namedHeader: {visitor}}, visitor},
		{"the app, forwarding its person", config.OriginEnforce,
			http.Header{InternalTokenHeader: {token}, ClientIPHeader: {visitor}}, visitor},
	} {
		h := New(discard(), lockedConfig(t, tc.mode), Edge{}, echoService{})
		e := echoes(t, getAt(h, "/echo", tc.header))
		if e.Addr != tc.want || e.SecretSeen {
			t.Errorf("%s: %+v, want %s and the secret unseen", tc.name, e, tc.want)
		}
	}
}

// Behind a proxy every visitor reaches the process from the proxy's few addresses: counted by those, everyone sharing
// one would share a limit. Counted by the address the proxy names, two visitors behind one proxy are two clients, in
// Postgres as deployed.
func TestOriginLockRateLimitsByTheProxysClient(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, ratelimit.Source())
	policy := ratelimit.Policy{Name: "test", Quota: 1, Window: time.Minute}
	h := New(discard(), lockedConfig(t, config.OriginEnforce), Edge{Limits: ratelimit.New(pool, policy)},
		whoService{})
	send := func(client string) int {
		req := httptest.NewRequest(http.MethodGet, "/who", nil)
		for k, v := range throughProxy(client) {
			req.Header[http.CanonicalHeaderKey(k)] = v
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// Networks of their own: the counts are in the shared test database, and outlive the test.
	one, other := network(), network()
	if code := send(one); code != http.StatusOK {
		t.Fatalf("the first visitor: %d, want 200", code)
	}
	if code := send(one); code != http.StatusTooManyRequests {
		t.Errorf("the first visitor again: %d, want 429", code)
	}
	if code := send(other); code != http.StatusOK {
		t.Errorf("another visitor behind the same proxy: %d, want a count of their own", code)
	}
}

// getAt is get with header's names in canonical form, as a server receives them (X-Real-IP is X-Real-Ip).
func getAt(h http.Handler, path string, header http.Header) *httptest.ResponseRecorder {
	c := http.Header{}
	for k, vs := range header {
		for _, v := range vs {
			c.Add(k, v)
		}
	}
	return get(h, path, c)
}
