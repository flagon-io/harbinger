package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// The transactions this package opens (InTx, InTenant, AsUser, AsWorker) hand their function a pgx.Tx of ours, which
// wraps pgx's with hooks run after it commits (OnCommit): how internal/outbox and internal/events deliver a change's
// side effects and wake the relay the moment the change is durable, never while it could still roll back.
//
// A savepoint (tx.Begin, or pgx.BeginFunc on the transaction) is ours too: its hooks join its parent's when it's
// released, and go with it when it's rolled back, so a hook runs exactly when the work that registered it commits.

// ErrNoHooks is OnCommit on a transaction this package didn't open: one begun straight from a pool has nowhere to keep
// a hook, so what needs one refuses it rather than quietly losing its fast path.
var ErrNoHooks = errors.New("database: the transaction wasn't opened by internal/database (InTx, InTenant, AsUser, " +
	"AsWorker), so it can't run a hook after it commits")

// tx is a transaction of ours, or a savepoint within one.
type tx struct {
	pgx.Tx
	parent *tx
	hooks  []func()
	done   bool
}

// Begin starts a savepoint, ours, whose hooks join this transaction's once it's released.
func (t *tx) Begin(ctx context.Context) (pgx.Tx, error) {
	inner, err := t.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &tx{Tx: inner, parent: t}, nil
}

// Commit releases a savepoint, its hooks passing to its parent. The root's hooks are run by the function that opened
// it, after its commit (inTx).
func (t *tx) Commit(ctx context.Context) error {
	if err := t.Tx.Commit(ctx); err != nil {
		t.hooks = nil
		return err
	}
	if t.parent != nil && !t.done {
		t.parent.hooks = append(t.parent.hooks, t.hooks...)
		t.hooks = nil
	}
	t.done = true
	return nil
}

// Rollback undoes a savepoint, or the transaction, and forgets its hooks.
func (t *tx) Rollback(ctx context.Context) error {
	if !t.done {
		t.hooks = nil
	}
	return t.Tx.Rollback(ctx)
}

// OnCommit runs fn once the transaction tx belongs to commits, and never if it rolls back: the transaction's own, or
// a savepoint's, which reaches the transaction only if the savepoint is released. Hooks run in the order they were
// added, on the goroutine that committed, each with a panic recovered: a hook hands work off (a channel, a goroutine)
// rather than doing it. tx must be one this package opened; any other is ErrNoHooks.
func OnCommit(t pgx.Tx, fn func()) error {
	ours, ok := t.(*tx)
	if !ok {
		return ErrNoHooks
	}
	ours.hooks = append(ours.hooks, fn)
	return nil
}

// inTx runs fn in a transaction of ours on db, after set (the transaction's settings, its first statements), and runs
// its hooks once it has committed.
func inTx(ctx context.Context, db Beginner, set, fn func(pgx.Tx) error) error {
	if parent, ok := db.(*tx); ok {
		// Within a transaction of ours: a savepoint, whose hooks are its root's, run when the root commits.
		return pgx.BeginFunc(ctx, parent, func(t pgx.Tx) error {
			if set != nil {
				if err := set(t); err != nil {
					return err
				}
			}
			return fn(t)
		})
	}
	inner, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	t := &tx{Tx: inner}
	defer func() { _ = inner.Rollback(context.WithoutCancel(ctx)) }() // a no-op once committed
	if set != nil {
		if err := set(t); err != nil {
			return err
		}
	}
	if err := fn(t); err != nil {
		return err
	}
	if err := inner.Commit(ctx); err != nil {
		return err
	}
	hooks := t.hooks
	t.hooks, t.done = nil, true
	for _, h := range hooks {
		runHook(ctx, h)
	}
	return nil
}

func runHook(ctx context.Context, h func()) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "a hook after a commit panicked", "panic", fmt.Sprint(p))
		}
	}()
	h()
}

// InTx runs fn in a transaction that acts for no one: no tenant, no user. It's for what belongs to the service itself
// (identity's email to a person, before anyone is signed in), and, like every transaction this package opens, runs
// hooks after it commits (OnCommit). fn's error rolls it back.
func InTx(ctx context.Context, db Beginner, fn func(pgx.Tx) error) error {
	return inTx(ctx, db, nil, fn)
}

// workerName is what a schema may be called to have a worker: a service's name.
var workerName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// AsWorker runs fn in a transaction acting as schema's worker: app.worker is set to the schema for that transaction
// only (SET LOCAL), which the platform tables' policies (WorkerTables) let read and write every workspace's rows, and
// no other table's do. It's for the relay, the sweeps and the feed, which work across workspaces by nature, and only
// internal/outbox, internal/events and internal/jobs may call it: internal/service's boundaries test fails any other
// caller, and `harbinger migrate` refuses a policy naming app.worker on any table but the platform's.
func AsWorker(ctx context.Context, db Beginner, schema string, fn func(pgx.Tx) error) error {
	if !workerName.MatchString(schema) {
		return fmt.Errorf("database: %q isn't a service's schema", schema)
	}
	return inTx(ctx, db, func(t pgx.Tx) error {
		_, err := t.Exec(ctx, `SELECT set_config('app.worker', $1, true)`, schema)
		return err
	}, fn)
}
