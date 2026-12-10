package migrate_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
)

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

// A table with a tenant_id but without forced row-level security stops migrate, naming it; once it's isolated,
// migrate passes. Each case gets its own schema, dropped afterwards.
func TestUpRefusesUnprotectedTenantTables(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skips without a test database

	cases := []struct {
		name, schema, ddl string
		wantErr           bool
	}{
		{"no row-level security", "migrate_test_open", `
			CREATE TABLE migrate_test_open.things (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);`, true},
		{"enabled but not forced", "migrate_test_unforced", `
			CREATE TABLE migrate_test_unforced.things (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			ALTER TABLE migrate_test_unforced.things ENABLE ROW LEVEL SECURITY;
			CREATE POLICY p ON migrate_test_unforced.things USING (true);`, true},
		{"forced without a policy", "migrate_test_nopolicy", `
			CREATE TABLE migrate_test_nopolicy.things (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			ALTER TABLE migrate_test_nopolicy.things ENABLE ROW LEVEL SECURITY;
			ALTER TABLE migrate_test_nopolicy.things FORCE ROW LEVEL SECURITY;`, true},
		{"isolated", "migrate_test_isolated", `
			CREATE TABLE migrate_test_isolated.things (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			ALTER TABLE migrate_test_isolated.things ENABLE ROW LEVEL SECURITY;
			ALTER TABLE migrate_test_isolated.things FORCE ROW LEVEL SECURITY;
			CREATE POLICY p ON migrate_test_isolated.things USING (true);`, false},
		{"no tenant_id", "migrate_test_global", `
			CREATE TABLE migrate_test_global.things (id uuid PRIMARY KEY);`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() { dropSchema(t, c.schema) })
			src := migrate.Source{Schema: c.schema, FS: fstest.MapFS{
				"00001_things.sql": {Data: []byte("-- +goose Up\n" + c.ddl + "\n")},
			}}
			err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), []migrate.Source{src})
			if c.wantErr != (err != nil) {
				t.Fatalf("Up: %v, want an error: %v", err, c.wantErr)
			}
			if c.wantErr && !strings.Contains(err.Error(), c.schema+".things") {
				t.Errorf("the error doesn't name the table: %v", err)
			}
		})
	}
}

// Only the platform's tables (database.WorkerTables) may let a service's worker across workspaces, and only the
// service's own worker: a policy naming app.worker anywhere else stops migrate, naming it.
func TestUpRefusesWorkerPoliciesOutsideThePlatformTables(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skips without a test database

	policy := func(schema, table, worker string) string {
		return `
			CREATE TABLE ` + schema + `.` + table + ` (id uuid PRIMARY KEY, tenant_id uuid);
			ALTER TABLE ` + schema + `.` + table + ` ENABLE ROW LEVEL SECURITY;
			ALTER TABLE ` + schema + `.` + table + ` FORCE ROW LEVEL SECURITY;
			CREATE POLICY platform ON ` + schema + `.` + table + ` USING (CASE
			  WHEN current_setting('app.worker', true) = '` + worker + `' THEN true
			  ELSE tenant_id = current_setting('app.tenant_id')::uuid END);`
	}
	cases := []struct {
		name, schema, ddl string
		wantErr           bool
	}{
		{"a service's own table", "migrate_test_worker_own", policy("migrate_test_worker_own", "notes",
			"migrate_test_worker_own"), true},
		{"another schema's worker", "migrate_test_worker_other", policy("migrate_test_worker_other", "outbox",
			"tenants"), true},
		{"the platform's table", "migrate_test_worker_outbox", policy("migrate_test_worker_outbox", "outbox",
			"migrate_test_worker_outbox"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() { dropSchema(t, c.schema) })
			src := migrate.Source{Schema: c.schema, FS: fstest.MapFS{
				"00001_things.sql": {Data: []byte("-- +goose Up\n" + c.ddl + "\n")},
			}}
			err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), []migrate.Source{src})
			if c.wantErr != (err != nil) {
				t.Fatalf("Up: %v, want an error: %v", err, c.wantErr)
			}
			if c.wantErr && !strings.Contains(err.Error(), "app.worker") {
				t.Errorf("the error doesn't say why: %v", err)
			}
		})
	}
}

// Migrations run once: a second Up applies nothing, and the history is the service's own, in its schema.
func TestUpRecordsHistoryInTheServicesSchema(t *testing.T) {
	t.Parallel()
	databasetest.Open(t)
	const schema = "migrate_test_history"
	t.Cleanup(func() { dropSchema(t, schema) })
	src := migrate.Source{Schema: schema, FS: fstest.MapFS{
		"00001_a.sql": {Data: []byte("-- +goose Up\nCREATE TABLE migrate_test_history.a (id int PRIMARY KEY);\n")},
	}}
	for range 2 {
		if err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), []migrate.Source{src}); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := pgx.Connect(t.Context(), databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	var applied int
	err = conn.QueryRow(t.Context(),
		`SELECT count(*) FROM migrate_test_history.goose_db_version WHERE version_id = 1 AND is_applied`).Scan(&applied)
	if err != nil || applied != 1 {
		t.Errorf("version 1 recorded %d times (%v), want once", applied, err)
	}
}

// dropSchema runs in a cleanup, after t.Context() is canceled.
func dropSchema(t *testing.T, schema string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, databasetest.OwnerURL())
	if err != nil {
		t.Error(err)
		return
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
		t.Error(err)
	}
}
