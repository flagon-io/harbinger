package sudogate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

// None lets everyone in; networks only the client addresses inside them.
func TestNetworks(t *testing.T) {
	t.Parallel()
	if err := New(config.Gate{Mode: config.GateNone}, nil).Admit(t.Context(), http.Header{}); err != nil {
		t.Errorf("none: %v", err)
	}
	g := New(config.Gate{Mode: config.GateNetworks, Networks: []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("2001:db8::/32")}}, nil)
	for addr, want := range map[string]error{"203.0.113.9": nil, "::ffff:203.0.113.9": nil, "2001:db8::1": nil,
		"198.51.100.1": ErrRefused, "2001:db9::1": ErrRefused} {
		ctx := auth.WithClientIP(t.Context(), netip.MustParseAddr(addr))
		if err := g.Admit(ctx, http.Header{}); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", addr, err, want)
		}
	}
	if err := g.Admit(t.Context(), http.Header{}); !errors.Is(err, ErrRefused) {
		t.Errorf("no client address: %v, want refused", err)
	}
	if err := New(config.Gate{Mode: "vpn"}, nil).Admit(t.Context(), http.Header{}); !errors.Is(err, ErrRefused) {
		t.Errorf("a gate that isn't one: %v, want refused", err)
	}
}

// A proxy's gate lets in only an assertion its keys signed, from its issuer, for its audience, unexpired; and while
// its keys can't be fetched, refuses everything as unavailable.
func TestProxy(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var down atomic.Bool
	var fetches atomic.Int32
	keys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches.Add(1)
		if down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "ES256",
			Use: "sig"}}}
		_ = json.MarshalWrite(w, set)
	}))
	t.Cleanup(keys.Close)
	cfg := config.Gate{Mode: config.GateProxy, Issuer: "https://proxy.example.test", Audience: "harbinger-sudo",
		KeysURL: keys.URL}
	sign := func(k *ecdsa.PrivateKey, claims jwt.Claims) string {
		t.Helper()
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: k},
			(&jose.SignerOptions{}).WithHeader("kid", "k1"))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	now := time.Now()
	good := jwt.Claims{Issuer: cfg.Issuer, Audience: jwt.Audience{cfg.Audience}, IssuedAt: jwt.NewNumericDate(now),
		Expiry: jwt.NewNumericDate(now.Add(time.Minute))}
	with := func(change func(*jwt.Claims)) jwt.Claims {
		c := good
		change(&c)
		return c
	}
	g := New(cfg, keys.Client())
	if err := g.Ready(t.Context()); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	for _, tc := range []struct {
		name      string
		assertion string
		want      error
	}{
		{"a good assertion", sign(key, good), nil},
		{"none", "", ErrRefused},
		{"not a token", "not-a-token", ErrRefused},
		{"another key's", sign(other, good), ErrRefused},
		{"another issuer's", sign(key, with(func(c *jwt.Claims) { c.Issuer = "https://elsewhere.example.test" })),
			ErrRefused},
		{"for another audience", sign(key, with(func(c *jwt.Claims) { c.Audience = jwt.Audience{"other"} })),
			ErrRefused},
		{"expired", sign(key, with(func(c *jwt.Claims) { c.Expiry = jwt.NewNumericDate(now.Add(-time.Hour)) })),
			ErrRefused},
		{"never ending", sign(key, with(func(c *jwt.Claims) { c.Expiry = nil })), ErrRefused},
	} {
		h := http.Header{}
		if tc.assertion != "" {
			h.Set(AssertionHeader, tc.assertion)
		}
		if err := g.Admit(t.Context(), h); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("the keys were fetched %d times, want once, then kept", n)
	}

	// Keys that can't be fetched: the gate doesn't start, and refuses as unavailable.
	down.Store(true)
	cold := New(cfg, keys.Client())
	if err := cold.Ready(t.Context()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Ready with the keys down: %v, want unavailable", err)
	}
	h := http.Header{}
	h.Set(AssertionHeader, sign(key, good))
	if err := cold.Admit(t.Context(), h); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Admit with the keys down: %v, want unavailable", err)
	}
}
