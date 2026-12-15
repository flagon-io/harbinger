package workflows

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	workflowsclient "github.com/flagon-io/harbinger/services/workflows/client"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

const workflowsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/workflows"

var (
	read  = auth.User(scope.WorkflowsRead)
	write = auth.User(scope.WorkflowsWrite)
)

func storeOf(tx pgx.Tx) *store.Queries { return store.New(tx) }

// Workflow is a workflow as the API shows it: what starts it, what must hold, and what it does.
type Workflow struct {
	ID                typeid.WorkflowID `json:"id" doc:"The workflow's ID." example:"workflow_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name              string            `json:"name" doc:"What people call it." example:"Follow up on finished tasks"`
	Description       string            `json:"description" doc:"What it's for, in a sentence or two." example:"When a task is done, tell the office."`
	Status            string            `json:"status" enum:"active,paused" doc:"active starts runs; paused starts none, and lets runs already started finish." example:"active"`
	PausedReason      *string           `json:"paused_reason" nullable:"true" enum:"owner_left" doc:"Why it's paused when no person paused it, or null: owner_left, its owner is no longer a member, so it starts nothing until an owner or admin turns it back on, owning it from then." example:"owner_left"`
	Trigger           Trigger           `json:"trigger"`
	Conditions        []Condition       `json:"conditions" nullable:"false" doc:"What must hold of the event for a run to start, every one of them."`
	Actions           []Action          `json:"actions" nullable:"false" doc:"What a run does, in order."`
	OwnerID           typeid.UserID     `json:"owner_id" doc:"The member who owns it: who last changed what it does, or turned it on. It acts as itself, never as them, with a role no more than theirs when it acts, and it's paused when they leave." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	DefinitionVersion int32             `json:"definition_version" doc:"The number of what it does as it now stands: one more with each change to its trigger, conditions or actions. A run keeps the one it started on." example:"1"`
	Version           int64             `json:"version" doc:"The workflow's version, one more with every change: its ETag, and what If-Match names." example:"1"`
	CreatedAt         time.Time         `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T15:04:05Z"`
	UpdatedAt         time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T15:04:05Z"`
	DeletedAt         *time.Time        `json:"deleted_at,omitempty" doc:"When it was deleted, in UTC: only in the changes feed's tombstones." example:"2026-12-10T15:04:05Z"`
}

func toWorkflow(w store.WorkflowsWorkflow) Workflow {
	var d Definition
	_ = json.Unmarshal(w.Definition, &d) // written by us, always a definition
	if d.Conditions == nil {
		d.Conditions = []Condition{}
	}
	if d.Actions == nil {
		d.Actions = []Action{}
	}
	for i := range d.Actions {
		if d.Actions[i].Input == nil {
			d.Actions[i].Input = map[string]string{}
		}
	}
	if d.Trigger.EventTypes == nil {
		d.Trigger.EventTypes = []string{}
	}
	return Workflow{ID: typeid.WorkflowID(w.ID), Name: w.Name, Description: w.Description, Status: w.Status,
		PausedReason: w.PausedReason, Trigger: d.Trigger, Conditions: d.Conditions, Actions: d.Actions, OwnerID: typeid.UserID(w.OwnerID),
		DefinitionVersion: w.DefinitionVersion, Version: w.Version, CreatedAt: w.CreatedAt.UTC(),
		UpdatedAt: w.UpdatedAt.UTC(), DeletedAt: utc(w.DeletedAt)}
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// etag is a version as ETag and If-Match write it.
func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

func workflowPath(tenant, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/workflows/" + typeid.WorkflowID(id).String()
}

var errNoWorkflow = huma.Error404NotFound("There's no such workflow.")

func (s *Service) registerWorkflows(api huma.API) {
	tags := []string{"Workflows"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workflow", Method: http.MethodPost, Path: workflowsPath, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("workflows.workflow:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated, Summary: "Create a workflow",
		Description: "Makes a workflow, for owners and admins: a trigger (an event of a type GET " +
			"/workflow-triggers lists, or a date on the record such an event is about, some days before or " +
			"after), conditions on the event that must all hold, and actions from GET /workflow-actions, taken in " +
			"order. It starts runs at once unless `status` is paused. Send `id`, a workflow ID the client made, to " +
			"make it safely from a queue: the same ID again answers the workflow it made, never a second. An " +
			"`Idempotency-Key` works too.",
	}), s.createWorkflow)
	huma.Register(api, huma.Operation{
		OperationID: "list-workflows", Method: http.MethodGet, Path: workflowsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("workflows.workflow:read", httpapi.Tool()), Summary: "List workflows",
		Description: "The workspace's workflows, newest first, a page at a time, narrowed to a status.",
	}, s.listWorkflows)
	huma.Register(api, huma.Operation{
		OperationID: "workflow-changes", Method: http.MethodGet, Path: workflowsPath + "/changes", Tags: tags,
		Security: read, Summary: "Workflows changed since a cursor",
		Extensions: httpapi.Permission("workflows.workflow:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Description: "Every workflow made, changed or deleted after the cursor, in the order the changes were " +
			"made, deleted ones as tombstones: what an offline client keeps its copy current with. The Link header " +
			"always names the next page; an empty page means caught up.",
	}, s.workflowChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-workflow", Method: http.MethodGet, Path: workflowsPath + "/{workflowId}", Tags: tags,
		Security: read, Summary: "Get a workflow",
		Extensions:  httpapi.Permission("workflows.workflow:read", httpapi.Tool()),
		Description: "One of the workspace's workflows. Another workspace's is 404.",
	}, s.getWorkflow)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-workflow", Method: http.MethodPatch, Path: workflowsPath + "/{workflowId}", Tags: tags,
		Security: write, Summary: "Change a workflow",
		Extensions: httpapi.Permission("workflows.workflow:edit", httpapi.Tool()),
		Description: "Changes what's sent of a workflow (a merge patch), for owners and admins: its name and " +
			"description; `status`, paused to start no more runs or active to start them again; and its trigger, " +
			"conditions and actions, each sent whole, which numbers a new definition: runs already started finish " +
			"on the one they started on. Send If-Match with the version it was made against: 412 when it's changed " +
			"since.",
	}), s.updateWorkflow)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-workflow", Method: http.MethodDelete, Path: workflowsPath + "/{workflowId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent, Summary: "Delete a workflow",
		Extensions: httpapi.Permission("workflows.workflow:delete", httpapi.Tool()),
		Description: "Deletes a workflow, for owners and admins: it starts no more runs, its timers are taken away, " +
			"and it stays as a tombstone in the changes feed; its runs stay in their history. Idempotent.",
	}), s.deleteWorkflow)
}

// WorkflowInput names a workflow in a workspace.
type WorkflowInput struct {
	httpapi.InWorkspace
	WorkflowID typeid.WorkflowID `path:"workflowId" doc:"The workflow's ID."`
}

type workflowOutput struct {
	Location string `header:"Location" doc:"The workflow's path."`
	ETag     string `header:"ETag" doc:"The workflow's version, quoted: what If-Match names."`
	Body     Workflow
}

type createdWorkflowOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status   int
	Location string `header:"Location" doc:"The workflow's path."`
	ETag     string `header:"ETag" doc:"The workflow's version, quoted: what If-Match names."`
	Body     Workflow
}

type createWorkflowInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.WorkflowID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make the workflow safely from a queue." example:"workflow_01kc54x3swfmn9p7jcbnq7z2mv"`
		Name        string             `json:"name" minLength:"1" maxLength:"200" doc:"What people call it." example:"Follow up on finished tasks"`
		Description string             `json:"description,omitempty" required:"false" maxLength:"2000" doc:"What it's for." example:"When a task is done, tell the office."`
		Status      string             `json:"status,omitempty" required:"false" enum:"active,paused" doc:"active, the default, starts runs at once; paused starts none until it's made active." example:"active"`
		Trigger     Trigger            `json:"trigger"`
		Conditions  []Condition        `json:"conditions,omitempty" required:"false" maxItems:"20" doc:"What must hold of the event for a run to start, every one of them: none for every event."`
		Actions     []Action           `json:"actions" minItems:"1" maxItems:"10" doc:"What a run does, in order: each runs once the one before it has succeeded."`
	}
}

// saved is a definition checked and written as stored.
func (s *Service) checked(d Definition, at string) ([]byte, error) {
	if d.Conditions == nil {
		d.Conditions = []Condition{}
	}
	if errs := d.check(at, s.triggerTypes(), s.actions()); len(errs) > 0 {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", errs...)
	}
	for i := range d.Actions {
		if d.Actions[i].Input == nil {
			d.Actions[i].Input = map[string]string{}
		}
	}
	return json.Marshal(d, json.Deterministic(true))
}

func (s *Service) createWorkflow(ctx context.Context, in *createWorkflowInput) (*createdWorkflowOutput, error) {
	m, user, err := manager(ctx, workflowsclient.CreateWorkflows)
	if err != nil {
		return nil, err
	}
	b := in.Body
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, httpapi.Invalid("body.name", "has a name")
	}
	def, err := s.checked(Definition{Trigger: b.Trigger, Conditions: b.Conditions, Actions: b.Actions}, "body")
	if err != nil {
		return nil, err
	}
	status := b.Status
	if status == "" {
		status = statusActive
	}
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	params := store.InsertWorkflowParams{ID: id, Name: name, Description: strings.TrimSpace(b.Description),
		Status: status, Definition: def, OwnerID: *user}
	var w store.WorkflowsWorkflow
	code := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		_, err := q.InsertWorkflow(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The client's ID again: the workflow it made, as it is now, if this is what made it.
			w, err = q.GetWorkflow(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (w.Name != params.Name || !sameJSON(w.Definition, def)) {
				return httpapi.IDTaken()
			}
			code = http.StatusOK
			return err
		}
		if err != nil {
			return err
		}
		if n, err := q.CountWorkflows(ctx); err != nil {
			return err
		} else if n > MaxWorkflows {
			return huma.Error409Conflict("A workspace has at most " + strconv.Itoa(MaxWorkflows) + " workflows: " +
				"delete one it no longer needs first.")
		}
		if w, err = q.GetWorkflow(ctx, id); err != nil {
			return err
		}
		if err := q.InsertWorkflowVersion(ctx, store.InsertWorkflowVersionParams{WorkflowID: id, Version: 1,
			Definition: def, CreatedBy: user}); err != nil {
			return err
		}
		if err := indexTriggers(ctx, q, w); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkflowCreated,
			User: valueOr(user), Subjects: map[string]uuid.UUID{"workflow_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return &createdWorkflowOutput{Status: code, Location: workflowPath(m.Workspace, w.ID), ETag: etag(w.Version),
		Body: toWorkflow(w)}, nil
}

func valueOr(u *uuid.UUID) uuid.UUID {
	if u == nil {
		return uuid.Nil()
	}
	return *u
}

// sameJSON says whether two JSON documents say the same, whatever their spacing or keys' order.
func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ra, _ := json.Marshal(x, json.Deterministic(true))
	rb, _ := json.Marshal(y, json.Deterministic(true))
	return bytes.Equal(ra, rb)
}

// indexTriggers writes the event types w listens for, in its transaction, and takes away its timers when it no longer
// has a date trigger: what the subscription reads.
func indexTriggers(ctx context.Context, q *store.Queries, w store.WorkflowsWorkflow) error {
	if err := q.ClearTriggers(ctx, w.ID); err != nil {
		return err
	}
	var d Definition
	if err := json.Unmarshal(w.Definition, &d); err != nil {
		return err
	}
	if w.DeletedAt != nil || d.Trigger.Kind != TriggerDate {
		if err := q.ClearTimers(ctx, w.ID); err != nil {
			return err
		}
	}
	if w.DeletedAt != nil {
		return nil
	}
	for _, t := range d.Trigger.EventTypes {
		if err := q.AddTrigger(ctx, store.AddTriggerParams{EventType: t, WorkflowID: w.ID}); err != nil {
			return err
		}
	}
	return nil
}

type listWorkflowsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Status string `query:"status" enum:"active,paused" doc:"Only those with this status."`
}

type listWorkflowsOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Workflow `nullable:"false"`
}

func (s *Service) listWorkflows(ctx context.Context, in *listWorkflowsInput) (*listWorkflowsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListWorkflowsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	if in.Status != "" {
		params.Status = &in.Status
	}
	var rows []store.WorkflowsWorkflow
	if err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListWorkflows(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(w store.WorkflowsWorkflow) any { return w.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Workflow, 0, len(rows))
	for _, w := range rows {
		out = append(out, toWorkflow(w))
	}
	return &listWorkflowsOutput{Link: link, Body: out}, nil
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type workflowChangesOutput struct {
	Link string     `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Workflow `nullable:"false"`
}

func (s *Service) workflowChanges(ctx context.Context, in *changesInput) (*workflowChangesOutput, error) {
	var from offline.Cursor
	if _, err := in.After(ctx, &from); err != nil {
		return nil, err
	}
	var rows []store.WorkflowsWorkflow
	if err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).WorkflowChanges(ctx, store.WorkflowChangesParams{
			Xact: strconv.FormatUint(from.Xact, 10), ID: from.ID, RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows, func(w store.WorkflowsWorkflow) offline.Cursor {
		x, _ := strconv.ParseUint(w.ChangedXact, 10, 64)
		return offline.Cursor{Xact: x, ID: w.ID}
	}, toWorkflow)
	if err != nil {
		return nil, err
	}
	return &workflowChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getWorkflow(ctx context.Context, in *WorkflowInput) (*workflowOutput, error) {
	var w store.WorkflowsWorkflow
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		w, err = store.New(tx).GetWorkflow(ctx, in.WorkflowID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && w.DeletedAt != nil {
		return nil, errNoWorkflow
	}
	if err != nil {
		return nil, err
	}
	return &workflowOutput{ETag: etag(w.Version), Body: toWorkflow(w)}, nil
}

type updateWorkflowInput struct {
	WorkflowInput
	offline.IfMatch
	Body struct {
		Name        *string                    `json:"name,omitempty" required:"false" minLength:"1" maxLength:"200" doc:"What people call it." example:"Follow up on finished tasks"`
		Description httpapi.Patch[string]      `json:"description" required:"false" maxLength:"2000" doc:"What it's for; null for nothing." example:"When a task is done, tell the office."`
		Status      *string                    `json:"status,omitempty" required:"false" enum:"active,paused" doc:"paused to start no more runs; active to start them again." example:"paused"`
		Trigger     *Trigger                   `json:"trigger,omitempty" required:"false"`
		Conditions  httpapi.Patch[[]Condition] `json:"conditions" required:"false" doc:"What must hold, all of them, sent whole; null for none."`
		Actions     *[]Action                  `json:"actions,omitempty" required:"false" doc:"What a run does, in order, sent whole."`
	} `contentType:"application/merge-patch+json"`
}

// lockForWrite locks the workflow for a write, checking If-Match: 404 for none (or deleted), 412 for a stale one.
func lockForWrite(ctx context.Context, q *store.Queries, id uuid.UUID, m offline.IfMatch) (store.WorkflowsWorkflow,
	error) {
	w, err := q.LockWorkflow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, errNoWorkflow
	}
	if err != nil {
		return w, err
	}
	return w, m.Check(w.Version)
}

func (s *Service) updateWorkflow(ctx context.Context, in *updateWorkflowInput) (*workflowOutput, error) {
	m, user, err := manager(ctx, workflowsclient.EditWorkflows)
	if err != nil {
		return nil, err
	}
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	b := in.Body
	var w store.WorkflowsWorkflow
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockForWrite(ctx, q, in.WorkflowID.UUID(), in.IfMatch)
		if err != nil {
			return err
		}
		p := store.UpdateWorkflowParams{ID: cur.ID, Name: cur.Name, Description: cur.Description, Status: cur.Status,
			Definition: cur.Definition, DefinitionVersion: cur.DefinitionVersion, OwnerID: cur.OwnerID,
			PausedReason: cur.PausedReason, UpdatedBy: user}
		if b.Name != nil {
			if p.Name = strings.TrimSpace(*b.Name); p.Name == "" {
				return httpapi.Invalid("body.name", "has a name")
			}
		}
		if b.Description.Sent {
			p.Description = strings.TrimSpace(b.Description.Value)
		}
		if b.Status != nil {
			p.Status, p.PausedReason = *b.Status, nil // a person's choice now, whatever paused it before
		}
		if b.Trigger != nil || b.Conditions.Sent || b.Actions != nil {
			var d Definition
			if err := json.Unmarshal(cur.Definition, &d); err != nil {
				return err
			}
			if b.Trigger != nil {
				d.Trigger = *b.Trigger
			}
			if b.Conditions.Sent {
				d.Conditions = b.Conditions.Value
			}
			if b.Actions != nil {
				d.Actions = *b.Actions
			}
			def, err := s.checked(d, "body")
			if err != nil {
				return err
			}
			if !sameJSON(def, cur.Definition) {
				p.Definition, p.DefinitionVersion = def, cur.DefinitionVersion+1
				if err := q.InsertWorkflowVersion(ctx, store.InsertWorkflowVersionParams{WorkflowID: cur.ID,
					Version: p.DefinitionVersion, Definition: def, CreatedBy: user}); err != nil {
					return err
				}
			}
		}
		// Whoever changes what it does, or turns it on, owns it from then: it acts with a role no more than theirs, so
		// what they give it they could do themselves (docs/engineering/workflows.md#who-a-workflow-is).
		if p.DefinitionVersion != cur.DefinitionVersion || cur.Status != statusActive && p.Status == statusActive {
			p.OwnerID = *user
		}
		if w, err = q.UpdateWorkflow(ctx, p); err != nil {
			return err
		}
		if err := indexTriggers(ctx, q, w); err != nil {
			return err
		}
		action := securitylog.WorkflowUpdated
		switch {
		case cur.Status == statusActive && w.Status == statusPaused:
			action = securitylog.WorkflowPaused
		case cur.Status == statusPaused && w.Status == statusActive:
			action = securitylog.WorkflowResumed
		}
		e := securitylog.Event{Action: action, User: valueOr(user), Subjects: map[string]uuid.UUID{"workflow_id": w.ID}}
		if w.OwnerID != cur.OwnerID {
			e.Details = map[string]any{"owner_id": typeid.UserID(w.OwnerID).String()}
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, e)
	})
	if err != nil {
		return nil, err
	}
	return &workflowOutput{ETag: etag(w.Version), Body: toWorkflow(w)}, nil
}

type deleteWorkflowInput struct {
	WorkflowInput
	offline.IfMatch
}

func (s *Service) deleteWorkflow(ctx context.Context, in *deleteWorkflowInput) (*struct{}, error) {
	m, user, err := manager(ctx, workflowsclient.DeleteWorkflows)
	if err != nil {
		return nil, err
	}
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockForWrite(ctx, q, in.WorkflowID.UUID(), in.IfMatch)
		if errors.Is(err, errNoWorkflow) {
			return nil // gone already, or never was: what was asked for is so
		}
		if err != nil {
			return err
		}
		w, err := q.DeleteWorkflow(ctx, store.DeleteWorkflowParams{ID: cur.ID, UpdatedBy: user})
		if err != nil {
			return err
		}
		if err := indexTriggers(ctx, q, w); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkflowDeleted,
			User: valueOr(user), Subjects: map[string]uuid.UUID{"workflow_id": w.ID}})
	})
	return nil, err
}
