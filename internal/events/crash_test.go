package events_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// killedSubscription names the subscription TestKilledFollower follows, in the child it runs as.
const killedSubscription = "EVENTS_TEST_KILLED_SUBSCRIPTION"

// appliedTable is the crash tests' record of what a follower applied, committed with its cursor: a row each time.
// It's made by the owner, as a migration would, and written by the app role.
func appliedTable(t *testing.T) {
	t.Helper()
	owner, err := pgx.Connect(t.Context(), databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(context.WithoutCancel(t.Context())) }()
	// One test at a time makes it: IF NOT EXISTS alone races.
	err = pgx.BeginFunc(t.Context(), owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtext('events_test.crash_applied'))`); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `CREATE TABLE IF NOT EXISTS events_test.crash_applied (
			subscription text NOT NULL, event_id uuid NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// applyInto is a handler recording each event of team it applies in crash_applied, in the subscription's
// transaction; block, when set, is called after the third, and never returns.
func applyInto(name string, team typeid.TeamID, block func()) events.Handler {
	n := 0
	return func(ctx context.Context, tx pgx.Tx, e events.Event) error {
		if e.SubjectID != team.UUID() {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events_test.crash_applied (subscription, event_id) VALUES ($1, $2)`,
			name, e.ID); err != nil {
			return err
		}
		n++
		if n == 3 && block != nil {
			block()
		}
		return nil
	}
}

// The child of TestAKilledFollowerLosesNothing: it follows the subscription, and hangs partway through its first
// batch, its transaction open, until it's killed.
func TestKilledFollower(t *testing.T) { //nolint:paralleltest // a child process, run alone
	spec := os.Getenv(killedSubscription)
	if spec == "" {
		t.Skip("the child of TestAKilledFollowerLosesNothing")
	}
	name, rawTeam, _ := strings.Cut(spec, " ")
	team := typeid.TeamID(uuid.MustParse(rawTeam))
	pool, l := open(t)
	f := events.NewFollower(pool, schema, events.Subscription{Name: name, Source: l,
		Types: []events.Declaration{teamChanged.Declared()}, Handle: applyInto(name, team, func() {
			fmt.Println("applying")
			time.Sleep(time.Hour)
		})})
	_ = f.Run(t.Context())
}

// A follower killed mid-batch, its transaction open, loses nothing and applies nothing twice: what it applied rolls
// back with its cursor, and once its lease runs out another replica applies every event once, from where the cursor
// stood.
func TestAKilledFollowerLosesNothing(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	appliedTable(t)
	ctx := t.Context()
	name := "test.killed" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	team := typeid.TeamID(uuid.NewV7())
	if _, err := pool.Exec(ctx, `INSERT INTO events_test.event_subscriptions (name, partition, source, position)
		VALUES ($1, 0, $2, $3)`, name, l.Name(), head(t, l)); err != nil {
		t.Fatal(err)
	}
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	record(t, pool, l, a, team, 3)
	record(t, pool, l, b, team, 3)
	if err := l.Settle(ctx); err != nil {
		t.Fatal(err)
	}

	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKilledFollower$", "-test.count=1") //nolint:gosec // this test binary
	child.Env = append(os.Environ(), killedSubscription+"="+name+" "+team.UUID().String())
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		if lines.Text() == "applying" {
			break
		}
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	var held int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM events_test.crash_applied WHERE subscription = $1`, name).
		Scan(&held); err != nil || held != 0 {
		t.Fatalf("the killed follower's batch left %d applied (%v), want none: it rolls back", held, err)
	}
	// Its lease runs out: here, at once.
	if _, err := pool.Exec(ctx, `UPDATE events_test.event_subscriptions SET leased_until = now() - interval '1 second'
		WHERE name = $1`, name); err != nil {
		t.Fatal(err)
	}
	run(t, events.NewFollower(pool, schema, events.Subscription{Name: name, Source: l,
		Types: []events.Declaration{teamChanged.Declared()}, Handle: applyInto(name, team, nil)}))
	counts := func() map[uuid.UUID]int {
		rows, err := pool.Query(ctx, `SELECT event_id, count(*) FROM events_test.crash_applied WHERE subscription = $1
			GROUP BY event_id`, name)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[uuid.UUID]int{}
		for rows.Next() {
			var id uuid.UUID
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				t.Fatal(err)
			}
			out[id] = n
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	waitFor(t, "every event applied", func() bool { return len(counts()) == 6 })
	for id, n := range counts() {
		if n != 1 {
			t.Errorf("%s applied %d times, want once", id, n)
		}
	}
}

// A subscription reset to an earlier position applies again everything after it: a replay, which an idempotent
// handler survives.
func TestAReplayFromAPositionAppliesEverythingAfterIt(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	appliedTable(t)
	ctx := t.Context()
	name := "test.replay" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	team := typeid.TeamID(uuid.NewV7())
	start := head(t, l)
	if _, err := pool.Exec(ctx, `INSERT INTO events_test.event_subscriptions (name, partition, source, position)
		VALUES ($1, 0, $2, $3)`, name, l.Name(), start); err != nil {
		t.Fatal(err)
	}
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	record(t, pool, l, a, team, 2)
	record(t, pool, l, b, team, 2)
	sub := events.Subscription{Name: name, Source: l, Types: []events.Declaration{teamChanged.Declared()},
		Handle: applyInto(name, team, nil)}
	total := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM events_test.crash_applied WHERE subscription = $1`, name).
			Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	stop := run(t, events.NewFollower(pool, schema, sub))
	waitFor(t, "four applied", func() bool { return total() == 4 })
	stop()
	// Reset to the position the subscription started from, as an operator would.
	if _, err := pool.Exec(ctx, `UPDATE events_test.event_subscriptions SET position = $2 WHERE name = $1`, name,
		start); err != nil {
		t.Fatal(err)
	}
	run(t, events.NewFollower(pool, schema, sub))
	waitFor(t, "four applied again", func() bool { return total() == 8 })
}
