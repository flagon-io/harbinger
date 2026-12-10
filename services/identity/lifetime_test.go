package identity_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/services/identity"
)

// age moves a session's every moment back by ago, as if it had been signed in, and last used, that long before.
func (a *api) age(id string, ago time.Duration) {
	a.t.Helper()
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE identity.sessions
		SET created_at = created_at - make_interval(secs => $2), last_seen_at = last_seen_at - make_interval(secs => $2),
		    expires_at = expires_at - make_interval(secs => $2)
		WHERE id = $1`, stored(id), ago.Seconds()); err != nil {
		a.t.Fatal(err)
	}
}

func near(got, want time.Time) bool { return got.Sub(want).Abs() < 5*time.Second }

// A session starts with SessionIdle to live, and each use, at most once a minute, rolls its end forward to SessionIdle
// after that use: one in use lives on, without a cutoff a month in.
func TestSessionsRollForwardWhileUsed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	_, s := a.signIn(ada, a.inbox.code(t, ada))
	start := a.currentSession(s.Token)
	if !near(start.ExpiresAt, start.CreatedAt.Add(identity.SessionIdle)) {
		t.Errorf("a new session ends at %v, want %v after it started", start.ExpiresAt, identity.SessionIdle)
	}

	// Used again within the minute: nothing is written.
	a.age(start.ID.String(), 30*time.Second)
	if again := a.currentSession(s.Token); !again.ExpiresAt.Equal(start.ExpiresAt.Add(-30 * time.Second)) {
		t.Errorf("used within the minute: ends at %v, want it unmoved", again.ExpiresAt)
	}

	// Used 40 days after signing in, having been used 10 days before: still alive, with SessionIdle from now.
	a.age(start.ID.String(), 40*24*time.Hour)
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.sessions
		SET last_seen_at = now() - interval '10 days', expires_at = now() + interval '4 days' WHERE id = $1`,
		start.ID); err != nil {
		t.Fatal(err)
	}
	// The edge marks the use before the operation reads the session, so the answer shows it.
	if moved := a.currentSession(s.Token); !near(moved.ExpiresAt, time.Now().Add(identity.SessionIdle)) ||
		!near(moved.LastSeenAt, time.Now()) {
		t.Errorf("used 40 days in: last seen %v, ends %v; want now, and %v from now", moved.LastSeenAt,
			moved.ExpiresAt, identity.SessionIdle)
	}
}

// However much it's used, a session ends SessionLifetime after its sign-in: its end rolls forward only that far.
func TestSessionsEndWithinTheirLifetime(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	_, s := a.signIn(ada, a.inbox.code(t, ada))
	id := a.currentSession(s.Token).ID

	a.age(id.String(), identity.SessionLifetime-24*time.Hour) // signed in 89 days ago, last used then
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.sessions
		SET last_seen_at = now() - interval '1 day', expires_at = now() + interval '13 days' WHERE id = $1`,
		id); err != nil {
		t.Fatal(err)
	}
	used := a.currentSession(s.Token)
	if end := used.CreatedAt.Add(identity.SessionLifetime); !near(used.ExpiresAt, end) {
		t.Errorf("used a day before its lifetime ends: ends %v, want %v, its sign-in plus %v", used.ExpiresAt, end,
			identity.SessionLifetime)
	}

	a.age(id.String(), 25*time.Hour) // a day on, used daily all along: past its lifetime
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.sessions SET last_seen_at = now() - interval '1 hour'
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(s.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("past its lifetime, used an hour ago: %d, want 401", rec.Code)
	}
}

// A session SessionIdle unused has ended, however recently it started.
func TestIdleSessionsEnd(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	_, s := a.signIn(ada, a.inbox.code(t, ada))
	a.age(a.currentSession(s.Token).ID.String(), identity.SessionIdle+time.Minute)
	if rec := a.do(s.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("%v unused: %d, want 401", identity.SessionIdle, rec.Code)
	}
}
