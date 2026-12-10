// Package jobs is background work: what a service does outside a request, durably, on whichever machine is free, at
// a pace its database can take (docs/engineering/architecture.md#background-jobs).
//
// Each service keeps its own queue, a jobs table in its own schema (Migrations, applied with the service's), and runs
// its own Runner over it, so a service that moves to a database of its own takes its jobs with it.
//
//   - A job is enqueued in the transaction of the change that needs it (Queue.Enqueue), so it exists exactly when the
//     change commits. Its payload holds IDs alone: the handler reads what it needs, as it is when it runs. A key
//     (Key) keeps one queued or running job per thing (ErrDuplicate); RunAt starts it later.
//   - A runner claims due jobs in batches (FOR UPDATE SKIP LOCKED: machines never wait on, or share, a job), each
//     under a lease it renews every third of its length while the handler works, so the lease bounds only how long a
//     dead machine holds a job, never how long a job may run. A job whose lease ended is claimed again; the attempt
//     that lost it can record nothing (ErrLost). Work runs at least once: a handler must be safe to run again.
//   - A failed attempt is retried with exponential backoff and jitter; the last attempt's failure fails the job, kept
//     7 days for its record (Retention), as does a handler saying it has failed for good (Fail).
//   - A periodic job (Queue.Schedule) runs every period at its own offset within it, a hash of its key (Next), so a
//     hundred thousand due daily spread over the day.
//   - A runner with a Pacer claims nothing while the service's database is busy, and a long job calls Pace between
//     its pages, reading by keyset, so background work yields to requests.
//   - A runner counts its runs by kind and outcome, and reports them with the queue's backlog (Queue.Backlog) in its
//     log every minute.
package jobs

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"math/rand/v2"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations is the queue's table in schema, a service's: applied before the service's own migrations, recorded
// apart from them.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "jobs"}
}

const (
	// Retention is how long a finished job (done, or failed after its last attempt) is kept before it's deleted.
	Retention = 7 * 24 * time.Hour
	// DefaultMaxAttempts is how many times a job is tried, unless enqueued with MaxAttempts.
	DefaultMaxAttempts = 5
)

var (
	// ErrDuplicate is enqueueing a job with a key a queued or running job of its kind already has.
	ErrDuplicate = errors.New("jobs: a job with this key is already queued or running")
	// ErrLost is an attempt whose lease ended and was taken by another claim: it stops, and records nothing.
	ErrLost = errors.New("jobs: the job's lease was lost")
	// ErrStop is a handler's answer that the job is done for good, periodic or not: what it was about is gone.
	ErrStop = errors.New("jobs: stop")
)

// again is a handler's answer that the job is to run again after a while, not counted as a failure.
type again struct{ after time.Duration }

func (a again) Error() string { return fmt.Sprintf("jobs: again in %s", a.after) }

// Again is a handler's answer that runs the job again after d, not counting a failure: for work that isn't done yet,
// such as a check to make again sooner than its period.
func Again(d time.Duration) error { return again{after: d} }

// failed is a handler's answer that the job has failed for good, whatever attempts it has left.
type failed struct{ err error }

func (f failed) Error() string { return f.err.Error() }
func (f failed) Unwrap() error { return f.err }

// Fail is a handler's answer that the job has failed for good, err its last error, however many attempts it has
// left: for work whose own schedule has run out. A one-off is kept failed for its record (Retention), as one whose
// last attempt failed is; a periodic job's turn fails, and it waits for its next.
func Fail(err error) error { return failed{err: err} }

// DB is what a queue reads and writes through: a transaction (to enqueue a job with the change that needs it), or a
// pool.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Queue is a service's jobs, in its schema's jobs table.
type Queue struct {
	schema, table string
}

// NewQueue is the queue in schema, a service's, whose migrations included Migrations(schema).
func NewQueue(schema string) *Queue {
	return &Queue{schema: schema, table: pgx.Identifier{schema, "jobs"}.Sanitize()}
}

// Option is an option of a job being enqueued.
type Option func(*options)

type options struct {
	key         string
	runAt       time.Time
	maxAttempts int
}

// Key makes the job the only queued or running one of its kind with key: enqueueing another is ErrDuplicate.
func Key(key string) Option { return func(o *options) { o.key = key } }

// RunAt starts the job at t rather than as soon as a runner is free.
func RunAt(t time.Time) Option { return func(o *options) { o.runAt = t } }

// MaxAttempts is how many times the job is tried before it fails (DefaultMaxAttempts otherwise); for a periodic job,
// how many times a turn is tried before it waits for the next.
func MaxAttempts(n int) Option { return func(o *options) { o.maxAttempts = n } }

func collect(opts []Option) options {
	o := options{maxAttempts: DefaultMaxAttempts}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Enqueue adds a job of kind to the queue in db, its payload IDs alone, and returns its ID. In a transaction, it exists
// only if the transaction commits; a duplicate key is ErrDuplicate, leaving the transaction usable.
func (q *Queue) Enqueue(ctx context.Context, db DB, kind string, payload any, opts ...Option) (uuid.UUID, error) {
	o := collect(opts)
	raw, err := json.Marshal(payload)
	if err != nil {
		return uuid.UUID{}, err
	}
	var at *time.Time
	if !o.runAt.IsZero() {
		at = &o.runAt
	}
	var id uuid.UUID
	err = db.QueryRow(ctx, `INSERT INTO `+q.table+` (kind, key, payload, max_attempts, run_at)
		VALUES ($1, $2, $3, $4, coalesce($5, now()))
		ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING
		RETURNING id`, kind, nullable(o.key), raw, o.maxAttempts, at).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, ErrDuplicate
	}
	return id, err
}

// Schedule makes the periodic job of kind and key, run every period at the key's own offset within it (Next), its
// payload IDs alone. Already there, it takes the new payload and period, keeping its next turn unless the period
// changed.
func (q *Queue) Schedule(ctx context.Context, db DB, kind, key string, payload any, every time.Duration,
	opts ...Option,
) error {
	if key == "" || every <= 0 {
		return errors.New("jobs: a periodic job needs a key and a period")
	}
	o := collect(opts)
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO `+q.table+` AS j (kind, key, payload, every, max_attempts, run_at)
		VALUES ($1, $2, $3, make_interval(secs => $4), $5, $6)
		ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO UPDATE
		SET payload = excluded.payload, every = excluded.every, max_attempts = excluded.max_attempts,
			run_at = CASE WHEN j.status = 'queued' AND j.every IS DISTINCT FROM excluded.every
				THEN excluded.run_at ELSE j.run_at END`,
		kind, key, raw, every.Seconds(), o.maxAttempts, Next(key, every, time.Now()))
	return err
}

// Ensure makes the periodic job of kind and key, run every period at the key's own offset within it (Next), unless
// one is already queued or running, which it leaves as it is, waiting on nothing: cheap enough to call with every
// change that needs the job to exist (a delivery made, usage recorded), in that change's transaction.
func (q *Queue) Ensure(ctx context.Context, db DB, kind, key string, payload any, every time.Duration,
	opts ...Option,
) error {
	if key == "" || every <= 0 {
		return errors.New("jobs: a periodic job needs a key and a period")
	}
	o := collect(opts)
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO `+q.table+` (kind, key, payload, every, max_attempts, run_at)
		VALUES ($1, $2, $3, make_interval(secs => $4), $5, $6)
		ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING`,
		kind, key, raw, every.Seconds(), o.maxAttempts, Next(key, every, time.Now()))
	return err
}

// Cancel deletes the queued or running job of kind and key, if there is one: a periodic job's schedule ends, and an
// attempt under way can record nothing (ErrLost).
func (q *Queue) Cancel(ctx context.Context, db DB, kind, key string) error {
	_, err := db.Exec(ctx, `DELETE FROM `+q.table+` WHERE kind = $1 AND key = $2 AND status IN ('queued', 'running')`,
		kind, key)
	return err
}

// Keys are the keys of kind's queued and running jobs, in order, up to limit of them after after ("" from the first):
// the things a kind's periodic jobs are kept for, read a page at a time.
func (q *Queue) Keys(ctx context.Context, db DB, kind, after string, limit int) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT key FROM `+q.table+`
		WHERE kind = $1 AND key > $2 AND status IN ('queued', 'running')
		ORDER BY key LIMIT $3`, kind, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Sweep deletes jobs finished longer ago than Retention, a batch at a time, and says how many.
func (q *Queue) Sweep(ctx context.Context, db DB) (int64, error) {
	var total int64
	for {
		tag, err := db.Exec(ctx, `DELETE FROM `+q.table+` WHERE id IN (
			SELECT id FROM `+q.table+` WHERE finished_at < now() - make_interval(secs => $1) LIMIT 5000)`,
			Retention.Seconds())
		total += tag.RowsAffected()
		if err != nil || tag.RowsAffected() < 5000 {
			return total, err
		}
	}
}

// Backlog is how a kind of job stands in a queue.
type Backlog struct {
	Kind    string
	Queued  int64 // waiting, due or not
	Due     int64 // waiting and due
	Running int64
	Failed  int64 // failed after every attempt, kept for their record
	// Oldest is how long the job due longest has waited to start.
	Oldest time.Duration
}

// Backlog is how each kind of job stands in the queue.
func (q *Queue) Backlog(ctx context.Context, db DB) ([]Backlog, error) {
	rows, err := db.Query(ctx, `SELECT kind,
			count(*) FILTER (WHERE status = 'queued'),
			count(*) FILTER (WHERE status = 'queued' AND run_at <= now()),
			count(*) FILTER (WHERE status = 'running'),
			count(*) FILTER (WHERE status = 'failed'),
			coalesce(extract(epoch FROM now() - min(run_at) FILTER (WHERE status = 'queued' AND run_at <= now())), 0)
		FROM `+q.table+` WHERE status <> 'done' GROUP BY kind ORDER BY kind`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Backlog, error) {
		var b Backlog
		var oldest float64
		err := row.Scan(&b.Kind, &b.Queued, &b.Due, &b.Running, &b.Failed, &oldest)
		b.Oldest = time.Duration(oldest * float64(time.Second))
		return b, err
	})
}

// Job is one claimed job, as its handler gets it.
type Job struct {
	ID      uuid.UUID
	Kind    string
	Key     string
	Payload jsontext.Value
	// Attempt is which try this is: 1 the first time.
	Attempt     int
	MaxAttempts int
	// Every is a periodic job's period; zero for a one-off.
	Every time.Duration
	lease uuid.UUID
}

// Last is whether this is the job's last attempt: if it fails, a one-off fails for good.
func (j Job) Last() bool { return j.Attempt >= j.MaxAttempts }

// Decode reads the job's payload into v.
func (j Job) Decode(v any) error { return json.Unmarshal(j.Payload, v) }

// claim leases up to n due jobs of kind for lease, the longest due first: queued and due, or running with their lease
// ended; with only, those whose payload holds one of only's, each JSON. Each claim is an attempt.
func (q *Queue) claim(ctx context.Context, db DB, kind string, n int, lease time.Duration, only []string) ([]Job,
	error) {
	rows, err := db.Query(ctx, `WITH due AS (
			SELECT id FROM `+q.table+`
			WHERE kind = $1 AND status IN ('queued', 'running') AND run_at <= now()
				AND ($4::jsonb[] IS NULL OR payload @> ANY($4::jsonb[]))
			ORDER BY run_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE `+q.table+` j SET status = 'running', lease = uuidv7(), attempts = j.attempts + 1,
			run_at = now() + make_interval(secs => $3)
		FROM due WHERE j.id = due.id
		RETURNING j.id, j.kind, coalesce(j.key, ''), j.payload, j.attempts, j.max_attempts,
			coalesce(extract(epoch FROM j.every), 0)::float8, j.lease`,
		kind, n, lease.Seconds(), only)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) {
		var j Job
		var every float64
		err := row.Scan(&j.ID, &j.Kind, &j.Key, &j.Payload, &j.Attempt, &j.MaxAttempts, &every, &j.lease)
		j.Every = time.Duration(every * float64(time.Second))
		return j, err
	})
}

// held is a write under a job's lease: none written means the lease was lost.
func held(tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() == 0 {
		return ErrLost
	}
	return err
}

// extend renews a running job's lease; ErrLost when another claim has it now, or it was cancelled.
func (q *Queue) extend(ctx context.Context, db DB, j Job, lease time.Duration) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET run_at = now() + make_interval(secs => $3)
		WHERE id = $1 AND lease = $2`, j.ID, j.lease, lease.Seconds()))
}

// complete records a one-off done, or ErrStop's job of either kind.
func (q *Queue) complete(ctx context.Context, db DB, j Job) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET status = 'done', lease = NULL, run_at = now(),
		finished_at = now(), last_error = NULL WHERE id = $1 AND lease = $2`, j.ID, j.lease))
}

// requeue queues the job again at at, its attempts back to none, keeping lastError ("" for none).
func (q *Queue) requeue(ctx context.Context, db DB, j Job, at time.Time, lastError string) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET status = 'queued', lease = NULL, run_at = $3, attempts = 0,
		last_error = $4 WHERE id = $1 AND lease = $2`, j.ID, j.lease, at, nullable(lastError)))
}

// retry queues a failed attempt again at at, its attempts counted.
func (q *Queue) retry(ctx context.Context, db DB, j Job, at time.Time, lastError string) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET status = 'queued', lease = NULL, run_at = $3, last_error = $4
		WHERE id = $1 AND lease = $2`, j.ID, j.lease, at, lastError))
}

// fail records a one-off failed for good.
func (q *Queue) fail(ctx context.Context, db DB, j Job, lastError string) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET status = 'failed', lease = NULL, run_at = now(),
		finished_at = now(), last_error = $3 WHERE id = $1 AND lease = $2`, j.ID, j.lease, lastError))
}

// release hands a job back untried, due at once, its attempt uncounted: the runner is stopping.
func (q *Queue) release(ctx context.Context, db DB, j Job) error {
	return held(db.Exec(ctx, `UPDATE `+q.table+` SET status = 'queued', lease = NULL, run_at = now(),
		attempts = greatest(attempts - 1, 0) WHERE id = $1 AND lease = $2`, j.ID, j.lease))
}

// Next is the first time after after at the key's offset within every: the offset is a hash of the key, so periodic
// jobs of one period spread evenly over it, and each comes at the same point of every period.
func Next(key string, every time.Duration, after time.Time) time.Time {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	period := every.Nanoseconds()
	offset := int64(h.Sum64() % uint64(period)) //nolint:gosec // period is positive, the remainder below it
	now := after.UnixNano()
	// The period's start before now, shifted by the offset, then on until it's after now.
	at := now - ((now-offset)%period+period)%period
	if at <= now {
		at += period
	}
	return time.Unix(0, at)
}

// jitter is d made between four fifths and six fifths of itself, so what happens together doesn't happen again
// together.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // jitter, not a secret
}

// Backoff is the delay before retrying after a job's nth failed attempt: first, doubled each attempt up to most,
// jittered.
func Backoff(first, most time.Duration, n int) time.Duration {
	d := first
	for i := 1; i < n && d < most; i++ {
		d *= 2
	}
	return jitter(min(d, most))
}
