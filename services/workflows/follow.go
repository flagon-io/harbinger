package workflows

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

// Automation follows every producer's public events (docs/engineering/workflows.md#from-events), one subscription to
// each, as webhooks does. For each event in a workspace, in the subscription's transaction, it reads the workflows
// listening for its type (the triggers index), and for each live one: an event trigger whose conditions hold starts a
// run, once however often the event is applied; a date trigger moves the record's timer to the date the event
// carries. The handler calls nothing out: it writes rows and enqueues jobs.

// Producer is a service whose public events can trigger workflows: its log, from its client, and every type it
// declares.
type Producer struct {
	// Source is its log, from its client: tenantsclient.Events(). Nil for a producer whose types are listed alone.
	Source events.Source
	// Types are its declarations; only the public ones can trigger workflows.
	Types []events.Declaration
}

// WithProducers returns the service following these producers' public events, and offering them as triggers.
func (s *Service) WithProducers(ps ...Producer) *Service {
	s.producers = ps
	return s
}

// public is every public type the producers declare, each name once, newest version first.
func (s *Service) public() []events.Declaration {
	var out []events.Declaration
	for _, p := range s.producers {
		for _, t := range p.Types {
			if t.Visibility != events.Public {
				continue
			}
			if i := slices.IndexFunc(out, func(o events.Declaration) bool { return o.Name == t.Name }); i >= 0 {
				if t.Version > out[i].Version {
					out[i] = t
				}
				continue
			}
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b events.Declaration) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// triggerTypes are the names of the types a workflow may follow.
func (s *Service) triggerTypes() []string {
	var out []string
	for _, t := range s.public() {
		out = append(out, t.Name)
	}
	return out
}

// EventFollower implements service.Consumer: a subscription to each producer's public types.
func (s *Service) EventFollower() *events.Follower {
	s.followerOnce.Do(func() {
		var subs []events.Subscription
		for _, p := range s.producers {
			var types []events.Declaration
			for _, t := range p.Types {
				if t.Visibility == events.Public {
					types = append(types, t)
				}
			}
			if len(types) == 0 || p.Source == nil {
				continue
			}
			subs = append(subs, events.Subscription{Name: Name + ".triggers." + p.Source.Name(), Source: p.Source,
				Types: types, Handle: s.applyEvent})
		}
		s.follower = events.NewFollower(s.pool, Name, subs...)
	})
	return s.follower
}

// newest is whether e is in the newest version of its type the producers declare: a workflow follows the name, and
// reads the newest.
func (s *Service) newest(e events.Event) bool {
	for _, t := range s.public() {
		if t.Name == e.Type && t.Version > e.Version {
			return false
		}
	}
	return true
}

// document is e as a run reads it: its envelope less what's the platform's own (where it sits in the log, the
// request that caused it), its data as it came.
func document(e events.Event) (Document, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	var d Document
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	for _, internal := range []string{"position", "source", "request_id", "traceparent"} {
		delete(d, internal)
	}
	return d, nil
}

// applyEvent starts the runs e triggers and moves the timers it moves, in tx, the subscription's, in e's workspace:
// once each, however often e is applied.
func (s *Service) applyEvent(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if e.Workspace == uuid.Nil() || !s.newest(e) {
		return nil // a person's or the platform's, no workspace's workflows; or an older version, beside the newest
	}
	if err := ownerLeft(ctx, tx, e); err != nil {
		return err
	}
	q := store.New(tx)
	workflows, err := q.TriggeredBy(ctx, e.Type)
	if err != nil || len(workflows) == 0 {
		return err
	}
	doc, err := document(e)
	if err != nil {
		return events.Permanent(err)
	}
	chain := causation(e)
	for _, w := range workflows {
		var d Definition
		if err := json.Unmarshal(w.Definition, &d); err != nil {
			return events.Permanent(fmt.Errorf("workflows: workflow %s's definition: %w", w.ID, err))
		}
		switch d.Trigger.Kind {
		case TriggerEvent:
			if w.Status != statusActive || !doc.holds(d.Conditions) {
				continue
			}
			if err := s.start(ctx, tx, q, w, d, origin{key: "event:" + e.ID.String(), eventID: &e.ID,
				eventType: e.Type, subject: e.Subject, subjectID: e.SubjectID, chain: chain}, doc); err != nil {
				return err
			}
		case TriggerDate:
			if ignored, _ := stopped(w.ID, d, chain); ignored {
				continue
			}
			if err := s.moveTimer(ctx, tx, q, w, d, e, doc, chain); err != nil {
				return err
			}
		}
	}
	return nil
}

// causation is the workflows whose runs caused e, oldest first: its actor's chain, when a workflow acted; none when
// anyone else did.
func causation(e events.Event) []uuid.UUID {
	switch {
	case e.Actor.Kind != events.ActorWorkflow:
		return []uuid.UUID{}
	case len(e.Actor.Chain) > 0:
		return e.Actor.Chain
	case e.Actor.ID != uuid.Nil():
		return []uuid.UUID{e.Actor.ID}
	}
	return []uuid.UUID{}
}

// stopped says whether workflow w, defined by d, starts on an event its chain of workflows caused: ignored when it
// doesn't follow other workflows' changes (FromWorkflows, off by default), which is no run at all; or why it's stopped,
// when it's in the chain already (a loop) or the chain is at MaxDepth, which is a run recorded as stopped. Neither for
// an event no workflow caused.
func stopped(w uuid.UUID, d Definition, chain []uuid.UUID) (ignored bool, why string) {
	switch {
	case len(chain) == 0:
		return false, ""
	case !d.Trigger.FromWorkflows:
		return true, ""
	case slices.Contains(chain, w):
		return false, "Stopped as a loop: what started it was this workflow's own change, through the workflows " +
			"that followed it."
	case len(chain) >= MaxDepth:
		return false, "Stopped for depth: what started it came at the end of a chain of " + strconv.Itoa(MaxDepth) +
			" workflows, each started by the one before."
	}
	return false, ""
}

// origin is what starts a run: its key, unique per workflow (an event's ID, or a timer's record and moment), the
// event it read, its subject, and the chain of workflows whose runs caused it.
type origin struct {
	key                string
	eventID            *uuid.UUID
	eventType, subject string
	subjectID          uuid.UUID
	chain              []uuid.UUID
}

// start makes a run of w for o, and its job, in tx: nothing when one was made for it before; a run recorded as
// stopped, with no job, when its chain of workflows says (stopped); and nothing when w has started LoopRuns for the
// record in the last LoopWindow, the backstop for any loop the chain misses.
func (s *Service) start(ctx context.Context, tx pgx.Tx, q *store.Queries, w store.WorkflowsWorkflow, d Definition,
	o origin, doc Document) error {
	ignored, why := stopped(w.ID, d, o.chain)
	if ignored {
		return nil
	}
	raw, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		return err
	}
	if why != "" {
		chain := o.chain[max(0, len(o.chain)-MaxDepth):]
		slog.WarnContext(ctx, "a workflow's run was stopped by its chain", "workflow_id", w.ID.String(),
			"depth", len(o.chain))
		_, err := q.InsertStoppedRun(ctx, store.InsertStoppedRunParams{WorkflowID: w.ID,
			WorkflowVersion: w.DefinitionVersion, TriggerKey: o.key, EventID: o.eventID, EventType: o.eventType,
			Subject: o.subject, SubjectID: o.subjectID, Document: raw, Causation: chain, Error: &why})
		return err
	}
	recent, err := q.RecentRuns(ctx, store.RecentRunsParams{WorkflowID: w.ID, SubjectID: o.subjectID,
		Since: s.now().Add(-LoopWindow)})
	if err != nil {
		return err
	}
	if recent >= LoopRuns {
		slog.WarnContext(ctx, "a workflow started too many runs for one record: stopped as a loop",
			"workflow_id", w.ID.String(), "runs", recent)
		return nil
	}
	r, err := q.InsertRun(ctx, store.InsertRunParams{WorkflowID: w.ID, WorkflowVersion: w.DefinitionVersion,
		TriggerKey: o.key, EventID: o.eventID, EventType: o.eventType, Subject: o.subject, SubjectID: o.subjectID,
		Document: raw, Causation: o.chain})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // started before, when the event was applied before
	}
	if err != nil {
		return err
	}
	return enqueueRun(ctx, tx, w.TenantID, r.ID)
}

// timerKey is a date trigger's timer's job's key: one per workflow and record.
func timerKey(workflow, subject uuid.UUID) string { return workflow.String() + ":" + subject.String() }

type timerJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Workflow  uuid.UUID `json:"workflow_id"`
	Subject   uuid.UUID `json:"subject_id"`
	FiresAt   time.Time `json:"fires_at"`
}

// moveTimer sets the record's timer from e: to the date it carries, offset, with its document; or, carrying no date
// there, keeps its time with the newer document. A date that has passed takes the timer away: it never fires late.
func (s *Service) moveTimer(ctx context.Context, tx pgx.Tx, q *store.Queries, w store.WorkflowsWorkflow,
	d Definition, e events.Event, doc Document, chain []uuid.UUID) error {
	raw, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		return err
	}
	chain = chain[max(0, len(chain)-MaxDepth):]
	at, ok := d.Trigger.firesAt(doc)
	if !ok {
		_, err := q.TouchTimerDocument(ctx, store.TouchTimerDocumentParams{WorkflowID: w.ID, SubjectID: e.SubjectID,
			EventID: e.ID, EventType: e.Type, Document: raw, Causation: chain})
		return err
	}
	cur, err := q.GetTimer(ctx, store.GetTimerParams{WorkflowID: w.ID, SubjectID: e.SubjectID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	case cur.FiresAt.Equal(at):
		_, err := q.TouchTimerDocument(ctx, store.TouchTimerDocumentParams{WorkflowID: w.ID, SubjectID: e.SubjectID,
			EventID: e.ID, EventType: e.Type, Document: raw, Causation: chain})
		return err
	}
	key := timerKey(w.ID, e.SubjectID)
	if err := queue.Cancel(ctx, tx, timerKind, key); err != nil {
		return err
	}
	if !at.After(s.now()) {
		return q.DeleteTimer(ctx, store.DeleteTimerParams{WorkflowID: w.ID, SubjectID: e.SubjectID})
	}
	if _, err := q.UpsertTimer(ctx, store.UpsertTimerParams{WorkflowID: w.ID, SubjectID: e.SubjectID,
		Subject: e.Subject, FiresAt: at, EventID: e.ID, EventType: e.Type, Document: raw,
		Causation: chain}); err != nil {
		return err
	}
	_, err = queue.Enqueue(ctx, tx, timerKind, timerJob{Workspace: w.TenantID, Workflow: w.ID, Subject: e.SubjectID,
		FiresAt: at}, jobs.Key(key), jobs.RunAt(at))
	return err
}

// timerJob fires a date trigger's timer once it's due: a run, if the workflow is active and its conditions hold of
// the record's latest document. A timer moved since, or gone, is nothing: the job of its new time fires it.
func (s *Service) timerJob(ctx context.Context, j jobs.Job) error {
	var p timerJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	ctx = tenancy.WithTenant(ctx, p.Workspace)
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		t, err := q.GetTimer(ctx, store.GetTimerParams{WorkflowID: p.Workflow, SubjectID: p.Subject})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !t.FiresAt.Equal(p.FiresAt) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := q.DeleteTimer(ctx, store.DeleteTimerParams{WorkflowID: p.Workflow, SubjectID: p.Subject}); err != nil {
			return err
		}
		w, err := q.GetWorkflow(ctx, p.Workflow)
		if err != nil {
			return err
		}
		var d Definition
		if err := json.Unmarshal(w.Definition, &d); err != nil {
			return jobs.Fail(err)
		}
		var doc Document
		if err := json.Unmarshal(t.Document, &doc); err != nil {
			return jobs.Fail(err)
		}
		if w.DeletedAt != nil || w.Status != statusActive || d.Trigger.Kind != TriggerDate || !doc.holds(d.Conditions) {
			return nil
		}
		key := "date:" + t.SubjectID.String() + ":" + strconv.FormatInt(t.FiresAt.Unix(), 10)
		return s.start(ctx, tx, q, w, d, origin{key: key, eventID: &t.EventID, eventType: t.EventType,
			subject: t.Subject, subjectID: t.SubjectID, chain: t.Causation}, doc)
	})
}
