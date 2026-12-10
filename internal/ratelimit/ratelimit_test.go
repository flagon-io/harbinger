package ratelimit_test

import (
	"context"
	"crypto/sha256"
	"net/netip"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/ratelimit"
)

// small is a policy a test can exhaust: 3 requests a minute, one back every 20 seconds.
var small = ratelimit.Policy{Name: "test", Quota: 3, Window: time.Minute}

func caller() string { return "user:" + uuid.NewV7().String() }

// A caller gets the quota at once, then is refused, told when one more comes back; another caller counts apart.
func TestTake(t *testing.T) {
	t.Parallel()
	l := ratelimit.New(databasetest.Open(t, ratelimit.Source()), small)
	alice, bob := caller(), caller()
	for want := 2; want >= 0; want-- {
		r := l.Take(t.Context(), alice)
		if !r.Allowed || r.Remaining != want {
			t.Fatalf("request with %d left: %+v", want, r)
		}
	}
	r := l.Take(t.Context(), alice)
	if r.Allowed || r.Remaining != 0 || r.RetryAfter <= 0 || r.RetryAfter > 20*time.Second ||
		r.Reset < 59*time.Second || r.Reset > time.Minute {
		t.Errorf("past the quota: %+v, want refused, one back within 20s, all within a minute", r)
	}
	first := l.Take(t.Context(), bob)
	if !first.Allowed || first.Remaining != 2 {
		t.Errorf("another caller: %+v, want their own quota", first)
	}

	h := l.Headers(first)
	if h["RateLimit-Policy"] != `"test";q=3;w=60` || h["RateLimit"] != `"test";r=2;t=20` ||
		h["X-RateLimit-Limit"] != "3" || h["X-RateLimit-Remaining"] != "2" || h["Retry-After"] != "" {
		t.Errorf("headers %v", h)
	}
	reset, _ := strconv.ParseInt(h["X-RateLimit-Reset"], 10, 64)
	if d := time.Until(time.Unix(reset, 0)); d < 19*time.Second || d > 21*time.Second {
		t.Errorf("X-RateLimit-Reset %s from now, want 20s", d)
	}
	if h := l.Headers(l.Take(t.Context(), alice)); h["Retry-After"] == "" {
		t.Errorf("a refusal's headers %v, want Retry-After", h)
	}
}

// Without Postgres the limiter still serves, counting in memory; a caller it refused stays refused without asking
// Postgres again.
func TestStoreDown(t *testing.T) {
	t.Parallel()
	databasetest.Open(t, ratelimit.Source())
	pool, err := database.Open(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	l := ratelimit.New(pool, small)
	refused := caller()
	for range small.Quota + 1 {
		l.Take(t.Context(), refused)
	}
	pool.Close() // Postgres is gone

	if r := l.Take(t.Context(), refused); r.Allowed {
		t.Errorf("a refused caller, the store gone: %+v, want still refused", r)
	}
	fresh := caller()
	for i := range small.Quota {
		if r := l.Take(t.Context(), fresh); !r.Allowed {
			t.Fatalf("request %d, the store gone: refused, want counted in memory", i+1)
		}
	}
	if r := l.Take(t.Context(), fresh); r.Allowed {
		t.Errorf("past the quota in memory: %+v, want refused", r)
	}
}

// Rows past their caller's window are cleared as other requests come. Only this test's own row is expired, a year
// back so it's the first in line: tests run side by side in one database, and the others' rows are theirs.
func TestExpiredCountsAreCleared(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, ratelimit.Source())
	l := ratelimit.New(pool, small)
	gone := caller()
	l.Take(t.Context(), gone)
	key := sha256.Sum256([]byte(small.Name + "\x00" + gone))
	tag, err := pool.Exec(t.Context(), `UPDATE ratelimit.limits SET full_at = now() - interval '1 year' WHERE key = $1`,
		key[:])
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("expiring the row: %v (%d rows)", err, tag.RowsAffected())
	}
	for range 5 {
		l.Take(t.Context(), caller())
	}
	var left bool
	if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM ratelimit.limits WHERE key = $1)`, key[:]).
		Scan(&left); err != nil || left {
		t.Errorf("the expired row left: %v (%v), want cleared", left, err)
	}
}

// A request is counted against its user, by a session or a personal access token alike (so making tokens buys no
// more), else its client network: an IPv6 client's whole /64.
func TestCaller(t *testing.T) {
	t.Parallel()
	user := uuid.NewV7()
	ctx := auth.WithClientIP(context.Background(), netip.MustParseAddr("2001:db8::1"))
	other := auth.WithClientIP(context.Background(), netip.MustParseAddr("2001:db8::2"))
	if ratelimit.Caller(ctx) != ratelimit.Caller(other) {
		t.Error("two addresses in one /64 counted apart")
	}
	if got := ratelimit.Caller(auth.WithUser(ctx, user)); got != "user:"+user.String() {
		t.Errorf("signed in: %q, want the user", got)
	}
	byToken := auth.WithPrincipal(ctx, auth.Principal{User: user, Kind: credential.PersonalAccessToken,
		CredentialID: uuid.NewV7(), Scopes: []string{"user:read"}})
	if got := ratelimit.Caller(byToken); got != "user:"+user.String() {
		t.Errorf("by a token: %q, want its user", got)
	}
	// A workspace's own tokens count together, against the workspace: making more buys no more either.
	acme := uuid.NewV7()
	for range 2 {
		byWorkspace := auth.WithPrincipal(ctx, auth.Principal{Kind: credential.WorkspaceAccessToken,
			CredentialID: uuid.NewV7(), Workspace: acme, Role: auth.RoleAdmin, Scopes: []string{"members:read"}})
		if got := ratelimit.Caller(byWorkspace); got != "workspace:"+acme.String() {
			t.Errorf("by a workspace access token: %q, want its workspace", got)
		}
	}
}
