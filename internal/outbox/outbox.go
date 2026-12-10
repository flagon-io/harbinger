// Package outbox delivers a change's side effects: what a service does outside its database because of a change (an
// email, a call to another service), written in the change's own transaction, so it exists exactly when the change
// commits (docs/engineering/events.md#the-outbox).
//
//   - Nothing calls out while a transaction is open, and nothing calls out after a commit without a row saying it must.
//     A message is written with its change (Box.Enqueue), in the service's own schema (Migrations), in the
//     transaction's workspace, or none.
//   - The fast path: the commit's hook (database.OnCommit) hands the message to the process at once, which delivers it
//     in the background, detached from the request's cancellation but keeping its request_id. The request has its
//     answer without waiting on a provider, and the side effect is as prompt as calling out inline.
//   - The sweep (Box.Run), in every replica, delivers what the fast path didn't: a process that stopped, a failure
//     retried on its schedule (Schedule), a message enqueued for later (Message.Delay). It's paced to the database
//     (jobs.Pacer).
//   - Both claim a message under a lease (FOR UPDATE SKIP LOCKED), so replicas never deliver one at once; a handler
//     has Timeout, well inside the lease, which is never renewed: what can take longer is a job (internal/jobs).
//   - At least once, in no promised order: a handler passes Delivery.ID onwards as its idempotency key, so a second
//     delivery changes nothing.
//   - A message past its NotAfter is given up untried (abandoned): never sent late, with a link that no longer works.
//     One with a key is dropped by the transaction that undoes its change (Box.Drop), and replaced by one that enqueues
//     another with the same key.
//   - A delivered message is deleted. A failed or abandoned one has its payload cleared at once and is kept 30 days
//     (Retention) for its kind, key, attempts and last error. A payload may hold what mustn't be kept.
package outbox

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/requestid"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations is the outbox's table in schema, a service's: applied before the service's own migrations, recorded
// apart from them.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "outbox"}
}

const (
	// Timeout bounds a handler's delivery of one message.
	Timeout = 30 * time.Second
	// Lease is how long a claim holds a message: twice Timeout, so it never lapses on one still being delivered.
	Lease = 2 * Timeout
	// Sweep is how often each replica's sweep looks for what's due, jittered a fifth either way.
	Sweep = 5 * time.Second
	// Batch is the most messages a sweep claims at once.
	Batch = 100
	// Concurrency is how many of a sweep's messages are delivered at once.
	Concurrency = 16
	// Retention is how long a failed or abandoned message is kept, its payload cleared, for its record.
	Retention = 30 * 24 * time.Hour
	// fastPath is how many fast-path deliveries a process runs at once: past it, the sweep takes the rest.
	fastPath = 32
)

// Schedule is when a failed delivery is tried again, each after the one before, jittered a fifth either way: after the
// last, the message has failed. A kind may give its own.
var Schedule = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour,
	6 * time.Hour}

// Message is a side effect to deliver once its transaction commits.
type Message struct {
	// Kind is the handler registered for it, dotted, its service's first: identity.mail_send.
	Kind string
	// Key, optional, keeps one pending message per workspace, kind and key: what Drop finds, and what enqueueing
	// another with the same key replaces.
	Key string
	// Payload is marshalled to JSON, and never kept past delivery.
	Payload any
	// Delay, optional, delivers it no sooner than now and Delay.
	Delay time.Duration
	// NotAfter, optional, gives it up untried past it: the link or code it carries has expired.
	NotAfter time.Time
}

// Delivery is a claimed message, handed to its handler.
type Delivery struct {
	// ID is also the idempotency key the handler sends onwards.
	ID   uuid.UUID
	Kind string
	// Workspace is the workspace the message was enqueued in; zero for none.
	Workspace uuid.UUID
	Payload   jsontext.Value
	// Attempt is which try this is: 1 the first time.
	Attempt int
}

// Decode reads the delivery's payload into v.
func (d Delivery) Decode(v any) error { return json.Unmarshal(d.Payload, v) }

// Handler delivers one message within its context's deadline (Timeout). A nil error deletes it; Permanent(err) fails
// it at once; any other error retries it on its kind's schedule.
type Handler func(ctx context.Context, d Delivery) error

// Kind is a kind of message a box delivers, and how.
type Kind struct {
	Name    string
	Handler Handler
	// Schedule is when a failed delivery is tried again: Schedule if unset.
	Schedule []time.Duration
}

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent is a handler's answer that the message can never be delivered: it fails at once, whatever tries it has
// left.
func Permanent(err error) error { return permanent{err: err} }

// Box is a service's outbox: its kinds, the fast path and the sweep.
type Box struct {
	pool   *pgxpool.Pool
	schema string
	table  string
	kinds  map[string]Kind
	names  []string
	log    *slog.Logger
	pacer  *jobs.Pacer
	// Only, when set, has the sweep claim only messages whose payload holds one of these, each as JSON (jsonb's @>):
	// for tests, which share one database side by side. Deployed it's empty, and every message is claimed.
	Only []any

	inflight sync.WaitGroup
	slots    chan struct{}
}

// New returns the outbox in schema, a service's, whose migrations included Migrations(schema), delivering kinds
// through pool, the service's.
func New(pool *pgxpool.Pool, schema string, kinds ...Kind) *Box {
	b := &Box{pool: pool, schema: schema, table: pgx.Identifier{schema, "outbox"}.Sanitize(), kinds: map[string]Kind{},
		log: slog.Default(), slots: make(chan struct{}, fastPath)}
	for _, k := range kinds {
		if k.Name == "" || k.Handler == nil {
			panic("outbox: a kind needs a name and a handler")
		}
		if _, dup := b.kinds[k.Name]; dup {
			panic("outbox: " + k.Name + " is registered twice")
		}
		if len(k.Schedule) == 0 {
			k.Schedule = Schedule
		}
		b.kinds[k.Name] = k
		b.names = append(b.names, k.Name)
	}
	if pool != nil {
		b.pacer = jobs.NewPacer(pool)
	}
	return b
}

// Enqueue records m in tx, in the transaction's workspace (or none), and returns its ID. tx must be one
// internal/database opened (InTx, InTenant, AsUser): its commit hands m to the fast path. Any other is
// database.ErrNoHooks, so no message is written where its fast path can't run. A pending message of the same kind
// with the same key, in the same workspace, is replaced: one already being delivered may still go.
func (b *Box) Enqueue(ctx context.Context, tx pgx.Tx, m Message) (uuid.UUID, error) {
	if _, ok := b.kinds[m.Kind]; !ok {
		return uuid.UUID{}, fmt.Errorf("outbox: no handler for %q in %s", m.Kind, b.schema)
	}
	raw, err := json.Marshal(m.Payload)
	if err != nil {
		return uuid.UUID{}, err
	}
	if string(raw) == "null" {
		raw = []byte("{}")
	}
	id := uuid.NewV7()
	var notAfter *time.Time
	if !m.NotAfter.IsZero() {
		notAfter = &m.NotAfter
	}
	var key *string
	if m.Key != "" {
		key = &m.Key
	}
	// Registered before the write, so a transaction that can't run it writes nothing.
	if m.Delay <= 0 {
		detached := context.WithoutCancel(ctx)
		if err := database.OnCommit(tx, func() { b.dispatch(detached, id) }); err != nil {
			return uuid.UUID{}, err
		}
	} else if err := database.OnCommit(tx, func() {}); err != nil {
		return uuid.UUID{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO `+b.table+` (id, kind, key, payload, due_at, not_after, request_id)
		VALUES ($1, $2, $3, $4, now() + make_interval(secs => $5), $6, $7)
		ON CONFLICT (tenant_id, kind, key) WHERE state = 'pending' AND key IS NOT NULL DO UPDATE
		SET id = excluded.id, payload = excluded.payload, due_at = excluded.due_at, not_after = excluded.not_after,
			request_id = excluded.request_id, attempts = 0, lease = NULL, leased_until = NULL, last_error = NULL,
			created_at = now()`,
		id, m.Kind, key, raw, m.Delay.Seconds(), notAfter, requestid.From(ctx))
	if err != nil {
		return uuid.UUID{}, err
	}
	return id, nil
}

// Drop deletes the pending message of kind with key in tx's workspace (or none), in the transaction that undoes its
// change, and says whether there was one: revoking an invitation drops its email. One already being delivered may
// still go.
func (b *Box) Drop(ctx context.Context, tx pgx.Tx, kind, key string) (bool, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM `+b.table+` WHERE kind = $1 AND key = $2 AND state = 'pending'`, kind, key)
	return tag.RowsAffected() > 0, err
}

// dispatch delivers the message with id in the background, now: the fast path. With every fast-path slot taken, it's
// left for the sweep.
func (b *Box) dispatch(ctx context.Context, id uuid.UUID) {
	select {
	case b.slots <- struct{}{}:
	default:
		return
	}
	b.inflight.Go(func() {
		defer func() { <-b.slots }()
		claimed, err := b.claim(ctx, &id, 1)
		if err != nil {
			b.log.ErrorContext(ctx, "claiming a message", "schema", b.schema, "message_id", id.String(),
				"error", err.Error())
			return
		}
		for _, c := range claimed {
			b.deliver(ctx, c)
		}
	})
}

// Wait returns once every fast-path delivery under way has finished: for shutdown, and for tests.
func (b *Box) Wait() { b.inflight.Wait() }

// claimed is a message claimed under a lease.
type claimed struct {
	Delivery
	lease    uuid.UUID
	notAfter *time.Time
	request  string
}

// claim leases, as the worker, the message with id if it's due, or up to n of what's due, the longest due first,
// each claim an attempt.
func (b *Box) claim(ctx context.Context, id *uuid.UUID, n int) ([]claimed, error) {
	only, err := b.only()
	if err != nil {
		return nil, err
	}
	var out []claimed
	err = database.AsWorker(ctx, b.pool, b.schema, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE `+b.table+` o
			SET lease = uuidv7(), leased_until = now() + make_interval(secs => $4), attempts = o.attempts + 1
			WHERE o.id IN (
				SELECT id FROM `+b.table+`
				WHERE state = 'pending' AND due_at <= now() AND (leased_until IS NULL OR leased_until < now())
					AND kind = ANY($1) AND ($2::uuid IS NULL OR id = $2)
					AND ($5::jsonb[] IS NULL OR payload @> ANY($5::jsonb[]))
				ORDER BY due_at LIMIT $3 FOR UPDATE SKIP LOCKED)
			RETURNING o.id, o.kind, o.tenant_id, o.payload, o.attempts, o.lease, o.not_after, o.request_id`,
			b.names, id, n, Lease.Seconds(), only)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (claimed, error) {
			var c claimed
			var tenant *uuid.UUID
			err := row.Scan(&c.ID, &c.Kind, &tenant, &c.Payload, &c.Attempt, &c.lease, &c.notAfter, &c.request)
			if tenant != nil {
				c.Workspace = *tenant
			}
			return c, err
		})
		return err
	})
	return out, err
}

// only is Only, each as JSON; nil when it's empty.
func (b *Box) only() ([]string, error) {
	if len(b.Only) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(b.Only))
	for _, v := range b.Only {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out = append(out, string(raw))
	}
	return out, nil
}

// deliver hands a claimed message to its handler, within Timeout, and records what came of it under its lease.
func (b *Box) deliver(ctx context.Context, c claimed) {
	if c.request != "" {
		ctx = requestid.With(ctx, c.request)
	}
	attrs := []any{"schema", b.schema, "kind", c.Kind, "message_id", c.ID.String(), "attempt", c.Attempt}
	rec := context.WithoutCancel(ctx)
	if c.notAfter != nil && c.notAfter.Before(time.Now()) {
		b.log.WarnContext(ctx, "a message was given up untried: past its time", attrs...)
		b.settle(rec, c, "abandoned", "past its time: given up untried")
		return
	}
	k := b.kinds[c.Kind]
	if c.Attempt > len(k.Schedule)+1 {
		// Claimed again and again as its lease ended, never settling: whatever it does stops its process.
		b.log.ErrorContext(ctx, "a message failed: its attempts ran out, each ending without an outcome", attrs...)
		b.settle(rec, c, "failed", "its attempts ran out, each ending without an outcome")
		return
	}
	run, cancel := context.WithTimeout(ctx, Timeout)
	err := safely(run, k.Handler, c.Delivery)
	cancel()
	if err == nil {
		if err := b.held(rec, `DELETE FROM `+b.table+` WHERE id = $1 AND lease = $2`, c.ID, c.lease); err != nil {
			b.log.ErrorContext(ctx, "recording a message delivered", append(attrs, "error", err.Error())...)
		}
		return
	}
	msg := err.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	b.log.WarnContext(ctx, "delivering a message failed", append(attrs, "error", msg)...)
	var p permanent
	if errors.As(err, &p) || c.Attempt > len(k.Schedule) {
		b.settle(rec, c, "failed", msg)
		return
	}
	wait := jitter(k.Schedule[c.Attempt-1])
	if err := b.held(rec, `UPDATE `+b.table+` SET lease = NULL, leased_until = NULL,
			due_at = now() + make_interval(secs => $3), last_error = $4 WHERE id = $1 AND lease = $2`,
		c.ID, c.lease, wait.Seconds(), msg); err != nil {
		b.log.ErrorContext(ctx, "recording a message to retry", append(attrs, "error", err.Error())...)
	}
}

// settle gives a claimed message up, failed or abandoned, its payload cleared and why kept.
func (b *Box) settle(ctx context.Context, c claimed, state, why string) {
	err := b.held(ctx, `UPDATE `+b.table+` SET state = $3, payload = NULL, lease = NULL, leased_until = NULL,
		settled_at = now(), last_error = $4 WHERE id = $1 AND lease = $2`, c.ID, c.lease, state, why)
	if err != nil {
		b.log.ErrorContext(ctx, "recording a message given up", "schema", b.schema, "kind", c.Kind,
			"message_id", c.ID.String(), "error", err.Error())
	}
}

// errLost is an outcome written after the message's lease was taken by another claim: nothing was recorded.
var errLost = errors.New("outbox: the message's lease was lost")

// held runs a write under a message's lease, as the worker: none written means the lease was lost.
func (b *Box) held(ctx context.Context, sql string, args ...any) error {
	return database.AsWorker(ctx, b.pool, b.schema, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return errLost
		}
		return err
	})
}

// safely runs h, a panic its failure rather than the process's.
func safely(ctx context.Context, h Handler, d Delivery) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("outbox: the handler panicked: %v", p)
		}
	}()
	return h(ctx, d)
}

// SweepOnce claims what's due, up to Batch, delivers it, Concurrency at a time, and says how many it claimed: one
// pass of the sweep, and for tests.
func (b *Box) SweepOnce(ctx context.Context) (int, error) {
	batch, err := b.claim(ctx, nil, Batch)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, Concurrency)
	for _, c := range batch {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			b.deliver(context.WithoutCancel(ctx), c)
		})
	}
	wg.Wait()
	return len(batch), nil
}

// Purge deletes failed and abandoned messages kept longer than Retention, a batch at a time, and says how many.
func (b *Box) Purge(ctx context.Context) (int64, error) {
	var total int64
	for {
		var n int64
		err := database.AsWorker(ctx, b.pool, b.schema, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `DELETE FROM `+b.table+` WHERE id IN (
				SELECT id FROM `+b.table+` WHERE state <> 'pending' AND settled_at < now() - make_interval(secs => $1)
				LIMIT 5000)`, Retention.Seconds())
			n = tag.RowsAffected()
			return err
		})
		total += n
		if err != nil || n < 5000 {
			return total, err
		}
	}
}

// Run sweeps until ctx ends, every Sweep, jittered, and at once again after a full batch, paced to the service's
// database; it deletes what's past Retention hourly. Then it waits for the fast path's deliveries under way.
func (b *Box) Run(ctx context.Context) error {
	defer b.Wait()
	purged := time.Now()
	for b.pacer.Wait(ctx) == nil {
		n, err := b.SweepOnce(ctx)
		if err != nil && ctx.Err() == nil {
			b.log.ErrorContext(ctx, "sweeping the outbox", "schema", b.schema, "error", err.Error())
		}
		if time.Since(purged) > time.Hour {
			purged = time.Now()
			if n, err := b.Purge(ctx); err != nil && ctx.Err() == nil {
				b.log.ErrorContext(ctx, "deleting old messages", "schema", b.schema, "error", err.Error())
			} else if n > 0 {
				b.log.InfoContext(ctx, "deleted old messages", "schema", b.schema, "messages", n)
			}
		}
		if n == Batch {
			continue
		}
		t := time.NewTimer(jitter(Sweep))
		select {
		case <-ctx.Done():
			t.Stop()
		case <-t.C:
		}
	}
	return nil
}

// Backlog is how a kind of message stands in an outbox.
type Backlog struct {
	Kind      string
	Pending   int64
	Failed    int64
	Abandoned int64
	// Oldest is how long the message due longest has waited.
	Oldest time.Duration
}

// Backlog is how each kind of message stands, as the worker: for the log line and `harbinger outbox`.
func (b *Box) Backlog(ctx context.Context) ([]Backlog, error) {
	var out []Backlog
	err := database.AsWorker(ctx, b.pool, b.schema, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT kind,
				count(*) FILTER (WHERE state = 'pending'),
				count(*) FILTER (WHERE state = 'failed'),
				count(*) FILTER (WHERE state = 'abandoned'),
				coalesce(extract(epoch FROM now() - min(due_at) FILTER (WHERE state = 'pending' AND due_at <= now())), 0)
			FROM `+b.table+` GROUP BY kind ORDER BY kind`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Backlog, error) {
			var bl Backlog
			var oldest float64
			err := row.Scan(&bl.Kind, &bl.Pending, &bl.Failed, &bl.Abandoned, &oldest)
			bl.Oldest = time.Duration(oldest * float64(time.Second))
			return bl, err
		})
		return err
	})
	return out, err
}

// jitter is d made between four fifths and six fifths of itself.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // jitter, not a secret
}
