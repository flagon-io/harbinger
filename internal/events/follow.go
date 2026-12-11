package events

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
)

const (
	// Lease is how long a replica holds a subscription's partition without renewing it: renewed with every batch, so
	// one that stops is taken over within a lease.
	Lease = 30 * time.Second
	// ClaimEvery is how often a replica tries a partition it doesn't hold, jittered a fifth either way.
	ClaimEvery = 10 * time.Second
	// BatchWait is how long a read waits for an event: well inside the lease, which the next batch renews.
	BatchWait = 20 * time.Second
	// BatchTime is the longest a batch's transaction runs before it's cut: what's applied commits with the cursor at
	// the last of it, and the rest is the next batch's.
	BatchTime = 3 * time.Second
	// Tries is how many times an event a handler fails on is tried before it's parked or halts its subscription.
	Tries = 10
	// firstRetry and lastRetry bound the wait between tries: doubling from the first, at most the last.
	firstRetry = time.Second
	lastRetry  = 5 * time.Minute
)

// Handler applies one event in tx, its subscription's transaction in the follower's own database, already in e's
// workspace (app.tenant_id is set to it, or unset for none). Whatever it writes commits with the cursor's advance, or
// not at all. It never calls out: it writes rows, and enqueues side effects (internal/outbox) or jobs in tx. It's
// idempotent: a replay applies events again on purpose, so it writes under a key it chooses or keeps state only when
// e.SubjectVersion is newer than what it holds.
type Handler func(ctx context.Context, tx pgx.Tx, e Event) error

// Poison is what a subscription does with an event its handler keeps failing on.
type Poison int

const (
	// Park sets it aside in the dead letters, with its error, and goes on: an operator replays or discards it.
	Park Poison = iota
	// Halt stops the subscription at it, in order, until it's reset: for a follower whose state is wrong with a gap.
	Halt
)

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks a handler's error as one no retry will cure: the event is parked or halts its subscription at once.
func Permanent(err error) error { return permanent{err: err} }

// Start is where a new subscription starts.
type Start struct {
	backfill  func(ctx context.Context) error
	fromStart bool
}

// FromHead starts a new subscription at the producer's head: it hears what happens from now. The default.
var FromHead = Start{}

// FromStart starts a new subscription at the oldest event the producer's log still holds (its horizon): for a read
// model built from what the log has, such as reporting's, which wants what happened before it was deployed as far
// back as the log keeps it.
var FromStart = Start{fromStart: true}

// Backfill starts a new subscription from the producer's current state: the runner reads the head, then calls fn,
// which pages through the producer's state through its client and writes it under each subject's version, then
// follows from the head it read. An event arriving meanwhile is applied again, harmlessly older or newer by
// subject_version. A rebuild (Follower.Reset) runs it again.
func Backfill(fn func(ctx context.Context) error) Start { return Start{backfill: fn} }

// Subscription is a follower's interest in one producer's log.
type Subscription struct {
	// Name is the follower's name for it, unique in its service: webhooks.deliveries.
	Name string
	// Source is the producer's log, from its client: tenantsclient.Events().
	Source Source
	// Types are the types and versions it handles. Nothing else is read; an event of one of these names in a version
	// not here halts it, until it's deployed knowing the version, when it resumes on its own.
	Types []Declaration
	// Handle applies each event.
	Handle Handler
	// OnPoison is what it does with an event Handle keeps failing on: Park, the default, or Halt.
	OnPoison Poison
	// Partitions is how many shares of the workspaces it follows apart, each with its own cursor and lease, in order
	// within each and none between: 1 unless one can't keep up. Changing it is a rebuild.
	Partitions int
	// Start is where it starts: FromHead, the default, or Backfill.
	Start Start
	// Rebuild, when set, empties what the subscription keeps, in the transaction that resets its cursor for a rebuild.
	Rebuild func(ctx context.Context, tx pgx.Tx) error
}

func (s Subscription) names() []string {
	var out []string
	for _, t := range s.Types {
		if !slices.Contains(out, t.Name) {
			out = append(out, t.Name)
		}
	}
	return out
}

func (s Subscription) knows(e Event) bool {
	return slices.ContainsFunc(s.Types, func(t Declaration) bool { return t.Name == e.Type && t.Version == e.Version })
}

func (s Subscription) partitions() int { return max(s.Partitions, 1) }

// Follower runs a service's subscriptions, in its schema, through its pool, on whichever replica holds each
// partition's lease.
type Follower struct {
	pool   *pgxpool.Pool
	schema string
	subs   map[string]Subscription
	order  []string
	cursor string
	dead   string
	me     string
	log    *slog.Logger
}

// NewFollower returns the follower of subs in schema, a service's, whose migrations include FollowerMigrations(schema).
func NewFollower(pool *pgxpool.Pool, schema string, subs ...Subscription) *Follower {
	id := func(table string) string { return pgx.Identifier{schema, table}.Sanitize() }
	f := &Follower{pool: pool, schema: schema, subs: map[string]Subscription{}, cursor: id("event_subscriptions"),
		dead: id("event_dead_letters"), me: machine(), log: slog.Default()}
	for _, s := range subs {
		switch {
		case !subjectPattern.MatchString(strings.ReplaceAll(s.Name, ".", "_")):
			panic("events: a subscription's name is lowercase: " + s.Name)
		case s.Source == nil || s.Handle == nil || len(s.Types) == 0:
			panic("events: " + s.Name + " needs a source, a handler and its types")
		case f.subs[s.Name].Name != "":
			panic("events: " + s.Name + " is subscribed twice")
		case s.Partitions < 0 || s.Partitions > 64:
			panic("events: " + s.Name + "'s partitions are 1 to 64")
		}
		for _, t := range s.Types {
			if err := t.check(); err != nil {
				panic(err)
			}
		}
		f.subs[s.Name] = s
		f.order = append(f.order, s.Name)
	}
	return f
}

// machine names this process to the leases it holds: its host, process and a random part.
func machine() string {
	host, _ := os.Hostname()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s/%d/%s", host, os.Getpid(), hex.EncodeToString(b))
}

// Subscriptions are the follower's, by name.
func (f *Follower) Subscriptions() []Subscription {
	out := make([]Subscription, 0, len(f.order))
	for _, name := range f.order {
		out = append(out, f.subs[name])
	}
	return out
}

// Run follows every subscription's partitions until ctx ends, each on whichever replica holds its lease, and lets
// go of what this one holds as it stops.
func (f *Follower) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for _, name := range f.order {
		s := f.subs[name]
		for p := range s.partitions() {
			wg.Go(func() { f.follow(ctx, s, p) })
		}
	}
	wg.Wait()
	release := context.WithoutCancel(ctx)
	release, cancel := context.WithTimeout(release, 5*time.Second)
	defer cancel()
	if _, err := f.pool.Exec(release, `UPDATE `+f.cursor+` SET leased_by = NULL, leased_until = NULL
		WHERE leased_by = $1`, f.me); err != nil {
		f.log.ErrorContext(ctx, "letting go of subscriptions", "schema", f.schema, "error", err.Error())
	}
	return nil
}

// follow claims a partition whenever it can, and follows it while it holds it.
func (f *Follower) follow(ctx context.Context, s Subscription, p int) {
	attrs := []any{"schema", f.schema, "subscription", s.Name, "partition", p}
	for ctx.Err() == nil {
		pos, held, err := f.claim(ctx, s, p)
		if err != nil && ctx.Err() == nil {
			f.log.ErrorContext(ctx, "claiming a subscription", append(attrs, "error", err.Error())...)
		}
		if err == nil && held {
			if err := f.hold(ctx, s, p, pos); err != nil && ctx.Err() == nil {
				f.log.ErrorContext(ctx, "following a subscription", append(attrs, "error", err.Error())...)
			}
			continue
		}
		pause(ctx, jitter(ClaimEvery))
	}
}

// pause waits d, or until ctx ends.
func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// claim makes the partition's cursor if it has none (at the producer's head, or starting a backfill there), and
// takes its lease if no one holds it: its position, and whether this replica holds it and it's running.
func (f *Follower) claim(ctx context.Context, s Subscription, p int) (Position, bool, error) {
	var exists bool
	if err := f.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+f.cursor+` WHERE name = $1 AND partition = $2)`,
		s.Name, p).Scan(&exists); err != nil {
		return 0, false, err
	}
	if !exists {
		head, err := Head(ctx, s.Source)
		if s.Start.fromStart && err == nil {
			head, err = horizon(ctx, s.Source)
		}
		if err != nil {
			return 0, false, err
		}
		state := "running"
		if s.Start.backfill != nil {
			state = "starting"
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO `+f.cursor+` (name, partition, source, position, state)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, s.Name, p, s.Source.Name(), head, state); err != nil {
			return 0, false, err
		}
	}
	var pos Position
	var state string
	var reason *string
	err := f.pool.QueryRow(ctx, `UPDATE `+f.cursor+` SET leased_by = $3, leased_until = now() + make_interval(secs => $4)
		WHERE name = $1 AND partition = $2 AND (leased_by IS NULL OR leased_until < now() OR leased_by = $3)
		RETURNING position, state, halted_reason`, s.Name, p, f.me, Lease.Seconds()).Scan(&pos, &state, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	switch state {
	case "starting":
		// Backfill from the producer's state, then follow from the head read before it began.
		if err := s.Start.backfill(ctx); err != nil {
			return 0, false, fmt.Errorf("backfilling: %w", err)
		}
		if _, err := f.pool.Exec(ctx, `UPDATE `+f.cursor+` SET state = 'running', updated_at = now()
			WHERE name = $1 AND partition = $2 AND leased_by = $3 AND state = 'starting'`, s.Name, p, f.me); err != nil {
			return 0, false, err
		}
	case "halted":
		// Halted on a version it didn't know: resumed once it's deployed knowing it. Anything else waits for a reset.
		if reason == nil || !f.knowsNow(s, *reason) {
			return pos, false, nil
		}
		if _, err := f.pool.Exec(ctx, `UPDATE `+f.cursor+` SET state = 'running', halted_reason = NULL,
			updated_at = now() WHERE name = $1 AND partition = $2 AND leased_by = $3 AND state = 'halted'`,
			s.Name, p, f.me); err != nil {
			return 0, false, err
		}
		f.log.InfoContext(ctx, "a subscription resumed, knowing the version it halted on", "schema", f.schema,
			"subscription", s.Name, "partition", p)
	}
	return pos, true, nil
}

// unknownVersion is how a halt on a version the subscription didn't know is recorded: what claim resumes from.
const unknownVersion = "unknown version: "

func (f *Follower) knowsNow(s Subscription, reason string) bool {
	key, ok := strings.CutPrefix(reason, unknownVersion)
	if !ok {
		return false
	}
	return slices.ContainsFunc(s.Types, func(t Declaration) bool { return t.key() == key })
}

// errLost is a write to a cursor this replica no longer holds, or that moved: nothing it did in that transaction
// stands.
var errLost = errors.New("events: the subscription's lease was lost, or its cursor moved")

// hold follows a partition while this replica holds it: reads after its cursor, applies each batch, and returns once
// the lease is lost, the partition halts, or ctx ends.
func (f *Follower) hold(ctx context.Context, s Subscription, p int, pos Position) error {
	names := s.names()
	for ctx.Err() == nil {
		if err := f.renew(ctx, s, p, pos); err != nil {
			if errors.Is(err, errLost) {
				return nil // another replica holds it now, or an operator moved it: claimed again in turn
			}
			return err
		}
		b, err := s.Source.Read(ctx, pos, Filter{Types: names, Partition: p, Partitions: s.partitions()}, ReadLimit,
			BatchWait)
		if errors.Is(err, ErrGone) {
			return f.halt(ctx, s, p, pos, "behind the producer's horizon: rebuild it")
		}
		if err != nil {
			if ctx.Err() == nil {
				f.log.WarnContext(ctx, "reading a producer's log", "schema", f.schema, "subscription", s.Name,
					"producer", s.Source.Name(), "error", err.Error())
				pause(ctx, jitter(time.Second))
			}
			continue
		}
		if pos, err = f.apply(ctx, s, p, pos, b); err != nil {
			if errors.Is(err, errLost) || errors.Is(err, errHalted) {
				return nil
			}
			return err
		}
	}
	return nil
}

// renew extends the lease, as long as this replica holds it and the cursor is where it left it.
func (f *Follower) renew(ctx context.Context, s Subscription, p int, pos Position) error {
	tag, err := f.pool.Exec(ctx, `UPDATE `+f.cursor+` SET leased_until = now() + make_interval(secs => $5)
		WHERE name = $1 AND partition = $2 AND leased_by = $3 AND position = $4 AND state = 'running'`,
		s.Name, p, f.me, pos, Lease.Seconds())
	if err == nil && tag.RowsAffected() == 0 {
		return errLost
	}
	return err
}

// errHalted is a partition halted by this batch: it applies nothing more until it's reset.
var errHalted = errors.New("events: the subscription halted")

// apply applies a batch and moves the cursor past it: the whole batch in one transaction where it can, else each
// event in its own, trying one that fails until it's parked or halts the partition. It returns the new position.
func (f *Follower) apply(ctx context.Context, s Subscription, p int, pos Position, b Batch) (Position, error) {
	evs := b.Events
	through := b.Through
	unknown := -1
	for i, e := range evs {
		if !s.knows(e) {
			unknown = i
			break
		}
	}
	if unknown >= 0 {
		evs = evs[:unknown]
		through = b.Events[unknown].Position - 1
	}
	if len(evs) > 0 || through > pos {
		next, err := f.applyTx(ctx, s, p, pos, evs, through)
		switch {
		case err == nil:
			pos = next
		case errors.Is(err, errLost):
			return pos, err
		default:
			// Find the one failing: each in its own transaction, the one failing tried until it's settled.
			for _, e := range evs {
				if pos, err = f.applyOne(ctx, s, p, pos, e); err != nil {
					return pos, err
				}
			}
			if through > pos {
				if pos, err = f.applyTx(ctx, s, p, pos, nil, through); err != nil {
					return pos, err
				}
			}
		}
	}
	if unknown >= 0 && pos == b.Events[unknown].Position-1 {
		e := b.Events[unknown]
		f.log.ErrorContext(ctx, "a subscription met a version it doesn't know: halted until it's deployed knowing it",
			"schema", f.schema, "subscription", s.Name, "partition", p, "event_id", e.ID.String(), "type", e.Type,
			"version", e.Version)
		if err := f.halt(ctx, s, p, pos, unknownVersion+fmt.Sprintf("%s@%d", e.Type, e.Version)); err != nil {
			return pos, err
		}
		return pos, errHalted
	}
	return pos, nil
}

// applyTx applies evs in one transaction, each in its workspace, and moves the cursor from pos to through, or to the
// last event applied when the transaction reached BatchTime first. It returns the new position.
func (f *Follower) applyTx(ctx context.Context, s Subscription, p int, pos Position, evs []Event,
	through Position) (Position, error) {
	began := time.Now()
	next := through
	err := database.InTx(ctx, f.pool, func(tx pgx.Tx) error {
		for i, e := range evs {
			if i > 0 && time.Since(began) > BatchTime {
				next = evs[i-1].Position
				break
			}
			if err := f.handle(ctx, tx, s, e); err != nil {
				return err
			}
		}
		return f.advance(ctx, tx, s, p, pos, next)
	})
	if err != nil {
		return pos, err
	}
	return next, nil
}

// handle runs the handler on e in tx, in e's workspace.
func (f *Follower) handle(ctx context.Context, tx pgx.Tx, s Subscription, e Event) error {
	tenant := ""
	if e.Workspace != uuid.Nil() {
		tenant = e.Workspace.String()
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		return err
	}
	return safely(ctx, s.Handle, tx, e)
}

// safely runs h, a panic its failure rather than the process's.
func safely(ctx context.Context, h Handler, tx pgx.Tx, e Event) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("events: the handler panicked: %v", p)
		}
	}()
	return h(ctx, tx, e)
}

// advance moves the cursor from pos to to in tx, as long as this replica holds it and no one moved it: otherwise
// errLost, and the transaction, with whatever it applied, rolls back.
func (f *Follower) advance(ctx context.Context, tx pgx.Tx, s Subscription, p int, pos, to Position) error {
	tag, err := tx.Exec(ctx, `UPDATE `+f.cursor+` SET position = $5, updated_at = now(),
			leased_until = now() + make_interval(secs => $6)
		WHERE name = $1 AND partition = $2 AND leased_by = $3 AND position = $4 AND state = 'running'`,
		s.Name, p, f.me, pos, to, Lease.Seconds())
	if err == nil && tag.RowsAffected() == 0 {
		return errLost
	}
	return err
}

// applyOne applies e alone, trying it up to Tries times with backoff while holding the lease, then parks it or halts
// the partition at it. It returns the new position.
func (f *Follower) applyOne(ctx context.Context, s Subscription, p int, pos Position, e Event) (Position, error) {
	wait := firstRetry
	var err error
	attempts := 0
	for attempts < Tries {
		attempts++
		var next Position
		next, err = f.applyTx(ctx, s, p, pos, []Event{e}, e.Position)
		if err == nil || errors.Is(err, errLost) {
			return next, err
		}
		var perm permanent
		if errors.As(err, &perm) || ctx.Err() != nil {
			break
		}
		f.log.WarnContext(ctx, "an event failed: trying it again", "schema", f.schema, "subscription", s.Name,
			"partition", p, "event_id", e.ID.String(), "type", e.Type, "attempt", attempts, "error", err.Error())
		if err := f.waitHolding(ctx, s, p, pos, jitter(wait)); err != nil {
			return pos, err
		}
		wait = min(wait*2, lastRetry)
	}
	if ctx.Err() != nil {
		return pos, ctx.Err()
	}
	if s.OnPoison == Halt {
		if herr := f.halt(ctx, s, p, pos, fmt.Sprintf("event %s (%s) failed: %s", e.ID, e.Type, err)); herr != nil {
			return pos, herr
		}
		return pos, errHalted
	}
	return f.park(ctx, s, p, pos, e, err, attempts)
}

// waitHolding waits d, renewing the lease as it goes: errLost if it's gone meanwhile.
func (f *Follower) waitHolding(ctx context.Context, s Subscription, p int, pos Position, d time.Duration) error {
	until := time.Now().Add(d)
	for time.Now().Before(until) && ctx.Err() == nil {
		pause(ctx, min(time.Until(until), Lease/3))
		if err := f.renew(ctx, s, p, pos); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// park sets e aside in the dead letters, with why, in the transaction that moves the cursor past it.
func (f *Follower) park(ctx context.Context, s Subscription, p int, pos Position, e Event, why error,
	attempts int) (Position, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return pos, err
	}
	var tenant *uuid.UUID
	if e.Workspace != uuid.Nil() {
		tenant = &e.Workspace
	}
	msg := why.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	err = database.AsWorker(ctx, f.pool, f.schema, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO `+f.dead+` (tenant_id, subscription, partition, event, error, attempts)
			VALUES ($1, $2, $3, $4, $5, $6)`, tenant, s.Name, p, raw, msg, attempts); err != nil {
			return err
		}
		return f.advance(ctx, tx, s, p, pos, e.Position)
	})
	if err != nil {
		return pos, err
	}
	f.log.ErrorContext(ctx, "an event was parked", "schema", f.schema, "subscription", s.Name, "partition", p,
		"event_id", e.ID.String(), "type", e.Type, "attempts", attempts, "error", msg)
	return e.Position, nil
}

// halt stops the partition at pos, saying why, as long as this replica holds it there.
func (f *Follower) halt(ctx context.Context, s Subscription, p int, pos Position, why string) error {
	tag, err := f.pool.Exec(ctx, `UPDATE `+f.cursor+` SET state = 'halted', halted_reason = $5, updated_at = now()
		WHERE name = $1 AND partition = $2 AND leased_by = $3 AND position = $4 AND state = 'running'`,
		s.Name, p, f.me, pos, why)
	if err == nil && tag.RowsAffected() == 0 {
		return errLost
	}
	if err == nil {
		f.log.ErrorContext(ctx, "a subscription halted", "schema", f.schema, "subscription", s.Name, "partition", p,
			"position", pos, "reason", why)
	}
	return err
}

// Head is a log's head: the position of the last event in it.
func Head(ctx context.Context, src Source) (Position, error) {
	// Reading from past the head reads nothing, and is never behind the horizon.
	b, err := src.Read(ctx, math.MaxInt64, Filter{}, 1, 0)
	return b.Head, err
}

// horizon is a log's horizon: the newest position emptied past retention, from which a read is never ErrGone.
func horizon(ctx context.Context, src Source) (Position, error) {
	b, err := src.Read(ctx, math.MaxInt64, Filter{}, 1, 0)
	return b.Horizon, err
}

// Follow follows a log from its head with no stored cursor, handing fn each event the filter wants, until ctx ends:
// for a process that only needs to hear of changes, with nothing to keep (a cache to evict). Behind the horizon,
// it goes on from the head.
func Follow(ctx context.Context, src Source, f Filter, fn func(Event)) error {
	head := func() (Position, error) { return Head(ctx, src) }
	pos, err := head()
	for ctx.Err() == nil {
		if err != nil {
			pause(ctx, jitter(time.Second))
			pos, err = head()
			continue
		}
		var b Batch
		b, err = src.Read(ctx, pos, f, ReadLimit, BatchWait)
		if errors.Is(err, ErrGone) {
			pos, err = head()
			continue
		}
		if err != nil {
			continue
		}
		for _, e := range b.Events {
			fn(e)
		}
		pos = b.Through
	}
	return nil
}

// CatchUp brings every subscription's partitions up to their producers' heads and returns, for a process that can't
// wait for Run's replicas: a seed, which writes through the producers and wants what follows them caught up before it
// finishes. It claims each partition as Run does (a backfill runs first, as it would), applies what's there as Run
// would, and lets go of the lease. A partition another replica holds, or one halted, is left as it is.
func (f *Follower) CatchUp(ctx context.Context) error {
	for _, name := range f.order {
		s := f.subs[name]
		for p := range s.partitions() {
			if err := f.catchUp(ctx, s, p); err != nil {
				return fmt.Errorf("events: catching %s up: %w", s.Name, err)
			}
		}
	}
	return nil
}

func (f *Follower) catchUp(ctx context.Context, s Subscription, p int) error {
	pos, held, err := f.claim(ctx, s, p)
	if err != nil || !held {
		return err
	}
	defer func() {
		_, _ = f.pool.Exec(context.WithoutCancel(ctx), `UPDATE `+f.cursor+` SET leased_by = NULL, leased_until = NULL
			WHERE name = $1 AND partition = $2 AND leased_by = $3`, s.Name, p, f.me)
	}()
	names := s.names()
	for ctx.Err() == nil {
		b, err := s.Source.Read(ctx, pos, Filter{Types: names, Partition: p, Partitions: s.partitions()}, ReadLimit, 0)
		if err != nil {
			return err
		}
		if len(b.Events) == 0 && b.Through <= pos {
			return nil
		}
		if pos, err = f.apply(ctx, s, p, pos, b); err != nil {
			if errors.Is(err, errLost) || errors.Is(err, errHalted) {
				return nil
			}
			return err
		}
	}
	return ctx.Err()
}
