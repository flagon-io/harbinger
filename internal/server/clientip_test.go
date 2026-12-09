package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

const (
	person   = "203.0.113.7"
	forged   = "198.51.100.9"
	proxy    = "10.0.0.5"   // a trusted proxy in front
	inner    = "10.0.0.9"   // another, behind it
	stranger = "192.0.2.44" // a connection from outside the trusted networks
	appAddr  = "172.16.3.4" // the app, calling the API
	token    = "internal-token-0123456789abcdefghijkl"
)

// clientsFrom is the client source the real loader makes of vars, in production, with the internal token.
func clientsFrom(t *testing.T, vars map[string]string) clientSource {
	t.Helper()
	c, err := config.LoadClientIP(func(k string) string { return vars[k] }, config.EnvProduction)
	if err != nil {
		t.Fatalf("%v: %v", vars, err)
	}
	return clientSource{ClientIP: c, internalToken: []byte(token)}
}

// request is a request from the connection at remote, with header's headers (canonical names, as received).
func request(remote string, header map[string][]string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = net.JoinHostPort(remote, "40000")
	for k, vs := range header {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	return r
}

// Each documented mode resolves the client it should, and a header from anyone but a trusted proxy is ignored.
func TestClientIP(t *testing.T) {
	t.Parallel()
	none := map[string]string{"CLIENT_IP_HEADER": "none"}
	single := map[string]string{"CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "10.0.0.0/8"}
	edge := map[string]string{"CLIENT_IP_HEADER": "CF-Connecting-IP", "TRUSTED_PROXIES": "0.0.0.0/0,::/0"}
	xff := map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For", "TRUSTED_PROXIES": "10.0.0.0/8, 2001:db8:ff::/48"}
	for _, tc := range []struct {
		name   string
		vars   map[string]string
		remote string
		header map[string][]string
		want   string
	}{
		{"none: the connection", none, person, nil, person},
		{"none: every header ignored", none, proxy,
			map[string][]string{"X-Forwarded-For": {forged}, "X-Real-Ip": {forged}}, proxy},
		{"a header from a trusted proxy", single, proxy, map[string][]string{"X-Real-Ip": {person}}, person},
		{"a header from a stranger: spoofed, ignored", single, stranger,
			map[string][]string{"X-Real-Ip": {forged}}, stranger},
		{"a header sent twice: ignored", single, proxy, map[string][]string{"X-Real-Ip": {person, forged}}, proxy},
		{"a header that isn't an address: ignored", single, proxy, map[string][]string{"X-Real-Ip": {"nope"}}, proxy},
		{"a trusted proxy naming no one: the proxy", single, proxy, nil, proxy},
		{"a proxy's single header, anything may connect", edge, stranger,
			map[string][]string{"Cf-Connecting-Ip": {person}}, person},
		{"X-Forwarded-For: the right-most untrusted hop", xff, proxy,
			map[string][]string{"X-Forwarded-For": {forged + ", " + person + ", " + inner}}, person},
		{"X-Forwarded-For over several lines", xff, proxy,
			map[string][]string{"X-Forwarded-For": {forged, person + "," + inner}}, person},
		{"X-Forwarded-For, an IPv6 client", xff, proxy,
			map[string][]string{"X-Forwarded-For": {"2001:db8:5::7"}}, "2001:db8:5::7"},
		{"X-Forwarded-For from a stranger: ignored", xff, stranger,
			map[string][]string{"X-Forwarded-For": {forged}}, stranger},
		{"X-Forwarded-For, every hop trusted: the left-most", xff, proxy,
			map[string][]string{"X-Forwarded-For": {inner}}, inner},
		{"X-Forwarded-For, garbage stops the walk", xff, proxy,
			map[string][]string{"X-Forwarded-For": {forged + ", nope, " + inner}}, inner},
		{"an IPv4-mapped address is IPv4", none, "::ffff:192.0.2.4", nil, "192.0.2.4"},
	} {
		c := clientsFrom(t, tc.vars)
		r := request(tc.remote, tc.header)
		got := c.clientIP(r, c.fromApp(r))
		if got.String() != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, got, tc.want)
		}
	}
}

// The app forwards the person it calls for in Harbinger-Client-IP, believed only with the internal token; anyone
// else's is ignored, whatever mode, and the token goes no further than the check.
func TestForwardedClient(t *testing.T) {
	t.Parallel()
	c := clientsFrom(t, map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For", "TRUSTED_PROXIES": "10.0.0.0/8"})
	for _, tc := range []struct {
		name   string
		header map[string][]string
		want   string
	}{
		{"the app, with the token", map[string][]string{"Harbinger-Internal-Token": {token},
			"Harbinger-Client-Ip": {person}}, person},
		{"without the token", map[string][]string{"Harbinger-Client-Ip": {forged}}, appAddr},
		{"with a wrong token", map[string][]string{"Harbinger-Internal-Token": {token + "x"},
			"Harbinger-Client-Ip": {forged}}, appAddr},
		{"the token twice", map[string][]string{"Harbinger-Internal-Token": {token, token},
			"Harbinger-Client-Ip": {forged}}, appAddr},
		{"the app, for no one", map[string][]string{"Harbinger-Internal-Token": {token}}, appAddr},
	} {
		r := request(appAddr, tc.header)
		app := c.fromApp(r)
		if got := c.clientIP(r, app); got.String() != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, got, tc.want)
		}
		if r.Header.Get(InternalTokenHeader) != "" {
			t.Errorf("%s: the token was left on the request", tc.name)
		}
	}
	noToken := clientSource{}
	r := request(appAddr, map[string][]string{"Harbinger-Internal-Token": {""}, "Harbinger-Client-Ip": {forged}})
	if noToken.fromApp(r) {
		t.Error("with no internal token configured, an empty one was believed")
	}
}

func TestClientNetwork(t *testing.T) {
	t.Parallel()
	c := clientSource{}
	for _, tc := range []struct{ name, addr, want string }{
		{"IPv4, alone", "203.0.113.7", "203.0.113.7/32"},
		{"IPv6, by its /64", "2001:db8:5:6::7", "2001:db8:5:6::/64"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "[" + tc.addr + "]:1"
		if got := auth.ClientNetwork(c.clientIP(r, false)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "pipe"
	if got := auth.ClientNetwork(c.clientIP(r, false)); got != "unknown" {
		t.Errorf("no address: %s, want unknown", got)
	}
}

// Every operation finds the client's address in its context, as the edge found it.
func TestOperationsKnowTheClient(t *testing.T) {
	t.Parallel()
	ip, err := config.LoadClientIP(func(k string) string {
		return map[string]string{"CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "192.0.2.0/24"}[k]
	}, config.EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	h := New(discard(), config.Config{Env: config.EnvProduction, ClientIP: ip}, Edge{}, addrService{})
	header := http.Header{}
	header.Set("X-Real-IP", person)
	header.Set(ClientIPHeader, forged)
	rec := get(h, "/addr", header) // httptest's connection is 192.0.2.1
	if rec.Code != http.StatusOK || rec.Body.String() != `{"addr":"`+person+`"}`+"\n" {
		t.Errorf("GET /addr: %d %s", rec.Code, rec.Body)
	}
}

type addrService struct{ fakeService }

func (addrService) Register(api huma.API) {
	type out struct {
		Body struct {
			Addr string `json:"addr" example:"192.0.2.1"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "get-addr", Method: http.MethodGet, Path: "/addr",
		Summary: "Addr", Description: "For a test."}, func(ctx context.Context, _ *struct{}) (*out, error) {
		o := &out{}
		if a, ok := auth.ClientIPFrom(ctx); ok {
			o.Body.Addr = a.String()
		}
		return o, nil
	})
}
