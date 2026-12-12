package events_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// schema is the tests' own: a service's events, as one keeps them.
const schema = "events_test"

// changed is the tests' payload.
type changed struct {
	Team typeid.TeamID `json:"team_id"`
	N    int           `json:"n"`
}

var teamChanged = events.Type[changed]{Name: "test.team.changed", Version: 1, Subject: "team",
	Visibility: events.Internal, Description: "A team changed, for the tests."}

// noted is a payload that can be too large.
type noted struct {
	Text string `json:"text"`
}

var teamNoted = events.Type[noted]{Name: "test.team.noted", Version: 1, Subject: "team",
	Visibility: events.Internal, Description: "A note on a team, for the tests."}

func open(t *testing.T) (*pgxpool.Pool, *events.Log) {
	t.Helper()
	pool := databasetest.Open(t, events.Migrations(schema), events.FollowerMigrations(schema))
	return pool, newLog(pool)
}

func newLog(pool *pgxpool.Pool) *events.Log {
	return events.NewLog(pool, schema, teamChanged.Declared(), teamNoted.Declared())
}

// record records n teamChanged events about team in tenant (none: zero), each in its own transaction.
func record(t *testing.T, pool *pgxpool.Pool, l *events.Log, tenant uuid.UUID, team typeid.TeamID, n int) {
	t.Helper()
	for i := range n {
		fn := func(tx pgx.Tx) error {
			_, err := teamChanged.Record(t.Context(), tx, l, team, changed{Team: team, N: i})
			return err
		}
		var err error
		if tenant == uuid.Nil() {
			err = database.InTx(t.Context(), pool, fn)
		} else {
			err = database.InTenant(t.Context(), pool, tenant, fn)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// drain relays everything committed, then reads the log from after, keeping what keep wants: the events, and the
// position read through.
func drain(t *testing.T, l *events.Log, after events.Position, keep func(events.Event) bool) ([]events.Event,
	events.Position) {
	t.Helper()
	if err := settle(t.Context(), l); err != nil {
		t.Fatal(err)
	}
	var out []events.Event
	for {
		b, err := l.Read(t.Context(), after, events.Filter{}, events.ReadLimit, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range b.Events {
			if keep(e) {
				out = append(out, e)
			}
		}
		if b.Through == after {
			return out, after
		}
		after = b.Through
		if after >= b.Head {
			return out, after
		}
	}
}

// settle relays until every committed event is in the log.
func settle(ctx context.Context, l *events.Log) error { return l.Settle(ctx) }

func about(team typeid.TeamID) func(events.Event) bool {
	return func(e events.Event) bool { return e.SubjectID == team.UUID() }
}

// An event is recorded with its change, in its workspace, and relayed into the log with the whole envelope: its
// subject, its version, who did it, what else it concerns. A change rolled back, or a savepoint rolled back, leaves
// none.
func TestRecordedEventsReachTheLogInTheirWorkspaces(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	ctx := t.Context()
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	person := uuid.NewV7()
	ctx = auth.WithPrincipal(ctx, auth.Principal{User: person, Kind: credential.Session, CredentialID: uuid.NewV7()})
	team, other := typeid.TeamID(uuid.NewV7()), typeid.UserID(uuid.NewV7())
	start := head(t, l)
	for _, tenant := range []uuid.UUID{a, b} {
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			if _, err := teamChanged.Record(ctx, tx, l, team, changed{Team: team, N: 1}, other); err != nil {
				return err
			}
			// A savepoint rolled back takes its event with it.
			err := database.InTx(ctx, tx, func(tx pgx.Tx) error {
				if _, err := teamChanged.Record(ctx, tx, l, team, changed{Team: team, N: 99}); err != nil {
					return err
				}
				return errors.New("undone")
			})
			if err == nil {
				t.Error("the savepoint wasn't rolled back")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A change rolled back leaves none.
	_ = database.InTenant(ctx, pool, a, func(tx pgx.Tx) error {
		if _, err := teamChanged.Record(ctx, tx, l, team, changed{Team: team, N: 98}); err != nil {
			t.Fatal(err)
		}
		return errors.New("rolled back")
	})
	got, _ := drain(t, l, start, about(team))
	if len(got) != 2 {
		t.Fatalf("logged %+v, want one event in each workspace", got)
	}
	for i, tenant := range []uuid.UUID{a, b} {
		e := got[i]
		var data changed
		if err := json.Unmarshal(e.Data, &data); err != nil {
			t.Fatal(err)
		}
		if e.Workspace != tenant || e.Type != teamChanged.Name || e.Version != 1 || e.Source != schema ||
			e.Subject != "team/"+team.String() || e.SubjectID != team.UUID() || e.SubjectVersion != 1 ||
			!reflect.DeepEqual(e.Actor, events.Actor{Kind: events.ActorUser, ID: person}) || e.Subjects["user_id"] != other.UUID() ||
			data.N != 1 || e.Position <= start || e.OccurredAt.IsZero() || e.OccurredAt.Location() != time.UTC {
			t.Errorf("event %d: %+v (data %+v), want the whole envelope, in %s", i, e, data, tenant)
		}
	}
	if got[1].Position <= got[0].Position {
		t.Errorf("positions %d then %d, want them in the order relayed", got[0].Position, got[1].Position)
	}
}

func head(t *testing.T, l *events.Log) events.Position {
	t.Helper()
	b, err := l.Read(t.Context(), 0, events.Filter{Types: []string{"test.none.ever"}}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	return b.Head
}

// Recording refuses a type the log wasn't made with, a transaction it can't hook, a payload too large, and no subject,
// writing nothing.
func TestRecordRefuses(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	ctx := t.Context()
	start := head(t, l)
	team := typeid.TeamID(uuid.NewV7())
	undeclared := events.Type[changed]{Name: "test.team.undeclared", Version: 1, Subject: "team",
		Visibility: events.Internal, Description: "Never declared."}
	err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := undeclared.Record(ctx, tx, l, team, changed{})
		return err
	})
	if !errors.Is(err, events.ErrUndeclared) {
		t.Errorf("an undeclared type: %v, want ErrUndeclared", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := teamChanged.Record(ctx, tx, l, team, changed{}); !errors.Is(err, database.ErrNoHooks) {
		t.Errorf("a transaction from the pool: %v, want ErrNoHooks", err)
	}
	_ = tx.Rollback(ctx)
	err = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := teamNoted.Record(ctx, tx, l, team, noted{Text: strings.Repeat("x", events.MaxData)})
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("a payload too large: %v, want it refused", err)
	}
	err = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := teamChanged.Record(ctx, tx, l, typeid.TeamID{}, changed{})
		return err
	})
	if err == nil {
		t.Error("an event about nothing was recorded")
	}
	got, _ := drain(t, l, start, about(team))
	if len(got) != 0 {
		t.Errorf("logged %+v, want nothing", got)
	}
}

// A subject's events reach the log in the order their changes committed, each its subject's next version, however
// many transactions change it at once while the relay runs; each workspace's subject is its own.
func TestASubjectsEventsAreInCommitOrder(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	start := head(t, l)
	team := typeid.TeamID(uuid.NewV7())
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	ctx, stop := context.WithCancel(t.Context())
	relayed := make(chan struct{})
	go func() {
		defer close(relayed)
		_ = l.Run(ctx)
	}()
	var wg sync.WaitGroup
	const writers, each = 8, 10
	for w := range writers {
		tenant := a
		if w%2 == 1 {
			tenant = b
		}
		wg.Go(func() { record(t, pool, l, tenant, team, each) })
	}
	wg.Wait()
	stop()
	<-relayed
	got, _ := drain(t, l, start, about(team))
	if len(got) != writers*each {
		t.Fatalf("logged %d events, want %d", len(got), writers*each)
	}
	last := map[uuid.UUID]int64{}
	for _, e := range got {
		if e.SubjectVersion != last[e.Workspace]+1 {
			t.Fatalf("in %s, version %d after %d: want each next, in the log's order", e.Workspace,
				e.SubjectVersion, last[e.Workspace])
		}
		last[e.Workspace] = e.SubjectVersion
	}
	if last[a] != writers/2*each || last[b] != writers/2*each {
		t.Errorf("versions reached %v, want %d in each workspace", last, writers/2*each)
	}
}

// A transaction that recorded its event first but commits last is still relayed, after what committed before it: a
// cursor never skips an event.
func TestNoEventIsSkipped(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	ctx := t.Context()
	start := head(t, l)
	slow, fast := typeid.TeamID(uuid.NewV7()), typeid.TeamID(uuid.NewV7())
	tenant := databasetest.NewTenant()
	recorded := make(chan struct{})
	commit := make(chan struct{})
	done := make(chan error)
	go func() {
		done <- database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			if _, err := teamChanged.Record(ctx, tx, l, slow, changed{Team: slow}); err != nil {
				return err
			}
			close(recorded)
			<-commit
			return nil
		})
	}()
	<-recorded
	record(t, pool, l, tenant, fast, 1)
	got, cursor := drain(t, l, start, func(e events.Event) bool { return e.SubjectID == slow.UUID() || e.SubjectID == fast.UUID() })
	if len(got) != 1 || got[0].SubjectID != fast.UUID() {
		t.Fatalf("before the slow commit: %+v, want the fast one alone", got)
	}
	close(commit)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got, _ = drain(t, l, cursor, about(slow))
	if len(got) != 1 || got[0].Position <= cursor {
		t.Fatalf("after the slow commit, from %d: %+v, want its event after the cursor", cursor, got)
	}
}

// Two replicas relaying at once number every event once: positions unique and gap-free.
func TestTwoRelaysNumberEveryEventOnce(t *testing.T) {
	t.Parallel()
	pool, first := open(t)
	second := newLog(pool)
	start := head(t, first)
	team := typeid.TeamID(uuid.NewV7())
	ctx, stop := context.WithCancel(t.Context())
	var relays sync.WaitGroup
	for _, l := range []*events.Log{first, second} {
		relays.Go(func() { _ = l.Run(ctx) })
	}
	var writers sync.WaitGroup
	for range 6 {
		writers.Go(func() { record(t, pool, first, databasetest.NewTenant(), team, 50) })
	}
	writers.Wait()
	stop()
	relays.Wait()
	got, through := drain(t, first, start, about(team))
	seen := map[events.Position]bool{}
	for _, e := range got {
		if seen[e.Position] {
			t.Fatalf("position %d given twice", e.Position)
		}
		seen[e.Position] = true
	}
	if len(got) != 300 {
		t.Errorf("logged %d, want 300", len(got))
	}
	// Every position from the start to where the read reached is one event, whoever recorded it.
	var count, lowest, highest int64
	err := database.AsWorker(t.Context(), pool, schema, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*), coalesce(min(position), 0), coalesce(max(position), 0)
			FROM events_test.events WHERE position > $1 AND position <= $2`, start, through).
			Scan(&count, &lowest, &highest)
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != highest-lowest+1 || lowest != int64(start)+1 {
		t.Errorf("positions %d to %d hold %d events, want them gap-free from %d", lowest, highest, count, start+1)
	}
}

// A workspace's transaction sees only its own events and versions; the service's worker sees every workspace's, and
// another service's worker none of them.
func TestEventsAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	ctx := t.Context()
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	record(t, pool, l, a, team, 1)
	record(t, pool, l, b, team, 1)
	count := func(tx pgx.Tx, table string) int {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM events_test.`+table+` WHERE subject_id = $1`,
			team.UUID()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Before the relay: the event outbox; after: the log. Another test's relay may move an event from one to the
	// other meanwhile, in one transaction, so it's counted in either.
	recorded := func(tx pgx.Tx) int {
		var n int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM events_test.event_outbox WHERE subject_id = $1) +
			(SELECT count(*) FROM events_test.events WHERE subject_id = $1)`, team.UUID()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	_ = database.InTenant(ctx, pool, a, func(tx pgx.Tx) error {
		if n := recorded(tx); n != 1 {
			t.Errorf("workspace A sees %d of the events, outboxed or logged, want its own one", n)
		}
		if n := count(tx, "event_subject_versions"); n != 1 {
			t.Errorf("workspace A sees %d subject versions, want its own one", n)
		}
		return nil
	})
	_ = database.AsWorker(ctx, pool, schema, func(tx pgx.Tx) error {
		if n := recorded(tx); n != 2 {
			t.Errorf("the worker sees %d of the events, outboxed or logged, want both", n)
		}
		return nil
	})
	drain(t, l, 0, func(events.Event) bool { return false })
	_ = database.InTenant(ctx, pool, a, func(tx pgx.Tx) error {
		if n := count(tx, "events"); n != 1 {
			t.Errorf("workspace A sees %d logged events, want its own one", n)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events_test.event_outbox (tenant_id, id, type, version, subject,
			subject_id, subject_version, subjects, actor, data) VALUES ($1, $2, 'x.y.z', 1, 'team/x', $2, 1, '{}',
			'{}', '{}')`, b, uuid.NewV7()); err == nil {
			t.Error("workspace A recorded an event as B's")
		}
		return nil
	})
	_ = database.AsWorker(ctx, pool, "tenants", func(tx pgx.Tx) error {
		if n := count(tx, "events"); n != 0 {
			t.Errorf("another service's worker sees %d of the workspaces' events, want none", n)
		}
		return nil
	})
}

// The feed serves the log to a follower through a producer's client, in process and remote alike: the same
// envelope, and a read waiting for an event answers as soon as one is relayed.
func TestTheFeedServesTheLog(t *testing.T) {
	t.Parallel()
	pool, l := open(t)
	start := head(t, l)
	keys := servicetoken.Ephemeral()
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, l.Feed)
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"producer": mux})
	sources := map[string]events.Source{
		"in process": events.Remote(rpc.InProcess("producer", mux, keys), schema),
		"remote":     events.Remote(rpc.Remote("producer", srv.URL, keys.Signer), schema),
	}
	tenant := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	record(t, pool, l, tenant, team, 1)
	want, _ := drain(t, l, start, about(team))
	if len(want) != 1 {
		t.Fatalf("logged %+v, want one", want)
	}
	for name, src := range sources {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b, err := src.Read(t.Context(), want[0].Position-1, events.Filter{Types: []string{teamChanged.Name}}, 1, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(b.Events) != 1 || !same(b.Events[0], want[0]) || b.Through != want[0].Position {
				t.Fatalf("read %+v through %d, want %+v", b.Events, b.Through, want[0])
			}
			// A long poll: answered once an event is there, not at its wait's end.
			next := typeid.TeamID(uuid.NewV7())
			began := time.Now()
			wrote := make(chan struct{})
			defer func() { <-wrote }()
			go func() {
				defer close(wrote)
				time.Sleep(200 * time.Millisecond)
				record(t, pool, l, tenant, next, 1)
				if err := settle(context.WithoutCancel(t.Context()), l); err != nil {
					t.Error(err)
				}
			}()
			from := b.Head
			for {
				b, err = src.Read(t.Context(), from, events.Filter{Types: []string{teamChanged.Name}}, 10,
					10*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(b.Events, func(e events.Event) bool { return e.SubjectID == next.UUID() }) {
					break
				}
				from = b.Through
			}
			if waited := time.Since(began); waited > 5*time.Second {
				t.Errorf("the long poll answered after %v, want as soon as the event was relayed", waited)
			}
		})
	}
}

func same(a, b events.Event) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

// The envelope on the wire: snake_case, TypeIDs, UTC, the workspace null when there's none, and read back whole.
func TestTheEnvelope(t *testing.T) {
	t.Parallel()
	workspace, team, user, app := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	at := time.Date(2026, 12, 10, 1, 2, 3, 0, time.FixedZone("x", 3600))
	e := events.Event{ID: uuid.NewV7(), Type: "test.team.changed", Version: 2, Source: "tenants", Position: 7,
		Workspace: workspace, Actor: events.Actor{Kind: events.ActorApp, ID: app, User: user},
		Subject: "team/" + typeid.TeamID(team).String(), SubjectID: team, SubjectVersion: 3,
		Subjects: map[string]uuid.UUID{"user_id": user}, OccurredAt: at, RequestID: "r1", Data: []byte(`{"n":1}`)}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]any{"id": typeid.EventID(e.ID).String(), "type": "test.team.changed",
		"version": 2.0, "source": "tenants", "position": 7.0, "workspace_id": typeid.WorkspaceID(workspace).String(),
		"subject": e.Subject, "subject_version": 3.0, "occurred_at": "2026-12-10T00:02:03Z", "request_id": "r1"} {
		if fields[name] != want {
			t.Errorf("%s is %v, want %v", name, fields[name], want)
		}
	}
	actor, _ := fields["actor"].(map[string]any)
	if actor["kind"] != "app" || actor["id"] != typeid.AppID(app).String() ||
		actor["user_id"] != typeid.UserID(user).String() {
		t.Errorf("actor is %v", actor)
	}
	if subjects, _ := fields["subjects"].(map[string]any); subjects["user_id"] != typeid.UserID(user).String() {
		t.Errorf("subjects are %v", fields["subjects"])
	}
	var back events.Event
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	e.OccurredAt = e.OccurredAt.UTC()
	if !same(back, e) || back.SubjectID != team || !reflect.DeepEqual(back.Actor, e.Actor) {
		t.Errorf("read back %+v, want %+v", back, e)
	}
	e.Workspace = uuid.Nil()
	raw, _ = json.Marshal(e)
	if !strings.Contains(string(raw), `"workspace_id":null`) {
		t.Errorf("no workspace: %s, want workspace_id null", raw)
	}
}

// A workflow's change names the workflow as who did it, its owner beside it, its run, and the chain of workflows that
// led to it, on the wire and read back.
func TestAWorkflowActor(t *testing.T) {
	t.Parallel()
	workflow, upstream, owner, run, team := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	e := events.Event{ID: uuid.NewV7(), Type: "test.team.changed", Version: 1, Source: "tenants", Position: 1,
		Workspace: uuid.NewV7(), Actor: events.Actor{Kind: events.ActorWorkflow, ID: workflow, User: owner, Run: run,
			Chain: []uuid.UUID{upstream, workflow}},
		Subject: "team/" + typeid.TeamID(team).String(), SubjectID: team, SubjectVersion: 1,
		Subjects: map[string]uuid.UUID{}, OccurredAt: time.Now().UTC(), Data: []byte(`{}`)}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var fields struct {
		Actor map[string]any `json:"actor"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	a := fields.Actor
	chain, _ := a["chain"].([]any)
	if a["kind"] != "workflow" || a["id"] != typeid.WorkflowID(workflow).String() ||
		a["user_id"] != typeid.UserID(owner).String() || a["run_id"] != typeid.WorkflowRunID(run).String() ||
		len(chain) != 2 || chain[0] != typeid.WorkflowID(upstream).String() {
		t.Errorf("actor is %v", a)
	}
	var back events.Event
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Actor, e.Actor) {
		t.Errorf("read back %+v, want %+v", back.Actor, e.Actor)
	}
}

// The registry refuses a type declared twice, outside its producer's namespaces, in another's namespace, public
// without a scope or with one the catalog doesn't have, or without a description.
func TestTheRegistryRefuses(t *testing.T) {
	t.Parallel()
	ok := events.Type[changed]{Name: "test.team.changed", Version: 1, Subject: "team", Visibility: events.Public,
		Scope: "teams:read", Description: "A team changed."}
	cases := map[string]func(*events.Registry) error{
		"twice": func(r *events.Registry) error {
			return r.Register("tests", []string{"test"}, ok.Declared(), ok.Declared())
		},
		"outside its namespaces": func(r *events.Registry) error {
			return r.Register("tests", []string{"other"}, ok.Declared())
		},
		"another's namespace": func(r *events.Registry) error {
			if err := r.Register("tests", []string{"test"}, ok.Declared()); err != nil {
				t.Fatal(err)
			}
			return r.Register("others", []string{"test"})
		},
		"public without a scope": func(r *events.Registry) error {
			d := ok
			d.Scope = ""
			return r.Register("tests", []string{"test"}, d.Declared())
		},
		"a scope not in the catalog": func(r *events.Registry) error {
			d := ok
			d.Scope = "teams:fly"
			return r.Register("tests", []string{"test"}, d.Declared())
		},
		"no description": func(r *events.Registry) error {
			d := ok
			d.Description = ""
			return r.Register("tests", []string{"test"}, d.Declared())
		},
		"a bad name": func(r *events.Registry) error {
			d := ok
			d.Name = "test"
			return r.Register("tests", []string{"test"}, d.Declared())
		},
	}
	for name, register := range cases {
		if err := register(events.NewRegistry()); err == nil {
			t.Errorf("%s: registered", name)
		}
	}
	r := events.NewRegistry()
	v2 := ok
	v2.Version = 2
	if err := r.Register("tests", []string{"test"}, ok.Declared(), v2.Declared()); err != nil {
		t.Fatal(err)
	}
	if got := r.Types(); len(got) != 2 || got[0].Version != 1 || got[1].Version != 2 || got[0].Source != "tests" {
		t.Errorf("registered %+v, want both versions, the first first", got)
	}
}

// The log keeps Retention: the relay empties a partition whose day is past it before it writes, recording the newest
// position it held as the horizon, and a read from behind the horizon is gone, in process and over the feed, rather
// than a silent gap. A schema of its own, since emptying a partition empties it for every test.
func TestRetentionEmptiesPastDaysAndReadsBehindAreGone(t *testing.T) {
	t.Parallel()
	const own = "events_retention_test"
	pool := databasetest.Open(t, events.Migrations(own))
	ctx := t.Context()
	l := events.NewLog(pool, own, teamChanged.Declared())
	// Three events relayed ten days ago, as a log left that long holds them.
	var start events.Position
	err := database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT position FROM events_retention_test.event_head FOR UPDATE`).
			Scan(&start); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events_retention_test.events (position, day, ring, tenant_id, id, type,
				version, subject, subject_id, subject_version, subjects, actor, data, occurred_at, request_id)
			SELECT $1 + n, d.day, d.day % $3, $2, uuidv7(), 'test.team.changed', 1, 'team/x', uuidv7(), 1, '{}',
				'{"kind": "system"}', '{}', now() - interval '10 days', ''
			FROM generate_series(1, 3) n, (SELECT floor(extract(epoch FROM now()) / 86400)::int - 10 AS day) d`,
			start, databasetest.NewTenant(), events.Ring); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE events_retention_test.event_head SET position = $1`, start+3)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	team := typeid.TeamID(uuid.NewV7())
	err = database.InTenant(ctx, pool, databasetest.NewTenant(), func(tx pgx.Tx) error {
		_, err := teamChanged.Record(ctx, tx, l, team, changed{Team: team})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := l.RelayOnce(ctx); err != nil || n != 1 {
		t.Fatalf("relayed %d (%v), want the new event", n, err)
	}
	if _, err := l.Read(ctx, start, events.Filter{}, 10, 0); !errors.Is(err, events.ErrGone) {
		t.Errorf("a read from before the emptied days: %v, want ErrGone", err)
	}
	b, err := l.Read(ctx, start+3, events.Filter{}, 10, 0)
	if err != nil || len(b.Events) != 1 || b.Events[0].SubjectID != team.UUID() || b.Horizon != start+3 ||
		b.Events[0].Position != start+4 {
		t.Fatalf("a read from the horizon: %+v (%v), want the new event at %d, the horizon at %d", b, err, start+4,
			start+3)
	}
	keys := servicetoken.Ephemeral()
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, l.Feed)
	feed := events.Remote(rpc.InProcess("producer", mux, keys), own)
	if _, err := feed.Read(ctx, start, events.Filter{}, 10, 0); !errors.Is(err, events.ErrGone) {
		t.Errorf("over the feed, from before the emptied days: %v, want ErrGone", err)
	}
	var left int
	err = database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM events_retention_test.events WHERE position > $1 AND position <= $2`,
			start, start+3).
			Scan(&left)
	})
	if err != nil || left != 0 {
		t.Errorf("%d events past retention kept (%v), want none", left, err)
	}
}

// The app role empties a partition only through its schema's function, and only as that schema's worker: a
// workspace's transaction, another schema's worker, or a partition outside the ring is refused.
func TestOnlyTheWorkerEmptiesAPartition(t *testing.T) {
	t.Parallel()
	const own = "events_empty_test"
	pool := databasetest.Open(t, events.Migrations(own), events.Migrations("events_empty_other_test"))
	ctx := t.Context()
	call := func(tx pgx.Tx, ring int) error {
		_, err := tx.Exec(ctx, `SELECT events_empty_test.empty_event_partition($1)`, ring)
		return err
	}
	refused := func(name, code string, err error) {
		t.Helper()
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != code {
			t.Errorf("%s: %v, want SQLSTATE %s", name, err, code)
		}
	}
	refused("a workspace's transaction", "42501", database.InTenant(ctx, pool, databasetest.NewTenant(),
		func(tx pgx.Tx) error { return call(tx, 0) }))
	refused("another schema's worker", "42501", database.AsWorker(ctx, pool, "events_empty_other_test",
		func(tx pgx.Tx) error { return call(tx, 0) }))
	refused("a partition outside the ring", "22023", database.AsWorker(ctx, pool, own,
		func(tx pgx.Tx) error { return call(tx, events.Ring) }))
	if err := database.AsWorker(ctx, pool, own, func(tx pgx.Tx) error { return call(tx, 0) }); err != nil {
		t.Errorf("the schema's worker: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE events_empty_test.events_00`); err == nil {
		t.Error("the app role truncated a partition itself")
	}
}
