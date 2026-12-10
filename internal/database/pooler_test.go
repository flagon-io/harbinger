package database_test

import (
	"context"
	"os"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
)

// Behind a pooler in transaction mode, two client connections take turns on one server connection. What a
// transaction sets for its tenant or its user ends with it: another tenant's transaction on that server connection
// next, or a query outside any, sees none of it. To be sure the turns were taken, the test waits until both clients'
// transactions ran on the same server backend, and checks that a session's setting does cross over there: the leak
// this would catch.
//
// It needs the pooler: the test database's app URL goes through compose.yml's PgBouncer, as CI's does. Straight to
// Postgres, the two clients never share a backend, and it's skipped (failed in CI, which always has the pooler).
func TestNothingATransactionSetsReachesTheNextClient(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	ctx := t.Context()
	first, second := acquire(t, pool), acquire(t, pool)
	tenant, other, user := databasetest.NewTenant(), databasetest.NewTenant(), uuid.NewV7()
	const leak = "harbinger_test.leak" // a session setting nothing else reads, for the control

	for range 200 {
		var firstPID int32
		err := database.InTenant(ctx, first, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&firstPID)
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := database.AsUser(ctx, first, user, func(pgx.Tx) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if err := database.AsWorker(ctx, first, "tenants", func(pgx.Tx) error { return nil }); err != nil {
			t.Fatal(err)
		}

		var pid int32
		var tenantID, userID, worker string
		err = database.InTenant(ctx, second, other, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT pg_backend_pid(), current_setting('app.tenant_id', true),
				coalesce(current_setting('app.user_id', true), ''), coalesce(current_setting('app.worker', true), '')`).
				Scan(&pid, &tenantID, &userID, &worker)
		})
		if err != nil {
			t.Fatal(err)
		}
		if tenantID != other.String() || userID != "" || worker != "" {
			t.Fatalf("another tenant's transaction saw tenant %q, user %q and worker %q, want %s and none", tenantID,
				userID, worker, other)
		}
		err = second.QueryRow(ctx, `SELECT pg_backend_pid(), coalesce(current_setting('app.tenant_id', true), ''),
			coalesce(current_setting('app.user_id', true), '')`).Scan(&pid, &tenantID, &userID)
		if err != nil {
			t.Fatal(err)
		}
		if tenantID != "" || userID != "" {
			t.Fatalf("outside a transaction, saw tenant %q and user %q, want none", tenantID, userID)
		}
		if pid != firstPID {
			continue
		}

		// The same backend served both: now the control, a session's setting, which must reach the second client.
		var leakPID int32
		err = first.QueryRow(ctx, `SELECT pg_backend_pid() FROM set_config($1, 'crossed', false)`, leak).
			Scan(&leakPID)
		if err != nil {
			t.Fatal(err)
		}
		var seen string
		err = second.QueryRow(ctx, `SELECT pg_backend_pid(), coalesce(current_setting($1, true), '')`, leak).
			Scan(&pid, &seen)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = second.Exec(context.WithoutCancel(ctx), `SELECT set_config($1, '', false)`, leak)
		if pid != leakPID {
			continue // another client took that backend between the two: try again
		}
		if seen != "crossed" {
			t.Fatalf("a session's setting didn't reach the next client on its backend (%q): the check can't see a leak",
				seen)
		}
		return
	}
	if os.Getenv("CI") != "" {
		t.Fatal("two clients never shared a server connection: the test database isn't behind the pooler")
	}
	t.Skip("two clients never shared a server connection: the test database isn't behind a pooler (make up)")
}

func acquire(t *testing.T, pool *pgxpool.Pool) *pgxpool.Conn {
	t.Helper()
	conn, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Release)
	return conn
}
