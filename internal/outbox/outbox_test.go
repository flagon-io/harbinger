package outbox_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/outbox"
)

// schema is the test's own: the outbox's table, as a service keeps it.
const schema = "outbox_test"

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return databasetest.Open(t, outbox.Migrations(schema))
}

// kind is a kind no other test uses, so each test's sweeps claim only its own messages.
func kind() string { return "test.k" + uuid.NewV7().String()[24:] }

// recorder is a handler recording what it was handed.
type recorder struct {
	mu   sync.Mutex
	got  []outbox.Delivery
	fail func(outbox.Delivery) error
}

func (r *recorder) handle(_ context.Context, d outbox.Delivery) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, d)
	if r.fail != nil {
		return r.fail(d)
	}
	return nil
}

func (r *recorder) deliveries() []outbox.Delivery {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]outbox.Delivery(nil), r.got...)
}

type row struct {
	state     string
	attempts  int
	payload   bool
	lastError *string
}

// read is the message with id, as the worker sees it; false when it's gone.
func read(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (row, bool) {
	t.Helper()
	var r row
	found := false
	err := database.AsWorker(t.Context(), pool, schema, func(tx pgx.Tx) error {
		err := tx.QueryRow(t.Context(), `SELECT state, attempts, payload IS NOT NULL, last_error
			FROM outbox_test.outbox WHERE id = $1`, id).Scan(&r.state, &r.attempts, &r.payload, &r.lastError)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, found
}

// A message is delivered right after its transaction commits, in its workspace, with its payload, and then deleted.
func TestFastPathDeliversOnCommit(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	var rec recorder
	k := kind()
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle})
	in := map[uuid.UUID]uuid.UUID{} // each message's workspace
	for _, tenant := range []uuid.UUID{databasetest.NewTenant(), databasetest.NewTenant()} {
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			id, err := box.Enqueue(ctx, tx, outbox.Message{Kind: k, Payload: map[string]string{"to": tenant.String()}})
			time.Sleep(10 * time.Millisecond) // time enough for a delivery that wasn't waiting on the commit
			for _, d := range rec.deliveries() {
				if d.ID == id {
					t.Error("delivered before the commit")
				}
			}
			in[id] = tenant
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	box.Wait()
	got := rec.deliveries()
	if len(got) != len(in) {
		t.Fatalf("delivered %+v, want each of %d once", got, len(in))
	}
	for _, d := range got {
		var payload map[string]string
		if tenant, ok := in[d.ID]; !ok || d.Workspace != tenant || d.Attempt != 1 ||
			d.Decode(&payload) != nil || payload["to"] != tenant.String() {
			t.Errorf("delivered %+v, want it once in its own workspace, with its payload", d)
		}
		if _, found := read(t, pool, d.ID); found {
			t.Error("a delivered message is kept")
		}
	}
}

// A change rolled back leaves no message, and nothing is delivered; a savepoint rolled back leaves none of its own.
// A transaction this package can't hook writes nothing.
func TestRollbackLeavesNoMessage(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	var rec recorder
	k := kind()
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle})
	failed := errors.New("rolled back")
	var dropped, kept uuid.UUID
	err := database.InTenant(ctx, pool, databasetest.NewTenant(), func(tx pgx.Tx) error {
		err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			var err error
			dropped, err = box.Enqueue(ctx, sp, outbox.Message{Kind: k})
			if err != nil {
				return err
			}
			return failed
		})
		if !errors.Is(err, failed) {
			return err
		}
		kept, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	box.Wait()
	if got := rec.deliveries(); len(got) != 1 || got[0].ID != kept {
		t.Errorf("delivered %+v, want %s alone", got, kept)
	}
	if _, found := read(t, pool, dropped); found {
		t.Error("the savepoint's message was kept")
	}

	var gone uuid.UUID
	err = database.InTenant(ctx, pool, databasetest.NewTenant(), func(tx pgx.Tx) error {
		var err error
		gone, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k})
		if err != nil {
			return err
		}
		return failed
	})
	box.Wait()
	if _, found := read(t, pool, gone); !errors.Is(err, failed) || found || len(rec.deliveries()) != 1 {
		t.Errorf("a rolled back transaction: %v, kept %v, delivered %d", err, found, len(rec.deliveries()))
	}

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := box.Enqueue(ctx, tx, outbox.Message{Kind: k})
		return err
	})
	if !errors.Is(err, database.ErrNoHooks) {
		t.Errorf("Enqueue in pgx's own transaction: %v, want ErrNoHooks", err)
	}
}

// A failure is retried later, by the sweep; Permanent fails it at once, its payload cleared and its error kept.
func TestFailuresAreRetriedThenFailed(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	rec := recorder{fail: func(d outbox.Delivery) error {
		if d.Attempt == 1 {
			return errors.New("the provider is down")
		}
		return outbox.Permanent(errors.New("the address bounced"))
	}}
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle,
		Schedule: []time.Duration{time.Millisecond, time.Millisecond}})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Payload: map[string]string{"code": "123456"}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	box.Wait()
	if r, found := read(t, pool, id); !found || r.state != "pending" || r.attempts != 1 || r.lastError == nil ||
		*r.lastError != "the provider is down" {
		t.Fatalf("after a failure: %+v (%v), want pending with its error", r, found)
	}
	time.Sleep(5 * time.Millisecond)
	if n, err := box.SweepOnce(ctx); err != nil || n != 1 {
		t.Fatalf("the sweep claimed %d (%v), want the retry", n, err)
	}
	if r, found := read(t, pool, id); !found || r.state != "failed" || r.payload || r.attempts != 2 {
		t.Errorf("after a permanent failure: %+v (%v), want failed, its payload cleared", r, found)
	}
	if n, _ := box.SweepOnce(ctx); n != 0 {
		t.Errorf("the sweep claimed %d failed messages", n)
	}
}

// A message past its NotAfter is given up untried; one dropped by the transaction that undoes its change is never
// sent; enqueueing one with a pending message's key replaces it.
func TestNotAfterDropAndReplace(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	var rec recorder
	k := kind()
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle})
	tenant := databasetest.NewTenant()
	in := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := database.InTenant(ctx, pool, tenant, fn); err != nil {
			t.Fatal(err)
		}
	}

	var late uuid.UUID
	in(func(tx pgx.Tx) (err error) {
		late, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, NotAfter: time.Now().Add(-time.Second)})
		return err
	})
	box.Wait()
	if r, found := read(t, pool, late); !found || r.state != "abandoned" || r.payload || len(rec.deliveries()) != 0 {
		t.Errorf("past its time: %+v (%v), delivered %d, want abandoned untried", r, found, len(rec.deliveries()))
	}

	var first, second uuid.UUID
	in(func(tx pgx.Tx) (err error) {
		first, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Key: "invitation/1/email", Delay: time.Hour})
		return err
	})
	in(func(tx pgx.Tx) (err error) {
		second, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Key: "invitation/1/email", Delay: time.Hour})
		return err
	})
	if _, found := read(t, pool, first); found || first == second {
		t.Error("enqueueing with the same key kept the first")
	}
	// Another workspace's message with the same key is its own.
	var other uuid.UUID
	if err := database.InTenant(ctx, pool, databasetest.NewTenant(), func(tx pgx.Tx) (err error) {
		other, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Key: "invitation/1/email", Delay: time.Hour})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	in(func(tx pgx.Tx) error {
		dropped, err := box.Drop(ctx, tx, k, "invitation/1/email")
		if err == nil && !dropped {
			t.Error("Drop found nothing")
		}
		return err
	})
	if _, found := read(t, pool, second); found {
		t.Error("a dropped message is kept")
	}
	if _, found := read(t, pool, other); !found {
		t.Error("Drop reached another workspace's message")
	}
}

// A workspace's transaction sees only its own messages, one in none only the service's own, and none can write
// another's: the platform tables' policy, which only the worker passes.
func TestMessagesAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: func(context.Context, outbox.Delivery) error { return nil }})
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	enqueue := func(tenant uuid.UUID) uuid.UUID {
		var id uuid.UUID
		fn := func(tx pgx.Tx) (err error) {
			id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Hour})
			return err
		}
		var err error
		if tenant == (uuid.UUID{}) {
			err = database.InTx(ctx, pool, fn)
		} else {
			err = database.InTenant(ctx, pool, tenant, fn)
		}
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	inA, inB, none := enqueue(a), enqueue(b), enqueue(uuid.UUID{})
	visible := func(tx pgx.Tx) map[uuid.UUID]bool {
		rows, err := tx.Query(ctx, `SELECT id FROM outbox_test.outbox WHERE id = ANY($1)`, []uuid.UUID{inA, inB, none})
		if err != nil {
			t.Fatal(err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			t.Fatal(err)
		}
		out := map[uuid.UUID]bool{}
		for _, id := range ids {
			out[id] = true
		}
		return out
	}
	_ = database.InTenant(ctx, pool, a, func(tx pgx.Tx) error {
		if got := visible(tx); len(got) != 1 || !got[inA] {
			t.Errorf("workspace A sees %v, want its own alone", got)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_test.outbox (tenant_id, kind, payload) VALUES ($1, $2, '{}')`,
			b, k); err == nil {
			t.Error("workspace A wrote a message as B's")
		}
		return nil
	})
	_ = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		if got := visible(tx); len(got) != 1 || !got[none] {
			t.Errorf("no workspace sees %v, want the service's own alone", got)
		}
		return nil
	})
	_ = database.AsWorker(ctx, pool, schema, func(tx pgx.Tx) error {
		if got := visible(tx); len(got) != 3 {
			t.Errorf("the worker sees %v, want all three", got)
		}
		return nil
	})
	_ = database.AsWorker(ctx, pool, "tenants", func(tx pgx.Tx) error {
		if got := visible(tx); len(got) != 1 || !got[none] {
			t.Errorf("another service's worker sees %v, want what a transaction in no workspace sees", got)
		}
		return nil
	})
}

// Two replicas sweeping one outbox at once deliver every message, none twice.
func TestTwoSweepsDeliverEachOnce(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	var mu sync.Mutex
	seen := map[uuid.UUID]int{}
	var total atomic.Int64
	handle := func(_ context.Context, d outbox.Delivery) error {
		mu.Lock()
		seen[d.ID]++
		mu.Unlock()
		total.Add(1)
		return nil
	}
	first := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: handle})
	second := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: handle})
	const n = 150
	for _, tenant := range []uuid.UUID{databasetest.NewTenant(), databasetest.NewTenant()} {
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			for range n / 2 {
				// Due at once, but left for the sweep: as if the process had stopped before its fast path.
				if _, err := first.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Microsecond}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Millisecond)
	var wg sync.WaitGroup
	for _, box := range []*outbox.Box{first, second} {
		wg.Go(func() {
			for {
				if n, err := box.SweepOnce(ctx); err != nil || n == 0 {
					return
				}
			}
		})
	}
	wg.Wait()
	if total.Load() != n || len(seen) != n {
		t.Errorf("delivered %d, %d distinct, want %d once each", total.Load(), len(seen), n)
	}
}

// Run sweeps until its context ends, delivering what's due, and returns once the fast path's deliveries are done.
func TestRunSweepsUntilStopped(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	k := kind()
	delivered := make(chan uuid.UUID, 1)
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: func(_ context.Context, d outbox.Delivery) error {
		delivered <- d.ID
		return nil
	}})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) (err error) {
		id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Millisecond})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- box.Run(ctx) }()
	select {
	case got := <-delivered:
		if got != id {
			t.Errorf("delivered %s, want %s", got, id)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the sweep never delivered it")
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// lapse ends the lease on the message with id at once, as a process that died holding it leaves it once its lease
// runs out.
func lapse(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	err := database.AsWorker(t.Context(), pool, schema, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE outbox_test.outbox SET leased_until = now() - interval '1 second'
			WHERE id = $1 AND lease IS NOT NULL`, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A message whose process died mid-delivery is delivered again once its lease runs out, by any replica, with the
// same ID (the handler's idempotency key) and the next attempt; one whose lease still runs is left to its holder.
// The holder writing late finds its lease taken and records nothing, so the message is settled once.
func TestACrashedDeliveryIsDeliveredAgain(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	started := make(chan outbox.Delivery, 1)
	release := make(chan struct{})
	// The first replica's handler hangs, as one whose process is about to die.
	first := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: func(_ context.Context, d outbox.Delivery) error {
		started <- d
		<-release
		return nil
	}})
	var rec recorder
	second := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, err = first.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Microsecond})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := first.SweepOnce(ctx); err != nil {
			t.Error(err)
		}
	}()
	held := <-started
	if n, err := second.SweepOnce(ctx); err != nil || n != 0 {
		close(release)
		t.Fatalf("a second sweep under a live lease claimed %d (%v), want none", n, err)
	}
	lapse(t, pool, id)
	if n, err := second.SweepOnce(ctx); err != nil || n != 1 {
		close(release)
		t.Fatalf("a sweep after the lease ran out claimed %d (%v), want 1", n, err)
	}
	got := rec.deliveries()
	if len(got) != 1 || got[0].ID != held.ID || held.Attempt != 1 || got[0].Attempt != 2 {
		t.Errorf("redelivered %+v after %+v, want the same message's second attempt", got, held)
	}
	if _, found := read(t, pool, id); found {
		t.Error("the redelivered message is still kept")
	}
	close(release)
	<-done
	if _, found := read(t, pool, id); found {
		t.Error("the late holder's outcome brought the message back")
	}
}

// A late holder's failure is not recorded either: the message's outcome is the one written under its live lease.
func TestALateFailureIsNotRecorded(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var calls atomic.Int64
	// The first delivery hangs and then fails; the second, after its lease ran out, fails for good.
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: func(_ context.Context, _ outbox.Delivery) error {
		if calls.Add(1) == 1 {
			started <- struct{}{}
			<-release
			return errors.New("late")
		}
		return outbox.Permanent(errors.New("for good"))
	}})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Microsecond})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := box.SweepOnce(ctx); err != nil {
			t.Error(err)
		}
	}()
	<-started
	lapse(t, pool, id)
	n, err := box.SweepOnce(ctx)
	close(release)
	<-done
	if err != nil || n != 1 {
		t.Fatalf("claimed %d (%v), want 1", n, err)
	}
	r, found := read(t, pool, id)
	if !found || r.state != "failed" || r.attempts != 2 || r.lastError == nil || *r.lastError != "for good" {
		t.Fatalf("message %+v (found %v), want failed on its second attempt, for good", r, found)
	}
}

// killedKind is the environment variable naming the kind TestKilledProcess's child claims: set only in the child.
const killedKind = "OUTBOX_TEST_KILLED_KIND"

// TestKilledProcess is the process TestAKilledProcessesMessagesAreDeliveredAgain kills: it claims its kind's
// messages, says which it's delivering, and hangs in its handlers until it's killed.
func TestKilledProcess(t *testing.T) { //nolint:paralleltest // a child process, run alone
	k := os.Getenv(killedKind)
	if k == "" {
		t.Skip("the child of TestAKilledProcessesMessagesAreDeliveredAgain")
	}
	pool := open(t)
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: func(_ context.Context, d outbox.Delivery) error {
		fmt.Printf("delivering %s\n", d.ID)
		time.Sleep(time.Hour)
		return nil
	}})
	if _, err := box.SweepOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// A process killed mid-batch, its handlers under way and the rest of its batch claimed, loses nothing: once its
// leases run out another delivers every message, each once more under the same ID.
func TestAKilledProcessesMessagesAreDeliveredAgain(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	const n = outbox.Concurrency + 4 // more than it delivers at once: some claimed and not yet started
	var rec recorder
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Handler: rec.handle})
	ids := map[uuid.UUID]uuid.UUID{} // each message's workspace
	for i, tenant := range []uuid.UUID{databasetest.NewTenant(), databasetest.NewTenant()} {
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			for range n/2 + i*(n%2) {
				id, err := box.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Microsecond})
				if err != nil {
					return err
				}
				ids[id] = tenant
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Millisecond)

	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKilledProcess$", "-test.count=1") //nolint:gosec // this test binary
	child.Env = append(os.Environ(), killedKind+"="+k)
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	started := map[uuid.UUID]bool{}
	lines := bufio.NewScanner(out)
	for len(started) < outbox.Concurrency && lines.Scan() {
		if id, ok := strings.CutPrefix(lines.Text(), "delivering "); ok {
			started[uuid.MustParse(id)] = true
		}
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait() // killed: its error says so
	if len(started) != outbox.Concurrency {
		t.Fatalf("the child started %d deliveries before it was killed, want %d", len(started), outbox.Concurrency)
	}

	if claimed, err := box.SweepOnce(ctx); err != nil || claimed != 0 {
		t.Fatalf("a sweep under the dead process's leases claimed %d (%v), want none", claimed, err)
	}
	err = database.AsWorker(ctx, pool, schema, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE outbox_test.outbox SET leased_until = now() - interval '1 second'
			WHERE kind = $1 AND lease IS NOT NULL`, k)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for {
		claimed, err := box.SweepOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if claimed == 0 {
			break
		}
	}
	got := map[uuid.UUID]int{}
	for _, d := range rec.deliveries() {
		got[d.ID]++
		if d.Attempt != 2 {
			t.Errorf("message %s delivered on attempt %d, want 2: the killed process's was the first", d.ID, d.Attempt)
		}
		if tenant, ok := ids[d.ID]; !ok || d.Workspace != tenant {
			t.Errorf("message %s delivered in %s, want its own workspace", d.ID, d.Workspace)
		}
	}
	for id := range ids {
		if got[id] != 1 {
			t.Errorf("message %s delivered %d times after the kill, want once", id, got[id])
		}
		if _, found := read(t, pool, id); found {
			t.Errorf("message %s is still kept after its delivery", id)
		}
	}
	if len(got) != n {
		t.Errorf("delivered %d messages, want %d", len(got), n)
	}
}

// A handler's panic is its delivery's failure, not the process's: retried on its schedule, then failed once the
// schedule is spent, the panic its last error.
func TestAPanicIsAFailureRetriedUntilItsScheduleIsSpent(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	var calls atomic.Int64
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Schedule: []time.Duration{time.Millisecond, time.Millisecond},
		Handler: func(context.Context, outbox.Delivery) error {
			calls.Add(1)
			panic("the handler's bug")
		}})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	box.Wait()
	for range 2 {
		time.Sleep(5 * time.Millisecond)
		if n, err := box.SweepOnce(ctx); err != nil || n != 1 {
			t.Fatalf("the sweep claimed %d (%v), want the retry", n, err)
		}
	}
	r, found := read(t, pool, id)
	if !found || r.state != "failed" || r.attempts != 3 || calls.Load() != 3 || r.lastError == nil ||
		!strings.Contains(*r.lastError, "the handler's bug") {
		t.Fatalf("after %d panics: %+v (%v), want failed on its third attempt, the panic its error", calls.Load(), r,
			found)
	}
}

// A message whose every attempt ended without an outcome (each stopping its process) is failed once its schedule is
// spent, without running its handler again.
func TestAMessageThatNeverSettlesFails(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	k := kind()
	var calls atomic.Int64
	box := outbox.New(pool, schema, outbox.Kind{Name: k, Schedule: []time.Duration{time.Millisecond},
		Handler: func(context.Context, outbox.Delivery) error {
			calls.Add(1)
			return nil
		}})
	var id uuid.UUID
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, err = box.Enqueue(ctx, tx, outbox.Message{Kind: k, Delay: time.Microsecond})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// As two claims that each stopped their process leave it: claimed twice, its last lease run out.
	err = database.AsWorker(ctx, pool, schema, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE outbox_test.outbox SET attempts = 2, lease = uuidv7(),
			leased_until = now() - interval '1 second' WHERE id = $1`, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := box.SweepOnce(ctx); err != nil || n != 1 {
		t.Fatalf("the sweep claimed %d (%v), want 1", n, err)
	}
	r, found := read(t, pool, id)
	if !found || r.state != "failed" || r.payload || calls.Load() != 0 {
		t.Fatalf("message %+v (%v) after %d handler calls, want failed untried", r, found, calls.Load())
	}
}
