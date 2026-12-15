// Package ratelimit is the API's general rate limit: every operation, counted per signed-in user, or, for a caller who
// hasn't signed in, per client network (auth.ClientNetwork: an IPv4 address, an IPv6 /64). It's how one runaway client
// can't take the capacity everyone shares, and it's on top of the tighter limits a service keeps for what it guards
// (identity's on sign-in attempts and codes).
//
// Every response says where the caller stands, in the IETF RateLimit header fields (draft-ietf-httpapi-ratelimit-
// headers) and in the X-RateLimit-* trio most clients already parse:
//
//	RateLimit-Policy: "hourly";q=5000;w=3600
//	RateLimit: "hourly";r=4999;t=1
//
// Past the limit the answer is 429, with Retry-After saying in how many seconds one more request will be allowed.
//
// The count is the generic cell rate algorithm: a caller's allowance is Quota a Window, spent at once if they like,
// coming back one request every Window/Quota, so a client that spent it all gets requests back one at a time, never a
// whole hour's at once. It's kept in Postgres (ratelimit.limits, this package's own schema), so every Machine counts
// the same requests and a deploy forgets nothing. The limiter must never be why the API is down: if Postgres errors or
// takes longer than StoreTimeout, it counts in this process's memory for that request instead, looser for a while
// (each Machine counting apart) but serving. A caller refused is remembered in memory until they may go again, so a
// client hammering past its limit costs no query per request.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"embed"
	"io/fs"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// Schema is the platform's schema for the counts.
const Schema = "ratelimit"

//go:embed migrations/*.sql
var migrations embed.FS

// Source is the limiter's migrations, applied by `harbinger migrate` beside the services'.
func Source() migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: Schema, FS: sub}
}

// Policy is a limit: Quota requests a Window, by the name the headers give it.
type Policy struct {
	Name   string
	Quota  int
	Window time.Duration
}

// Default is every operation's limit: 5,000 requests an hour per caller, generous for any integration and a ceiling a
// loop in one can't push past.
var Default = Policy{Name: "hourly", Quota: 5000, Window: time.Hour}

// StoreTimeout is how long the limiter waits on Postgres before counting in memory instead.
const StoreTimeout = time.Second

// Limiter counts requests against a policy.
type Limiter struct {
	pool   *pgxpool.Pool
	policy Policy

	mu      sync.Mutex
	memory  map[string]time.Time // full_at by key: the count while Postgres is out of reach
	refused map[string]time.Time // when each refused caller may go again
}

// New returns a limiter counting against policy in pool's ratelimit.limits.
func New(pool *pgxpool.Pool, policy Policy) *Limiter {
	return &Limiter{pool: pool, policy: policy, memory: map[string]time.Time{}, refused: map[string]time.Time{}}
}

// Result is where a caller stands after a request.
type Result struct {
	Allowed bool
	// Remaining is how many more requests they may make right away.
	Remaining int
	// Reset is how long until their whole allowance is back.
	Reset time.Duration
	// RetryAfter is, when refused, how long until one more request is allowed.
	RetryAfter time.Duration
}

// Caller is who a request is counted against: its user, by a session or any token of theirs alike, so making tokens
// buys no more allowance; an installed app, by its installation tokens, all of them together, its own budget apart from
// its workspace's; a workspace acting as itself, by its own access tokens, all of them together, for the same reason;
// else the client network.
func Caller(ctx context.Context) string {
	if user, ok := auth.UserFrom(ctx); ok {
		return "user:" + user.String()
	}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.AsInstallation() {
		return "installation:" + p.Installation.String()
	}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.AsWorkspace() {
		return "workspace:" + p.Workspace.String()
	}
	addr, _ := auth.ClientIPFrom(ctx)
	return "network:" + auth.ClientNetwork(addr)
}

// Take counts one request from caller.
func (l *Limiter) Take(ctx context.Context, caller string) Result {
	key := string(digest(l.policy.Name + "\x00" + caller))
	now := time.Now()
	l.mu.Lock()
	until, refused := l.refused[key]
	if refused && now.Before(until) {
		l.mu.Unlock()
		return l.refusal(until.Sub(now), until.Sub(now)+l.policy.Window-l.interval())
	}
	delete(l.refused, key)
	l.mu.Unlock()

	before, after, now, err := l.charge(ctx, []byte(key))
	if err != nil {
		slog.WarnContext(ctx, "rate limit store unavailable: counting in memory", "error", err.Error())
		before, after, now = l.chargeMemory(key)
	}
	r := l.result(before, after, now)
	if !r.Allowed {
		l.mu.Lock()
		if len(l.refused) > 100_000 { // a flood of callers: forget them all rather than grow without bound
			clear(l.refused)
		}
		l.refused[key] = now.Add(r.RetryAfter)
		l.mu.Unlock()
	}
	return r
}

func (l *Limiter) interval() time.Duration { return l.policy.Window / time.Duration(l.policy.Quota) }

// charge counts one request in Postgres: full_at moves on by one interval, unless that would put it more than a
// window ahead, which refuses the request and leaves it be. It returns full_at before and after (before is zero for a
// caller with no row) and the database's now.
func (l *Limiter) charge(ctx context.Context, key []byte) (before, after, now time.Time, err error) {
	ctx, cancel := context.WithTimeout(ctx, StoreTimeout)
	defer cancel()
	var old *time.Time
	err = l.pool.QueryRow(ctx, `
		WITH expired AS (
		  DELETE FROM ratelimit.limits
		  WHERE key IN (SELECT e.key FROM ratelimit.limits e
		                WHERE e.full_at < now() AND e.key <> $1
		                ORDER BY e.full_at LIMIT 10 FOR UPDATE SKIP LOCKED)
		)
		INSERT INTO ratelimit.limits AS l (key, full_at)
		VALUES ($1, now() + make_interval(secs => $2))
		ON CONFLICT (key) DO UPDATE
		SET full_at = CASE
		  WHEN greatest(l.full_at, now()) + make_interval(secs => $2) <= now() + make_interval(secs => $3)
		  THEN greatest(l.full_at, now()) + make_interval(secs => $2)
		  ELSE l.full_at END
		RETURNING old.full_at, new.full_at, now()`,
		key, l.interval().Seconds(), l.policy.Window.Seconds()).Scan(&old, &after, &now)
	if old != nil {
		before = *old
	}
	return before, after, now, err
}

// chargeMemory counts one request in this process, as charge does in Postgres.
func (l *Limiter) chargeMemory(key string) (before, after, now time.Time) {
	now = time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.memory) > 100_000 {
		for k, full := range l.memory {
			if full.Before(now) {
				delete(l.memory, k)
			}
		}
	}
	before = l.memory[key]
	after = before
	if next := maxTime(before, now).Add(l.interval()); !next.After(now.Add(l.policy.Window)) {
		after = next
	}
	l.memory[key] = after
	return before, after, now
}

// result reads a charge: allowed when full_at moved on.
func (l *Limiter) result(before, after, now time.Time) Result {
	ahead := after.Sub(now)
	if !after.After(before) {
		return l.refusal(max(after.Add(l.interval()).Sub(now.Add(l.policy.Window)), time.Second), ahead)
	}
	return Result{Allowed: true, Remaining: int((l.policy.Window - ahead) / l.interval()), Reset: ahead}
}

func (l *Limiter) refusal(retryAfter, reset time.Duration) Result {
	return Result{Remaining: 0, Reset: reset, RetryAfter: max(retryAfter, time.Second)}
}

// Headers are the response headers saying where the caller stands: the policy, what's left and when it's all back,
// in the IETF draft's fields and the X-RateLimit-* trio, and, when refused, Retry-After.
func (l *Limiter) Headers(r Result) map[string]string {
	name := strconv.Quote(l.policy.Name)
	reset := seconds(r.Reset)
	h := map[string]string{
		"RateLimit-Policy":      name + ";q=" + strconv.Itoa(l.policy.Quota) + ";w=" + strconv.Itoa(seconds(l.policy.Window)),
		"RateLimit":             name + ";r=" + strconv.Itoa(r.Remaining) + ";t=" + strconv.Itoa(reset),
		"X-RateLimit-Limit":     strconv.Itoa(l.policy.Quota),
		"X-RateLimit-Remaining": strconv.Itoa(r.Remaining),
		"X-RateLimit-Reset":     strconv.FormatInt(time.Now().Add(time.Duration(reset)*time.Second).Unix(), 10),
	}
	if !r.Allowed {
		h["Retry-After"] = strconv.Itoa(seconds(r.RetryAfter))
	}
	return h
}

// seconds is d in whole seconds, rounded up: a client waiting that long is never early.
func seconds(d time.Duration) int { return int(math.Ceil(max(d, 0).Seconds())) }

func digest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
