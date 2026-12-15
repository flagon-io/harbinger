// Package databasetest gives a test real Postgres: the test database migrated as the owner role, and a pool as the
// app role, under row-level security as the API runs. Tests never mock the database.
//
// It connects to the URLs in HARBINGER_TEST_DATABASE_OWNER_URL, HARBINGER_TEST_DATABASE_URL and
// HARBINGER_TEST_DATABASE_SUPERUSER_URL, or locally to
// compose.yml's harbinger_test (`make up`). When that isn't reachable a test is skipped, except in CI, where it fails:
// a database test that didn't run never passes there.
//
// The app role connects through compose.yml's PgBouncer, in transaction mode, as the API does hosted: a test that
// leans on a session fails here, not in production. The owner and the superuser go straight to Postgres, as
// migrations do.
//
// Tests run side by side (t.Parallel), in the one database: each makes its own tenants, people and keys, never
// counting or changing rows it didn't make. Parallel of a test binary's tests use the database at once.
package databasetest

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/migrate"
)

const (
	localOwnerURL = "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger_test"
	localAppURL   = "postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger_test"
	localSuperURL = "postgres://postgres:postgres@127.0.0.1:5432/harbinger_test"
)

// OwnerURL is the test database as the owner role.
func OwnerURL() string { return env("HARBINGER_TEST_DATABASE_OWNER_URL", localOwnerURL) }

// AppURL is the test database as the app role.
func AppURL() string { return env("HARBINGER_TEST_DATABASE_URL", localAppURL) }

// SuperuserURL is the test database as a superuser, for the tests proving the API refuses to run as one.
func SuperuserURL() string { return env("HARBINGER_TEST_DATABASE_SUPERUSER_URL", localSuperURL) }

// Open migrates sources into the test database, once a test binary, and returns a pool on it as the app role, closed
// when tb ends. Tests share the database, and run side by side in it (t.Parallel): each makes its own tenants
// (NewTenant) and its own people, so none sees, or waits on, another's rows.
func Open(tb testing.TB, sources ...migrate.Source) *pgxpool.Pool {
	tb.Helper()
	hold(tb)
	ctx, cancel := context.WithTimeout(tb.Context(), 2*time.Minute)
	defer cancel()
	pool, err := database.Open(ctx, AppURL())
	if err == nil {
		err = pool.Ping(ctx)
	}
	if err != nil {
		if os.Getenv("CI") != "" {
			tb.Fatalf("the test database: %v", err)
		}
		tb.Skipf("no test database (run make up): %v", err)
	}
	tb.Cleanup(pool.Close)
	if err := migrateOnce(ctx, sources); err != nil {
		tb.Fatalf("migrating: %v", err)
	}
	return pool
}

// migrated is the source sets, by their schemas, this test binary has migrated: parallel tests migrate each set once
// rather than queue, one by one, on migrate's lock, whose wait fails after migrate.LockTimeout. A failed migration
// isn't kept: the next test tries again.
var (
	migrating sync.Mutex
	migrated  = map[string]bool{}
)

func migrateOnce(ctx context.Context, sources []migrate.Source) error {
	schemas := make([]string, 0, len(sources))
	for _, src := range sources {
		schemas = append(schemas, src.Schema+"/"+src.Component)
	}
	key := strings.Join(schemas, ",")
	migrating.Lock()
	defer migrating.Unlock()
	if migrated[key] {
		return nil
	}
	if err := Up(ctx, sources); err != nil {
		return err
	}
	migrated[key] = true
	return nil
}

// Up is migrate.Up into the test database as the owner, waiting its turn for up to two minutes. Other test binaries
// migrate the same database side by side, and wait on migrate's lock together: a wait past migrate.LockTimeout fails,
// which for a deploy is right, but here only means another package was first, so Up tries again. Any other error is
// migrate.Up's own. A test of migrate itself calls this rather than migrate.Up.
func Up(ctx context.Context, sources []migrate.Source) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		err := migrate.Up(ctx, slog.New(slog.DiscardHandler), OwnerURL(), sources)
		if err == nil || !lockTimedOut(err) || ctx.Err() != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// lockTimedOut is whether err is Postgres giving up a wait for a lock (lock_not_available, 55P03).
func lockTimedOut(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code == "55P03"
	}
	return strings.Contains(err.Error(), "(SQLSTATE 55P03)")
}

// NewTenant returns a tenant ID no other test uses.
func NewTenant() uuid.UUID { return uuid.NewV7() }

func env(name, local string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return local
}
