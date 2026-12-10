package server

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/ratelimit"
)

// network is an IPv6 client in a /64 no other test or run uses: the counts are in the shared test database.
func network() string {
	id := uuid.NewV7()
	return netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, id[10], id[11], id[12], id[13], id[14], id[15], 0, 0, 0, 0,
		0, 1}).String()
}

// Every operation is counted, per signed-in user, else per client network, and every answer says where the caller
// stands; past the limit it's 429 before the operation runs, with Retry-After, in the error shape.
func TestRateLimits(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, ratelimit.Source())
	policy := ratelimit.Policy{Name: "test", Quota: 2, Window: time.Minute}
	// A user of its own, not alice: the counts are in the shared test database, and outlive the test.
	token, user := uuid.NewV7().String(), uuid.NewV7()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{token: user}, Limits: ratelimit.New(pool, policy)},
		whoService{})
	send := func(from, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/who", nil)
		req.RemoteAddr = "[" + from + "]:40000"
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	here, there := network(), network()
	for _, want := range []string{`"test";r=1;t=30`, `"test";r=0;t=60`} {
		rec := send(here, "")
		if rec.Code != http.StatusOK || rec.Header().Get("RateLimit") != want ||
			rec.Header().Get("RateLimit-Policy") != `"test";q=2;w=60` {
			t.Fatalf("within the limit: %d %v, want 200 and RateLimit %s", rec.Code, rec.Header(), want)
		}
	}
	rec := send(here, "")
	var e httpapi.Error
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" ||
		rec.Header().Get("Cache-Control") != CacheError || json.Unmarshal(rec.Body.Bytes(), &e) != nil || e.Message == "" {
		t.Errorf("past the limit: %d %v %s, want 429 with Retry-After, in the error shape", rec.Code, rec.Header(),
			rec.Body)
	}

	// A signed-in caller is counted as themselves, wherever they are, not as the network they share.
	if rec := send(here, token); rec.Code != http.StatusOK {
		t.Errorf("signed in, from the spent network: %d, want their own count", rec.Code)
	}
	send(there, token)
	if rec := send(network(), token); rec.Code != http.StatusTooManyRequests {
		t.Errorf("signed in, a third request from a third network: %d, want 429", rec.Code)
	}
}
