package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

func TestClientIP(t *testing.T) {
	t.Parallel()
	const (
		person  = "203.0.113.7"
		forged  = "198.51.100.9"
		www     = "fdaa:0:1:a7b:1::2"
		proxy   = "172.16.0.1:43210"
		visitor = "2001:db8:5:6::7"
	)
	for _, tc := range []struct {
		name   string
		env    config.Env
		remote string
		header map[string][]string
		want   string
	}{
		{"on Fly, a public client: Fly's address for it", config.EnvProduction, proxy,
			map[string][]string{FlyClientIPHeader: {person}}, person},
		{"on Fly, a public client forging the forwarded header: ignored", config.EnvProduction, proxy,
			map[string][]string{FlyClientIPHeader: {person}, ClientIPHeader: {forged}}, person},
		{"on Fly, www over the private network: the person it forwards", config.EnvStaging, proxy,
			map[string][]string{FlyClientIPHeader: {www}, ClientIPHeader: {person}}, person},
		{"on Fly, www for no one: www", config.EnvStaging, proxy,
			map[string][]string{FlyClientIPHeader: {www}}, www},
		{"on Fly, www forwarding garbage: www", config.EnvStaging, proxy,
			map[string][]string{FlyClientIPHeader: {www}, ClientIPHeader: {"nope"}}, www},
		{"on Fly, www forwarding two: www", config.EnvStaging, proxy,
			map[string][]string{FlyClientIPHeader: {www}, ClientIPHeader: {person, forged}}, www},
		{"on Fly, an IPv6 client", config.EnvProduction, proxy,
			map[string][]string{FlyClientIPHeader: {visitor}}, visitor},
		{"on Fly, no Fly-Client-IP: unknown, never the proxy's address", config.EnvProduction, proxy,
			map[string][]string{ClientIPHeader: {person}}, ""},
		{"on Fly, Fly-Client-IP twice: unknown", config.EnvProduction, proxy,
			map[string][]string{FlyClientIPHeader: {www, person}, ClientIPHeader: {forged}}, ""},
		{"on Fly, a private connection without Fly's header: unknown", config.EnvProduction, "[" + www + "]:1234",
			map[string][]string{ClientIPHeader: {person}}, ""},
		{"locally, the connection", config.EnvLocal, "192.0.2.4:5555", nil, "192.0.2.4"},
		{"locally, Fly's header means nothing", config.EnvLocal, "192.0.2.4:5555",
			map[string][]string{FlyClientIPHeader: {person}}, "192.0.2.4"},
		{"locally, a forged forwarded header from another machine: ignored", config.EnvTest, "192.0.2.4:5555",
			map[string][]string{ClientIPHeader: {forged}}, "192.0.2.4"},
		{"locally, www on loopback: the person it forwards", config.EnvLocal, "127.0.0.1:5555",
			map[string][]string{ClientIPHeader: {person}}, person},
		{"locally, www on IPv6 loopback: the person it forwards", config.EnvLocal, "[::1]:5555",
			map[string][]string{ClientIPHeader: {person}}, person},
		{"an IPv4-mapped address is IPv4", config.EnvLocal, "[::ffff:192.0.2.4]:5555", nil, "192.0.2.4"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.remote
		for k, v := range tc.header {
			r.Header[http.CanonicalHeaderKey(k)] = v
		}
		got := clientIP(tc.env, r, false)
		if (tc.want == "" && got.IsValid()) || (tc.want != "" && got.String() != tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, got, tc.want)
		}
	}
}

func TestClientNetwork(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, addr, want string }{
		{"IPv4, alone", "203.0.113.7", "203.0.113.7/32"},
		{"IPv6, by its /64", "2001:db8:5:6::7", "2001:db8:5:6::/64"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "[" + tc.addr + "]:1"
		if got := auth.ClientNetwork(clientIP(config.EnvTest, r, false)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := auth.ClientNetwork(clientIP(config.EnvProduction, r, false)); got != "unknown" {
		t.Errorf("no address: %s, want unknown", got)
	}
}

// Every operation finds the client's address in its context, as the edge found it.
func TestOperationsKnowTheClient(t *testing.T) {
	t.Parallel()
	h := New(discard(), config.Config{Env: config.EnvProduction}, Edge{}, addrService{})
	header := http.Header{}
	header.Set(FlyClientIPHeader, "203.0.113.7")
	header.Set(ClientIPHeader, "198.51.100.9")
	rec := get(h, "/addr", header)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"addr":"203.0.113.7"}`+"\n" {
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
