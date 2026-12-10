package purge_test

import (
	"slices"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/purge"
)

// schema is the tests' own: a service's tables, one referencing another without a cascade, and a log of events the
// purge leaves to its retention.
const schema = "purge_test"

var tables = fstest.MapFS{"00001_tables.sql": {Data: []byte(`-- +goose Up
CREATE TABLE purge_test.notes (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  CONSTRAINT notes_pkey PRIMARY KEY (tenant_id, id)
);
CREATE TABLE purge_test.comments (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  note_id uuid NOT NULL,
  CONSTRAINT comments_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT comments_note_fkey FOREIGN KEY (tenant_id, note_id) REFERENCES purge_test.notes (tenant_id, id)
);
CREATE TABLE purge_test.events (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  CONSTRAINT events_pkey PRIMARY KEY (tenant_id, id)
);
CREATE TABLE purge_test.settings (
  name text NOT NULL,
  CONSTRAINT settings_pkey PRIMARY KEY (name)
);
ALTER TABLE purge_test.notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE purge_test.notes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purge_test.notes USING (tenant_id = current_setting('app.tenant_id')::uuid);
ALTER TABLE purge_test.comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE purge_test.comments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purge_test.comments USING (tenant_id = current_setting('app.tenant_id')::uuid);
ALTER TABLE purge_test.events ENABLE ROW LEVEL SECURITY;
ALTER TABLE purge_test.events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purge_test.events USING (tenant_id = current_setting('app.tenant_id')::uuid);
-- +goose Down
DROP TABLE purge_test.comments, purge_test.notes, purge_test.events, purge_test.settings;
`)}}

// seed writes n notes, each with two comments, and an event, in tenant.
func seed(t *testing.T, p database.Beginner, tenant uuid.UUID, n int) {
	t.Helper()
	ctx := t.Context()
	err := database.InTenant(ctx, p, tenant, func(tx pgx.Tx) error {
		for range n {
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO purge_test.notes DEFAULT VALUES RETURNING id`).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO purge_test.comments (note_id) VALUES ($1), ($1)`, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO purge_test.events DEFAULT VALUES`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// count is how many of tenant's rows each table holds.
func count(t *testing.T, p database.Beginner, tenant uuid.UUID) map[string]int {
	t.Helper()
	ctx := t.Context()
	out := map[string]int{}
	err := database.InTenant(ctx, p, tenant, func(tx pgx.Tx) error {
		for _, table := range []string{"notes", "comments", "events"} {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM purge_test.`+table).Scan(&n); err != nil {
				return err
			}
			out[table] = n
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A purge deletes every row of the workspace from each tenant-owned table, a page at a time, a table another
// references after that one, and leaves the log of events and every other workspace's rows.
func TestAPurgeEmptiesTheWorkspaceAlone(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := databasetest.Open(t, migrate.Source{Schema: schema, FS: tables})
	gone, kept := databasetest.NewTenant(), databasetest.NewTenant()
	seed(t, pool, gone, 5)
	seed(t, pool, kept, 3)
	p := purge.New(pool, schema, nil, events.Declaration{}, nil).WithPage(2)
	got, err := p.Tables(ctx)
	if err != nil || !slices.Equal(got, []string{"comments", "notes"}) {
		t.Fatalf("tables %v (%v), want the tenant-owned ones but the log", got, err)
	}
	if err := p.Purge(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if c := count(t, pool, gone); c["notes"] != 0 || c["comments"] != 0 || c["events"] != 1 {
		t.Errorf("the deleted workspace has %v, want none but its event", c)
	}
	if c := count(t, pool, kept); c["notes"] != 3 || c["comments"] != 6 || c["events"] != 1 {
		t.Errorf("the other workspace has %v, want all of it", c)
	}
	// Purging again finds nothing, and is done.
	if err := p.Purge(ctx, gone); err != nil {
		t.Error(err)
	}
}
