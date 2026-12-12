---
title: Events and the outbox
description:
  How a service records what a change causes in the change's own transaction, delivers its side effects, and publishes
  its events for other services to follow, in one process or split, behind a transaction-mode pooler.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

This is the event spine, built a step at a time by [the delivery plan](#delivery-plan): what each step built is said
where it's described, and what isn't yet is the design it follows. It's the event spine from
[the foundation's designs](open-work.md#the-foundations-designs), and it follows
[the event model](../product/universal-capabilities.md#the-event-model) the product chose. Every rule in
[AGENTS.md](../../AGENTS.md) applies; this page says how a change's consequences leave its transaction, and why.

## The decisions

1. **Two things leave a change, kept apart.** A **side effect** is something this service does outside its database
   because of the change: an email, a call to another service, a webhook's delivery. An **event** is a fact other
   services react to: `workspace.member.removed`. Each is written in the change's own transaction, in the service's own
   schema, so it exists exactly when the change commits. A side effect has one handler and is deleted once done; an
   event has any number of followers and is kept for them to read.
2. **Side effects go through the outbox** ([`internal/outbox`](#the-outbox)): delivered right after the commit, in the
   same process, and retried by a sweep any replica runs. At least once, under a lease, never in a promised order, given
   up past its `NotAfter`, dropped by the transaction that undoes its change.
3. **Events go through the event outbox to the service's log** ([`internal/events`](#events)). A relay, one replica at
   a time, moves committed events into the log in one dense, gap-free order: every event of one subject in the order
   its changes committed, and every follower sees the same order. The log is kept 7 days.
4. **Followers pull.** A consumer reads the producer's log through the producer's client, after a cursor it keeps in
   its own schema and advances in the transaction that applies the events, so a batch takes effect exactly once in its
   database. In one process the client hands the read to the producer's handler; split, it goes over the private
   network. The same subscription, handlers and cursor in both, and a stream or a broker can replace the read later
   without touching either ([the transport](#the-transport)).
5. **Postgres alone**, with no broker ([the technology](#the-technology)). Everything is rows, `FOR UPDATE SKIP LOCKED`,
   transaction-level advisory locks and polling with jitter; `LISTEN` only wakes things sooner, on a direct connection
   of its own, and polling covers its absence. We revisit at a measured rate, and the seam for a broker is one
   interface.
6. **Nothing needs a session** on the pooled connection ([behind the pooler](#behind-a-transaction-mode-pooler)).
7. **Every platform table a change writes is the service's own** ([the tables](#the-tables-each-service-keeps)): its
   outbox, events, cursors, jobs, idempotency keys and security log, so a service can move to its own database with
   all of it. The rate limit stays the API's.
8. **One registry of event types**, declared in each producer's client package with its payload's schema and the scope
   a subscriber needs, shared by followers, webhooks and installed apps ([the registry](#the-registry)).

What they cost: an event is three writes (the event outbox, the log, the outbox row's delete) where one would do with a
broker taking the rest; a follower is up to a second behind when the wake-up can't reach it; and a cross-tenant reader
exists, the [worker](#the-worker-reads-across-workspaces), which only the platform's packages may be.

### Two decisions on cost and risk

- **The worker reads across workspaces** ([below](#the-worker-reads-across-workspaces)). The relay, the sweeps and
  the feed read every workspace's rows of a handful of platform tables, which their row-level security allows only to
  a transaction that declares itself the worker: on those tables alone, checked by `harbinger migrate` and the
  boundaries test. A schedule table holding no workspace's data beside every queue would double every write and turn
  one claim into a claim per workspace.
- **The log is kept 7 days** ([retention](#retention-and-the-horizon)): it covers a follower down over a long weekend,
  and a new follower or a rebuild starts from the producer's current state rather than from history. 30 days would
  cost about four times the storage (at the scale [below](#how-far-it-goes), roughly 70 GB against 300 GB). Webhook
  deliveries keep their own 30 days either way.

## How a change's consequences travel

![A change's transaction in the tenants service writes three rows together: the change itself (a member removed), an outbox row for its side effect, and an event_outbox row for its event. After the commit, the outbox dispatcher in the same process sends the side effect: here identity's POST /messages, through identity's client, retried by the sweep if it fails. The relay, one replica at a time, moves committed events from event_outbox into the events log in one dense order. The log is served as a feed, GET /tenants/events, read by a consumer such as webhooks: its subscription long-polls after its cursor, under a lease, and applies each batch in one transaction that writes the handler's rows (deliveries, and jobs to send each) and advances the cursor. A poison event is parked in event_dead_letters.](diagrams/events.svg)

## The outbox

Built: [`internal/outbox`](../../internal/outbox/outbox.go). For a side effect: one thing this service does outside its
database because of one change. The rule, from the playbook's dual-write problem: **nothing calls out while a
transaction is open**, and nothing calls out after a commit without a row saying it must. Work that runs long or in
pages is a job (`internal/jobs`), not a side effect: an email is a side effect; an email to every member of a workspace
is a job that pages through them, enqueueing a side effect a page at a time.

### The table

A platform component, made in each service's schema by the outbox's own migrations
([`00001_outbox.sql`](../../internal/outbox/migrations/00001_outbox.sql)) before the service's, as the job queue is:

```sql
CREATE TABLE <schema>.outbox (
  tenant_id     uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid, -- null: the service's own
  id            uuid NOT NULL DEFAULT uuidv7(),
  kind          text NOT NULL,                     -- the handler: 'mail.send', 'tenants.invitation_email'
  key           text,                              -- one pending message per key: what Drop and replacing find
  payload       jsonb,                             -- cleared once given up; the row goes once delivered
  state         text NOT NULL DEFAULT 'pending',   -- pending, failed, abandoned
  attempts      integer NOT NULL DEFAULT 0,
  due_at        timestamptz NOT NULL DEFAULT now(),
  lease         uuid,                              -- the claim holding it, and until when
  leased_until  timestamptz,
  not_after     timestamptz,                       -- past it, given up untried
  last_error    text,
  request_id    text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  settled_at    timestamptz,
  CONSTRAINT outbox_pkey PRIMARY KEY (id),
  CONSTRAINT outbox_state_check CHECK (state IN ('pending', 'failed', 'abandoned'))
);
CREATE UNIQUE INDEX outbox_tenant_id_kind_key_key ON <schema>.outbox (tenant_id, kind, key) NULLS NOT DISTINCT
  WHERE state = 'pending' AND key IS NOT NULL;
CREATE INDEX outbox_due_at_idx ON <schema>.outbox (due_at) WHERE state = 'pending';
CREATE INDEX outbox_tenant_id_settled_at_idx ON <schema>.outbox (tenant_id, settled_at) WHERE state <> 'pending';
```

A delivered message is deleted, not marked: the table holds only what's waiting or what failed, so it stays small and
vacuum keeps up. Its policy is [the platform tables'](#the-worker-reads-across-workspaces), so a workspace's
transaction sees only its own messages, one in no workspace only the service's own, and only the service's worker
every one.

### Writing one

```go
package outbox

// Message is a side effect to deliver once its transaction commits.
type Message struct {
    Kind     string        // the handler registered for it
    Key      string        // optional: one pending message per (workspace, kind, key)
    Payload  any           // marshalled to JSON; never kept past delivery
    Delay    time.Duration // optional: not before now+Delay
    NotAfter time.Time     // optional: given up untried past it (the link or code it carries has expired)
}

// Kind is a kind of message and its handler, with its own retry schedule if it needs one.
type Kind struct {
    Name     string
    Handler  Handler
    Schedule []time.Duration // Schedule if unset
}

// New is a service's outbox, in its schema, delivering its kinds through its pool.
func New(pool *pgxpool.Pool, schema string, kinds ...Kind) *Box

// Enqueue records m in tx, in the transaction's workspace or none. tx must be one internal/database opened (InTx,
// InTenant, AsUser): its commit hands m to the fast path. Any other is database.ErrNoHooks, so no message is written
// where its fast path can't run. A pending message of the same kind and key, in the same workspace, is replaced.
func (b *Box) Enqueue(ctx context.Context, tx pgx.Tx, m Message) (uuid.UUID, error)

// Drop deletes the pending message with this kind and key, in the transaction that undoes its change: revoking an
// invitation drops its email. One already being delivered may still go.
func (b *Box) Drop(ctx context.Context, tx pgx.Tx, kind, key string) (bool, error)

// Delivery is a claimed message, handed to its handler.
type Delivery struct {
    ID        uuid.UUID // also the idempotency key the handler sends onwards
    Kind      string
    Workspace uuid.UUID // zero for none
    Payload   jsontext.Value
    Attempt   int
}

// Handler delivers one message, within Timeout. A nil error deletes it; Permanent(err) fails it at once; any other
// error retries it on its kind's schedule.
type Handler func(ctx context.Context, d Delivery) error

func Permanent(err error) error

func (b *Box) Run(ctx context.Context) error // the sweep, until ctx ends; started with the service's background work
func (b *Box) Wait()                         // the fast path's deliveries under way: for shutdown, and tests
```

A service keeps one box, built in its constructor with its kinds, its table among its `Components` and its sweep in
its `Background`. `internal/database`'s transactions carry the after-commit hook this needs: the `pgx.Tx` that `InTx`,
`InTenant`, `AsUser` and `AsWorker` hand their function is ours, wrapping pgx's, and `database.OnCommit(tx, fn)` runs
`fn` once it commits. A savepoint's hooks join its parent's when it's released and go with it when it's rolled back,
and a transaction of ours opened inside another is a savepoint of it. A hook runs after a successful commit and never
after a rollback; one on a transaction begun straight from a pool is refused (`database.ErrNoHooks`).

### Delivering it

- **The fast path.** The commit's hook hands the new ID to the box, which delivers it at once in the background,
  detached from the request's cancellation and deadline but keeping its `request_id`, up to 32 at once in a process
  (past that, the sweep takes it), and waited for on shutdown. The request has its answer without waiting on a mail
  provider, and the side effect is as prompt as calling out inline.
- **Claiming, by both.** Fast path and sweep alike claim a message as the service's worker before running it: the fast
  path by its ID, the sweep by what's due of its own kinds, each with `FOR UPDATE SKIP LOCKED` and a lease, so two
  replicas never deliver one at once:

  ```sql
  UPDATE <schema>.outbox o SET lease = uuidv7(), leased_until = now() + $lease, attempts = o.attempts + 1
  WHERE o.id IN (SELECT id FROM <schema>.outbox
                 WHERE state = 'pending' AND due_at <= now() AND (leased_until IS NULL OR leased_until < now())
                   AND kind = ANY($kinds)
                 ORDER BY due_at LIMIT $batch FOR UPDATE SKIP LOCKED)
  RETURNING ...;
  ```

  What becomes of a message is written only under the lease that claimed it, so a delivery whose lease was taken
  records nothing.

- **Leased longer than it can take.** A handler gets `Timeout` (30 seconds) and its lease is 60, so a lease never lapses
  on a message still being delivered. No renewal: a side effect that can take longer is a job. One claimed again and
  again without an outcome (it stops its process) fails once its schedule is spent.
- **The sweep** runs in every replica, every 5 seconds with ±20% jitter, up to 100 at a claim and 16 at once, at once
  again when it claimed a full batch, and paced by `internal/jobs`' pacer: it claims nothing while the service's pool
  or database is busy.
- **Retries**: 10 seconds, 1 minute, 5 minutes, 30 minutes, 2 hours, 6 hours, each ±20%, then `failed`. A kind may
  give its own schedule. A handler's error is logged with the message's ID and kind, never its payload.
- **At least once.** A replica that stops between the handler's success and the delete delivers it again. So every
  handler passes `Delivery.ID` onwards as its idempotency key: to another service's client as `Idempotency-Key`
  (`rpc.WithIdempotencyKey`), so the second delivery changes nothing.
- **Not ordered.** Two messages are delivered in any order, concurrently. Where order matters it's an event's, or the
  handler reads the current state when it runs.
- **`NotAfter`.** A message past it is given up untried (`abandoned`) and logged: never sent late, with a link that no
  longer works.
- **Dropped with its change.** A message carries an optional key (`invitation/<id>/email`). The transaction that undoes
  the change drops it (`Drop`), and one that replaces it (resending an invitation) enqueues with the same key, which
  replaces the one waiting under a new ID.
- **Payloads aren't kept.** A delivered message is deleted. A failed or abandoned one has its payload cleared at once,
  keeping its kind, key, attempts and last error for 30 days, then deleted by the sweep, hourly. A payload may carry
  what mustn't be kept.

### What it guarantees

Each guarantee has a test that fails without it, against real Postgres through the pooler in transaction mode, as the
whole suite runs ([`outbox_test.go`](../../internal/outbox/outbox_test.go) unless named).

| Guarantee                                                                                                                                                                                       | Enforced by                                                                                                                    |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| **Written with its change, or not at all.** A message is a row in the change's own transaction: rolled back, or in a savepoint rolled back, it's gone; a transaction it can't hook writes none. | `TestRollbackLeavesNoMessage`, `TestOnCommitRunsHooksOnlyAfterACommit` (`internal/database`)                                   |
| **Delivered only after the commit**, at once, in its own workspace, and then deleted.                                                                                                           | `TestFastPathDeliversOnCommit`                                                                                                 |
| **No loss across a crash or a redeploy.** A process stopped before its fast path, or killed mid-batch with deliveries under way, loses nothing: once its leases run out, any replica delivers.  | `TestTwoSweepsDeliverEachOnce`, `TestAKilledProcessesMessagesAreDeliveredAgain` (a child process, killed)                      |
| **Never delivered twice at once**, across replicas.                                                                                                                                             | `TestTwoSweepsDeliverEachOnce`, `TestACrashedDeliveryIsDeliveredAgain`                                                         |
| **One outcome, under the live lease.** A holder whose lease ran out writes nothing, succeeding or failing.                                                                                      | `TestACrashedDeliveryIsDeliveredAgain`, `TestALateFailureIsNotRecorded`                                                        |
| **At least once, deduplicated by its receiver.** Every attempt carries the message's ID, sent onwards as its idempotency key; the same key again changes nothing.                               | `TestACrashedDeliveryIsDeliveredAgain`, `TestMessagesAreAcceptedOncePerKey` (`services/identity`)                              |
| **Retried on its schedule, then failed**, its payload cleared and its error kept; a panic is a failure, not the process's; one never settling fails untried once its schedule is spent.         | `TestFailuresAreRetriedThenFailed`, `TestAPanicIsAFailureRetriedUntilItsScheduleIsSpent`, `TestAMessageThatNeverSettlesFails`  |
| **Never late, never after its change is undone.** Past `NotAfter` it's abandoned untried; dropped or replaced by key, the old one is never sent.                                                | `TestNotAfterDropAndReplace`                                                                                                   |
| **Each workspace's own.** A workspace's transaction sees and writes only its messages, one in none only the service's own; only the service's worker sees all, and no other service's.          | `TestMessagesAreTheirWorkspaces`                                                                                               |
| **Safe behind a transaction-mode pooler.** The worker's setting, like every other, is the transaction's alone.                                                                                  | `TestNothingATransactionSetsReachesTheNextClient`, `TestAsWorkerSetsTheWorkerForItsTransactionOnly` (both `internal/database`) |

Not guaranteed: order. Two messages may be delivered in either order, or at once.

### What uses it

| Service    | Kind                       | Enqueued by                                                                         | Delivers                                                                                                                                                           |
| ---------- | -------------------------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `identity` | `mail.send`                | `POST /messages`, answering 202, in the transaction claiming its key                | The email, addressed by the person's settings, through the mail provider, whose own idempotency key is the message's                                               |
| `tenants`  | `tenants.invitation_email` | Making or resending an invitation, keyed by it, until it expires; revoking drops it | The invitation's email, read as it is when it runs: to an address straight, or to an account through identity's `POST /messages` with the delivery's ID as its key |

`POST /messages` claims the call's `Idempotency-Key` among identity's idempotency keys, hashed apart from any
operation's, in the transaction that enqueues the email: the same key again is 202 and enqueues nothing. Two hops, each
at least once and each deduplicated, so a person gets an invitation once.

## Events

Built: [`internal/events`](../../internal/events/events.go), its producer side. An event says something happened, to
whoever follows it. It's recorded in the change's transaction, and **an event is never undone**: a change reversed is
a new event.

### Recording one

The event outbox is a short queue; the log is where events are read. The relay moves one to the other. Each is a
platform component in the service's schema, made by the events' own migrations
([`00001_events.sql`](../../internal/events/migrations/00001_events.sql)) before the service's:

```sql
CREATE TABLE <schema>.event_outbox (
  seq             bigint GENERATED ALWAYS AS IDENTITY,
  tenant_id       uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  id              uuid NOT NULL,
  type            text NOT NULL,
  version         integer NOT NULL,
  subject         text NOT NULL,           -- 'member/user_01kc…': its kind and typed ID, as the envelope says it
  subject_id      uuid NOT NULL,           -- the subject's ID, stored as every ID is
  subject_version bigint NOT NULL,         -- the subject's own version after this change
  subjects        jsonb NOT NULL,          -- every other ID it concerns, by name
  actor           jsonb NOT NULL,          -- {"kind": "user", "id": ...}
  data            jsonb NOT NULL,
  occurred_at     timestamptz NOT NULL DEFAULT now(),
  request_id      text NOT NULL DEFAULT '',
  traceparent     text,
  CONSTRAINT event_outbox_pkey PRIMARY KEY (seq)
);

CREATE TABLE <schema>.event_subject_versions (
  tenant_id  uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  subject    text NOT NULL,                -- its kind: member
  subject_id uuid NOT NULL,
  version    bigint NOT NULL
);
CREATE UNIQUE INDEX ... ON <schema>.event_subject_versions (tenant_id, subject_id, subject) NULLS NOT DISTINCT;
```

```go
package events

// Type is an event type, declared once in its producer's client package, with its payload's Go type.
type Type[T any] struct {
    Name        string     // <namespace>.<resource>.<action>: workspace.member.removed; or <namespace>.<action>
                           // for the namespace's own resource: workspace.created
    Version     int        // from 1; a breaking change is a new version, declared beside the old
    Subject     string     // the subject's kind: member
    Scope       string     // what a subscriber needs to receive it (internal/scope); empty for internal events
    Visibility  Visibility // Internal (services only) or Public (webhooks and installed apps too)
    Description string
}

// Record writes an event of type t about subject (a typed ID) to l's event outbox in tx, in the transaction's
// workspace (or none), after the change it describes, and returns the subject's version it carries. related are the
// other things it concerns, each named by its ID's prefix (user_id).
func (t Type[T]) Record(ctx context.Context, tx pgx.Tx, l *Log, subject Ref, data T, related ...Ref) (int64, error)

// WithActor credits the events recorded in ctx to a: for work no request's principal did (a job, a provider's word).
func WithActor(ctx context.Context, a Actor) context.Context
```

- **The subject's version is the log's to give.** Recording an event takes the next version from the subject's row in
  `event_subject_versions`, locking it until the transaction ends. A second change to the subject records its event
  only once the first has committed, so a subject's versions follow the order its changes committed, by
  construction, whatever the producer's own locks. The row stays when the subject goes, so a member who leaves and
  comes back goes on from where they were. A read model keeps whatever has the newest version.
- **Only what's declared.** A service's log is made with its types (`events.NewLog(pool, schema, types...)`), and
  recording any other is `events.ErrUndeclared`.
- **Who did it** is the request's principal: a person, an app acting for one, a workspace's access token, an operator
  of the install; with no principal, the system, unless `WithActor` says otherwise.
- **With the change, or not at all.** Recording needs a transaction of ours (`database.ErrNoHooks` otherwise), and its
  commit wakes the relay through the same hook as the outbox. A payload is at most 64 KiB of JSON.

### The relay

The relay (`Log.Run`, with the service's background work) moves committed events into the log and gives each its
**position**: a dense, gap-free number in the order they're moved. One replica at a time relays a service's events:
the transaction's first statement takes a transaction-level advisory lock, and a replica that doesn't get it moves
nothing, so nothing holds a session.

```sql
BEGIN;  -- as the worker (database.AsWorker)
SELECT pg_try_advisory_xact_lock(hashtextextended('<schema>.events.relay', 0));   -- false: another replica has it
WITH head AS (SELECT position FROM <schema>.event_head FOR UPDATE),
moved AS (
  DELETE FROM <schema>.event_outbox
  WHERE seq IN (SELECT seq FROM <schema>.event_outbox ORDER BY seq LIMIT 1000)
  RETURNING *
),
numbered AS (SELECT moved.*, (SELECT position FROM head) + row_number() OVER (ORDER BY seq) AS position FROM moved)
INSERT INTO <schema>.events (position, day, ring, ...)
SELECT position, $day, $day % 32, ... FROM numbered
RETURNING position;
UPDATE <schema>.event_head SET position = <the newest moved>;
SELECT pg_notify('<schema>_events', <the new head>::text);
COMMIT;
```

Why it's ordered: the relay sees only committed rows, and moves them in insertion order. Two changes to one subject
are serialized by the subject's version row, and the second records its event only after the first has committed, so
the first's event is always visible to the relay before the second's exists. A later batch is numbered only after the
earlier one committed. So:

- **Every follower sees one order**, the log's, and a cursor never skips an event: nothing can commit behind it.
- **A subject's events are in the order its changes committed**, numbered by `subject_version`, so a follower can
  check, and a read model ignores anything older than what it holds, which keeps a replay harmless.
- **A workspace's events are in the log's order**, which for two changes that didn't touch the same subject is simply
  the order they were relayed: nothing earlier is promised between independent changes.
- **Not ordered:** events of different producers (identity's and tenants' logs have no order between them), events in
  different [partitions](#subscriptions) of one subscription, side effects, and webhook deliveries.

It relays at once when a commit in its process wakes it, and again at once after a full batch. Otherwise it looks
500 milliseconds after a look that moved events, then twice as long after each that moved none, up to 5 seconds,
with ±20% jitter: only a process that records without relaying (a command, another replica) waits for the look, and
a relay a service looking twice a second kept a small database busy doing nothing. No long transaction anywhere holds it back: it never reads a snapshot's horizon. `pg_notify` is
sent once per batch by the relay alone, never by a request's transaction: a notification takes a lock on the
server's shared queue at commit, which every notifying transaction then queues for. `Log.Pending` is what waits to be
relayed and the age of the oldest, the relay's lag; `Log.Settle` relays until nothing does, for tests and tools.

### The log

```sql
CREATE TABLE <schema>.events (
  position        bigint NOT NULL,
  day             integer NOT NULL,        -- days since the epoch, when it was relayed
  ring            smallint NOT NULL,       -- day % 8: which of the ring's partitions
  tenant_id       uuid,
  id              uuid NOT NULL,
  type            text NOT NULL,
  version         integer NOT NULL,
  subject         text NOT NULL,
  subject_id      uuid NOT NULL,
  subject_version bigint NOT NULL,
  subjects        jsonb NOT NULL,
  actor           jsonb NOT NULL,
  data            jsonb NOT NULL,
  occurred_at     timestamptz NOT NULL,
  request_id      text NOT NULL,
  traceparent     text,
  CONSTRAINT events_ring_check CHECK (ring = day % 8)
) PARTITION BY LIST (ring);
-- events_00 .. events_07, made by the migrations, each with its policy and:
CREATE UNIQUE INDEX events_00_position_key ON <schema>.events_00 (position);
CREATE INDEX events_00_tenant_id_position_idx ON <schema>.events_00 (tenant_id, position);

CREATE TABLE <schema>.event_head (only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), position bigint NOT NULL);
CREATE TABLE <schema>.event_horizon (only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
  position bigint NOT NULL, swept_at timestamptz NOT NULL);
```

A ring of daily partitions (`events.Ring`), made by the migrations, so the app role never changes a table and no
deploy has to make next week's. The ring is as long as retention needs and no longer: one partition for each of the 7
days kept and one for today, 8 in all. The partition today writes to last held the day 8 days ago, past retention, so
the sweep before the day's first write empties it, and a partition only ever holds one day; the events package fails to
compile with a ring too short for `events.Retention`. Each partition is a table and two indexes in every producer's
schema, and a read of the log filters on `position`, not on the day, so it plans across every partition: a longer
ring only adds to the catalog a small database has to keep cached, and to every read's planning. Only the relay writes
the log, and nothing changes a row once written. A feed of one object's changes since a cursor (an offline client
catching up on a record) reads the same log by `subject_id`, with an index on `(tenant_id, subject_id, position)`
added when the first one ships: nothing in the envelope changes for it.

### Retention and the horizon

The log keeps 7 days (`events.Retention`; a longer retention needs a longer ring, a migration with it). Before it writes
to a new day, and hourly, the relay's replica, in its own transaction, empties each partition whose newest event is past
retention: it records the newest position it held as the **horizon**, then `TRUNCATE`s it, with a 2-second
`lock_timeout`, retried by the next batch if a slow reader holds it. The sweep counts as done only once its transaction
commits, so a batch that fails after it sweeps again before the next write. The partition a day is about to be written
to is always one of them, so a partition only ever holds one day. Truncating a partition costs no vacuum and returns its
space at once, where deleting 7 days of rows a row at a time would cost a day's writes again. The app role is granted
nothing for it (on Fly it's a Managed Postgres Writer, which no one may grant to): the relay calls the schema's
`empty_event_partition(ring)`, which runs as the migrations' role (`SECURITY DEFINER`), refuses all but that schema's
worker and any partition outside the ring, and `TRUNCATE`s it. `TRUNCATE` isn't subject to row-level security, which the
function's check on its caller, and the boundaries test's on who calls it, make up for.

A read after a cursor behind the horizon would skip events that no longer exist, so the feed answers it as gone (410,
`events.ErrGone`) rather than serving what follows as if nothing were missing. That follower halts until it's rebuilt
([a halted subscription](#starting-replay-and-backfill)).

### The envelope

What a follower reads, the same in every transport, its fields as the API's are (snake_case, UTC times in RFC 3339,
TypeIDs over UUIDv7s, [IDs](architecture.md#ids)):

| Field             | What                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`              | The event's ID, `event_…`. A webhook's `webhook-id`; what a follower dedupes by.                                                                                                                                                                                                                                                                                                                                                                   |
| `type`            | `<namespace>.<resource>.<action>`, past tense: `workspace.member.removed`; or `<namespace>.<action>` for the namespace's own resource: `workspace.created`.                                                                                                                                                                                                                                                                                        |
| `version`         | The payload's schema version, a whole number. A breaking change is a new version, recorded beside the old.                                                                                                                                                                                                                                                                                                                                         |
| `source`          | The producing service: `tenants`.                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `position`        | Its place in its producer's log.                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `workspace_id`    | The workspace it happened in; null for one that's a person's or the platform's (`user.deleted`).                                                                                                                                                                                                                                                                                                                                                   |
| `actor`           | Who did it: `{"kind": …, "id": …}`, its kind `user`, `app` (with the person it acted for as `user_id`), `installation`, `workspace_access_token`, `workflow` (with its owner as `user_id`, its run as `run_id`, and `chain`, the workflows whose runs led to it, oldest first: [loops](workflows.md#from-events)), `operator` or `system` (no `id`). Kinds are added, never changed: a follower meeting one it doesn't know treats it as `system`. |
| `subject`         | What it's about, as kind and ID: `member/user_01kc…`.                                                                                                                                                                                                                                                                                                                                                                                              |
| `subject_version` | The subject's version after the change.                                                                                                                                                                                                                                                                                                                                                                                                            |
| `subjects`        | Every other ID it concerns, by name: `{"user_id": …, "team_id": …}`.                                                                                                                                                                                                                                                                                                                                                                               |
| `occurred_at`     | When the change's transaction recorded it, by the database's clock.                                                                                                                                                                                                                                                                                                                                                                                |
| `request_id`      | The request that caused it, when one did: one value finds its logs. Absent otherwise.                                                                                                                                                                                                                                                                                                                                                              |
| `traceparent`     | The W3C trace context of the work that recorded it, so what follows it links back: absent until the API traces.                                                                                                                                                                                                                                                                                                                                    |
| `data`            | The payload, against `type` and `version`'s schema.                                                                                                                                                                                                                                                                                                                                                                                                |

The feed answers a JSON array of these. Where a transport has headers per message (a stream, a broker), the attributes
travel as CloudEvents 1.0 attributes in binary mode, and the body is `data` alone.

**What a payload may hold.** IDs and the state a follower needs, never a secret, and personal data only where a
follower must keep a copy (a member's name for a list), since the log keeps it 7 days and followers longer. Erasing a
person is then their `user.deleted`, which every follower holding their data handles. A follower that needs more reads
the producer's current state through its client.

### The feed

A producer serves its log on its internal handler at `POST /events` (`events.FeedPath`, `Log.Feed`), from any
replica: a `FeedRequest` (`after`, `types`, `partition`, `partitions`, `limit`, `wait_ms`) in, a `FeedAnswer`
(`events`, `through`, `head`, `horizon`) out, or 410 behind the horizon. It's a long poll: it answers as soon as an
event the read wants is there, and otherwise looks again when its process's relay moves events or the listener hears
another's, and on its own every second, or every 20 seconds while the listener hears the log, up to `wait_ms` (at most 20 seconds), with no transaction open while it waits. `through` is the position the read
covered: every event it wants up to there is in the answer, so a follower moves its cursor there even when none was,
and a follower of a rare type never reads the same stretch twice. A read answers at most 500 events or about 512 KiB.

The producer's client hands it to followers as an `events.Source` (`tenantsclient.Events()`), over the client's
transport: in one process the call is handed to the producer's handler, as every in-process call is; split, it goes
over the private network, authenticated as every internal call is, each attempt given the read's wait and the usual
2 seconds besides (`rpc.WithAttemptTimeout`). A replica shutting down answers its waiting reads at once.

### The registry

An event type is declared once, in its producer's client package (`services/tenants/client/events.go`), with its Go
payload type: followers import the client, which the boundaries already allow, and decode into the producer's own
types (`events.Decode`). A service that records events is a `service.Producer`: its namespaces and its log. The
composition (`cmd/harbinger`) registers every hosted producer's types in an `events.Registry` as it starts, and the
process won't start with a type declared twice, a name outside its producer's namespaces, a namespace two producers
claim, a public type without a scope, a scope not in the catalog, or a type without a description.

- **Namespaces.** An app's types begin with its key (`crm.deal.won`); the core's with one of its own nouns
  (`workspace`, `user`, `app`, `webhook`, `record`, `billing`, `payment`: `events.CoreNamespaces`), which no app may take as its
  key.
- **Schemas** (next, with [the spine's proof](open-work.md#the-event-spines-proof)) are JSON Schema, generated from
  the payload's Go type as the API's are, and a test fails a change that removes, renames or retypes a field of a
  published version.
- **Visibility.** An `Internal` type is for services. A `Public` type is also what webhooks and installed apps can
  subscribe to, listed by `GET /webhook-event-types` with its schema and scope; the docs site renders them beside the
  API reference.
- **One vocabulary.** The scope a subscriber needs is from the same catalog as tokens' scopes, so an installation
  receives a type only if it holds that scope ([installable apps](apps.md#installable-apps)).

The security log's actions keep their own names, and an action that's also worth following is recorded as both: the
security log proves it happened, an event tells others ([the playbook's rule](#what-we-follow)).

### What records them

| Service              | Type                            | Visibility, scope                  | Recorded when                                                                                                       |
| -------------------- | ------------------------------- | ---------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `tenants`            | `workspace.created`             | Internal                           | A workspace is made, beside its first owner's `workspace.member.added`                                              |
| `tenants`            | `workspace.updated`             | Public, `workspaces:read`          | Its name or address changes: both, as they are after                                                                |
| `tenants`            | `workspace.member.added`        | Public, `members:read`             | Someone becomes a member: by making it, an invitation, a verified domain or directory sync (`via`), with their role |
| `tenants`            | `workspace.member.role_changed` | Public, `members:read`             | A member's role changes, ownership granted included, with the role before                                           |
| `tenants`            | `workspace.member.removed`      | Public, `members:read`             | Someone stops being a member: removed, left, deprovisioned or their account closed (`reason`), with their role      |
| `messaging`          | `message.sent`                  | Public, `messages:read`            | A message is handed to its provider                                                                                 |
| `messaging`          | `message.delivered`             | Public, `messages:read`            | Its provider reports it delivered                                                                                   |
| `messaging`          | `message.failed`                | Public, `messages:read`            | It fails, is blocked by a check, or expires unsent, with the reason                                                 |
| `messaging`          | `message.held`                  | Public, `messages:read`            | A check holds it until it may go: the window, the rate, the attempts so far                                         |
| `messaging`          | `consent.changed`               | Public, `consents:read`            | An entry is added to the consent ledger: a grant or a revocation, by any method                                     |
| `agreements`         | `agreement.changed`             | Public, `agreements:read`          | Any write to an agreement: the agreement as it now stands, its yearly amount included                               |
| `agreements`         | `agreement.occurrence.changed`  | Public, `agreements:read`          | Any write to an occurrence: as it now stands, with its local day, job, the resource booked and its price            |
| `fieldservice`       | `visit.assigned`                | Internal                           | A visit is given a technician, its time booked on their schedule                                                    |
| `fieldservice`       | `visit.completed`               | Internal                           | A visit's work was done on site                                                                                     |
| `fieldservice`       | `visit.not_completed`           | Internal                           | A visit ended with nothing done, with why                                                                           |
| `fieldservice`       | `visit.cancelled`               | Internal                           | A visit was called off before anyone went, with why                                                                 |
| `fieldservice`       | `job.changed`                   | Public, `jobs:read`                | Any write to a job, its lines or its status: the job as it now stands, with its total and when it was done          |
| `routing`            | `route.plan.made`               | Public, `routes:read`              | A day's route plan is made: each resource's jobs, driving and time at stops                                         |
| `applicationrecords` | `application_record.recorded`   | Public, `application-records:read` | An application record is made, a correction included                                                                |

Seeding an install's workspaces (`harbinger seed`, `release`) writes tenants' rows directly and records none: a
follower that keeps a copy of memberships backfills from tenants' state. The apps' seeds write through the same path
as their API, so they record their events, and Field service's tells once of jobs written before it had events.

### What it guarantees

Each with a test that fails without it, against real Postgres through the pooler in transaction mode
([`events_test.go`](../../internal/events/events_test.go) unless named):

| Guarantee                                                                                                                                                                                                    | Enforced by                                                                                                      |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------- |
| **Exactly one append, with its change.** An event is a row in the change's transaction: rolled back, or in a savepoint rolled back, it's gone; a transaction it can't hook records none.                     | `TestRecordedEventsReachTheLogInTheirWorkspaces`, `TestRecordRefuses`                                            |
| **Only what's declared,** within its size, about a subject.                                                                                                                                                  | `TestRecordRefuses`, `TestTheRegistryRefuses`, `TestEveryServicesEventsRegister` (`cmd/harbinger`)               |
| **A subject's events in commit order,** numbered one after another however many transactions change it at once, each workspace's apart.                                                                      | `TestASubjectsEventsAreInCommitOrder`                                                                            |
| **No skipped event.** One recorded first and committed last is relayed after what committed before it, behind no cursor.                                                                                     | `TestNoEventIsSkipped`                                                                                           |
| **One log order, gap-free,** with replicas relaying at once.                                                                                                                                                 | `TestTwoRelaysNumberEveryEventOnce`                                                                              |
| **Each workspace's own.** A workspace's transaction sees and writes only its events and versions; only the service's worker reads across them, and no other service's.                                       | `TestEventsAreTheirWorkspaces`                                                                                   |
| **The same envelope everywhere,** in process and over the network, and a long poll answers as soon as an event is relayed.                                                                                   | `TestTheFeedServesTheLog`, `TestTheEnvelope`, `TestTenantsRecordsWorkspaceAndMembershipEvents` (`cmd/harbinger`) |
| **No silent gap.** Past retention a partition is emptied and its newest position becomes the horizon; a read from behind it is gone.                                                                         | `TestRetentionEmptiesPastDaysAndReadsBehindAreGone`                                                              |
| **A ring sized to retention.** Every day kept has a partition of its own, and today's held only a day past it; a log made with a longer ring is migrated to it keeping every event retained at its position. | `TestTheRingHoldsWhatRetentionKeeps`, `TestTheRingShrinksToRetentionKeepingWhatItKeeps`                          |
| **Safe behind a transaction-mode pooler.** Every setting is the transaction's; the relay's lock is the transaction's; nothing waits with a transaction open.                                                 | The whole suite through the pooler, `TestNothingATransactionSetsReachesTheNextClient` (`internal/database`)      |

## Consuming events

### Subscriptions

Built. A follower declares a **subscription** to a producer: the types and versions it handles, its handler, and what
to do with an event it can't handle. A service that follows events is a `service.Consumer`, and the process runs its
follower beside its other background work, on every machine.

```go
package events

// Handler applies one event in tx, the subscription's transaction, already in e's workspace (app.tenant_id is set
// to it, or unset for none). Whatever it writes commits with the cursor's advance, or not at all.
type Handler func(ctx context.Context, tx pgx.Tx, e Event) error

type Subscription struct {
    Name       string        // the follower's name for it, unique in its service: 'webhooks.deliveries'
    Source     Source        // the producer's log, from its client: tenantsclient.Events()
    Types      []Declaration // the types and versions it handles; nothing else is read
    Handle     Handler
    OnPoison   Poison        // Park (the default) or Halt
    Partitions int           // 1 unless it needs more: see below
    Start      Start         // where a new one starts: FromHead (the default), FromStart, or Backfill(fn)
    Rebuild    func(ctx context.Context, tx pgx.Tx) error // empties what it keeps, for a rebuild
}

// NewFollower is a service's follower of subs, in its schema; Run follows them until ctx ends, each partition on
// whichever replica holds its lease.
func NewFollower(pool *pgxpool.Pool, schema string, subs ...Subscription) *Follower
func (f *Follower) Run(ctx context.Context) error

// Decode reads e's data as t's payload, refusing another type or version.
func Decode[T any](t Type[T], e Event) (T, error)
```

The follower's side keeps, in its own schema, made by `events.FollowerMigrations(schema)` among its components (a
producer's own are `events.Migrations(schema)`; a service that does both has both):

```sql
CREATE TABLE <schema>.event_subscriptions (
  name          text NOT NULL,
  partition     smallint NOT NULL DEFAULT 0,
  source        text NOT NULL,                     -- the producer it follows
  position      bigint NOT NULL,                   -- the last event applied
  state         text NOT NULL DEFAULT 'running',   -- starting (backfilling), running, halted
  halted_reason text,
  leased_by     text,                              -- the process holding it
  leased_until  timestamptz,
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT event_subscriptions_pkey PRIMARY KEY (name, partition)
);

CREATE TABLE <schema>.event_dead_letters (
  tenant_id    uuid,
  id           uuid NOT NULL DEFAULT uuidv7(),
  subscription text NOT NULL,
  partition    smallint NOT NULL,
  event        jsonb NOT NULL,                     -- the envelope, as read
  error        text NOT NULL,
  attempts     integer NOT NULL,
  parked_at    timestamptz NOT NULL DEFAULT now(),
  resolved_at  timestamptz,                        -- replayed or discarded, by an operator
  resolution   text,
  resolved_by  text,
  CONSTRAINT event_dead_letters_pkey PRIMARY KEY (id)
);
```

A subscription's cursor names no workspace, so it has no policy; dead letters are each their event's workspace's,
under the platform tables' policy, and parked as the worker.

How one runs:

- **One holder at a time.** A replica claims a subscription's lease (30 seconds) with a conditional update, renews it
  with every batch, and lets it go on shutdown. Every replica tries every subscription it doesn't hold every 10
  seconds, so one that stops is taken over within a lease.
- **Read, then apply.** The holder reads up to 500 events after its position, waiting up to 20 seconds for one, with no
  transaction open while it waits. Then it applies the batch in **one transaction** in its own database: each event's
  handler, with `app.tenant_id` set (`set_config(..., true)`) to that event's workspace, then the cursor:

  ```sql
  UPDATE <schema>.event_subscriptions SET position = $last, updated_at = now(), leased_until = now() + $lease
  WHERE name = $name AND partition = $p AND position = $first_minus_one AND leased_by = $me;
  ```

  If that touches no row, another replica moved the cursor or took the lease, and the whole batch rolls back. So a
  batch takes effect once in the consumer's database whatever crashes, retries or races happen around it: **exactly
  once in effect, from at-least-once reads.** A batch whose transaction would pass 3 seconds is cut smaller.

- **A handler is idempotent anyway.** A replay applies events again on purpose, so a handler writes under a key it
  chooses (a delivery is unique by endpoint and event ID) or applies state only if `subject_version` is newer than what
  it holds. A handler never calls out: it writes rows, and enqueues side effects or jobs in the same transaction, which
  then commit with the cursor.
- **Partitions**, when one subscription can't keep up alone. With `Partitions: n`, each partition follows the
  workspaces whose hash falls to it (`hashtext(tenant_id) % n`, read through the log's `(tenant_id, position)`
  indexes), with a cursor and a lease of its own. A workspace's events stay in order within its partition; nothing is
  ordered between partitions. Changing `n` is a rebuild ([replay](#starting-replay-and-backfill)).

### Poison events

An event a handler keeps failing on stops nothing else for long:

- A failing batch is retried at once event by event to find the one failing, then that event is retried 10 times with
  backoff (1 second, doubling to 5 minutes, ±20%).
- **`Park`** (the default): after the last try, or at once on `events.Permanent(err)`, the event goes to
  `event_dead_letters` with its error, in the same transaction as the cursor's step past it, and the rest flow. An
  operator replays or discards it ([runbooks](#runbooks)).
- **`Halt`**: the subscription stops at that event, in order, until it's fixed. For a follower whose state is wrong
  with a gap: a replica that's behind is better than one that's wrong.
- **An unknown version** (a producer deployed before its follower learned the new version) always halts, logged, until
  the follower is deployed with it; it then resumes on its own, losing nothing.

### Starting, replay and backfill

- **A new subscription** (built) starts at the producer's head: it hears what happens from now. One that needs what came before
  backfills from the producer's **current state**, not its history: `Start: events.Backfill(fn)`. The runner reads the
  head, then calls `fn`, which pages through the producer's state through its client (`GET /tenants/memberships?after=`,
  an internal endpoint every producer of state offers), writing its rows under `subject_version`; then it follows from
  the head it read first. An event that arrives during the backfill is applied again, harmlessly older or newer by
  `subject_version`. So history needn't be kept forever for a follower added years later.
- **From the horizon** (built): `Start: events.FromStart` starts a new subscription at the oldest event the log still
  holds, for a read model that wants what the log has (reporting's), until it has a backfill.
- **Catching up** (built): `Follower.CatchUp` brings every subscription up to its producer's head and returns, for a
  process that can't wait for the runner: the seed, which then finishes with reporting counting what it wrote.
- **Replay** (next, with `harbinger events`) is resetting a cursor, by an operator, in one transaction with whatever rebuilds the
  read model: `harbinger events reset --consumer webhooks --subscription webhooks.deliveries --to start|head|<position>|<time>`.
  A cursor is never set forward by hand to skip something: that's what parking is for.
- **A halted subscription** (behind the horizon, or `Halt`ed) applies nothing until
  it's reset. Behind the horizon, the reset is a rebuild: empty the read model, then backfill.

### What a follower is guaranteed

Each with a test against real Postgres through the pooler in transaction mode
([`follow_test.go`](../../internal/events/follow_test.go) unless named), two workspaces in each:

| Guarantee                                                                                                                                                       | Enforced by                                                                          |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| **Each event applied in its workspace,** in its own transaction's `app.tenant_id`, and a subject's events in order, across partitions splitting the workspaces. | `TestAFollowerAppliesEachWorkspacesEventsInOrder`                                    |
| **Once in effect.** Two replicas share a subscription by its lease; when one stops, the other goes on from its cursor, each event committed once.               | `TestCompetingFollowersApplyEachEventOnce`                                           |
| **Poison stops nothing else.** An event failing for good is parked in its workspace, which alone sees it, and the rest flow; `Halt` stops at it.                | `TestAPoisonEventIsParkedAndTheRestFlow`, `TestAHaltingSubscriptionStopsAtThePoison` |
| **No version applied unknown.** A version the follower doesn't know halts it before that event; deployed knowing it, it resumes there.                          | `TestAnUnknownVersionHaltsUntilItsKnown`                                             |
| **A backfill once, then from the head it read,** with what happened meanwhile applied too.                                                                      | `TestABackfillRunsOnceThenFollowsFromTheHeadItRead`                                  |
| **Volatile following hears from the head,** in order.                                                                                                           | `TestFollowHearsFromTheHead`                                                         |
| **Another process's relay heard as it commits,** through `LISTEN` on the direct connection, which comes back when it's killed.                                  | `TestAListenerWakesReadsOnAnotherProcesssRelay` (`listen_test.go`)                   |

### The transport

![In one process, the API hosts tenants and webhooks, and webhooks reads tenants' events through tenants' events client, handed to tenants' handler in process, with one Postgres through the pooler, a schema each. Split, each runs in its own process with its own Postgres, and webhooks reads GET /tenants/events through the same client, remote, as a long poll after its cursor; each queries through the pooler and listens on a direct connection. The same subscription, handlers and cursor in both.](diagrams/events-split.svg)

The runner reads through one interface, and a transport is anything that implements it:

```go
// Source is a producer's log as a follower reads it.
type Source interface {
    // Read returns up to limit events of these types after from, waiting up to wait for one. ErrGone: from is behind
    // the horizon.
    Read(ctx context.Context, from Position, f Filter, limit int, wait time.Duration) (Batch, error)
    Name() string
}

type Filter struct {
    Types      []string
    Partition  int
    Partitions int
}

type Batch struct {
    Events  []Event
    Through Position // where the follower goes on from: past the events it read, and any its filter passed over
    Head    Position // the newest position in the log: what lag is measured against
    Horizon Position
}
```

- **Today: pull, over the producer's client** (built). The feed is an internal endpoint of the producer,
  `POST /<service>/events` ([the feed](#the-feed)), a long poll answering as soon as an event is there.
  In one process the client hands it to the producer's handler, as every in-process call is; split, it goes over the
  private network, authenticated as every internal call is. The producer serves it from any replica: a read waits on
  its own process's relay, or on `LISTEN` where it has a direct connection, and otherwise looks again every second.
  While the listener hears the log, a read looks on its own only every 20 seconds, as a safety net.
- **Later, a stream, behind the same interface.** When the internal transport gains streaming (a server stream over
  HTTP/2 or gRPC), the feed can be a long-lived subscription: the follower opens it at its cursor, the producer pushes
  batches as they're relayed, and a dropped stream is reopened at the cursor. Its `Source` reads from the open stream
  and reopens it when `from` isn't where the stream stands, so the runner, the handlers and the cursor don't change.
  What it buys is latency without polling, and flow control by the stream's own window. It changes no guarantee: the
  cursor is still the follower's, committed with its effects, so a stream never needs acknowledgements, and a dropped
  one loses nothing. Long-polling is within a second of it today, so it's an upgrade to make with the transport, not
  a reason to change it.
- **Later, a broker, behind the same interface.** The relay publishes each batch to the broker instead of, or as well
  as, the log, and the broker's `Source` reads by its own sequence as the position. Producers' `Record`, followers'
  handlers and their cursors stay as they are ([the technology](#the-technology)).
- **Volatile following** (built). A process that only needs to hear of changes, with nothing to keep (the edge's membership
  cache, below), follows from the head with no stored cursor: `events.Follow(ctx, source, filter, fn)`.

## Read models and replicas

A follower that needs another service's data on its hot path keeps a copy of what it needs, from events, in its own
schema, and answers from it in one query. The rules:

- **A copy is filled by events and a backfill**, and kept by `subject_version`, never older than what it has.
- **Never authorize from an unbounded copy.** Who may do what is decided by its owner; a copy may only narrow it
  sooner, never widen it, and a cache of an answer is bounded in time.

Where that applies first:

| Copy                                   | Keeps                                                                                | Fed by                                                                                        | Used for                                                                                                    |
| -------------------------------------- | ------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| The edge's membership cache, in memory | A caller's membership in a workspace, as tenants answered it, for 15 seconds at most | Tenants' answer to `POST /memberships`; evicted on `workspace.member.*` by volatile following | Not asking tenants for every request of a burst: one call per caller and workspace a quarter-minute at most |
| `apps.memberships`                     | Each workspace's members and roles                                                   | `workspace.member.added`, `.removed`, `.role_changed`; backfilled from tenants                | Listing a workspace's apps with access, and removing a grant's workspace when its person leaves             |
| `webhooks.installations`               | Each installation's app, version, scopes and events                                  | apps' `app.installation.*`; backfilled from apps                                              | Which installations receive an event                                                                        |

The edge's cache is the one that decides access, so it's bounded twice: an entry lives 15 seconds at most whatever
happens, and an event about it evicts it sooner, usually within a second. A removed member's last requests are refused
within 15 seconds anywhere, at worst. Every edge machine follows tenants' membership events volatilely, from the head,
which costs one long poll each.

## Tenancy for the platform tables

### The worker reads across workspaces

The outbox, the event outbox, the log and the dead letters hold workspaces' data, so they're under row-level
security, enabled and forced, like every tenant-owned table. (A job's payload holds IDs alone, and the jobs table no
`tenant_id`: a handler reads and writes its workspace's rows in `database.InTenant`.) A request's transaction sees only its workspace's rows.
But the relay, the sweeps and the feed work across workspaces by nature, so these tables, and only these, have a
second way in: a transaction that declares itself the service's **worker**.

```sql
CREATE POLICY platform ON <schema>.outbox
  USING (CASE
    WHEN current_setting('app.worker', true) = '<schema>' THEN true
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END)
  WITH CHECK (CASE
    WHEN current_setting('app.worker', true) = '<schema>' THEN true
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END);
```

- `database.AsWorker(ctx, db, schema, fn)` (built) sets `app.worker` with `set_config(..., true)`, so it ends with the
  transaction and never reaches the pooler's next client, and only to a service's schema name. Only `internal/outbox`,
  `internal/events` and `internal/jobs` may call it: [`internal/service`'s boundaries test](../../internal/service/boundaries_test.go)
  fails any other caller, and any `TRUNCATE` outside `internal/events`.
- `harbinger migrate` (built) refuses a policy naming `app.worker` on any table but these (`database.WorkerTables`,
  and the partitions of the log), or comparing it to another schema than the table's own, so a service's own tables
  can't gain the way in. The template above is `database.WorkerTables`' documentation; a component's migration makes
  it with its schema's name, which it reads as it runs (`current_schema()`).
- A request in a workspace never sees another's rows, nor the service's own rows that belong to no workspace (a sign-in
  code's email in identity), and a transaction with no workspace never sees a workspace's.
- A follower applies each event in that event's workspace, under its own tables' ordinary policies, so a payload can
  only ever land in the workspace it was recorded in: the producer's insert was checked against the transaction's
  workspace, and the follower's write against the event's.

## Behind a transaction-mode pooler

Every service works unchanged behind a pooler in transaction mode, whether its database is shared or its own. What
holds today ([data](architecture.md#data)) holds for all of this:

| Need                                | How                                                                                                               | Connection                                  |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| A workspace, a person, the worker   | `SET LOCAL` through `InTenant`, `AsUser`, `AsWorker`; `set_config(..., true)` between a batch's events            | Pooled                                      |
| One relay a service, one truncation | `pg_try_advisory_xact_lock`, the transaction's first statement                                                    | Pooled                                      |
| Claiming outbox rows, jobs, a lease | `FOR UPDATE SKIP LOCKED` and conditional updates, in short transactions                                           | Pooled                                      |
| Statements                          | Unnamed, their descriptions cached by pgx (`database.ExecMode`, `QueryExecModeCacheDescribe`); nothing `PREPARE`d | Pooled                                      |
| Notifying                           | `pg_notify` in the relay's transaction, delivered at its commit                                                   | Pooled                                      |
| Waiting for an event                | In Go, with no transaction open: never a held cursor, a temporary table or a session lock                         | None                                        |
| `LISTEN`                            | A session of its own, one per process, listening on its services' channels                                        | Direct (`DATABASE_DIRECT_URL`)              |
| Migrations                          | goose's session lock, long DDL                                                                                    | Direct, as the owner (`DATABASE_OWNER_URL`) |

- **`DATABASE_DIRECT_URL`** (built) is the app role at the database's own host, used for `LISTEN` alone (and, for a
  service with a database of its own, its `<NAME>_DATABASE_DIRECT_URL` beside its `<NAME>_DATABASE_URL`). It's
  required outside `APP_ENV=local` wherever a service runs, as every process listens on it (`events.Listen`, one session
  a database, on the channels of the logs it hosts there). `harbinger serve` refuses to start without it, or if it names the
  pooler's host (`database.HostKind`), so a `LISTEN` can't silently stop hearing behind a pooler. Locally it defaults
  to compose's Postgres. `harbinger database-hosts` and the `hosting` log line say which kind of host it names.
- **When it drops,** nothing waits on it: waiting feed reads are woken and look again every second, as they do
  without a listener, so events are a second later at worst, or a relay's idle look (up to 5 seconds) for one
  recorded by a process that doesn't relay. While it hears, they look on their own only every 20 seconds. The listener reconnects with backoff, and every minute it
  notifies itself and replaces a connection that doesn't hear it within 5 seconds, so one that silently stopped
  delivering is noticed. Readiness never depends on it.
- **Timeouts.** Everything here runs within the app role's 5-second `statement_timeout` and 15-second
  `idle_in_transaction_session_timeout`: batches are sized to finish well inside them, and nothing waits with a
  transaction open.

## The tables each service keeps

Every service that has them keeps these in its own schema, made by its own migrations from the platform's templates,
so a service moved to its own database takes all of it, and nothing it writes in a transaction is in another schema.

| Table                                               | Package                | Written                           | Kept                                             |
| --------------------------------------------------- | ---------------------- | --------------------------------- | ------------------------------------------------ |
| `outbox`                                            | `internal/outbox`      | With the change                   | Until delivered; failed ones 30 days, no payload |
| `event_outbox`                                      | `internal/events`      | With the change                   | Until relayed: seconds                           |
| `event_subject_versions`                            | `internal/events`      | With the change                   | Always: a subject's version goes on              |
| `events`, `event_head`, `event_horizon`             | `internal/events`      | By the relay                      | 7 days                                           |
| `event_subscriptions`, `event_dead_letters`         | `internal/events`      | With the events applied           | Cursors always; dead letters 30 days             |
| `jobs`                                              | `internal/jobs`        | With the change, or on a schedule | As `internal/jobs` says                          |
| `jobs` and `event_subscriptions` for the purge      | `internal/purge`       | When a workspace is deleted       | As `internal/jobs` says; cursors always          |
| `idempotency_keys`                                  | `internal/idempotency` | With the write it guards (built)  | 24 hours                                         |
| `security_user_events`, `security_workspace_events` | `internal/securitylog` | With the change                   | As the security log says                         |

### The security log moves

Today the security log is the platform's schema, `securitylog`, written inside each service's transaction: a write in
another schema, which a service on its own database couldn't make. It moves to each service's schema, as idempotency
keys did: `securitylog.Writer` takes the service's schema, and its tables and policies are the same two, by person and
by workspace. Expand, then contract: the service tables first, written from then on; then a migration copies the old
rows to the service whose actions they are (`oauth.*` and `app.*` to apps, `workspace.payment_method.*` and
`workspace.plan_changed` to billing, the rest of `workspace.*` to tenants, webhooks' own to webhooks); then, a deploy
later, the `securitylog` schema goes.

Reading it after: the person's and a workspace's log operations (`GET /users/me/security-events`,
`GET /workspaces/{workspaceId}/security-events`) are answered by the API's composition, which asks each service's
internal `GET /<service>/security-events` through its client, a page each, and merges them by ID (a UUIDv7, so by
time). Its cursor holds each service's last ID. It's exact and immediate, with a person's own action showing the moment
it's done, and with a handful of services it costs a handful of index lookups. An export reads it the same way.

### What stays shared

**The rate limit** (`ratelimit`) stays the API's: it counts requests at the edge, and the API is the only public door
however the services are deployed. With services split, the API keeps a database of its own for it, and it already
counts in memory when that database fails.

## The technology

Postgres alone, with the seam for a broker kept.

| Option                                          | Fits                                                                                                                                                                                                | Against, for us                                                                                                                                                                                                         |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Postgres alone** (chosen)                     | Recording is part of the change's transaction for free. Nothing new to run, back up, secure or upgrade, on Fly or for someone self-hosting. Replay is a cursor. Row-level security covers the data. | Every event is writes and vacuum on the service's database. Polling costs a little when idle. Throughput is the database's.                                                                                             |
| A replicated log-structured broker              | Very high throughput, partitions, retention and compaction built in, a large ecosystem.                                                                                                             | Heavy to run: a cluster with volumes, its own upgrades and monitoring, for volumes we're orders of magnitude under. Still needs the outbox: the dual write doesn't go away.                                             |
| A lightweight streaming server with persistence | One small binary, per-subject ordering, durable consumers, replay; streaming push.                                                                                                                  | A second stateful system on Fly (a three-node cluster with volumes for durability) and in every self-hosted install, with its own failure modes; still needs the outbox; isolation by workspace is ours to build again. |
| An in-memory stream store                       | Fast, simple consumer groups.                                                                                                                                                                       | Memory-bound and weaker on durability for a 7-day log; another stateful service.                                                                                                                                        |
| A cloud's managed queue                         | Nothing to run.                                                                                                                                                                                     | Not on Fly, and nothing a self-hosted install can count on: against "no cloud-only features". Queues don't replay.                                                                                                      |

Why Postgres: the guarantee comes from the transaction, and every broker still needs an outbox in Postgres to get it,
so a broker adds a hop and a system without removing anything. The playbook's default is the same: start with
`SKIP LOCKED` in Postgres, and move when the traffic measurably competes with the application's queries.

### How far it goes

At 100,000 workspaces, if a fifth are active on a day and each records about a thousand events, that's 20 million a
day: about 230 a second on average, and around 2,500 a second at a busy peak, spread over the services' logs. Each
event is an insert in the change's transaction, a move by the relay in batches of up to 1,000, and a read by each
follower in batches of 500: a few thousand small writes a second at peak, well within one Postgres, and one relay
moves an order of magnitude more than that. At half a kilobyte an event, 7 days is about 70 GB of log, held in 32
partitions that empty without vacuum.

### When we revisit

Any one of these, sustained for a day, measured by [the metrics below](#observability):

- a service's database spends more than a quarter of its write I/O or WAL on the outbox, the event outbox and the log;
- a service records more than 5,000 events a second at its daily peak;
- relay lag (the oldest event not yet in the log) over 5 seconds at p99, while the database isn't otherwise busy;
- a follower that needs more than 16 partitions to keep up;
- tracked events (what people do on a business's own sites) arrive: they're another order of volume, and go to a
  pipeline of their own rather than a service's log.

Then the broker slots in behind `Source` and the relay's sink, as [the transport](#the-transport) says, with producers
and handlers unchanged.

## What changes where

- **Webhooks is a follower** (built). It subscribes to every producer's public types (`Visibility: Public`), one
  subscription per producer (`webhooks.deliveries.<producer>`). For each event in a workspace, the active endpoints
  subscribed to its type each get a delivery, unique by endpoint and event ID, and a job to send it, in the
  subscription's transaction; an older version beside its type's newest is sent to no one. Delivery, signing and
  retries are as they are ([services/webhooks](../../services/webhooks/README.md)), with `deliver` run by
  `internal/jobs`, and `GET /webhook-event-types` lists the ping and the producers' public types. Installations, once
  they receive events, are a second set of receivers in the same handler: those holding the type's scope that
  subscribed to it (`webhooks.installations`).
- **Deleting a workspace** (built) records `workspace.deleted` in tenants' deleting transaction, an owner's or an
  account's closing, with a row in `tenants.workspace_purges` for every service with a schema. The platform purges each
  service's schema as it migrates it, so no service can forget a table ([`internal/purge`](../../internal/purge/purge.go)):
  in each, a subscription (`platform.workspace_purges`) enqueues a purge job, keyed by the workspace, which deletes
  the workspace's rows from every table with a `tenant_id`, platform tables included, a page at a time, each page
  its own transaction in the workspace, paced, a table another references after that one. It then confirms to
  tenants through its client (`ConfirmPurge`), which fills `purged_at`. The log's own copies of its events go with
  retention, and the security log outlives it. `TestDeletingAWorkspacePurgesItEverywhere` deletes one of two
  workspaces with rows in several services and finds no row of it left in any service's tenant-owned table, and all
  of the other's. An alert on a purge not confirmed within a day comes with the events' metrics
  ([observability](#observability)); `UnconfirmedPurges` is its query.
- **Deleting an account** stays a question asked before anything changes (whether a workspace stops it: tenants
  answers through its client, synchronously, as now), then identity's deleting transaction records `user.deleted`.
  Every service holding a person's data follows it: apps revokes their grants and removes them from its memberships
  copy, tenants removes what's left of their memberships and invitations, each service's security log keeps what it
  must and no more. **Exporting an account** stays a synchronous gathering through each service's client while it's
  small; once one service's part can be large, it becomes a job in identity that gathers each part a page at a time,
  writes the file to the private bucket, and emails its link through the outbox, the link's expiry as its `NotAfter`.
- **Verified domains are checked again** by a job in tenants, each domain on its own schedule, with jitter. The first
  check that doesn't find a record records `workspace.domain.check_failed` and enqueues the owners' notice; still gone
  72 hours and 4 checks later, `workspace.domain.unverified` ([checking again](single-sign-on.md#checking-again)).
- **Email to a person** is an outbox side effect (built for invitations, [what uses it](#what-uses-it)): the service
  enqueues its email in its change's transaction, and its handler calls identity's `POST /messages` with the message's
  ID as `Idempotency-Key`. Identity claims the key and enqueues `mail.send` in its own outbox in one transaction,
  answering 202; its handler sends through the mail provider, whose idempotency key is the message's own. Two hops,
  each at least once and each deduplicated, so a person gets the email once. A service's other emails to a person
  (a security notice beside its change) still call `POST /messages` after the commit, and move to the outbox as each
  is next changed.
- **Apps learns of memberships** from tenants' events, closing the gap [workspaces](workspaces.md#members) describes:
  a member leaving takes the workspace out of their grants.

## Observability

Counted per service, subscription and kind, as OpenTelemetry metrics once the API exports them; until then, a log line
per subscription every minute (`events.stats`) and `harbinger events status`, which reads the same numbers.

| Measure                               | What                                                                                         | Alert                                                                 |
| ------------------------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `events.relay.lag`                    | Age of the oldest row in `event_outbox`                                                      | Over 30 seconds for 5 minutes                                         |
| `events.subscription.lag`             | Per subscription: the age of the oldest event after its cursor, and the head less the cursor | Over 5 minutes for 10 minutes; over a day, page: it nears the horizon |
| `events.subscription.halted`          | 1 for a halted subscription                                                                  | Any                                                                   |
| `events.subscription.holder`          | Whether anyone holds the lease                                                               | Unheld for 2 minutes                                                  |
| `events.dead_letters`                 | Unresolved parked events, by subscription and type                                           | Any new one                                                           |
| `outbox.backlog`, `outbox.oldest_due` | Pending messages, by kind, and the age of the oldest due                                     | Oldest due over 10 minutes                                            |
| `outbox.failed`, `outbox.abandoned`   | Messages given up, by kind                                                                   | A rate over the kind's normal                                         |
| `events.recorded`, `events.applied`   | Throughput, by type                                                                          | None: for capacity, against [when we revisit](#when-we-revisit)       |
| `events.listener.connected`           | Whether `LISTEN` is up                                                                       | Down for 10 minutes (a warning: polling covers it)                    |

Each log line carries the subscription, the event's ID and type, and its `request_id` when it has one, never a payload.

### Runbooks

**A stuck subscription** (lag growing, not halted):

1. `harbinger events status --consumer <service>`: who holds the lease, the cursor, the head, the last error.
2. Unheld: the consumer's machines aren't running it; check they're up and that `Run` is started with the
   subscription.
3. Held, and the same batch retrying: a handler is failing; its error is in the logs by subscription. If it's one
   event, it parks after its tries; if it's every event, fix the handler and deploy.
4. Held and slow: the consumer's database is busy (the pacer says so), or the subscription needs partitions.

**A halted subscription:** behind the horizon, or a `Halt`. Fix the cause first, or it halts again. Then rebuild:
`harbinger events reset --consumer <service> --subscription <name> --to head --rebuild`, which runs the subscription's
rebuild (empties its read model) and its backfill, and follows from the head it read. Watch the lag fall to zero.

**A dead letter:** `harbinger events dead-letters --consumer <service>` lists them with their errors. Fix the handler,
deploy, then `harbinger events dead-letters replay <id>` (applies it through the handler now, in its own transaction)
or `discard <id>`, each recorded with who did it.

**Replaying a follower** (a read model found wrong): `harbinger events reset --to <position|time|start>` within the
retention, or a rebuild beyond it. Handlers are idempotent, so a replay over events already applied changes nothing
but what was wrong.

**The relay held back** (relay lag growing, the event outbox filling): the relay's transaction is failing or its lock
is held. Its error is logged; `pg_locks` shows a holder of its advisory lock.

## Proof

Every test against real Postgres through the compose pooler in transaction mode, as the rest of the suite runs, with
two workspaces wherever there's a tenant. The outbox's crashes are real: a child test process killed mid-batch, its
leases then run out ([what it guarantees](#what-it-guarantees)). So are a follower's: a child process holding a
subscription's lease, killed mid-batch. Every type of event conforms, declared, described, versioned and typed down to
each field's JSON name (`TestEveryEventConforms`).

| Test                              | Shows                                                                                                                                                                                                                            | Status                                                                                                                                |
| --------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| Rollback                          | A change rolled back leaves no outbox row and no event; a savepoint rolled back leaves none of its own.                                                                                                                          | Built: `TestRecordedEventsReachTheLogInTheirWorkspaces`, the outbox's                                                                 |
| Crash before commit, after commit | Before: nothing. After, with the process killed before the fast path: the sweep delivers it, and the relay relays it.                                                                                                            | Built for the outbox (`TestAKilledProcessesMessagesAreDeliveredAgain`); the relay by `TestNoEventIsSkipped`                           |
| Crash mid-delivery                | A handler killed after its call out: the message is delivered again after its lease, with the same idempotency key, and the receiver changes once.                                                                               | Built: `TestACrashedDeliveryIsDeliveredAgain`, `TestAKilledProcessesMessagesAreDeliveredAgain`                                        |
| Crash between apply and cursor    | Impossible by construction: a test kills the transaction at every statement and checks the consumer's rows and cursor always agree.                                                                                              | Built for a process killed mid-batch (`TestAKilledFollowerLosesNothing`); every statement, next                                       |
| Two replicas                      | Two processes on one database: every message delivered, every event applied, none twice at once; one relay at a time; leases taken over when one stops.                                                                          | Built: `TestCompetingFollowersApplyEachEventOnce`, `TestTwoRelaysNumberEveryEventOnce`                                                |
| Ordering under contention         | Many transactions changing the same subjects concurrently: every follower sees each subject's events in `subject_version` order, and all followers the same order.                                                               | Built: `TestASubjectsEventsAreInCommitOrder`                                                                                          |
| No skipped event                  | A slow transaction committing after later ones: its event is relayed, never behind a cursor.                                                                                                                                     | Built: `TestNoEventIsSkipped`                                                                                                         |
| The pooler                        | The whole suite through the pooler in transaction mode, and a check that nothing these packages set reaches the next client.                                                                                                     | Built: the whole suite, `TestNothingATransactionSetsReachesTheNextClient`                                                             |
| The direct connection drops       | `LISTEN` killed: events still arrive, within the polling interval, and the listener comes back.                                                                                                                                  | Built: `TestAListenerWakesReadsOnAnotherProcesssRelay`                                                                                |
| A split service                   | Producer and follower in two processes with two databases, the follower reading over the network: the same results as in one process.                                                                                            | Built in one database (`TestTenantsRecordsWorkspaceAndMembershipEvents`, tenants apart); two, next                                    |
| Replay from zero                  | A follower reset to the start of the log re-applies everything, and its read model is unchanged.                                                                                                                                 | Built from a position (`TestAReplayFromAPositionAppliesEverythingAfterIt`); from zero, with `harbinger events reset`                  |
| Behind the horizon                | A cursor older than a truncated partition gets gone, halts, and a rebuild with backfill restores it.                                                                                                                             | The read's refusal built (`TestRetentionEmptiesPastDaysAndReadsBehindAreGone`); the rebuild, next                                     |
| A poison event                    | One event that always fails is parked after its tries and the rest flow; `Halt` stops at it; an unknown version halts and resumes after the follower learns it.                                                                  | Built: `TestAPoisonEventIsParkedAndTheRestFlow`, `TestAHaltingSubscriptionStopsAtThePoison`, `TestAnUnknownVersionHaltsUntilItsKnown` |
| `NotAfter` and `Drop`             | A message past its time is abandoned untried; one dropped by the undoing transaction is never sent.                                                                                                                              | Built: the outbox's                                                                                                                   |
| Tenancy                           | A request in one workspace can't read or write another's outbox, events or dead letters; a follower writes each event only in its workspace; a policy naming `app.worker` outside the platform tables fails `harbinger migrate`. | Built: `TestEventsAreTheirWorkspaces`, `TestAPoisonEventIsParkedAndTheRestFlow`, the outbox's                                         |
| Load                              | A benchmark at 2,500 events a second across 1,000 workspaces for 10 minutes: relay lag under a second at p99, no follower falling behind.                                                                                        | Next                                                                                                                                  |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design the event spine`: this page.
2. Built. `feat(database)`: transactions with after-commit hooks, `AsWorker`, `DATABASE_DIRECT_URL` with its host check, and
   the platform tables' policy template; the `harbinger migrate` check on `app.worker`; the boundaries test's callers.
3. Built. `feat(outbox)`: `internal/outbox`, its table template, the fast path and the sweep, `NotAfter`, `Drop`, retention;
   first used by identity's `POST /messages` becoming 202 with its own `mail.send`, and tenants' invitation emails.
4. Built. `feat(events)`: `internal/events`' producer side: `Type`, `Record`, the event outbox, the relay, the ring-partitioned
   log, the horizon and truncation, the feed endpoint and `Source` over the client; the registry. tenants records its
   membership and workspace events.
5. Built. `feat(events)`: the consumer side: subscriptions, leases, the cursor's compare-and-set, partitions, parking and
   halting, backfill, volatile following; `LISTEN` on the direct connection, making `DATABASE_DIRECT_URL` required
   outside local. `harbinger events` (status, reset, dead letters) and the `events.stats` line follow
   ([open work](open-work.md#the-event-spines-proof)).
6. Built. `feat(webhooks)`: webhooks as a follower: public types in the registry, deliveries from events, delivery on
   `internal/jobs`; the apps design's data model corrected.
7. Built. `feat(tenants)`: `workspace.deleted` followed by every service, purge jobs, `workspace_purges` and its check.
8. `feat(apps)`: the memberships copy, grants losing a workspace their person left, `user.deleted` followed.
9. `feat(securitylog)`: the log in each service's schema, the copy and the merged read; then, a deploy later, dropping
   `securitylog`.
10. `feat(server)`: the edge's membership cache, evicted by tenants' events.
11. `test(events)`: the load benchmark and the split-service test in CI.

## Decided, and when to revisit

| Question                             | Decision                                                                                         | Revisit when                                                                                     |
| ------------------------------------ | ------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------ |
| A broker?                            | No: Postgres alone, a broker behind `Source` later.                                              | Any trigger in [when we revisit](#when-we-revisit).                                              |
| Push or pull across services?        | Pull, long-polled, after a cursor the follower keeps.                                            | The internal transport streams: then a stream behind `Source`, same guarantees.                  |
| Order?                               | Per subject by commit, one log order for every follower; nothing across producers or partitions. | A follower needs order across producers: that's one producer's event, or a join in the follower. |
| How long the log is kept?            | 7 days.                                                                                          | Followers rebuild often because they fall behind it, or replay is something people ask for.      |
| Backfill from history or from state? | From state, through the producer's client.                                                       | A follower needs history no producer keeps as state: that's an audit trail, not the log.         |
| The worker's way across workspaces?  | On the platform tables alone.                                                                    | Never cheaply: decide before the first table.                                                    |
| The edge's membership cache?         | 15 seconds at most, evicted by events.                                                           | A removal must take effect at once: then no cache, and the call per request.                     |
| The security log?                    | Each service's own, read merged through the API.                                                 | The merge's cost shows in its operation's latency, with many more services.                      |

## What we follow

From the playbook, read on 2026-12-09: the transactional outbox and idempotent consumers, ordering per entity with a
version, CloudEvents' binary mode for an envelope, schema evolution by new versions, dead letters watched and replayed
deliberately; queues in Postgres with `SKIP LOCKED` until the traffic measurably competes; a pooler's transaction mode
and what it breaks; webhooks at least once with no promised order; and that events tell others what happened while
the audit store proves it.
