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
)

const (
	originSecret = "the-edge's-secret-0123456789abcdefghij"
	edgeAddr     = "172.70.1.2" // the edge's own address, as Fly's proxy sees it
	visitor      = "203.0.113.7"
	forgedAddr   = "198.51.100.9"
	flycastPeer  = "fdaa:0:1:a7b:1::2"
)

// lockedConfig is production's, with the origin lock in mode.
func lockedConfig(mode config.OriginMode) config.Config {
	return config.Config{Env: config.EnvProduction, PublicURL: "https://api.example.test",
		MCPPublicURL: "https://mcp.example.test", Origin: config.Origin{Mode: mode, Secret: originSecret}}
}

// throughEdge is a request as the edge passes it on: its secret, its client's address, and Fly's address for the edge.
func throughEdge(client string) http.Header {
	return http.Header{OriginSecretHeader: {originSecret}, ConnectingIPHeader: {client}, FlyClientIPHeader: {edgeAddr}}
}

// echoService answers with the client's address as the edge found it, and whether the origin secret reached it.
type echoService struct{}

func (echoService) Name() string            { return "echo" }
func (echoService) Migrations() fs.FS       { return nil }
func (echoService) Register(huma.API)       {}
func (echoService) Routes(m *http.ServeMux) { m.HandleFunc("GET /echo", echo) }

func echo(w http.ResponseWriter, r *http.Request) {
	addr, _ := auth.ClientIPFrom(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{"addr": addr.String(),
		"secret_seen": r.Header.Get(OriginSecretHeader) != ""})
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

// Enforced, only a request through the edge is served: around it, straight to Fly, it's 403 in the error shape. The
// probes, which Fly's checks ask the Machine directly, and the app's calls over Flycast are let through, and the MCP
// server's host is locked as the API's is.
func TestOriginLockEnforced(t *testing.T) {
	t.Parallel()
	h := New(discard(), lockedConfig(config.OriginEnforce), Edge{}, echoService{})
	for _, tc := range []struct {
		name   string
		path   string
		header http.Header
		want   int
	}{
		{"through the edge", "/echo", throughEdge(visitor), http.StatusOK},
		{"around it", "/echo", http.Header{FlyClientIPHeader: {visitor}}, http.StatusForbidden},
		{"around it, naming a client", "/echo",
			http.Header{FlyClientIPHeader: {visitor}, ConnectingIPHeader: {forgedAddr}}, http.StatusForbidden},
		{"a wrong secret", "/echo",
			http.Header{OriginSecretHeader: {originSecret + "x"}, FlyClientIPHeader: {visitor}}, http.StatusForbidden},
		{"the secret twice", "/echo",
			http.Header{OriginSecretHeader: {originSecret, originSecret}, FlyClientIPHeader: {visitor}},
			http.StatusForbidden},
		{"an empty secret", "/echo", http.Header{OriginSecretHeader: {""}, FlyClientIPHeader: {visitor}},
			http.StatusForbidden},
		{"no address at all", "/echo", nil, http.StatusForbidden},
		{"Fly's liveness check", LivePath, nil, http.StatusOK},
		{"Fly's readiness check", ReadyPath, nil, http.StatusOK},
		{"the app over Flycast", "/echo", http.Header{FlyClientIPHeader: {flycastPeer}}, http.StatusOK},
		{"the MCP server's host, around the edge", "https://mcp.example.test/",
			http.Header{FlyClientIPHeader: {visitor}}, http.StatusForbidden},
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

// In report mode everything is served, and a request around the edge says so on its access log line, never with the
// secret or what was sent in its place; through the edge, or on the private network, nothing is said.
func TestOriginLockReports(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := New(slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))), lockedConfig(config.OriginReport), Edge{},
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
	if l := line(http.Header{OriginSecretHeader: {"a-guess"}, FlyClientIPHeader: {visitor}}); l["origin_lock"] != "report" {
		t.Errorf("around the edge: %v, want origin_lock report", l)
	}
	if strings.Contains(buf.String(), "a-guess") {
		t.Errorf("the log shows what was sent as the secret: %s", buf.String())
	}
	if l := line(throughEdge(visitor)); l["origin_lock"] != nil {
		t.Errorf("through the edge: %v, want nothing said", l)
	}
	if strings.Contains(buf.String(), originSecret) {
		t.Errorf("the log shows the secret: %s", buf.String())
	}
	if l := line(http.Header{FlyClientIPHeader: {flycastPeer}}); l["origin_lock"] != nil {
		t.Errorf("over Flycast: %v, want nothing said", l)
	}
}

// The client is the address the edge names only when the request proves it came through the edge; otherwise that
// header is anyone's, and ignored. The secret goes no further than the check, in every mode.
func TestOriginLockAndTheClient(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mode   config.OriginMode
		header http.Header
		want   string
	}{
		{"through the edge: the client it names", config.OriginEnforce, throughEdge(visitor), visitor},
		{"through the edge, IPv6", config.OriginEnforce, throughEdge("2001:db8::7"), "2001:db8::7"},
		{"reported, through the edge", config.OriginReport, throughEdge(visitor), visitor},
		{"reported, around the edge, naming a client: Fly's address", config.OriginReport,
			http.Header{ConnectingIPHeader: {forgedAddr}, FlyClientIPHeader: {visitor}}, visitor},
		{"through the edge, naming none: the edge's", config.OriginEnforce,
			http.Header{OriginSecretHeader: {originSecret}, FlyClientIPHeader: {edgeAddr}}, edgeAddr},
		{"through the edge, naming two: the edge's", config.OriginEnforce,
			http.Header{OriginSecretHeader: {originSecret}, ConnectingIPHeader: {visitor, forgedAddr},
				FlyClientIPHeader: {edgeAddr}}, edgeAddr},
		{"off: the edge's header is never believed", config.OriginOff, throughEdge(forgedAddr), edgeAddr},
		{"over Flycast, the app forwarding its person", config.OriginEnforce,
			http.Header{FlyClientIPHeader: {flycastPeer}, ClientIPHeader: {visitor}}, visitor},
	} {
		h := New(discard(), lockedConfig(tc.mode), Edge{}, echoService{})
		e := echoes(t, getAt(h, "/echo", tc.header))
		if e.Addr != tc.want || e.SecretSeen {
			t.Errorf("%s: %+v, want %s and the secret unseen", tc.name, e, tc.want)
		}
	}
}

// Behind the edge every visitor reaches Fly from the edge's few addresses: counted by those, everyone sharing one
// would share a limit. Counted by the address the edge names, two visitors behind one edge address are two clients,
// in Postgres as deployed.
func TestOriginLockRateLimitsByTheEdgesClient(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, ratelimit.Source())
	policy := ratelimit.Policy{Name: "test", Quota: 1, Window: time.Minute}
	h := New(discard(), lockedConfig(config.OriginEnforce), Edge{Limits: ratelimit.New(pool, policy)}, whoService{})
	send := func(client string) int {
		req := httptest.NewRequest(http.MethodGet, "/who", nil)
		for k, v := range throughEdge(client) {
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
		t.Errorf("another visitor behind the same edge address: %d, want a count of their own", code)
	}
}

// getAt is get with header's names in canonical form, as a server receives them (Fly-Client-IP is Fly-Client-Ip).
func getAt(h http.Handler, path string, header http.Header) *httptest.ResponseRecorder {
	c := http.Header{}
	for k, vs := range header {
		for _, v := range vs {
			c.Add(k, v)
		}
	}
	return get(h, path, c)
}
