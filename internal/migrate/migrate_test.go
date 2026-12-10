package migrate_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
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

// isolatedThings is a migration making schema's things table, tenant-owned under forced row-level security.
func isolatedThings(schema string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE ` + schema + `.things (tenant_id uuid NOT NULL, id uuid NOT NULL DEFAULT uuidv7(), PRIMARY KEY (tenant_id, id));
ALTER TABLE ` + schema + `.things ENABLE ROW LEVEL SECURITY;
ALTER TABLE ` + schema + `.things FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON ` + schema + `.things
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
`)}
}

// addColumn is a migration adding column to schema's things.
func addColumn(schema, column string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\nALTER TABLE " + schema + ".things ADD COLUMN " + column + " text;\n")}
}

// applied is the versions schema's history has applied, in the order it applied them.
func applied(t *testing.T, schema string) []int64 {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	rows, err := conn.Query(t.Context(), `SELECT version_id FROM `+pgx.Identifier{schema}.Sanitize()+
		`.goose_db_version WHERE is_applied AND version_id > 0 ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

// eachSeesItsOwn writes a row of things for each of two tenants, as the app role, filling every column the
// migrations added, and checks each tenant sees only its own.
func eachSeesItsOwn(t *testing.T, pool *pgxpool.Pool, schema string, columns ...string) {
	t.Helper()
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	table := pgx.Identifier{schema, "things"}.Sanitize()
	insert := `INSERT INTO ` + table + ` (` + strings.Join(columns, ", ") + `, tenant_id) VALUES (` +
		strings.Repeat("'x', ", len(columns)) + `$1)`
	for _, tenant := range []uuid.UUID{a, b} {
		err := database.InTenant(t.Context(), pool, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), insert, tenant)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tenant := range []uuid.UUID{a, b} {
		var seen []uuid.UUID
		err := database.InTenant(t.Context(), pool, tenant, func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `SELECT tenant_id FROM `+table)
			if err != nil {
				return err
			}
			seen, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(seen) != 1 || seen[0] != tenant {
			t.Errorf("tenant %s sees %v, want its own row alone", tenant, seen)
		}
	}
}

// A migration named for the time it was written applies after the numbered ones before it, in its own turn.
func TestUpAppliesTimestampedAfterNumbered(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	const schema = "migrate_test_timestamped"
	t.Cleanup(func() { dropSchema(t, schema) })
	files := fstest.MapFS{
		"00001_things.sql": isolatedThings(schema),
		"00002_name.sql":   addColumn(schema, "name"),
	}
	src := []migrate.Source{{Schema: schema, FS: files}}
	if err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), src); err != nil {
		t.Fatal(err)
	}
	files["20261210120000_note.sql"] = addColumn(schema, "note")
	if err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), src); err != nil {
		t.Fatal(err)
	}
	if got, want := applied(t, schema), []int64{1, 2, 20261210120000}; !slices.Equal(got, want) {
		t.Errorf("applied %v, want %v", got, want)
	}
	eachSeesItsOwn(t, pool, schema, "name", "note")
}

// A migration written earlier, landing after a later one is already applied, is applied on the next migrate rather
// than refused as missing; and migrate still refuses a tenant-owned table without forced row-level security that such
// a migration makes.
func TestUpAppliesMigrationsOutOfOrder(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t)
	const schema = "migrate_test_out_of_order"
	t.Cleanup(func() { dropSchema(t, schema) })
	files := fstest.MapFS{
		"00001_things.sql":         isolatedThings(schema),
		"20261210130000_later.sql": addColumn(schema, "later"),
	}
	src := []migrate.Source{{Schema: schema, FS: files}}
	if err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), src); err != nil {
		t.Fatal(err)
	}
	files["20261210120000_earlier.sql"] = addColumn(schema, "earlier")
	if err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), src); err != nil {
		t.Fatalf("the earlier migration, landing later: %v", err)
	}
	if got, want := applied(t, schema), []int64{1, 20261210130000, 20261210120000}; !slices.Equal(got, want) {
		t.Errorf("applied %v, want %v", got, want)
	}
	eachSeesItsOwn(t, pool, schema, "later", "earlier")

	files["20261210110000_open.sql"] = &fstest.MapFile{Data: []byte(
		"-- +goose Up\nCREATE TABLE " + schema + ".open (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);\n")}
	err := migrate.Up(t.Context(), discard(), databasetest.OwnerURL(), src)
	if err == nil || !strings.Contains(err.Error(), schema+".open") {
		t.Errorf("Up: %v, want it to refuse %s.open, made out of order without row-level security", err, schema)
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
