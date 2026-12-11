package workflows

import (
	"context"
	"encoding/json/v2"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

// A run's actions run in order as one job (workflows.run), keyed by the run, so a run never has two actions going
// at once. For each, the job reads the run and the definition it pinned, takes the action outside any transaction,
// then records its attempt and moves the run on in one, conditional on the run still being where it left it. A
// machine that stops mid-action loses its lease, the job runs again, and the action's idempotency key, the run's and
// the step's, the same on every attempt, makes its call change nothing the second time
// (docs/engineering/workflows.md#retries-and-idempotency).

// The states of a run.
const (
	runQueued    = "queued"
	runRunning   = "running"
	runRetrying  = "retrying"
	runSucceeded = "succeeded"
	runFailed    = "failed"
	// runStopped is a run its chain of workflows stopped before it acted: a loop, or past MaxDepth (follow.go).
	runStopped = "stopped"
)

// The states of a workflow.
const (
	statusActive = "active"
	statusPaused = "paused"
)

// Retries is when an action failing on what may pass is tried again, each after the attempt before, ±20%: 8 attempts
// over under 4 hours, well inside the day an idempotency key is remembered, so a retry is always recognized. After the
// last, the run fails.
var Retries = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour}

// MaxAttempts is how many times an action is tried.
var MaxAttempts = len(Retries) + 1

type runJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Run       uuid.UUID `json:"run_id"`
}

// enqueueRun makes the run's job, in tx: one queued at a time per run.
func enqueueRun(ctx context.Context, tx pgx.Tx, tenant, run uuid.UUID) error {
	_, err := queue.Enqueue(ctx, tx, runKind, runJob{Workspace: tenant, Run: run}, jobs.Key(run.String()))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil // already queued: it'll take the run from where it is
	}
	if err != nil {
		return err
	}
	return scheduleRetention(ctx, tx, tenant)
}

// stepKey is an action's idempotency key: its run and its place in it, never the attempt.
func stepKey(run uuid.UUID, position int32) string {
	return typeid.WorkflowRunID(run).String() + ":" + strconv.Itoa(int(position))
}

func jittered(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // jitter, not a secret
}

func (s *Service) runJob(ctx context.Context, j jobs.Job) error {
	var p runJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	ctx = tenancy.WithTenant(ctx, p.Workspace)
	for {
		again, err := s.step(ctx, p.Workspace, p.Run)
		if err != nil || again == 0 {
			return err
		}
		if again > 0 {
			return jobs.Again(again)
		}
	}
}

// step takes the run's next action, and records how it went: it answers -1 to take the next, 0 when the run has
// ended (or isn't there), or how long to wait before trying the action again.
func (s *Service) step(ctx context.Context, tenant, id uuid.UUID) (time.Duration, error) {
	var (
		r     store.WorkflowsRun
		def   Definition
		owner uuid.UUID
		tries int32
	)
	err := database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if r, err = q.GetRun(ctx, id); err != nil {
			return err
		}
		w, err := q.GetWorkflow(ctx, r.WorkflowID)
		if err != nil {
			return err
		}
		owner = w.OwnerID
		v, err := q.GetWorkflowVersion(ctx, store.GetWorkflowVersionParams{WorkflowID: r.WorkflowID,
			Version: r.WorkflowVersion})
		if err != nil {
			return err
		}
		if err := json.Unmarshal(v.Definition, &def); err != nil {
			return jobs.Fail(err)
		}
		st, err := q.GetStep(ctx, store.GetStepParams{RunID: id, Position: r.Position})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			tries = st.Attempts
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if r.Status == runSucceeded || r.Status == runFailed || r.Status == runStopped {
		return 0, nil
	}
	if int(r.Position) >= len(def.Actions) {
		return 0, s.settle(ctx, tenant, r, func(q *store.Queries) error {
			_, err := q.SetRun(ctx, store.SetRunParams{ID: r.ID, Status: runSucceeded, Position: r.Position})
			return err
		})
	}

	var doc Document
	if err := json.Unmarshal(r.Document, &doc); err != nil {
		return 0, jobs.Fail(err)
	}
	a := def.Actions[r.Position]
	input := doc.renderAll(a.Input)
	rawInput, err := json.Marshal(input, json.Deterministic(true))
	if err != nil {
		return 0, err
	}
	var out any
	kind, ok := s.actions()[a.Type]
	if !ok {
		err = failed("%s can't be taken here: its service isn't reachable", a.Type)
	} else {
		// The run acts as its workflow, owned by its owner now, carrying the chain that led to it, itself last: what the
		// events its changes cause carry, so no workflow in it starts on them again.
		chain := append(slices.Clone(r.Causation), r.WorkflowID)
		out, err = kind.do(ctx, s, call{Workspace: typeid.WorkspaceID(tenant), Workflow: typeid.WorkflowID(r.WorkflowID),
			Owner: owner, Run: typeid.WorkflowRunID(r.ID), Chain: chain, Key: stepKey(r.ID, r.Position), Input: input,
			Document: doc})
	}
	attempt := tries + 1
	var wait time.Duration = -1
	err = s.settle(ctx, tenant, r, func(q *store.Queries) error {
		params := store.UpsertStepParams{RunID: r.ID, Position: r.Position, Action: a.Type, Attempts: attempt,
			Input: rawInput}
		run := store.SetRunParams{ID: r.ID, Position: r.Position}
		switch {
		case err == nil:
			params.Status = "succeeded"
			if out != nil {
				raw, merr := json.Marshal(out, json.Deterministic(true))
				if merr != nil {
					return merr
				}
				params.Output = raw
			}
			run.Status, run.Position = runRunning, r.Position+1
		case retryable(err) && int(attempt) < MaxAttempts:
			wait = jittered(Retries[attempt-1])
			next := s.now().Add(wait)
			msg := err.Error()
			params.Status, params.Error, params.NextAttemptAt = "retrying", &msg, &next
			run.Status, run.Error = runRetrying, &msg
		default:
			msg := err.Error()
			params.Status, params.Error = "failed", &msg
			run.Status, run.Error = runFailed, &msg
			wait = 0
		}
		if _, err := q.UpsertStep(ctx, params); err != nil {
			return err
		}
		_, err := q.SetRun(ctx, run)
		return err
	})
	if errors.Is(err, errMoved) {
		return 0, nil
	}
	return wait, err
}

// errMoved is a run that isn't where its job left it: retried by hand, or settled by another attempt. Nothing this
// attempt did is recorded; the job that has it now carries on.
var errMoved = errors.New("workflows: the run moved")

// settle records what an action did in the run's transaction, locking the run, as long as it's still at the same
// action and not ended.
func (s *Service) settle(ctx context.Context, tenant uuid.UUID, r store.WorkflowsRun, fn func(*store.Queries) error) error {
	return database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.LockRun(ctx, r.ID)
		if err != nil {
			return err
		}
		if cur.Position != r.Position || cur.Status == runSucceeded || cur.Status == runFailed || cur.Status == runStopped {
			return errMoved
		}
		return fn(q)
	})
}
