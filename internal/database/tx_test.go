package database_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
)

// A hook runs once its transaction commits, and never when it rolls back; a savepoint's hooks reach the transaction
// only if the savepoint is released, and run only when the transaction commits.
func TestOnCommitRunsHooksOnlyAfterACommit(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	ctx := t.Context()
	tenant := databasetest.NewTenant()
	var ran []string
	hook := func(name string) func() { return func() { ran = append(ran, name) } }

	err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		if err := database.OnCommit(tx, hook("outer")); err != nil {
			return err
		}
		// A savepoint released: its hook joins the transaction's.
		if err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error { return database.OnCommit(sp, hook("released")) }); err != nil {
			return err
		}
		// A savepoint rolled back: its hook goes with it.
		failed := errors.New("rolled back")
		err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			if err := database.OnCommit(sp, hook("rolled back")); err != nil {
				return err
			}
			return failed
		})
		if !errors.Is(err, failed) {
			return err
		}
		// A transaction of ours opened within it is a savepoint: its hooks are the transaction's.
		if err := database.InTx(ctx, tx, func(inner pgx.Tx) error { return database.OnCommit(inner, hook("nested")) }); err != nil {
			return err
		}
		if len(ran) != 0 {
			t.Errorf("hooks ran before the commit: %v", ran)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"outer", "released", "nested"}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}

	ran = nil
	failed := errors.New("failed")
	err = database.AsUser(ctx, pool, databasetest.NewTenant(), func(tx pgx.Tx) error {
		if err := database.OnCommit(tx, hook("rolled back")); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) || len(ran) != 0 {
		t.Errorf("a rolled back transaction: %v, ran %v", err, ran)
	}
}

// A hook panicking is logged, and the rest still run: the commit has happened, whatever a hook does.
func TestOnCommitSurvivesAPanickingHook(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	after := false
	err := database.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		if err := database.OnCommit(tx, func() { panic("boom") }); err != nil {
			return err
		}
		return database.OnCommit(tx, func() { after = true })
	})
	if err != nil || !after {
		t.Errorf("InTx: %v, the hook after the panic ran: %v", err, after)
	}
}

// A transaction begun straight from a pool has nowhere to keep a hook: OnCommit refuses it.
func TestOnCommitRefusesAnotherTransaction(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return database.OnCommit(tx, func() {}) })
	if !errors.Is(err, database.ErrNoHooks) {
		t.Errorf("OnCommit on pgx's own transaction: %v, want ErrNoHooks", err)
	}
}

// AsWorker sets app.worker for its transaction only, and only to a service's schema.
func TestAsWorkerSetsTheWorkerForItsTransactionOnly(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	ctx := t.Context()
	var got string
	err := database.AsWorker(ctx, pool, "tenants", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT current_setting('app.worker', true)`).Scan(&got)
	})
	if err != nil || got != "tenants" {
		t.Errorf("inside: %q (%v), want tenants", got, err)
	}
	var after *string
	if err := pool.QueryRow(ctx, `SELECT nullif(current_setting('app.worker', true), '')`).Scan(&after); err != nil ||
		after != nil {
		t.Errorf("after: %v (%v), want unset", after, err)
	}
	for _, bad := range []string{"", "Tenants", "tenants; DROP", "1tenants"} {
		if err := database.AsWorker(ctx, pool, bad, func(pgx.Tx) error { return nil }); err == nil {
			t.Errorf("AsWorker(%q): no error", bad)
		}
	}
}
