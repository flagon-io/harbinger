package events

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
)

const (
	// Retention is how long the log keeps an event: a follower further behind than this rebuilds from the producer's
	// state. An event is kept its relay's day and the Retention days after it, so at least Retention, and up to a day
	// more.
	Retention = 7 * 24 * time.Hour
	// Ring is how many daily partitions the log has, made by its migrations: one for each day Retention keeps, and
	// today's. The partition today writes to last held the day Ring days ago, past retention, so the sweep before the
	// day's first write empties it, and a partition only ever holds one day. Each partition is a table and two indexes
	// in every producer's schema, which every read of the log plans across: no more than retention needs.
	Ring = 8
	// RelayEvery is how soon the relay looks again for committed events after a look that moved some, when no commit
	// in its process woke it, jittered a fifth either way. Each look in a row that moves none waits twice as long as
	// the last, up to RelayIdle: a commit in its own process wakes it at once, so only a process that records without
	// relaying (a command, another replica) waits for the look. A relay a service, each looking twice a second, kept a
	// small database busy doing nothing.
	RelayEvery = 500 * time.Millisecond
	// RelayIdle is the longest the relay waits between looks while nothing is committed.
	RelayIdle = 5 * time.Second
	// RelayBatch is the most events one relay transaction moves.
	RelayBatch = 1000
	// ReadLimit is the most events one read returns, and readBytes about the most bytes of them.
	ReadLimit = 500
	readBytes = 512 << 10
	// MaxWait is the longest a read waits for an event, with no transaction open while it does.
	MaxWait = 20 * time.Second
	// recheck is how often a waiting read looks again, when nothing in its process says the log moved and no listener
	// hears the log (Listen).
	recheck = time.Second
	// heardRecheck is recheck while a listener hears the log: it wakes the read as any process relays, so the look is
	// only a safety net. Every follower waits like this, a few dozen in one process, so a look a second each kept a
	// small database busy doing nothing.
	heardRecheck = 5 * time.Second
)

// The ring holds every day Retention keeps and today's: this fails to compile when it doesn't.
const _ = uint(Ring - retentionDays - 1)

// retentionDays is how many days before today the log keeps.
const retentionDays = int(Retention / (24 * time.Hour))

// ErrGone is a read from behind the horizon: events after it have been emptied past retention, so reading on would
// skip them. The follower halts until it's rebuilt.
var ErrGone = errors.New("events: behind the log's horizon")

// Log is a service's events: its declared types, the relay moving its event outbox into its log, and the log read.
type Log struct {
	pool     *pgxpool.Pool
	schema   string
	outbox   string
	versions string
	events   string
	head     string
	horizon  string
	// emptyPartition is the schema's function that empties one of the ring's partitions (TRUNCATE).
	emptyPartition string
	types          map[string]*Declaration
	log            *slog.Logger

	wakeup chan struct{}
	// moved is closed, and replaced, each time the relay moves events: what a waiting read waits on.
	mu    sync.Mutex
	moved chan struct{}
	// listeners is how many listeners hear the log now (Listen): while one does, a waiting read rechecks rarely.
	listeners atomic.Int32
	// swept is when the relay last emptied what's past retention.
	swept time.Time
	// stopped is closed once Run returns, so reads waiting on the log answer at once: a replica shutting down never
	// holds a follower's long poll.
	stopped chan struct{}
	stop    sync.Once
}

// NewLog returns the log in schema, a service's, whose migrations included Migrations(schema): the events it records,
// of types alone, through pool, the service's. The schema is also the events' source, as followers name it.
func NewLog(pool *pgxpool.Pool, schema string, types ...Declaration) *Log {
	id := func(table string) string { return pgx.Identifier{schema, table}.Sanitize() }
	l := &Log{pool: pool, schema: schema, outbox: id("event_outbox"), versions: id("event_subject_versions"),
		events: id("events"), head: id("event_head"), horizon: id("event_horizon"), emptyPartition: id("empty_event_partition"), types: map[string]*Declaration{},
		log: slog.Default(), wakeup: make(chan struct{}, 1), moved: make(chan struct{}),
		stopped: make(chan struct{})}
	for _, t := range types {
		if err := t.check(); err != nil {
			panic(err)
		}
		if l.types[t.key()] != nil {
			panic("events: " + t.key() + " is declared twice")
		}
		l.types[t.key()] = &t
	}
	return l
}

// Name is the log's, as followers and the envelope's source name it: its service's.
func (l *Log) Name() string { return l.schema }

// Types are the types the log records.
func (l *Log) Types() []Declaration {
	out := make([]Declaration, 0, len(l.types))
	for _, t := range l.types {
		out = append(out, *t)
	}
	return out
}

// wake has the relay look now: a commit recorded an event.
func (l *Log) wake() {
	select {
	case l.wakeup <- struct{}{}:
	default:
	}
}

// changed is closed the next time the relay moves events.
func (l *Log) changed() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.moved
}

// recheck is how long a waiting read goes between looks: rarely while a listener hears the log, else recheck.
func (l *Log) recheck() time.Duration {
	if l.listeners.Load() > 0 {
		return heardRecheck
	}
	return recheck
}

// announce tells waiting reads the log moved.
func (l *Log) announce() {
	l.mu.Lock()
	defer l.mu.Unlock()
	close(l.moved)
	l.moved = make(chan struct{})
}

// Run relays until ctx ends: every RelayEvery, backing off to RelayIdle while nothing moves, jittered, at once when a
// commit in this process recorded an event, and at once again after a full batch. Once a day, and whenever the day turns, it first empties the log's partitions
// past Retention.
func (l *Log) Run(ctx context.Context) error {
	defer l.stop.Do(func() { close(l.stopped) })
	wait := RelayEvery
	for ctx.Err() == nil {
		n, err := l.RelayOnce(ctx)
		if err != nil && ctx.Err() == nil {
			l.log.ErrorContext(ctx, "relaying events", "producer", l.schema, "error", err.Error())
		}
		if n == RelayBatch {
			continue
		}
		wait = relayWait(wait, n > 0)
		t := time.NewTimer(jitter(wait))
		select {
		case <-ctx.Done():
		case <-l.wakeup:
			wait = RelayEvery
		case <-t.C:
		}
		t.Stop()
	}
	return nil
}

// relayWait is how long the relay waits before its next look, having waited last and moved events or not.
func relayWait(last time.Duration, moved bool) time.Duration {
	if moved {
		return RelayEvery
	}
	return max(RelayEvery, min(last*2, RelayIdle))
}

// relayLock is the advisory lock one replica relays a service's events under, for its transaction alone.
func (l *Log) relayLock() string { return l.schema + ".events.relay" }

// RelayOnce moves up to RelayBatch committed events from the event outbox into the log, as the worker, numbering
// them after the head in the order they were recorded, and says how many it moved: none while another replica
// relays. When the day has turned since it last looked, or a day has passed, it first empties the partitions past
// Retention, recording the newest position each held as the horizon.
func (l *Log) RelayOnce(ctx context.Context) (int, error) {
	moved := 0
	var head int64
	swept := false
	err := database.AsWorker(ctx, l.pool, l.schema, func(tx pgx.Tx) error {
		var mine bool
		var day int
		err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0)),
			floor(extract(epoch FROM now()) / 86400)::int`, l.relayLock()).Scan(&mine, &day)
		if err != nil || !mine {
			return err
		}
		if l.dueToSweep(day) {
			if err := l.sweep(ctx, tx, day); err != nil {
				return err
			}
			swept = true
		}
		rows, err := tx.Query(ctx, `WITH head AS (SELECT position FROM `+l.head+` FOR UPDATE),
			moved AS (
				DELETE FROM `+l.outbox+` WHERE seq IN (SELECT seq FROM `+l.outbox+` ORDER BY seq LIMIT $1)
				RETURNING *
			),
			numbered AS (SELECT moved.*, (SELECT position FROM head) + row_number() OVER (ORDER BY seq) AS position
				FROM moved)
			INSERT INTO `+l.events+` (position, day, ring, tenant_id, id, type, version, subject, subject_id,
				subject_version, subjects, actor, data, occurred_at, request_id, traceparent)
			SELECT position, $2, $2 % `+fmt.Sprint(Ring)+`, tenant_id, id, type, version, subject, subject_id,
				subject_version, subjects, actor, data, occurred_at, request_id, traceparent
			FROM numbered
			RETURNING position`, RelayBatch, day)
		if err != nil {
			return err
		}
		positions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil || len(positions) == 0 {
			return err
		}
		moved = len(positions)
		for _, p := range positions {
			head = max(head, p)
		}
		if _, err := tx.Exec(ctx, `UPDATE `+l.head+` SET position = $1`, head); err != nil {
			return err
		}
		// Once per batch, by the relay alone: a notification queues every notifying transaction behind one lock.
		_, err = tx.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel(l.schema), fmt.Sprint(head))
		return err
	})
	if err != nil {
		return 0, err
	}
	if swept {
		// Only once it's committed: a sweep rolled back with its batch empties nothing, so the next batch sweeps again
		// before it writes to the day's partition.
		l.mu.Lock()
		l.swept = time.Now()
		l.mu.Unlock()
	}
	if moved > 0 {
		l.announce()
	}
	return moved, nil
}

// Pending is how many committed events wait to be relayed, and how long the oldest has: the relay's lag.
func (l *Log) Pending(ctx context.Context) (int64, time.Duration, error) {
	var n int64
	var oldest float64
	err := database.AsWorker(ctx, l.pool, l.schema, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*), coalesce(extract(epoch FROM now() - min(occurred_at)), 0)
			FROM `+l.outbox).Scan(&n, &oldest)
	})
	return n, time.Duration(oldest * float64(time.Second)), err
}

// Settle relays until no committed event waits: a relay that finds another replica relaying moves nothing, and that
// one may stop before it reaches what was just committed. For tests and tools, which read what a change recorded as
// soon as it's done.
func (l *Log) Settle(ctx context.Context) error {
	for {
		if _, err := l.RelayOnce(ctx); err != nil {
			return err
		}
		n, _, err := l.Pending(ctx)
		if err != nil || n == 0 {
			return err
		}
		t := time.NewTimer(5 * time.Millisecond)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// Channel is the notification channel a service's relay tells of each batch on, its new head as the payload.
func Channel(schema string) string { return schema + "_events" }

// dueToSweep is whether the relay empties what's past retention before this batch: the first time, when the day has
// turned, and hourly.
func (l *Log) dueToSweep(day int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	last := l.swept
	return last.IsZero() || int(last.Unix()/86400) != day || time.Since(last) > time.Hour
}

// sweep empties, in the relay's transaction, each partition whose newest event is past retention: the day the
// partition is about to be written again is always one of them, so a partition only ever holds one day. The newest
// position emptied becomes the horizon. A partition a slow reader holds isn't waited on past 2 seconds: the relay's
// transaction fails, and the next one tries again before it writes there.
func (l *Log) sweep(ctx context.Context, tx pgx.Tx, day int) error {
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '2s'`); err != nil {
		return err
	}
	// The ring holds the days retention keeps and today's, so the partition today writes to, if it holds anything but
	// today, holds a day past it.
	oldest := day - retentionDays
	var horizon int64
	for r := range Ring {
		part := pgx.Identifier{l.schema, fmt.Sprintf("events_%02d", r)}.Sanitize()
		var newestDay int
		var newest int64
		err := tx.QueryRow(ctx, `SELECT day, position FROM `+part+` ORDER BY position DESC LIMIT 1`).
			Scan(&newestDay, &newest)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if newestDay >= oldest {
			continue
		}
		// TRUNCATE, through the schema's function: the app role is granted nothing to empty a table with.
		if _, err := tx.Exec(ctx, `SELECT `+l.emptyPartition+`($1)`, r); err != nil {
			return fmt.Errorf("emptying %s past retention: %w", part, err)
		}
		horizon = max(horizon, newest)
	}
	if horizon > 0 {
		if _, err := tx.Exec(ctx, `UPDATE `+l.horizon+` SET position = greatest(position, $1), swept_at = now()`,
			horizon); err != nil {
			return err
		}
		l.log.InfoContext(ctx, "emptied the log past retention", "producer", l.schema, "horizon", horizon)
	}
	return nil
}

// Filter is what a read wants of the log.
type Filter struct {
	// Types are the types it wants, by name: nothing else is read. None is every type.
	Types []string
	// Partition, of Partitions, is the share of workspaces it follows, by a hash of each workspace's ID; Partitions 0
	// or 1 is all of them.
	Partition  int
	Partitions int
}

// Batch is what a read returns.
type Batch struct {
	// Events are those after the read's position, in the log's order.
	Events []Event
	// Through is the position the read covered: every event the filter wants up to it is in Events, so a follower
	// may move its cursor here even when Events is empty.
	Through Position
	// Head is the newest position in the log, what lag is measured against; Horizon the newest one emptied.
	Head    Position
	Horizon Position
}

// Read returns up to limit events the filter wants after from, waiting up to wait for one, with no transaction open
// while it does: ErrGone when from is behind the horizon.
func (l *Log) Read(ctx context.Context, from Position, f Filter, limit int, wait time.Duration) (Batch, error) {
	limit = min(max(limit, 1), ReadLimit)
	wait = min(max(wait, 0), MaxWait)
	deadline := time.Now().Add(wait)
	for {
		changed := l.changed()
		b, err := l.read(ctx, from, f, limit)
		if err != nil || len(b.Events) > 0 || !time.Now().Before(deadline) {
			return b, err
		}
		t := time.NewTimer(min(l.recheck(), time.Until(deadline)))
		select {
		case <-ctx.Done():
			t.Stop()
			return b, nil
		case <-l.stopped:
			t.Stop()
			return b, nil
		case <-changed:
		case <-t.C:
		}
		t.Stop()
	}
}

// read is one look at the log, as the worker, in one statement, so the head and the events agree.
func (l *Log) read(ctx context.Context, from Position, f Filter, limit int) (Batch, error) {
	var b Batch
	types := f.Types
	if types == nil {
		types = []string{}
	}
	partitions := max(f.Partitions, 1)
	cut := false
	err := database.AsWorker(ctx, l.pool, l.schema, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT h.position, z.position FROM `+l.head+` h, `+l.horizon+` z`).
			Scan(&b.Head, &b.Horizon); err != nil {
			return err
		}
		if from < b.Horizon {
			return ErrGone
		}
		rows, err := tx.Query(ctx, `SELECT position, tenant_id, id, type, version, subject, subject_id,
				subject_version, subjects, actor, data, occurred_at, request_id, coalesce(traceparent, '')
			FROM `+l.events+`
			WHERE position > $1 AND position <= $2
			  AND (cardinality($3::text[]) = 0 OR type = ANY($3))
			  AND ($5 = 1 OR (hashtext(coalesce(tenant_id::text, '')) & 2147483647) % $5 = $4)
			ORDER BY position LIMIT $6`, from, b.Head, types, f.Partition, partitions, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		size := 0
		for rows.Next() && !cut {
			var e Event
			var tenant *uuid.UUID
			var subjects, actor []byte
			var data []byte
			if err := rows.Scan(&e.Position, &tenant, &e.ID, &e.Type, &e.Version, &e.Subject, &e.SubjectID,
				&e.SubjectVersion, &subjects, &actor, &data, &e.OccurredAt, &e.RequestID, &e.Traceparent); err != nil {
				return err
			}
			if tenant != nil {
				e.Workspace = *tenant
			}
			e.Source = l.schema
			e.OccurredAt = e.OccurredAt.UTC()
			e.Data = jsontext.Value(data)
			if err := json.Unmarshal(subjects, &e.Subjects); err != nil {
				return err
			}
			var a storedActor
			if err := json.Unmarshal(actor, &a); err != nil {
				return err
			}
			e.Actor = a.actor()
			size += len(data) + 512
			b.Events = append(b.Events, e)
			cut = size > readBytes
		}
		return rows.Err()
	})
	if err != nil {
		return Batch{}, err
	}
	b.Through = b.Head
	if n := len(b.Events); n == limit || cut {
		b.Through = b.Events[n-1].Position
	}
	return b, nil
}

// jitter is d made between four fifths and six fifths of itself.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // jitter, not a secret
}
