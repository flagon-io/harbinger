// Package database opens the API's connection to Postgres and runs work as a tenant.
//
// Tenant isolation is Postgres's job, not the code's: every tenant-owned table has row-level security enabled and
// forced, with a policy matching its tenant_id to the transaction's app.tenant_id. The API connects as an app role
// that is neither superuser nor BYPASSRLS, so a query that forgets its tenant errors, reading and writing nothing: it
// fails closed. InTenant is the only way work gets a tenant.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StatementTimeout bounds every query the API runs, so one tenant's slow query can't hold a connection everyone
// shares.
const StatementTimeout = 5 * time.Second

// IdleInTransactionTimeout ends a session whose transaction sits idle that long, so one that began and wandered off
// (a handler stuck on a slow call mid-transaction) can't hold its locks and block vacuum indefinitely. The API's
// transactions run their queries back to back: anything idle this long is stuck.
const IdleInTransactionTimeout = 15 * time.Second

// Open connects to url as the app role and checks that it is one: a superuser or BYPASSRLS role would see every
// tenant's rows, so Open refuses it.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx's message can quote the URL, password and all: say only that it didn't parse.
		return nil, errors.New("the database URL doesn't parse")
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprint(StatementTimeout.Milliseconds())
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = fmt.Sprint(IdleInTransactionTimeout.Milliseconds())
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var super, bypass bool
	err = pool.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).
		Scan(&super, &bypass)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("checking the database role: %w", err)
	}
	if super || bypass {
		pool.Close()
		return nil, errors.New("the database role bypasses row-level security: connect as the app role")
	}
	return pool, nil
}

// InTenant runs fn in a transaction acting for tenant: app.tenant_id is set for that transaction only (SET LOCAL,
// never SET, which would stay on the pooled connection for whoever uses it next). fn's error rolls it back.
func InTenant(ctx context.Context, db Beginner, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	if tenant == uuid.Nil() {
		return errors.New("no tenant")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// AsUser runs fn in a transaction acting for user, across tenants: app.user_id is set for that transaction only. It's
// for what a person owns across workspaces, such as their own memberships, which a table's policy lets them see by
// user_id; it sets no tenant, so every tenant-owned row is still out of reach unless a policy names the user.
func AsUser(ctx context.Context, db Beginner, user uuid.UUID, fn func(pgx.Tx) error) error {
	if user == uuid.Nil() {
		return errors.New("no user")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, user.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Beginner starts transactions: a pool or one of its connections.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Querier runs queries: a pool, a connection or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// UnprotectedTables lists the tables in schemas that have a tenant_id column but aren't isolated: row-level security
// not enabled, not forced, or no policy. Any one is a leak between tenants waiting to happen; migrate refuses to finish
// while there is one.
func UnprotectedTables(ctx context.Context, q Querier, schemas []string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT format('%I.%I', n.nspname, c.relname)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p')
		  AND n.nspname = ANY($1)
		  AND EXISTS (SELECT 1 FROM pg_attribute a
		              WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped)
		  AND NOT (c.relrowsecurity AND c.relforcerowsecurity
		           AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid))
		ORDER BY 1`, schemas)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
