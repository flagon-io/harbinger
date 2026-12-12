package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/jobs"
)

// The tests' queues: two services' schemas, each with its own. Every pool here is the app's, through the
// transaction-mode pooler as the API's is (databasetest.AppURL: PgBouncer, locally and in CI), so every test runs the
// runner behind it.
const schema, other = "jobstest", "jobstest_other"

var queue = jobs.NewQueue(schema)

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return databasetest.Open(t, jobs.Migrations(schema), jobs.Migrations(other))
}

func runner(db *pgxpool.Pool, k jobs.Kind) *jobs.Runner {
	r := jobs.NewRunner(queue, db, nil, slog.New(slog.DiscardHandler))
	r.Poll, r.IdlePoll = 20*time.Millisecond, 20*time.Millisecond
	r.Register(k)
	return r
}

// kind is a kind no other test or run uses: the test database is shared.
func kind(name string) string {
	return "test." + name + "_" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
}

type state struct {
	status   string
	runAt    time.Time
	attempts int
	leased   bool
	lastErr  *string
	finished bool
}

// jobState is the newest job of kind and key.
func jobState(t *testing.T, db *pgxpool.Pool, kind, key string) (s state, ok bool) {
	t.Helper()
	err := db.QueryRow(t.Context(), `SELECT status, run_at, attempts, lease IS NOT NULL, last_error,
			finished_at IS NOT NULL
		FROM jobstest.jobs WHERE kind = $1 AND key = $2 ORDER BY created_at DESC LIMIT 1`, kind, key).
		Scan(&s.status, &s.runAt, &s.attempts, &s.leased, &s.lastErr, &s.finished)
	return s, err == nil
}

func due(t *testing.T, db *pgxpool.Pool, kind string) {
	t.Helper()
	if _, err := db.Exec(t.Context(), `UPDATE jobstest.jobs SET run_at = now() WHERE kind = $1`, kind); err != nil {
		t.Fatal(err)
	}
}

func enqueue(t *testing.T, db *pgxpool.Pool, kind, key string, opts ...jobs.Option) {
	t.Helper()
	if _, err := queue.Enqueue(t.Context(), db, kind, map[string]string{"id": key}, append(opts, jobs.Key(key))...); err != nil {
		t.Fatal(err)
	}
}

// Two runners at once, on several slots each, run every job exactly once, and count them.
func TestTwoRunnersNeverRunTheSameJob(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("once")
	const n = 200
	for i := range n {
		enqueue(t, db, k, fmt.Sprint(i))
	}
	var mu sync.Mutex
	runs := map[string]int{}
	var total atomic.Int64
	handler := func(_ context.Context, j jobs.Job) error {
		mu.Lock()
		runs[j.Key]++
		mu.Unlock()
		total.Add(1)
		time.Sleep(time.Millisecond)
		return nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	rs := []*jobs.Runner{runner(db, jobs.Kind{Name: k, Handler: handler, Concurrency: 8}),
		runner(db, jobs.Kind{Name: k, Handler: handler, Concurrency: 8})}
	for _, r := range rs {
		r.Report = time.Hour // a report resets the counts: none while the test reads them
		wg.Go(func() { _ = r.Run(ctx) })
	}
	// A run is counted once its outcome is recorded, after its handler returns: wait for every count, not every run.
	// Counts are read before the runners stop, whose last report resets them.
	counted := func() int64 {
		return rs[0].Counts()[[2]string{k, jobs.Done}] + rs[1].Counts()[[2]string{k, jobs.Done}]
	}
	deadline := time.After(30 * time.Second)
	for counted() < n {
		select {
		case <-deadline:
			t.Fatalf("ran %d of %d, counted %d", total.Load(), n, counted())
		case <-time.After(20 * time.Millisecond):
		}
	}
	done := counted()
	cancel()
	wg.Wait()
	if len(runs) != n || done != n {
		t.Errorf("ran %d distinct jobs, counted %d, want %d", len(runs), done, n)
	}
	for key, c := range runs {
		if c != 1 {
			t.Errorf("job %s ran %d times", key, c)
		}
	}
	var left int
	err := db.QueryRow(t.Context(), `SELECT count(*) FROM jobstest.jobs WHERE kind = $1 AND status <> 'done'`, k).
		Scan(&left)
	if err != nil || left != 0 {
		t.Errorf("%d jobs not done (%v), want none", left, err)
	}
}

// A runner whose slots are all busy isn't idle: when a job finishes it takes the next at once, never after the wait
// it backs off to while its queue is empty.
func TestABusyRunnerTakesTheNextJobAtOnce(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("busy")
	const n = 10
	for i := range n {
		enqueue(t, db, k, fmt.Sprint(i))
	}
	var ran atomic.Int64
	r := jobs.NewRunner(queue, db, nil, slog.New(slog.DiscardHandler))
	r.Poll, r.IdlePoll = time.Second, time.Minute
	r.Report = time.Hour
	r.Register(jobs.Kind{Name: k, Concurrency: 1, Handler: func(context.Context, jobs.Job) error {
		ran.Add(1)
		time.Sleep(50 * time.Millisecond)
		return nil
	}})
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() { _ = r.Run(ctx) })
	defer func() { cancel(); wg.Wait() }()
	// One at a time, each waking the runner as it finishes: well under a second each. Waiting a poll between them
	// would take n seconds; backing off while busy, minutes.
	deadline := time.After(5 * time.Second)
	for r.Counts()[[2]string{k, jobs.Done}] < n {
		select {
		case <-deadline:
			t.Fatalf("ran %d of %d jobs in 5s, one at a time", ran.Load(), n)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Each service's queue is its own: a job in one schema is never another's to claim.
func TestEachServiceHasItsOwnQueue(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("own")
	if _, err := jobs.NewQueue(other).Enqueue(t.Context(), db, k, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	ran := 0
	r := runner(db, jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error { ran++; return nil }})
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 0 || ran != 0 {
		t.Errorf("the other queue's job, from this one's runner: ran %d (%v)", n, err)
	}
	o := jobs.NewRunner(jobs.NewQueue(other), db, nil, slog.New(slog.DiscardHandler))
	o.Register(jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error { ran++; return nil }})
	if n, err := o.RunDue(t.Context(), 10); err != nil || n != 1 || ran != 1 {
		t.Errorf("from its own queue's runner: ran %d (%v)", n, err)
	}
}

// A handler that says its job has failed for good (Fail) fails it at once, its attempts left unused, kept with its
// error; a periodic job's turn fails, and it waits for its next.
func TestFailEndsAJob(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("fail")
	enqueue(t, db, k, "one-off", jobs.MaxAttempts(5))
	if err := queue.Schedule(t.Context(), db, k, "periodic", map[string]string{}, time.Hour); err != nil {
		t.Fatal(err)
	}
	due(t, db, k)
	r := runner(db, jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error {
		return jobs.Fail(errors.New("its own schedule ran out"))
	}})
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 2 {
		t.Fatalf("ran %d (%v)", n, err)
	}
	if s, _ := jobState(t, db, k, "one-off"); s.status != "failed" || s.attempts != 1 || !s.finished ||
		s.lastErr == nil || *s.lastErr != "its own schedule ran out" {
		t.Errorf("the one-off: %+v", s)
	}
	if s, _ := jobState(t, db, k, "periodic"); s.status != "queued" || s.finished || !s.runAt.After(time.Now()) {
		t.Errorf("the periodic job: %+v", s)
	}
	if c := r.Counts()[[2]string{k, jobs.Failed}]; c != 2 {
		t.Errorf("counted %d failed, want 2", c)
	}
}

// A runner with Only claims only the jobs whose payload holds one of its; Keys lists a kind's queued and running
// jobs' keys, a page at a time.
func TestOnlyAndKeys(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("only")
	for _, key := range []string{"a", "b", "c"} {
		enqueue(t, db, k, key)
	}
	ran := map[string]bool{}
	r := runner(db, jobs.Kind{Name: k, Handler: func(_ context.Context, j jobs.Job) error {
		ran[j.Key] = true
		return nil
	}})
	r.Only = []any{map[string]string{"id": "a"}, map[string]string{"id": "c"}}
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 2 || !ran["a"] || !ran["c"] {
		t.Errorf("ran %d (%v): %v, want a and c", n, err, ran)
	}
	keys, err := queue.Keys(t.Context(), db, k, "", 10)
	if err != nil || len(keys) != 1 || keys[0] != "b" {
		t.Errorf("keys left: %v (%v), want b", keys, err)
	}
	for _, key := range []string{"d", "e"} {
		enqueue(t, db, k, key)
	}
	if page, err := queue.Keys(t.Context(), db, k, "b", 1); err != nil || len(page) != 1 || page[0] != "d" {
		t.Errorf("the page after b: %v (%v), want d", page, err)
	}
}

// A key keeps one queued or running job per thing, in the change's transaction, which a duplicate leaves usable; a
// job for later waits; a finished job's key is free again.
func TestKeysAndLaterJobs(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("keys")
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := queue.Enqueue(t.Context(), tx, k, map[string]string{}, jobs.Key("export")); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Enqueue(t.Context(), tx, k, map[string]string{}, jobs.Key("export")); !errors.Is(err, jobs.ErrDuplicate) {
		t.Fatalf("a second with the key: %v, want ErrDuplicate", err)
	}
	if _, err := queue.Enqueue(t.Context(), tx, k, map[string]string{}, jobs.Key("later"),
		jobs.RunAt(time.Now().Add(time.Hour))); err != nil {
		t.Fatalf("after a duplicate, in the same transaction: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := runner(db, jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error { return nil }})
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("ran %d (%v), want the one due now, not the one for later", n, err)
	}
	if _, err := queue.Enqueue(t.Context(), db, k, map[string]string{}, jobs.Key("export")); err != nil {
		t.Errorf("the key again, once its job is done: %v", err)
	}
}

// A job may run longer than its lease: the runner renews it, and nobody else claims it meanwhile.
func TestLeasesAreRenewed(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("long")
	enqueue(t, db, k, "it")
	started := make(chan struct{})
	r := runner(db, jobs.Kind{Name: k, Lease: 300 * time.Millisecond, Handler: func(ctx context.Context, _ jobs.Job) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
			return nil
		}
	}})
	finished := make(chan struct{})
	go func() { _, _ = r.RunDue(context.Background(), 1); close(finished) }()
	<-started
	o := runner(db, jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error {
		t.Error("another runner ran it while it was leased")
		return nil
	}})
	for range 6 {
		time.Sleep(200 * time.Millisecond)
		if n, err := o.RunDue(t.Context(), 1); err != nil || n != 0 {
			t.Fatalf("while renewed: another ran %d (%v)", n, err)
		}
	}
	<-finished
	if s, _ := jobState(t, db, k, "it"); s.status != "done" || r.Counts()[[2]string{k, jobs.Done}] != 1 {
		t.Errorf("after running five leases long: %+v, %v", s, r.Counts())
	}
}

// A machine that dies holding a job leaves it to be claimed again once its lease ends; the attempt that lost it is
// told (its context ends, ErrLost) and records nothing.
func TestALostLeaseRecordsNothing(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("lost")
	enqueue(t, db, k, "it")
	started := make(chan struct{})
	var cause error
	first := runner(db, jobs.Kind{Name: k, Lease: 300 * time.Millisecond, Handler: func(ctx context.Context, _ jobs.Job) error {
		close(started)
		<-ctx.Done()
		cause = context.Cause(ctx)
		return nil // it would finish the job, if it still held it
	}})
	finished := make(chan struct{})
	go func() { _, _ = first.RunDue(context.Background(), 1); close(finished) }()
	<-started

	second := runner(db, jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error {
		return jobs.Again(time.Hour) // still there afterwards, to look at
	}})
	// As if its machine had stopped renewing, and the lease had ended. The first runner still renews, so a renewal
	// can land between the two; once the second claims it, the first's renewals find it lost.
	n, err := 0, error(nil)
	for range 20 {
		due(t, db, k)
		if n, err = second.RunDue(t.Context(), 1); err != nil || n == 1 {
			break
		}
	}
	if err != nil || n != 1 {
		t.Fatalf("once the lease ended: ran %d (%v), want it", n, err)
	}
	before, _ := jobState(t, db, k, "it")
	<-finished
	after, _ := jobState(t, db, k, "it")
	if !errors.Is(cause, jobs.ErrLost) || first.Counts()[[2]string{k, jobs.Lost}] != 1 {
		t.Errorf("the first attempt's context ended by %v, counts %v, want ErrLost", cause, first.Counts())
	}
	if after.status != "queued" || !after.runAt.Equal(before.runAt) || after.leased {
		t.Errorf("after the first attempt's end: %+v, want it as the second left it, %+v", after, before)
	}
}

// A failing job is retried later and later, jittered; its last attempt's failure fails it, kept for its record (and
// in the backlog) until it's swept. A periodic job's failed turn waits for the next.
func TestFailuresBackOff(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("backoff")
	enqueue(t, db, k, "it", jobs.MaxAttempts(3))
	r := runner(db, jobs.Kind{Name: k, Backoff: 10 * time.Second, MaxBackoff: 15 * time.Second,
		Handler: func(context.Context, jobs.Job) error { return errors.New("the far end said no") }})
	// 10 seconds then 15 (20, at most 15), each within a fifth either way.
	for attempt, window := range [][2]time.Duration{{8 * time.Second, 12 * time.Second}, {12 * time.Second, 18 * time.Second}} {
		start := time.Now()
		if n, err := r.RunDue(t.Context(), 1); err != nil || n != 1 {
			t.Fatalf("attempt %d: ran %d (%v)", attempt+1, n, err)
		}
		s, _ := jobState(t, db, k, "it")
		wait := s.runAt.Sub(start)
		if s.status != "queued" || s.attempts != attempt+1 || s.lastErr == nil || *s.lastErr != "the far end said no" ||
			wait < window[0]-time.Second || wait > window[1]+time.Second {
			t.Errorf("after failure %d: %+v, due in %v, want %v to %v", attempt+1, s, wait, window[0], window[1])
		}
		due(t, db, k)
	}
	if n, err := r.RunDue(t.Context(), 1); err != nil || n != 1 {
		t.Fatalf("the last attempt: ran %d (%v)", n, err)
	}
	if s, _ := jobState(t, db, k, "it"); s.status != "failed" || !s.finished || s.attempts != 3 {
		t.Errorf("out of attempts: %+v, want failed after 3", s)
	}
	if n, err := r.RunDue(t.Context(), 1); err != nil || n != 0 {
		t.Errorf("a failed job ran again: %d (%v)", n, err)
	}
	if c := r.Counts(); c[[2]string{k, jobs.Retried}] != 2 || c[[2]string{k, jobs.Failed}] != 1 {
		t.Errorf("counted %v", c)
	}
	backlog, err := queue.Backlog(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range backlog {
		found = found || (b.Kind == k && b.Failed == 1 && b.Queued == 0)
	}
	if !found {
		t.Errorf("the backlog: %+v, want %s with one failed", backlog, k)
	}
	if _, err := db.Exec(t.Context(), `UPDATE jobstest.jobs SET finished_at = now() - interval '8 days'
		WHERE kind = $1`, k); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Sweep(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if _, ok := jobState(t, db, k, "it"); ok {
		t.Error("a failed job past its retention is still there")
	}

	// Periodic: its turn failed, it waits for the next, its failures forgotten but the last error kept.
	p := kind("periodic")
	if err := queue.Schedule(t.Context(), db, p, "it", map[string]string{}, 24*time.Hour, jobs.MaxAttempts(1)); err != nil {
		t.Fatal(err)
	}
	due(t, db, p)
	pr := runner(db, jobs.Kind{Name: p, Handler: func(context.Context, jobs.Job) error { return errors.New("no") }})
	if n, err := pr.RunDue(t.Context(), 1); err != nil || n != 1 {
		t.Fatalf("periodic: ran %d (%v)", n, err)
	}
	want := jobs.Next("it", 24*time.Hour, time.Now())
	if s, _ := jobState(t, db, p, "it"); s.status != "queued" || s.attempts != 0 || s.lastErr == nil ||
		s.runAt.Sub(want).Abs() > time.Second {
		t.Errorf("periodic, its turn failed: %+v, want due at its next turn %v", s, want)
	}
}

// A periodic job runs at its key's own offset within its period; done, it's due again a period later; ErrStop ends
// it, and Cancel too.
func TestPeriodicJobs(t *testing.T) {
	t.Parallel()
	day := 24 * time.Hour
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	offsets := map[time.Duration]bool{}
	for i := range 1000 {
		next := jobs.Next(fmt.Sprint(i), day, now)
		if !next.After(now) || next.Sub(now) > day {
			t.Fatalf("Next for %d: %v, want within a day after %v", i, next, now)
		}
		if again := jobs.Next(fmt.Sprint(i), day, next); again.Sub(next) != day {
			t.Fatalf("the turn after %v: %v, want a day later", next, again)
		}
		offsets[next.Sub(now).Truncate(time.Hour)] = true
	}
	if len(offsets) != 24 {
		t.Errorf("1000 keys' turns fall in %d of a day's 24 hours, want all: spread over the day", len(offsets))
	}

	db := open(t)
	k := kind("periodic")
	for _, key := range []string{"a", "b"} {
		if err := queue.Schedule(t.Context(), db, k, key, map[string]string{"id": key}, day); err != nil {
			t.Fatal(err)
		}
	}
	// Scheduling again changes nothing but what it's given.
	if err := queue.Schedule(t.Context(), db, k, "a", map[string]string{"id": "a"}, day); err != nil {
		t.Fatal(err)
	}
	s, _ := jobState(t, db, k, "a")
	if want := jobs.Next("a", day, time.Now()); s.runAt.Sub(want).Abs() > time.Second {
		t.Errorf("scheduled for %v, want its turn %v", s.runAt, want)
	}
	due(t, db, k)
	r := runner(db, jobs.Kind{Name: k, Handler: func(_ context.Context, j jobs.Job) error {
		var p struct {
			ID string `json:"id"`
		}
		if err := j.Decode(&p); err != nil || p.ID != j.Key || j.Every != day {
			return fmt.Errorf("payload %+v (%w), every %v", p, err, j.Every)
		}
		if j.Key == "b" {
			return jobs.ErrStop
		}
		return nil
	}})
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 2 {
		t.Fatalf("ran %d (%v), want 2", n, err)
	}
	if s, ok := jobState(t, db, k, "a"); !ok || s.status != "queued" || s.lastErr != nil ||
		s.runAt.Sub(jobs.Next("a", day, time.Now())).Abs() > time.Second {
		t.Errorf("a, done: %+v (there: %v), want due at its next turn", s, ok)
	}
	if s, _ := jobState(t, db, k, "b"); s.status != "done" {
		t.Errorf("b stopped: %+v, want done", s)
	}
	if err := queue.Cancel(t.Context(), db, k, "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := jobState(t, db, k, "a"); ok {
		t.Error("a cancelled, but it's still there")
	}
}

// Ensuring a periodic job that's already there leaves it as it is: its turn and its payload stay.
func TestEnsuringLeavesAJobAlone(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("ensure")
	day := 24 * time.Hour
	if err := queue.Ensure(t.Context(), db, k, "a", map[string]string{"v": "first"}, day); err != nil {
		t.Fatal(err)
	}
	first, ok := jobState(t, db, k, "a")
	if !ok {
		t.Fatal("ensured, but there's no job")
	}
	if want := jobs.Next("a", day, time.Now()); first.runAt.Sub(want).Abs() > time.Second {
		t.Errorf("ensured for %v, want its turn %v", first.runAt, want)
	}
	due(t, db, k)
	if err := queue.Ensure(t.Context(), db, k, "a", map[string]string{"v": "second"}, day); err != nil {
		t.Fatal(err)
	}
	var payload string
	r := runner(db, jobs.Kind{Name: k, Handler: func(_ context.Context, j jobs.Job) error {
		var p struct {
			V string `json:"v"`
		}
		if err := j.Decode(&p); err != nil {
			return err
		}
		payload = p.V
		return jobs.ErrStop
	}})
	if n, err := r.RunDue(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("ran %d (%v), want 1: ensuring again made no second job, and kept it due", n, err)
	}
	if payload != "first" {
		t.Errorf("payload %q, want the first: ensuring again changes nothing", payload)
	}
	if err := queue.Ensure(t.Context(), db, k, "", nil, day); err == nil {
		t.Error("ensured a job with no key")
	}
}

// Stopping, the runner waits for running jobs, then ends their contexts and hands them back due at once, their
// attempts uncounted.
func TestStoppingHandsJobsBack(t *testing.T) {
	t.Parallel()
	db := open(t)
	k := kind("drain")
	enqueue(t, db, k, "slow")
	started := make(chan struct{})
	r := runner(db, jobs.Kind{Name: k, Lease: time.Hour, Handler: func(ctx context.Context, _ jobs.Job) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	r.Drain = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = r.Run(ctx); close(done) }()
	<-started
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the runner didn't stop")
	}
	s, ok := jobState(t, db, k, "slow")
	if !ok || s.status != "queued" || s.leased || s.attempts != 0 || time.Until(s.runAt) > time.Second {
		t.Errorf("handed back: %+v (there: %v), want due now, unleased, no attempt counted", s, ok)
	}
}

// While the service's pool is mostly in use, the pacer says busy, and a runner claims nothing until it isn't.
func TestBusyDatabasesWait(t *testing.T) {
	t.Parallel()
	open(t)
	// The app's pool, as the API opens it (through the pooler, statements unnamed), of 4 connections.
	url := databasetest.AppURL()
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	pool, err := database.Open(t.Context(), url+sep+"pool_max_conns=4")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pacer := jobs.NewPacer(pool)
	if pacer.Busy(t.Context()) {
		t.Fatal("busy with nothing in use")
	}
	var held []*pgxpool.Conn
	for range 3 {
		c, err := pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	time.Sleep(1100 * time.Millisecond) // past the last look
	if !pacer.Busy(t.Context()) {
		t.Fatal("not busy with 3 of 4 connections in use")
	}

	k := kind("paced")
	enqueue(t, pool, k, "it")
	var ran atomic.Bool
	r := jobs.NewRunner(queue, pool, pacer, slog.New(slog.DiscardHandler))
	r.Poll, r.IdlePoll = 20*time.Millisecond, 20*time.Millisecond
	r.Register(jobs.Kind{Name: k, Handler: func(context.Context, jobs.Job) error { ran.Store(true); return nil }})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { _ = r.Run(ctx); close(done) }()
	time.Sleep(500 * time.Millisecond)
	if ran.Load() {
		t.Fatal("ran while the database was busy")
	}
	for _, c := range held {
		c.Release()
	}
	deadline := time.After(10 * time.Second)
	for !ran.Load() {
		select {
		case <-deadline:
			t.Fatal("never ran once the database was free")
		case <-time.After(50 * time.Millisecond):
		}
	}
	cancel()
	<-done
}
