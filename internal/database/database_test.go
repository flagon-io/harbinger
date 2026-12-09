package database_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
)

// The API never runs as a role that would see every tenant's rows.
func TestOpenRefusesRolesThatBypassRowLevelSecurity(t *testing.T) {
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

func TestOpenNeverPrintsTheURL(t *testing.T) {
	_, err := database.Open(t.Context(), "postgres://someone:hunter2@[not a host/db")
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("Open: %v", err)
	}
}

func TestInTenantRefusesNoTenant(t *testing.T) {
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
