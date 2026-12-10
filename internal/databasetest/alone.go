package databasetest

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// OpenAlone is Open on a database of the test's own, made for it (Fresh), migrated, and dropped when tb ends: for a
// test of what holds across the whole install, such as how many workspaces it has, which every other test's rows in
// the shared database would change under it. Slower than Open by a database made and migrated, so only for those.
func OpenAlone(tb testing.TB, sources ...migrate.Source) *pgxpool.Pool {
	tb.Helper()
	hold(tb)
	ctx, cancel := context.WithTimeout(tb.Context(), time.Minute)
	defer cancel()
	name := "harbinger_test_alone_" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	if err := Fresh(ctx, name); err != nil {
		if os.Getenv("CI") != "" {
			tb.Fatalf("a database of the test's own: %v", err)
		}
		tb.Skipf("no test database (run make up): %v", err)
	}
	tb.Cleanup(func() { drop(name) })
	if err := migrate.Up(ctx, slog.New(slog.DiscardHandler), OnDatabase(OwnerURL(), name), sources); err != nil {
		tb.Fatalf("migrating: %v", err)
	}
	// A few connections are plenty for one test, and each database is a pool of its own at the pooler, holding server
	// connections beside the shared database's.
	pool, err := database.Open(ctx, withMaxConns(OnDatabase(AppURL(), name), 4))
	if err != nil {
		tb.Fatalf("the test's own database: %v", err)
	}
	tb.Cleanup(pool.Close) // closed before the database is dropped: cleanups run last first
	return pool
}

// withMaxConns is the URL u, its pool holding at most n connections (pgxpool's pool_max_conns, never sent to the
// server).
func withMaxConns(u string, n int) string {
	parsed, err := url.Parse(u)
	if err != nil {
		return u
	}
	q := parsed.Query()
	q.Set("pool_max_conns", strconv.Itoa(n))
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// drop drops a database OpenAlone made, whoever is still connected to it: the pooler's server connections among them.
func drop(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, SuperuserURL())
	if err != nil {
		return // left for the next Fresh of its name, which there won't be: harmless, and dropped with the volume
	}
	defer func() { _ = conn.Close(ctx) }()
	_, _ = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
}
