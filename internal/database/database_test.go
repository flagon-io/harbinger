package database_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
)

// The API never runs as a role that would see every tenant's rows.
func TestOpenRefusesRolesThatBypassRowLevelSecurity(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skips without a test database
	pool, err := database.Open(t.Context(), databasetest.SuperuserURL())
	if err == nil {
		pool.Close()
		t.Fatal("Open accepted a superuser")
	}
	if !strings.Contains(err.Error(), "bypasses row-level security") {
		t.Errorf("Open: %v", err)
	}
}

// Every connection the API opens is bounded: no query runs, and no transaction sits idle, past its budget.
func TestOpenSetsTimeouts(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	for setting, want := range map[string]string{
		"statement_timeout":                   database.StatementTimeout.String(),
		"idle_in_transaction_session_timeout": database.IdleInTransactionTimeout.String(),
	} {
		var ms int64
		err := pool.QueryRow(t.Context(), `SELECT setting::bigint FROM pg_settings WHERE name = $1`, setting).Scan(&ms)
		if got := (time.Duration(ms) * time.Millisecond).String(); err != nil || got != want {
			t.Errorf("%s: %s (%v), want %s", setting, got, err, want)
		}
	}
}

// A value passed for jsonb, or scanned from it, is encoded as a response would be: a nil list is [], and it reads
// back as it went in.
func TestJSONBEncodesAsTheAPIDoes(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	type doc struct {
		Name  string            `json:"name"`
		Tags  []string          `json:"tags"`
		Extra map[string]string `json:"extra"`
	}
	var text string
	var back doc
	err := pool.QueryRow(t.Context(), `SELECT $1::jsonb::text, $1::jsonb`, doc{Name: "a"}).Scan(&text, &back)
	if want := `{"name": "a", "tags": [], "extra": {}}`; err != nil || text != want {
		t.Errorf("stored %s (%v), want %s", text, err, want)
	}
	if back.Name != "a" || back.Tags == nil || len(back.Tags) != 0 || back.Extra == nil {
		t.Errorf("read back %+v", back)
	}
}

// A server's pool opens its warm connections from the start, unasked, so the first request after it starts finds
// them open.
func TestOpenWarmKeepsItsConnectionsOpen(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skips without a test database
	pool, err := database.OpenWarm(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	waitForConns(t, pool, database.WarmConns)
	if got := pool.Stat().IdleConns(); got < database.WarmConns {
		t.Errorf("%d idle connections, want %d", got, database.WarmConns)
	}
}

// Warm connections that break (a failover drops them all) are replaced without waiting for a request to need them.
func TestOpenWarmReplacesBrokenConnections(t *testing.T) {
	t.Parallel()
	databasetest.Open(t)
	pool, err := database.OpenWarm(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	waitForConns(t, pool, database.WarmConns)
	opened := pool.Stat().NewConnsCount()
	for _, conn := range pool.AcquireAllIdle(t.Context()) {
		if err := conn.Conn().Close(t.Context()); err != nil { // as a dropped network connection would leave it
			t.Fatal(err)
		}
		conn.Release()
	}
	deadline := time.Now().Add(10 * time.Second)
	for pool.Stat().NewConnsCount() == opened || pool.Stat().TotalConns() < database.WarmConns {
		if time.Now().After(deadline) {
			t.Fatalf("not replaced: %d connections open, want %d", pool.Stat().TotalConns(), database.WarmConns)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A one-off command's pool keeps nothing open it isn't using; both rotate their connections at staggered times.
func TestOpenSizesThePoolForItsUse(t *testing.T) {
	t.Parallel()
	databasetest.Open(t)
	cold, err := database.Open(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer cold.Close()
	warm, err := database.OpenWarm(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer warm.Close()
	for name, pool := range map[string]*pgxpool.Pool{"Open": cold, "OpenWarm": warm} {
		cfg := pool.Config()
		wantMin, wantIdle := int32(0), int32(0)
		if pool == warm {
			wantMin, wantIdle = database.WarmConns, database.SpareConns
		}
		if cfg.MinConns != wantMin || cfg.MinIdleConns != wantIdle {
			t.Errorf("%s: MinConns %d, MinIdleConns %d, want %d and %d",
				name, cfg.MinConns, cfg.MinIdleConns, wantMin, wantIdle)
		}
		if cfg.MinConns > cfg.MaxConns {
			t.Errorf("%s: MinConns %d past MaxConns %d", name, cfg.MinConns, cfg.MaxConns)
		}
		if cfg.MaxConnLifetime != database.ConnLifetime || cfg.MaxConnLifetimeJitter != database.ConnLifetimeJitter ||
			cfg.HealthCheckPeriod != database.HealthCheckPeriod {
			t.Errorf("%s: lifetime %s, jitter %s, health check every %s", name,
				cfg.MaxConnLifetime, cfg.MaxConnLifetimeJitter, cfg.HealthCheckPeriod)
		}
	}
}

// A query whose caller stops waiting (the rate limiter's StoreTimeout, a client gone) is cancelled on the server: it
// leaves the lock queue it was in, rather than taking the lock later for nobody, and its connection stays in the pool.
// The locks are transactions', as everything the API holds is: through a pooler, a session's lock would stay on a
// server connection the next client is handed.
func TestATimedOutQueryIsCancelledAndKeepsItsConnection(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	key := rand.Int64() //nolint:gosec // an advisory lock no other test takes: unique, not secret
	holder, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := holder.Exec(t.Context(), `SELECT pg_advisory_xact_lock($1)`, key); err != nil {
		t.Fatal(err)
	}
	waiter, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer waiter.Release()
	tx, err := waiter.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, key)
	cancel()
	if err == nil {
		t.Fatal("took a lock that was held")
	}
	if waiter.Conn().IsClosed() {
		t.Fatal("the connection was dropped")
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatalf("rolling back the cancelled transaction: %v", err)
	}
	if err := holder.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	// By the lock's key, not the backend: behind the pooler, the backend is someone else's once rolled back.
	var held bool
	err = pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory'
		AND objsubid = 1 AND (classid::bigint << 32 | objid::bigint) = $1)`, key).Scan(&held)
	if err != nil || held {
		t.Errorf("the cancelled query took the lock once it was free: %v (%v)", held, err)
	}
	var n int
	if err := waiter.QueryRow(t.Context(), `SELECT 1`).Scan(&n); err != nil {
		t.Errorf("the connection doesn't work after: %v", err)
	}
}

// No statement is prepared by name on the server: through a pooler in transaction mode, the next query may run on a
// server connection that never saw it. A query run again and again, with arguments, prepares nothing more on the
// server connection its transaction holds (a pooler's may carry others' from before).
func TestQueriesPrepareNothingByName(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	if mode := pool.Config().ConnConfig.DefaultQueryExecMode; mode != database.ExecMode {
		t.Errorf("exec mode %s, want %s", mode, database.ExecMode)
	}
	const count = `SELECT count(*) FROM pg_prepared_statements`
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		var before, after int
		if err := tx.QueryRow(t.Context(), count).Scan(&before); err != nil {
			return err
		}
		for i := range 3 {
			var n int
			if err := tx.QueryRow(t.Context(), `SELECT $1::int + 1`, i).Scan(&n); err != nil || n != i+1 {
				t.Errorf("%d + 1 = %d (%v)", i, n, err)
			}
		}
		if err := tx.QueryRow(t.Context(), count).Scan(&after); err != nil {
			return err
		}
		if after != before {
			t.Errorf("%d statements prepared on the server, want none", after-before)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The app role carries its own timeouts, so they reach every connection a pooler opens for it: Open gives them to a
// role that hasn't them. A role of the test's own, so no other test's connections go unbounded meanwhile.
func TestOpenGivesTheRoleItsTimeouts(t *testing.T) {
	t.Parallel()
	databasetest.Open(t)
	super, err := pgx.Connect(t.Context(), databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = super.Close(context.Background()) }()
	name := "harbinger_roletest_" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	role := pgx.Identifier{name}.Sanitize()
	db := pgx.Identifier{databasetest.DatabaseName()}.Sanitize()
	for _, stmt := range []string{
		"CREATE ROLE " + role + " LOGIN PASSWORD '" + name + "' NOSUPERUSER NOBYPASSRLS",
		"GRANT CONNECT ON DATABASE " + db + " TO " + role,
	} {
		if _, err := super.Exec(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = super.Exec(ctx, "REVOKE CONNECT ON DATABASE "+db+" FROM "+role)
		_, _ = super.Exec(ctx, "DROP ROLE "+role)
	})
	u, err := url.Parse(databasetest.SuperuserURL()) // straight to Postgres, which knows the new role
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(name, name)
	pool, err := database.Open(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	var got string
	err = super.QueryRow(t.Context(), `
		SELECT coalesce(array_to_string(s.setconfig, ','), '') FROM pg_roles r
		LEFT JOIN pg_db_role_setting s ON s.setrole = r.oid AND s.setdatabase = 0 WHERE r.rolname = $1`,
		name).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		fmt.Sprintf("statement_timeout=%d", database.StatementTimeout.Milliseconds()),
		fmt.Sprintf("idle_in_transaction_session_timeout=%d", database.IdleInTransactionTimeout.Milliseconds()),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the role's settings: %q, want %s", got, want)
		}
	}
}

// waitForConns waits until pool holds at least n connections, which it opens in the background.
func waitForConns(t *testing.T, pool *pgxpool.Pool, n int32) {
	t.Helper()
	// Idle, not total: a connection still being opened counts toward the total before it can be used.
	deadline := time.Now().Add(10 * time.Second)
	for pool.Stat().IdleConns() < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d connections ready, want %d", pool.Stat().IdleConns(), n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestOpenNeverPrintsTheURL(t *testing.T) {
	t.Parallel()
	_, err := database.Open(t.Context(), "postgres://someone:hunter2@[not a host/db")
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("Open: %v", err)
	}
}

func TestInTenantRefusesNoTenant(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	called := false
	err := database.InTenant(t.Context(), pool, uuid.Nil(), func(pgx.Tx) error { called = true; return nil })
	if err == nil || called {
		t.Errorf("InTenant with no tenant: %v, ran: %v", err, called)
	}
}

// The tenant is the transaction's alone: it's gone once the transaction ends, so the pooled connection never carries
// it to the next caller.
func TestInTenantSetsTheTenantForItsTransactionOnly(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	conn, err := pool.Acquire(t.Context()) // the same connection, during and after
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tenant := databasetest.NewTenant()
	err = database.InTenant(t.Context(), conn, tenant, func(tx pgx.Tx) error {
		var got string
		if err := tx.QueryRow(t.Context(), `SELECT current_setting('app.tenant_id')`).Scan(&got); err != nil {
			return err
		}
		if got != tenant.String() {
			t.Errorf("app.tenant_id = %q, want %q", got, tenant)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var after string
	if err := conn.QueryRow(t.Context(), `SELECT coalesce(current_setting('app.tenant_id', true), '')`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != "" {
		t.Errorf("app.tenant_id outlived its transaction: %q", after)
	}
}
