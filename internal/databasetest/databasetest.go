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
package databasetest

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
	"uuid"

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

// Open migrates sources into the test database and returns a pool on it as the app role, closed when t ends. Tests
// share the database: each makes its own tenants (NewTenant), so none sees another's rows.
func Open(t testing.TB, sources ...migrate.Source) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, AppURL())
	if err == nil {
		err = pool.Ping(ctx)
	}
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("the test database: %v", err)
		}
		t.Skipf("no test database (run make up): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Up(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), OwnerURL(), sources); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	return pool
}

// NewTenant returns a tenant ID no other test uses.
func NewTenant() uuid.UUID { return uuid.NewV7() }

func env(name, local string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return local
}
