package securitylog_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/securitylog"
)

// Entries past 90 days are removed, oldest first, a batch at a time, from their own log alone; nothing younger is,
// whatever cutoff is asked for: the tables' own policy refuses it.
func TestExpiringKeeps90Days(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, securitylog.Source())
	ctx := t.Context()
	super, err := pgx.Connect(ctx, databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = super.Close(ctx) })
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme, globex := uuid.NewV7(), uuid.NewV7()
	// Three entries a log from 100 days ago, and one from 89, as the database made them: past the row-level security
	// a test alone gets around.
	for _, ago := range []int{100, 100, 100, 89} {
		for _, user := range []uuid.UUID{alice, bob} {
			if _, err := super.Exec(ctx, `INSERT INTO securitylog.user_events (user_id, id, action, created_at)
				VALUES ($1, uuidv7(-make_interval(days => $2)), 'account.exported', now() - make_interval(days => $2))`,
				user, ago); err != nil {
				t.Fatal(err)
			}
		}
		for _, ws := range []uuid.UUID{acme, globex} {
			if _, err := super.Exec(ctx, `INSERT INTO securitylog.workspace_events (tenant_id, id, action, created_at)
				VALUES ($1, uuidv7(-make_interval(days => $2)), 'workspace.renamed', now() - make_interval(days => $2))`,
				ws, ago); err != nil {
				t.Fatal(err)
			}
		}
	}
	left := func(table, column string, owner uuid.UUID) int {
		var n int
		if err := super.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE `+column+` = $1`, owner).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Asking for everything to now: two of the three old entries, then the last, never the young one.
	now := time.Now()
	if n, err := securitylog.ExpireWorkspace(ctx, pool, acme, now, 2); err != nil || n != 2 {
		t.Fatalf("acme's first batch: %d (%v), want 2", n, err)
	}
	if n, err := securitylog.ExpireWorkspace(ctx, pool, acme, now, 2); err != nil || n != 1 {
		t.Fatalf("acme's second batch: %d (%v), want the last old one", n, err)
	}
	if n, err := securitylog.ExpireUser(ctx, pool, alice, now, 10); err != nil || n != 3 {
		t.Fatalf("alice's: %d (%v), want her 3 old entries", n, err)
	}
	for _, c := range []struct {
		name, table, column string
		owner               uuid.UUID
		want                int
	}{
		{"acme", "securitylog.workspace_events", "tenant_id", acme, 1},
		{"globex, never asked", "securitylog.workspace_events", "tenant_id", globex, 4},
		{"alice", "securitylog.user_events", "user_id", alice, 1},
		{"bob, never asked", "securitylog.user_events", "user_id", bob, 4},
	} {
		if got := left(c.table, c.column, c.owner); got != c.want {
			t.Errorf("%s: %d entries left, want %d", c.name, got, c.want)
		}
	}
	// The policy itself refuses the young: a DELETE of everything in globex's tenant touches only the old.
	err = database.InTenant(ctx, pool, globex, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM securitylog.workspace_events`)
		if tag.RowsAffected() != 3 {
			t.Errorf("an unbounded DELETE in globex removed %d, want only its 3 past 90 days", tag.RowsAffected())
		}
		return err
	})
	if err != nil || left("securitylog.workspace_events", "tenant_id", globex) != 1 {
		t.Errorf("globex after the DELETE: %v, %d left, want its young entry", err,
			left("securitylog.workspace_events", "tenant_id", globex))
	}
}
