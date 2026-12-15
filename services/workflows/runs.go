package workflows

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/typeid"
	workflowsclient "github.com/flagon-io/harbinger/services/workflows/client"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

const runsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/workflow-runs"

// Run is one run of a workflow as the API shows it.
type Run struct {
	ID              typeid.WorkflowRunID `json:"id" doc:"The run's ID." example:"workflowrun_01kc54x3swfmn9p7jcbnq7z2mv"`
	WorkflowID      typeid.WorkflowID    `json:"workflow_id" doc:"The workflow that ran." example:"workflow_01kc54x3swfmn9p7jcbnq7z2mv"`
	WorkflowVersion int32                `json:"workflow_version" doc:"The workflow's definition it ran on: its definition_version then." example:"1"`
	EventType       string               `json:"event_type" doc:"The type of the event that started it, or that carried the date it ran for." example:"task.completed"`
	Subject         string               `json:"subject" doc:"What the event was about, as kind and ID." example:"task/task_01kc54x3swfmn9p7jcbnq7z2mv"`
	Status          string               `json:"status" enum:"queued,running,retrying,succeeded,failed,stopped" doc:"queued, to start; running; retrying, an action that failed on what may pass, to be tried again; succeeded, every action done; failed, an action failed for good or ran out of tries; stopped, never started by the chain of workflows that caused it: a loop, or past its depth." example:"succeeded"`
	CausedBy        []typeid.WorkflowID  `json:"caused_by" nullable:"false" doc:"The workflows whose runs caused what started it, oldest first: [] when a person, an app, a token or the platform did."`
	Error           string               `json:"error" doc:"Why it's retrying, failed or stopped, as the failing action or the chain said; empty otherwise." example:""`
	CreatedAt       time.Time            `json:"created_at" doc:"When it started, in UTC." example:"2026-12-10T15:04:05Z"`
	FinishedAt      *time.Time           `json:"finished_at" doc:"When it succeeded or failed, in UTC: null until then." example:"2026-12-10T15:04:06Z"`
}

// RunDetail is a run with its steps, and what it read.
type RunDetail struct {
	Run
	Event jsontext.Value `json:"event" doc:"The event the run read: its type, subject, actor, time and data." example:"{\"type\":\"task.completed\",\"data\":{\"title\":\"Call back\"}}"`
	Steps []Step         `json:"steps" nullable:"false" doc:"Each action it took, in order, as far as it got."`
}

// Step is one action of a run.
type Step struct {
	ID            typeid.RunStepID `json:"id" doc:"The step's ID." example:"runstep_01kc54x3swfmn9p7jcbnq7z2mv"`
	Position      int32            `json:"position" doc:"Its place in the workflow's actions, from 0." example:"0"`
	Action        string           `json:"action" doc:"The action taken." example:"call_webhook"`
	Status        string           `json:"status" enum:"running,retrying,succeeded,failed" doc:"How it went: retrying is to be tried again at next_attempt_at." example:"succeeded"`
	Attempts      int32            `json:"attempts" doc:"How many times it was tried." example:"1"`
	Input         jsontext.Value   `json:"input" doc:"Its input, as rendered from the event." example:"{\"url\":\"https://hooks.example.com/visits\"}"`
	Output        jsontext.Value   `json:"output" doc:"What it answered, when it succeeded; null otherwise." example:"{\"status\":204}"`
	Error         string           `json:"error" doc:"Why its last attempt failed; empty when none did." example:""`
	NextAttemptAt *time.Time       `json:"next_attempt_at" doc:"When it's tried again, in UTC: null unless it's retrying." example:"2026-12-10T15:05:05Z"`
	StartedAt     time.Time        `json:"started_at" doc:"When it was first tried, in UTC." example:"2026-12-10T15:04:05Z"`
	FinishedAt    *time.Time       `json:"finished_at" doc:"When it succeeded or failed, in UTC." example:"2026-12-10T15:04:06Z"`
}

func toRun(r store.WorkflowsRun) Run {
	out := Run{ID: typeid.WorkflowRunID(r.ID), WorkflowID: typeid.WorkflowID(r.WorkflowID),
		WorkflowVersion: r.WorkflowVersion, EventType: r.EventType, Subject: r.Subject, Status: r.Status,
		CreatedAt: r.CreatedAt.UTC(), FinishedAt: utc(r.FinishedAt), CausedBy: []typeid.WorkflowID{}}
	for _, w := range r.Causation {
		out.CausedBy = append(out.CausedBy, typeid.WorkflowID(w))
	}
	if r.Error != nil {
		out.Error = *r.Error
	}
	return out
}

func toStep(st store.WorkflowsRunStep) Step {
	out := Step{ID: typeid.RunStepID(st.ID), Position: st.Position, Action: st.Action, Status: st.Status,
		Attempts: st.Attempts, Input: jsontext.Value(st.Input), Output: jsontext.Value("null"),
		NextAttemptAt: utc(st.NextAttemptAt), StartedAt: st.StartedAt.UTC(), FinishedAt: utc(st.FinishedAt)}
	if len(st.Output) > 0 {
		out.Output = jsontext.Value(st.Output)
	}
	if st.Error != nil {
		out.Error = *st.Error
	}
	return out
}

var errNoRun = huma.Error404NotFound("There's no such run.")

func (s *Service) registerRuns(api huma.API) {
	tags := []string{"Workflow runs"}
	huma.Register(api, huma.Operation{
		OperationID: "list-workflow-runs", Method: http.MethodGet, Path: runsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("workflows.workflow:read", httpapi.Tool()), Summary: "List workflow runs",
		Description: "The workspace's runs, newest first, a page at a time, narrowed to a workflow and a status. " +
			"Runs are kept 30 days after they finish.",
	}, s.listRuns)
	huma.Register(api, huma.Operation{
		OperationID: "get-workflow-run", Method: http.MethodGet, Path: runsPath + "/{workflowRunId}", Tags: tags,
		Security: read, Summary: "Get a workflow run",
		Extensions: httpapi.Permission("workflows.workflow:read", httpapi.Tool()),
		Description: "One run, with the event it read and each action it took: its input, attempts, outcome and " +
			"error. Another workspace's is 404.",
	}, s.getRun)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workflow-run-retry", Method: http.MethodPost, Path: runsPath + "/{workflowRunId}/retries",
		Tags: tags, Security: write, DefaultStatus: http.StatusAccepted,
		Extensions: httpapi.Permission("workflows.workflow:retry", httpapi.Tool()),
		Summary:    "Retry a failed run",
		Description: "Takes a failed run up again from the action that failed, for owners and admins, on the " +
			"definition it started on, with that action's attempts counted afresh and its idempotency key the same, " +
			"so what already happened isn't done twice. A run that hasn't failed is 409.",
	}), s.retryRun)
}

// RunInput names a run in a workspace.
type RunInput struct {
	httpapi.InWorkspace
	RunID typeid.WorkflowRunID `path:"workflowRunId" doc:"The run's ID."`
}

type listRunsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	WorkflowID string `query:"workflow_id" doc:"Only this workflow's runs." example:"workflow_01kc54x3swfmn9p7jcbnq7z2mv"`
	Status     string `query:"status" enum:"queued,running,retrying,succeeded,failed,stopped" doc:"Only those with this status."`
}

type listRunsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Run  `nullable:"false"`
}

func (s *Service) listRuns(ctx context.Context, in *listRunsInput) (*listRunsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListRunsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	if in.WorkflowID != "" {
		id, err := typeid.Parse[typeid.WorkflowID](strings.TrimSpace(in.WorkflowID))
		if err != nil {
			return nil, httpapi.Invalid("query.workflow_id", "is a workflow's ID")
		}
		params.WorkflowID = new(id.UUID())
	}
	if in.Status != "" {
		params.Status = &in.Status
	}
	var rows []store.WorkflowsRun
	if err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListRuns(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.WorkflowsRun) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Run, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRun(r))
	}
	return &listRunsOutput{Link: link, Body: out}, nil
}

type runOutput struct {
	Body RunDetail
}

func (s *Service) detail(ctx context.Context, q *store.Queries, id uuid.UUID) (RunDetail, error) {
	r, err := q.GetRun(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunDetail{}, errNoRun
	}
	if err != nil {
		return RunDetail{}, err
	}
	steps, err := q.RunSteps(ctx, id)
	if err != nil {
		return RunDetail{}, err
	}
	out := RunDetail{Run: toRun(r), Event: jsontext.Value(r.Document), Steps: make([]Step, 0, len(steps))}
	for _, st := range steps {
		out.Steps = append(out.Steps, toStep(st))
	}
	return out, nil
}

func (s *Service) getRun(ctx context.Context, in *RunInput) (*runOutput, error) {
	var out RunDetail
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		out, err = s.detail(ctx, store.New(tx), in.RunID.UUID())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &runOutput{Body: out}, nil
}

func (s *Service) retryRun(ctx context.Context, in *RunInput) (*runOutput, error) {
	if _, _, err := manager(ctx, workflowsclient.RetryWorkflowRuns); err != nil {
		return nil, err
	}
	var out RunDetail
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		r, err := q.LockRun(ctx, in.RunID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRun
		}
		if err != nil {
			return err
		}
		if r.Status != runFailed {
			return huma.Error409Conflict("Only a failed run can be retried: this one is " + r.Status + ".")
		}
		st, err := q.GetStep(ctx, store.GetStepParams{RunID: r.ID, Position: r.Position})
		if err == nil {
			if _, err := q.UpsertStep(ctx, store.UpsertStepParams{RunID: r.ID, Position: r.Position,
				Action: st.Action, Status: "retrying", Attempts: 0, Input: st.Input, Error: st.Error}); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := q.SetRun(ctx, store.SetRunParams{ID: r.ID, Status: runQueued, Position: r.Position}); err != nil {
			return err
		}
		if err := enqueueRun(ctx, tx, r.TenantID, r.ID); err != nil {
			return err
		}
		out, err = s.detail(ctx, q, r.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &runOutput{Body: out}, nil
}
