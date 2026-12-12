package events_test

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// A log made with the ring of 32 is made the ring of Ring by its migration without losing an event retention keeps
// or moving one: what's past retention goes, as the sweep would have taken it, its newest position the horizon;
// each event kept keeps its position and its workspace, in the partition its day now names; a reader goes on from
// its cursor; and the relay writes and sweeps the smaller ring after. Two workspaces, each seeing only its own.
func TestTheRingShrinksToRetentionKeepingWhatItKeeps(t *testing.T) {
	t.Parallel()
	const own = "events_ring_test"
	first, err := os.ReadFile("migrations/00001_events.sql")
	if err != nil {
		t.Fatal(err)
	}
	// A database of the test's own: the log as its first migration made it, and nothing after.
	pool := databasetest.OpenAlone(t, migrate.Source{Schema: own, Component: "events",
		FS: fstest.MapFS{"00001_events.sql": {Data: first}}})
	ctx := t.Context()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()

	// Two events a day, one each workspace's, on each of the 11 days to today, and two 20 days ago, as a log left
	// that long holds them: written as the code before wrote them, day % 32.
	var today int
	err = database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT floor(extract(epoch FROM now()) / 86400)::int`).Scan(&today); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events_ring_test.events (position, day, ring, tenant_id, id, type,
				version, subject, subject_id, subject_version, subjects, actor, data, occurred_at, request_id)
			SELECT row_number() OVER (ORDER BY d.day, w.n), d.day, d.day % 32, w.tenant, uuidv7(), 'test.team.changed',
				1, 'team/x', uuidv7(), 1, '{}', '{"kind": "system"}', '{}', now(), ''
			FROM (SELECT $1 - 20 AS day UNION ALL SELECT $1 - g FROM generate_series(0, 10) g) d,
				(VALUES (1, $2::uuid), (2, $3::uuid)) w(n, tenant)`, today, acme, globex); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE events_ring_test.event_head SET position = 24`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// Positions 1 and 2 are 20 days ago, 3 to 8 the three days before retention's oldest, 9 to 24 the 8 days kept.
	const horizon, head = 8, 24
	l := events.NewLog(pool, own, teamChanged.Declared())
	cursor := events.Position(10) // a reader part way through the oldest day kept
	before, err := l.Read(ctx, cursor, events.Filter{}, 100, 0)
	if err != nil || len(before.Events) != head-int(cursor) {
		t.Fatalf("before: read %d from %d (%v), want %d", len(before.Events), cursor, err, head-int(cursor))
	}

	name := pool.Config().ConnConfig.Database
	if err := migrate.Up(ctx, slog.New(slog.DiscardHandler), databasetest.OnDatabase(databasetest.OwnerURL(), name),
		[]migrate.Source{events.Migrations(own)}); err != nil {
		t.Fatalf("migrating to the smaller ring: %v", err)
	}

	var parts, misplaced int
	var check string
	err = database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_inherits
			WHERE inhparent = 'events_ring_test.events'::regclass`).Scan(&parts); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid = 'events_ring_test.events'::regclass AND conname = 'events_ring_check'`).
			Scan(&check); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM events_ring_test.events
			WHERE ring <> day % $1 OR tableoid <> format('events_ring_test.events_%s', lpad(ring::text, 2, '0'))::regclass`,
			events.Ring).Scan(&misplaced)
	})
	if err != nil || parts != events.Ring || check != fmt.Sprintf("CHECK ((ring = (day %% %d)))", events.Ring) ||
		misplaced != 0 {
		t.Fatalf("after: %d partitions, %q, %d events outside their day's partition (%v); want %d, day %% %d, none",
			parts, check, misplaced, err, events.Ring, events.Ring)
	}

	// The reader goes on from its cursor and reads what it read before, position for position.
	after, err := l.Read(ctx, cursor, events.Filter{}, 100, 0)
	if err != nil || after.Horizon != horizon || after.Head != head || len(after.Events) != len(before.Events) {
		t.Fatalf("after: read %d from %d, horizon %d, head %d (%v); want %d, %d, %d", len(after.Events), cursor,
			after.Horizon, after.Head, err, len(before.Events), horizon, head)
	}
	for i, e := range after.Events {
		if b := before.Events[i]; e.Position != b.Position || e.ID != b.ID || e.Workspace != b.Workspace {
			t.Errorf("event %d: %d %v in %v, was %d %v in %v", i, e.Position, e.ID, e.Workspace, b.Position, b.ID,
				b.Workspace)
		}
	}
	if _, err := l.Read(ctx, horizon-1, events.Filter{}, 10, 0); !errors.Is(err, events.ErrGone) {
		t.Errorf("a read from behind the horizon: %v, want ErrGone", err)
	}
	// Each workspace sees the 8 days kept of its own, and none of the other's.
	for _, w := range []uuid.UUID{acme, globex} {
		var mine, theirs int
		err := database.InTenant(ctx, pool, w, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id <> $1)
				FROM events_ring_test.events`, w).Scan(&mine, &theirs)
		})
		if err != nil || mine != 8 || theirs != 0 {
			t.Errorf("workspace %v sees %d of its own and %d of another's (%v), want 8 and none", w, mine, theirs, err)
		}
	}

	// The relay writes the smaller ring, sweeping it first, and the reader reads on to what it wrote.
	team := typeid.TeamID(uuid.NewV7())
	err = database.InTenant(ctx, pool, acme, func(tx pgx.Tx) error {
		_, err := teamChanged.Record(ctx, tx, l, team, changed{Team: team})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := l.RelayOnce(ctx); err != nil || n != 1 {
		t.Fatalf("relayed %d (%v), want the new event", n, err)
	}
	b, err := l.Read(ctx, head, events.Filter{}, 10, 0)
	if err != nil || len(b.Events) != 1 || b.Events[0].Position != head+1 || b.Events[0].SubjectID != team.UUID() {
		t.Fatalf("read on: %+v (%v), want the new event at %d", b, err, head+1)
	}

	// The code before writes day % 32: into a partition gone, it fails, and nothing is written.
	err = database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error {
		day := today + (8-today%32+32)%32 // the next day day % 32 is 8, a partition gone
		_, err := tx.Exec(ctx, `INSERT INTO events_ring_test.events (position, day, ring, tenant_id, id, type, version,
				subject, subject_id, subject_version, subjects, actor, data, occurred_at, request_id)
			VALUES (1000, $1, $1 % 32, $2, uuidv7(), 'test.team.changed', 1, 'team/x', uuidv7(), 1, '{}',
				'{"kind": "system"}', '{}', now(), '')`, day, acme)
		return err
	})
	if err == nil {
		t.Error("the code before wrote day % 32 to a partition gone")
	}
}
