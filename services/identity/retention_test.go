package identity_test

import (
	"crypto/rand"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/identity"
)

// The install's retention removes sessions once they've expired, and every person's log past 90 days, theirs alone;
// a deleted account's log, which the walk no longer finds, goes by a job of its own.
func TestRetentionRemovesExpiredSessionsAndOldLogs(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	super, err := pgx.Connect(ctx, databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = super.Close(ctx) })
	alice, bob, gone := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, u := range []uuid.UUID{alice, bob} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.users (id) VALUES ($1)`, u); err != nil {
			t.Fatal(err)
		}
		for _, expires := range []string{"-1 day", "1 day"} {
			hash := make([]byte, 32)
			_, _ = rand.Read(hash)
			if _, err := pool.Exec(ctx, `INSERT INTO identity.sessions (token_hash, user_id, method, expires_at)
				VALUES ($1, $2, 'email_code', now() + $3::interval)`, hash, u, expires); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, u := range []uuid.UUID{alice, bob, gone} {
		for _, ago := range []int{100, 100, 10} {
			if _, err := super.Exec(ctx, `INSERT INTO securitylog.user_events (user_id, id, action, created_at)
				VALUES ($1, uuidv7(-make_interval(days => $2)), 'account.exported', now() - make_interval(days => $2))`,
				u, ago); err != nil {
				t.Fatal(err)
			}
		}
	}
	count := func(sql string, u uuid.UUID) int {
		var n int
		if err := super.QueryRow(ctx, sql, u).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	sessions := func(u uuid.UUID) int {
		return count(`SELECT count(*) FROM identity.sessions WHERE user_id = $1`, u)
	}
	entries := func(u uuid.UUID) int {
		return count(`SELECT count(*) FROM securitylog.user_events WHERE user_id = $1`, u)
	}

	svc := identity.New(pool, nil, identity.PwnedPasswords{})
	if err := svc.RetentionJob(ctx); err != nil {
		t.Fatal(err)
	}
	for name, u := range map[string]uuid.UUID{"alice": alice, "bob": bob} {
		if n := sessions(u); n != 1 {
			t.Errorf("%s: %d sessions, want the live one alone", name, n)
		}
		if n := entries(u); n != 1 {
			t.Errorf("%s: %d log entries, want the 10-day-old one alone", name, n)
		}
	}
	if n := entries(gone); n != 3 {
		t.Errorf("a deleted account's log, by the walk: %d entries, want all 3: the walk doesn't find them", n)
	}
	if err := svc.ForgetLogJob(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if n := entries(gone); n != 1 {
		t.Errorf("a deleted account's log, by its own job: %d entries, want the young one alone", n)
	}
}
