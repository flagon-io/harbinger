package events_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// applied is what a follower's handler applied and committed: each event with the workspace its transaction was in.
type applied struct {
	mu   sync.Mutex
	evs  []events.Event
	in   map[uuid.UUID]string // by event ID, the transaction's app.tenant_id
	seen map[uuid.UUID]int    // by event ID, how many times it committed
}

func newApplied() *applied { return &applied{in: map[uuid.UUID]string{}, seen: map[uuid.UUID]int{}} }

// handler applies the tests' events about teams, recording each once its transaction commits; fail, when set, decides
// an event's failure.
func (a *applied) handler(teams []typeid.TeamID, fail func(events.Event) error) events.Handler {
	return func(ctx context.Context, tx pgx.Tx, e events.Event) error {
		if !slices.ContainsFunc(teams, func(t typeid.TeamID) bool { return t.UUID() == e.SubjectID }) {
			return nil
		}
		if fail != nil {
			if err := fail(e); err != nil {
				return err
			}
		}
		var tenant string
		if err := tx.QueryRow(ctx, `SELECT coalesce(current_setting('app.tenant_id', true), '')`).
			Scan(&tenant); err != nil {
			return err
		}
		return database.OnCommit(tx, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.evs = append(a.evs, e)
			a.in[e.ID] = tenant
			a.seen[e.ID]++
		})
	}
}

func (a *applied) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.seen)
}

// waitFor waits until cond holds, or fails the test after 20 seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// relay runs l's relay until the test ends.
func relay(t *testing.T, l *events.Log) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = l.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// run runs f until the test ends, or until the returned stop is called.
func run(t *testing.T, f *events.Follower) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = f.Run(ctx)
	}()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	t.Cleanup(stop)
	return stop
}

// subscription is a test's own subscription to the tests' log, named for it.
func subscription(t *testing.T, l *events.Log, h events.Handler) events.Subscription {
	t.Helper()
	return events.Subscription{Name: "test.s" + strings.ReplaceAll(uuid.NewV7().String(), "-", ""), Source: l,
		Types: []events.Declaration{teamChanged.Declared()}, Handle: h}
}

// cursor is a subscription's partition's state.
func cursor(t *testing.T, pool *pgxpool.Pool, name string, partition int) (state, reason string) {
	t.Helper()
	var why *string
	err := pool.QueryRow(t.Context(), `SELECT state, halted_reason FROM `+schema+`.event_subscriptions
		WHERE name = $1 AND partition = $2`, name, partition).Scan(&state, &why)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ""
	}
	if err != nil {
		t.Fatal(err)
	}
	if why != nil {
		reason = *why
	}
	return state, reason
}

// A follower applies every event it subscribes to, from the head when it started, each in its own workspace's
// transaction, in order within each subject, over partitions that split the workspaces between them.
func TestAFollowerAppliesEachWorkspacesEventsInOrder(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	teams := []typeid.TeamID{typeid.TeamID(uuid.NewV7()), typeid.TeamID(uuid.NewV7())}
	got := newApplied()
	s := subscription(t, l, got.handler(teams, nil))
	s.Partitions = 3
	f := events.NewFollower(pool, schema, s)
	run(t, f)
	waitFor(t, "every partition's cursor", func() bool {
		for p := range 3 {
			if state, _ := cursor(t, pool, s.Name, p); state != "running" {
				return false
			}
		}
		return true
	})
	record(t, pool, l, a, teams[0], 5)
	record(t, pool, l, b, teams[1], 5)
	waitFor(t, "ten events", func() bool { return got.count() == 10 })
	got.mu.Lock()
	defer got.mu.Unlock()
	last := map[uuid.UUID]int64{}
	for _, e := range got.evs {
		want := a
		if e.SubjectID == teams[1].UUID() {
			want = b
		}
		if e.Workspace != want || got.in[e.ID] != want.String() {
			t.Errorf("%s applied in %q, want %s", e.ID, got.in[e.ID], want)
		}
		if e.SubjectVersion <= last[e.SubjectID] {
			t.Errorf("%s's version %d after %d", e.SubjectID, e.SubjectVersion, last[e.SubjectID])
		}
		last[e.SubjectID] = e.SubjectVersion
		if got.seen[e.ID] != 1 {
			t.Errorf("%s applied %d times", e.ID, got.seen[e.ID])
		}
	}
}

// An event its handler can't apply is parked with its error, in its workspace, which alone sees it, and the
// subscription goes on past it.
func TestAPoisonEventIsParkedAndTheRestFlow(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	got := newApplied()
	poison := func(e events.Event) error {
		if e.SubjectVersion == 2 {
			return events.Permanent(errors.New("can't apply the second"))
		}
		return nil
	}
	s := subscription(t, l, got.handler([]typeid.TeamID{team}, poison))
	run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "the cursor", func() bool { state, _ := cursor(t, pool, s.Name, 0); return state == "running" })
	record(t, pool, l, a, team, 3)
	waitFor(t, "two events", func() bool { return got.count() == 2 })
	var n int
	var why string
	err := database.InTenant(t.Context(), pool, a, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*), max(error) FROM `+schema+`.event_dead_letters
			WHERE subscription = $1`, s.Name).Scan(&n, &why)
	})
	if err != nil || n != 1 || why != "can't apply the second" {
		t.Errorf("its workspace's dead letters: %d, %q (%v), want the second", n, why, err)
	}
	err = database.InTenant(t.Context(), pool, b, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM `+schema+`.event_dead_letters
			WHERE subscription = $1`, s.Name).Scan(&n)
	})
	if err != nil || n != 0 {
		t.Errorf("another workspace sees %d of its dead letters (%v)", n, err)
	}
}

// A subscription that halts on poison stops there, applying nothing after it, until it's reset.
func TestAHaltingSubscriptionStopsAtThePoison(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	got := newApplied()
	poison := func(e events.Event) error {
		if e.SubjectVersion == 2 {
			return events.Permanent(errors.New("can't apply the second"))
		}
		return nil
	}
	s := subscription(t, l, got.handler([]typeid.TeamID{team}, poison))
	s.OnPoison = events.Halt
	run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "the cursor", func() bool { state, _ := cursor(t, pool, s.Name, 0); return state == "running" })
	record(t, pool, l, a, team, 3)
	waitFor(t, "the halt", func() bool { state, _ := cursor(t, pool, s.Name, 0); return state == "halted" })
	time.Sleep(200 * time.Millisecond)
	if n := got.count(); n != 1 {
		t.Errorf("applied %d, want the one before the poison", n)
	}
}

// An event in a version the subscription doesn't know halts it before it; deployed knowing it, it resumes there.
func TestAnUnknownVersionHaltsUntilItsKnown(t *testing.T) {
	t.Parallel()
	pool, _ := open(t)
	a := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	got := newApplied()
	// A type of this test's own, in two versions: the log is shared, and no other test's subscription knows it.
	v1 := events.Type[changed]{Name: "test.team.moved", Version: 1, Subject: "team", Visibility: events.Internal,
		Description: "A team moved, for the tests."}
	v2 := v1
	v2.Version = 2
	wider := events.NewLog(pool, schema, teamChanged.Declared(), teamNoted.Declared(), v1.Declared(), v2.Declared())
	relay(t, wider)
	recordAs := func(typ events.Type[changed], n int) {
		err := database.InTenant(t.Context(), pool, a, func(tx pgx.Tx) error {
			_, err := typ.Record(t.Context(), tx, wider, team, changed{Team: team, N: n})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	s := subscription(t, wider, got.handler([]typeid.TeamID{team}, nil))
	s.Types = []events.Declaration{v1.Declared()}
	stop := run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "the cursor", func() bool { state, _ := cursor(t, pool, s.Name, 0); return state == "running" })
	recordAs(v1, 1)
	recordAs(v2, 2)
	recordAs(v1, 3)
	waitFor(t, "the halt", func() bool { state, _ := cursor(t, pool, s.Name, 0); return state == "halted" })
	if n := got.count(); n != 1 {
		t.Errorf("applied %d before the unknown version, want 1", n)
	}
	if _, why := cursor(t, pool, s.Name, 0); why != "unknown version: test.team.moved@2" {
		t.Errorf("halted for %q, want the version it met", why)
	}
	stop()
	s.Types = append(s.Types, v2.Declared())
	run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "the rest", func() bool { return got.count() == 3 })
}

// Two replicas following the same subscription share it by its lease: one applies, and when it stops, the other
// takes over where it left off, every event applied once.
func TestCompetingFollowersApplyEachEventOnce(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	teams := []typeid.TeamID{typeid.TeamID(uuid.NewV7()), typeid.TeamID(uuid.NewV7())}
	got := newApplied()
	s := subscription(t, l, got.handler(teams, nil))
	s.Partitions = 2
	stopOne := run(t, events.NewFollower(pool, schema, s))
	run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "both cursors", func() bool {
		one, _ := cursor(t, pool, s.Name, 0)
		two, _ := cursor(t, pool, s.Name, 1)
		return one == "running" && two == "running"
	})
	record(t, pool, l, a, teams[0], 5)
	record(t, pool, l, b, teams[1], 5)
	waitFor(t, "the first ten", func() bool { return got.count() == 10 })
	stopOne()
	record(t, pool, l, a, teams[0], 5)
	record(t, pool, l, b, teams[1], 5)
	waitFor(t, "all twenty", func() bool { return got.count() == 20 })
	got.mu.Lock()
	defer got.mu.Unlock()
	for id, n := range got.seen {
		if n != 1 {
			t.Errorf("%s applied %d times", id, n)
		}
	}
}

// A follower with nothing to keep hears what happens from the head, in order.
func TestFollowHearsFromTheHead(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	record(t, pool, l, a, team, 2)
	if err := l.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var heard []int64
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = events.Follow(ctx, l, events.Filter{Types: []string{teamChanged.Name}}, func(e events.Event) {
			if e.SubjectID == team.UUID() {
				mu.Lock()
				heard = append(heard, e.SubjectVersion)
				mu.Unlock()
			}
		})
	}()
	defer func() {
		cancel()
		<-done
	}()
	time.Sleep(300 * time.Millisecond)
	record(t, pool, l, a, team, 2)
	waitFor(t, "two events", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(heard) == 2
	})
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(heard, []int64{3, 4}) {
		t.Errorf("heard versions %v, want [3 4]: from the head, in order", heard)
	}
}

// A subscription that starts with a backfill runs it once, from the head it read first, then follows from there: what
// happens meanwhile is applied too.
func TestABackfillRunsOnceThenFollowsFromTheHeadItRead(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	relay(t, l)
	a := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	got := newApplied()
	var mu sync.Mutex
	runs := 0
	s := subscription(t, l, got.handler([]typeid.TeamID{team}, nil))
	s.Start = events.Backfill(func(context.Context) error {
		mu.Lock()
		runs++
		mu.Unlock()
		record(t, pool, l, a, team, 2) //nolint:contextcheck // the test's context, which outlives the backfill's
		return nil
	})
	stop := run(t, events.NewFollower(pool, schema, s))
	waitFor(t, "the backfill and what happened meanwhile", func() bool { return got.count() == 2 })
	stop()
	run(t, events.NewFollower(pool, schema, s))
	record(t, pool, l, a, team, 1)
	waitFor(t, "the next", func() bool { return got.count() == 3 })
	mu.Lock()
	defer mu.Unlock()
	if runs != 1 {
		t.Errorf("the backfill ran %d times, want once", runs)
	}
}
