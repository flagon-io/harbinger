// Package tasks keeps a workspace's tasks (docs/engineering/records-life.md#tasks): work for a member, due on a day or
// by a time, on a record of any object or on none, each in one stage of the task pipeline: to do and doing open, done
// and won't do closed.
//
// A task's record is reached through the directory of a record's life (internal/recordref): its owner, asked through
// its client, says whether the caller may read it, as the task is made and whenever it's shown. A task on a record is
// shown to whoever may read the record, and to its assignee and its maker whatever becomes of the record, named only
// where they may still read it. Its assignee is a member of the workspace, checked through tenants' client.
//
// Tasks follow offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a create takes the
// caller's ID, every write an Idempotency-Key, a change If-Match, a delete leaves a tombstone, and GET .../tasks/changes
// is the feed. Their events (services/tasks/client) say who's to be told, notify, for notifications to deliver, and
// feed the timeline of the record each is on (services/activity).
package tasks

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
	"github.com/flagon-io/harbinger/services/tasks/internal/store"
)

// Name is the service's name and its schema's.
const Name = "tasks"

//go:embed migrations/*.sql
var migrations embed.FS

// Members says which of some people and teams aren't a workspace's: the tenants service's client.
type Members interface {
	Absent(ctx context.Context, workspace uuid.UUID, users, teams []uuid.UUID) ([]uuid.UUID, []uuid.UUID, error)
}

// Service is the tasks service.
type Service struct {
	pool      *pgxpool.Pool
	keys      *idempotency.Keys
	events    *events.Log
	directory *recordref.Directory
	members   Members
}

// New returns the service, querying through pool as the app role. It needs WithDirectory and WithMembers before it
// serves.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, tasksclient.EventTypes()...)}
}

// WithDirectory sets the directory of a record's life: the objects a task may be on, and their owners.
func (s *Service) WithDirectory(d *recordref.Directory) *Service { s.directory = d; return s }

// WithMembers sets who says whether an assignee is a member: the tenants service's client.
func (s *Service) WithMembers(m Members) *Service { s.members = m; return s }

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// Components implements service.Components: its log of events, in its schema.
func (s *Service) Components() []migrate.Source { return []migrate.Source{events.Migrations(Name)} }

// EventNamespaces implements service.Producer: tasks' events are named in task, theirs alone.
func (s *Service) EventNamespaces() []string { return tasksclient.EventNamespaces }

// EventLog implements service.Producer: tasks' log, of the types its client declares.
func (s *Service) EventLog() *events.Log { return s.events }

// Internal is the service's internal handler, for other services through its client: its log, which followers read,
// and making a task as a workspace (internal.go).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	mux.HandleFunc("POST "+tasksclient.CreatePath, s.createEndpoint)
	return mux
}

const (
	tasksPath       = "/workspaces/{" + httpapi.WorkspaceParam + "}/tasks"
	taskPath        = tasksPath + "/{taskId}"
	recordTasksPath = recordref.RecordPath + "/tasks"
	batchesPath     = "/workspaces/{" + httpapi.WorkspaceParam + "}/task-batches"
	// MaxBatch is the most tasks one batch changes.
	MaxBatch = 100
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Tasks",
		Description: "A workspace's tasks: work for a member, due by a day or a time, on a record or on none."})
	tags := []string{"Tasks"}
	read, write := auth.Workspace(scope.TasksRead), auth.Workspace(scope.TasksWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-task", Method: http.MethodPost, Path: tasksPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("tasks.task:create", httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Create a task",
		Description: "Makes a task: a title, an assignee who's a member of the workspace (422 otherwise), a due " +
			"day (`due_on`) or time (`due_at`), never both, and the record it's on, by its object's key and ID, " +
			"which you must be able to read (422 otherwise). Send `id` to give it the ID you made for it (a " +
			"`task_` TypeID over a UUIDv7): the same create sent again answers 200 with the task as it is, and one " +
			"with another body is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.createTask)
	huma.Register(api, huma.Operation{
		OperationID: "list-tasks", Method: http.MethodGet, Path: tasksPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("tasks.task:read", httpapi.Tool()),
		Summary:    "List tasks",
		Description: "The workspace's tasks you may see, soonest due first and undated last, a page at a time. " +
			"`assignee` keeps one member's (`me` for yours, `none` for nobody's), `status` those in stages " +
			"(`open` for to do and doing, `closed` for done and won't do, or stages by name, comma-separated), and " +
			"`object` with `record_id` one record's. Use it for \"what's on my plate\". Reads only; changes nothing.",
	}, s.listTasks)
	huma.Register(api, huma.Operation{
		OperationID: "get-task", Method: http.MethodGet, Path: taskPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("tasks.task:read", httpapi.Tool()),
		Summary:    "Get a task",
		Description: "One task, with the `version` to send in `If-Match` when changing it. One you may not see, or " +
			"another workspace's, is 404. Reads only; changes nothing.",
	}, s.getTask)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-task", Method: http.MethodPatch, Path: taskPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("tasks.task:edit", httpapi.Tool()),
		Summary:    "Change a task",
		Description: "Changes only the fields sent, as a JSON merge patch: its title, description, status (done or " +
			"won't do completes it; to do or doing opens it again), assignee (null for nobody) and due day or time " +
			"(setting one clears the other; null clears it). Send `If-Match` with the version you saw to be refused " +
			"(412) if it changed since, and an `Idempotency-Key` to retry safely.",
	}), s.updateTask)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-task", Method: http.MethodDelete, Path: taskPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("tasks.task:delete", httpapi.Tool()), DefaultStatus: http.StatusNoContent,
		Summary: "Delete a task",
		Description: "Deletes a task: the changes feed reports it removed. It's idempotent: one already gone, or " +
			"never there, is 204 too. Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.deleteTask)
	huma.Register(api, huma.Operation{
		OperationID: "list-task-changes", Method: http.MethodGet, Path: tasksPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("tasks.task:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the tasks",
		Description: "Every task made, changed or deleted since the cursor, in the order the changes happened, each " +
			"once, as it is now: one deleted is its tombstone, with `deleted_at` set. Follow `Link` (rel=\"next\"), " +
			"which every page has: an empty page means you're caught up.",
	}, s.taskChanges)
	huma.Register(api, huma.Operation{
		OperationID: "list-record-tasks", Method: http.MethodGet, Path: recordTasksPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("tasks.task:read", httpapi.Tool()),
		Summary:    "List a record's tasks",
		Description: "The tasks on one record, of any object, soonest due first, a page at a time; `status` as on " +
			"the workspace's list. A record you may not read, or another workspace's, is 404. Reads only; changes " +
			"nothing.",
	}, s.listRecordTasks)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-record-task", Method: http.MethodPost, Path: recordTasksPath, Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("tasks.task:create", httpapi.Tool()),
		Summary:    "Create a task on a record",
		Description: "Makes a task on one record, of any object, as POST /tasks does with its `record`: a follow-up " +
			"on a customer, a job or a deal. A record you may not read is 404. Send an `Idempotency-Key` to retry " +
			"safely.",
	}), s.createRecordTask)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-task-batch", Method: http.MethodPost, Path: batchesPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("tasks.task:edit", httpapi.Tool()),
		Summary:    "Change tasks in a batch",
		Description: "Sets the same status, or the same assignee (null for nobody), or both, on up to 100 tasks at " +
			"once: completing a day's tasks, or handing someone's to another. Each answers on its own, with its " +
			"status and its task or its error: one you may not see is 404, and the rest go ahead. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createBatch)
}

// The task pipeline's stages: open, then closed.
const (
	statusTodo   = "todo"
	statusDoing  = "doing"
	statusDone   = "done"
	statusWontDo = "wont_do"
)

func closed(status string) bool { return status == statusDone || status == statusWontDo }

// Task is a task as the API shows it.
type Task struct {
	ID          typeid.TaskID    `json:"id" doc:"The task's ID."`
	Title       string           `json:"title" doc:"What's to be done." example:"Call about the back gate"`
	Description string           `json:"description" doc:"More about it, or empty." example:"The latch sticks; ask whether they want it replaced."`
	Status      string           `json:"status" enum:"todo,doing,done,wont_do" doc:"Its stage: to do and doing are open, done and won't do closed." example:"todo"`
	Record      *recordref.Named `json:"record" doc:"The record it's on, named where you may read it, or null for none."`
	AssigneeID  *typeid.UserID   `json:"assignee_id" nullable:"true" doc:"The member it's for, or null for nobody yet."`
	DueOn       *string          `json:"due_on" nullable:"true" format:"date" doc:"The day it's due by, or null." example:"2026-12-14"`
	DueAt       *time.Time       `json:"due_at" nullable:"true" doc:"The time it's due by, in UTC, or null." example:"2026-12-14T17:00:00Z"`
	CompletedAt *time.Time       `json:"completed_at" nullable:"true" doc:"When it was closed, in UTC, or null while it's open." example:"2026-12-14T15:20:00Z"`
	CompletedBy *typeid.UserID   `json:"completed_by" nullable:"true" doc:"Who closed it, or null."`
	CreatedBy   *typeid.UserID   `json:"created_by" nullable:"true" doc:"Who made it, or null for a workspace's own token."`
	Version     int32            `json:"version" doc:"How many times it's been written: send it in If-Match." example:"1"`
	CreatedAt   time.Time        `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt   time.Time        `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
}

func userID(u *uuid.UUID) *typeid.UserID {
	if u == nil {
		return nil
	}
	id := typeid.UserID(*u)
	return &id
}

// show is rows as the API shows them to the caller, each with its record named where they may read it; a task on a
// record they may not read, which isn't theirs to do and which they didn't make, is left out.
func (s *Service) show(ctx context.Context, t uuid.UUID, rows []store.TasksTask) ([]Task, error) {
	var refs []recordref.Ref
	for _, r := range rows {
		if r.ObjectKey != nil {
			refs = append(refs, recordref.Ref{Object: *r.ObjectKey, ID: *r.RecordID})
		}
	}
	names, err := s.directory.Readable(ctx, t, refs)
	if err != nil {
		return nil, err
	}
	me, _ := auth.UserFrom(ctx)
	out := make([]Task, 0, len(rows))
	for _, r := range rows {
		task := Task{ID: typeid.TaskID(r.ID), Title: r.Title, Description: r.Description, Status: r.Status,
			AssigneeID: userID(r.OwnerID), DueAt: utc(r.DueAt), CompletedAt: utc(r.CompletedAt),
			CompletedBy: userID(r.CompletedBy), CreatedBy: userID(r.CreatedBy), Version: r.Version,
			CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
		if r.DueOn.Valid {
			day := r.DueOn.Time.Format(time.DateOnly)
			task.DueOn = &day
		}
		if r.ObjectKey != nil {
			ref := recordref.Ref{Object: *r.ObjectKey, ID: *r.RecordID}
			name, readable := names[ref]
			mine := me != uuid.Nil() && (r.OwnerID != nil && *r.OwnerID == me || r.CreatedBy != nil && *r.CreatedBy == me)
			if !readable && !mine {
				continue
			}
			task.Record = &recordref.Named{Object: ref.Object, ID: s.directory.Encode(ref), Name: name}
		}
		out = append(out, task)
	}
	return out, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// noDue is the due key of a task with no due: the last day there is, so undated tasks come last.
var noDue = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

// dueKey is when a task is due, for ordering: its time, or the end of its day, or noDue.
func dueKey(on pgtype.Date, at *time.Time) time.Time {
	switch {
	case at != nil:
		return at.UTC()
	case on.Valid:
		return on.Time.AddDate(0, 0, 1)
	}
	return noDue
}

func invalid(field, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
		&huma.ErrorDetail{Location: field, Message: message})
}

var (
	errNotFound = huma.Error404NotFound("There's no such task.")
	errTaken    = huma.Error409Conflict("That ID is taken. Make a new one, or leave it out for one to be made.")
	errNoUser   = invalid("query.assignee", "is a person: a workspace's own token has no tasks of its own")
)

func tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return uuid.Nil(), huma.Error401Unauthorized("Sign in to continue.")
	}
	return t, nil
}

// who is the person acting, or nil for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// checkAssignee refuses an assignee who isn't a member of the workspace, at field.
func (s *Service) checkAssignee(ctx context.Context, t uuid.UUID, assignee *uuid.UUID, field string) error {
	if assignee == nil {
		return nil
	}
	absent, _, err := s.members.Absent(ctx, t, []uuid.UUID{*assignee}, nil)
	if err != nil {
		return err
	}
	if len(absent) > 0 {
		return invalid(field, "isn't a member of the workspace")
	}
	return nil
}

// readable is whether the caller may read the record: the readable check, asked of its owner.
func (s *Service) readable(ctx context.Context, t uuid.UUID, ref recordref.Ref) (bool, error) {
	found, err := s.directory.Readable(ctx, t, []recordref.Ref{ref})
	if err != nil {
		return false, err
	}
	_, ok := found[ref]
	return ok, nil
}

// taskBody is what a create takes.
type taskBody struct {
	ID          *typeid.TaskID   `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a task_ TypeID over a UUIDv7."`
	Title       string           `json:"title" minLength:"1" maxLength:"200" doc:"What's to be done, 1 to 200 characters." example:"Call about the back gate"`
	Description string           `json:"description,omitempty" required:"false" maxLength:"10000" doc:"More about it." example:"The latch sticks; ask whether they want it replaced."`
	Status      string           `json:"status,omitempty" required:"false" enum:"todo,doing,done,wont_do" doc:"Its stage: to do unless it says." example:"todo"`
	AssigneeID  *typeid.UserID   `json:"assignee_id,omitempty" required:"false" doc:"The member it's for."`
	DueOn       string           `json:"due_on,omitempty" required:"false" format:"date" doc:"The day it's due by." example:"2026-12-14"`
	DueAt       *time.Time       `json:"due_at,omitempty" required:"false" doc:"Or the time it's due by." example:"2026-12-14T17:00:00Z"`
	Record      *recordref.Input `json:"record,omitempty" required:"false" doc:"The record it's on: its object's key and its ID."`
}

type recordTaskBody struct {
	ID          *typeid.TaskID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a task_ TypeID over a UUIDv7."`
	Title       string         `json:"title" minLength:"1" maxLength:"200" doc:"What's to be done, 1 to 200 characters." example:"Call about the back gate"`
	Description string         `json:"description,omitempty" required:"false" maxLength:"10000" doc:"More about it." example:"The latch sticks; ask whether they want it replaced."`
	Status      string         `json:"status,omitempty" required:"false" enum:"todo,doing,done,wont_do" doc:"Its stage: to do unless it says." example:"todo"`
	AssigneeID  *typeid.UserID `json:"assignee_id,omitempty" required:"false" doc:"The member it's for."`
	DueOn       string         `json:"due_on,omitempty" required:"false" format:"date" doc:"The day it's due by." example:"2026-12-14"`
	DueAt       *time.Time     `json:"due_at,omitempty" required:"false" doc:"Or the time it's due by." example:"2026-12-14T17:00:00Z"`
}

type createTaskInput struct {
	httpapi.InWorkspace
	Body taskBody
}

type createRecordTaskInput struct {
	recordref.InRecord
	Body recordTaskBody
}

type createTaskOutput struct {
	Status   int
	ETag     string `header:"ETag" doc:"The task's version, quoted."`
	Location string `header:"Location" doc:"The task's path."`
	Body     Task
}

type taskOutput struct {
	ETag string `header:"ETag" doc:"The task's version, quoted: send it in If-Match to change it only if it hasn't changed since."`
	Body Task
}

func (s *Service) createTask(ctx context.Context, in *createTaskInput) (*createTaskOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var ref *recordref.Ref
	if in.Body.Record != nil {
		r, err := s.directory.Parse(in.Body.Record.Object, in.Body.Record.ID)
		if err != nil {
			return nil, recordref.Invalid("body.record")
		}
		ok, err := s.readable(ctx, t, r)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, recordref.Invalid("body.record")
		}
		ref = &r
	}
	b := in.Body
	return s.create(ctx, t, recordTaskBody{ID: b.ID, Title: b.Title, Description: b.Description, Status: b.Status,
		AssigneeID: b.AssigneeID, DueOn: b.DueOn, DueAt: b.DueAt}, ref)
}

func (s *Service) createRecordTask(ctx context.Context, in *createRecordTaskInput) (*createTaskOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := in.Ref(s.directory)
	if err != nil {
		return nil, err
	}
	ok, err := s.readable(ctx, t, ref)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, recordref.ErrNoRecord
	}
	return s.create(ctx, t, in.Body, &ref)
}

// create makes a task on ref, or on none, once its record has been checked.
func (s *Service) create(ctx context.Context, t uuid.UUID, b recordTaskBody, ref *recordref.Ref) (*createTaskOutput,
	error) {
	title := strings.TrimSpace(b.Title)
	if title == "" {
		return nil, invalid("body.title", "is required")
	}
	status := b.Status
	if status == "" {
		status = statusTodo
	}
	params := store.CreateTaskParams{ID: uuid.NewV7(), Title: title, Description: strings.TrimSpace(b.Description),
		Status: status, CreatedBy: who(ctx)}
	if b.ID != nil {
		if b.ID.IsZero() || !typeid.IsV7(*b.ID) {
			return nil, invalid("body.id", "must be a task_ TypeID over a UUIDv7")
		}
		params.ID = b.ID.UUID()
	}
	if b.DueOn != "" && b.DueAt != nil {
		return nil, invalid("body.due_at", "can't be given with due_on: a task is due by a day or by a time")
	}
	if b.DueOn != "" {
		day, err := time.Parse(time.DateOnly, b.DueOn)
		if err != nil {
			return nil, invalid("body.due_on", "must be a day: 2026-12-14")
		}
		params.DueOn = pgtype.Date{Time: day, Valid: true}
	}
	params.DueAt = utc(b.DueAt)
	params.DueKey = dueKey(params.DueOn, params.DueAt)
	if b.AssigneeID != nil {
		u := b.AssigneeID.UUID()
		params.OwnerID = &u
	}
	if err := s.checkAssignee(ctx, t, params.OwnerID, "body.assignee_id"); err != nil {
		return nil, err
	}
	if ref != nil {
		params.ObjectKey, params.RecordID = &ref.Object, &ref.ID
	}
	if closed(status) {
		now := time.Now().UTC()
		params.CompletedAt, params.CompletedBy = &now, who(ctx)
	}
	var row store.TasksTask
	code := http.StatusCreated
	err := database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		made, err := q.CreateTask(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the task as it is, or by another.
			row, err = q.GetTask(ctx, params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !sameTask(row, params) {
				return errTaken
			}
			code = http.StatusOK
			return err
		}
		if err != nil {
			return err
		}
		row = made
		return s.recordEvents(ctx, tx, store.TasksTask{}, row, true)
	})
	if err != nil {
		return nil, err
	}
	shown, err := s.show(ctx, t, []store.TasksTask{row})
	if err != nil {
		return nil, err
	}
	task := shown[0]
	return &createTaskOutput{Status: code, ETag: httpapi.VersionTag(task.Version), Location: taskURL(t, row.ID),
		Body: task}, nil
}

// sameTask reports whether row holds what the create p asks for: a create sent again.
func sameTask(row store.TasksTask, p store.CreateTaskParams) bool {
	eq := func(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	sameAt := (row.DueAt == nil) == (p.DueAt == nil) && (row.DueAt == nil || row.DueAt.Equal(*p.DueAt))
	sameRecord := (row.ObjectKey == nil) == (p.ObjectKey == nil) &&
		(row.ObjectKey == nil || *row.ObjectKey == *p.ObjectKey && *row.RecordID == *p.RecordID)
	return row.Title == p.Title && row.Description == p.Description && row.Status == p.Status &&
		eq(row.OwnerID, p.OwnerID) && row.DueOn == p.DueOn && sameAt && sameRecord
}

// recordEvents records what a write did to a task, from before to after (before is zero for a create), each with
// whom to tell: its creation, its assignment to someone new, its closing and its reopening.
func (s *Service) recordEvents(ctx context.Context, tx pgx.Tx, before, after store.TasksTask, made bool) error {
	actor := who(ctx)
	payload := func(notify ...*uuid.UUID) tasksclient.Task {
		p := tasksclient.Task{Task: typeid.TaskID(after.ID), Title: after.Title, Assignee: userID(after.OwnerID),
			Notify: []typeid.UserID{}}
		if after.ObjectKey != nil {
			ref := recordref.Ref{Object: *after.ObjectKey, ID: *after.RecordID}
			p.Record = &tasksclient.Record{Object: ref.Object, ID: s.directory.Encode(ref)}
		}
		for _, n := range notify {
			if n != nil && (actor == nil || *n != *actor) && !slices.Contains(p.Notify, typeid.UserID(*n)) {
				p.Notify = append(p.Notify, typeid.UserID(*n))
			}
		}
		return p
	}
	id := typeid.TaskID(after.ID)
	if made {
		if _, err := tasksclient.TaskCreated.Record(ctx, tx, s.events, id, payload()); err != nil {
			return err
		}
	}
	if after.OwnerID != nil && (before.OwnerID == nil || *before.OwnerID != *after.OwnerID) {
		if _, err := tasksclient.TaskAssigned.Record(ctx, tx, s.events, id, payload(after.OwnerID)); err != nil {
			return err
		}
	}
	switch {
	case closed(after.Status) && (made || !closed(before.Status)):
		_, err := tasksclient.TaskCompleted.Record(ctx, tx, s.events, id, payload(after.CreatedBy))
		return err
	case !made && closed(before.Status) && !closed(after.Status):
		_, err := tasksclient.TaskReopened.Record(ctx, tx, s.events, id, payload(after.OwnerID))
		return err
	}
	return nil
}

type listTasksInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Assignee string `query:"assignee" maxLength:"40" doc:"Only one member's tasks: me for yours, none for nobody's, or a member's user ID." example:"me"`
	Status   string `query:"status" maxLength:"60" doc:"Only tasks in these stages: open, closed, or todo, doing, done and wont_do, comma-separated." example:"open"`
	Object   string `query:"object" maxLength:"81" doc:"With record_id, only one record's tasks: its object's key." example:"customers.customer"`
	RecordID string `query:"record_id" maxLength:"90" doc:"With object, only that record's tasks: its ID." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

type listRecordTasksInput struct {
	recordref.InRecord
	httpapi.Page
	Status string `query:"status" maxLength:"60" doc:"Only tasks in these stages: open, closed, or todo, doing, done and wont_do, comma-separated." example:"open"`
}

type listTasksOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Task `nullable:"false"`
}

// statuses is a status filter's stages, or a 422.
func statuses(filter string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(filter, ",") {
		switch part = strings.TrimSpace(part); part {
		case "":
		case "open":
			out = append(out, statusTodo, statusDoing)
		case "closed":
			out = append(out, statusDone, statusWontDo)
		case statusTodo, statusDoing, statusDone, statusWontDo:
			out = append(out, part)
		default:
			return nil, invalid("query.status", "must be open, closed, todo, doing, done or wont_do")
		}
	}
	return out, nil
}

// taskKey is where a page of tasks starts: after this due key and ID.
type taskKey struct {
	Due time.Time `json:"d"`
	ID  uuid.UUID `json:"i"`
}

func (s *Service) listTasks(ctx context.Context, in *listTasksInput) (*listTasksOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	params := store.ListTasksParams{}
	switch in.Assignee {
	case "":
	case "me":
		u, ok := auth.UserFrom(ctx)
		if !ok {
			return nil, errNoUser
		}
		params.OwnerID = &u
	case "none":
		params.Unassigned = true
	default:
		u, err := typeid.Decode("user", in.Assignee)
		if err != nil {
			return nil, invalid("query.assignee", "must be me, none or a user_ ID")
		}
		params.OwnerID = &u
	}
	if (in.Object == "") != (in.RecordID == "") {
		return nil, invalid("query.record_id", "comes with object, and object with it")
	}
	if in.Object != "" {
		ref, err := s.directory.Parse(in.Object, in.RecordID)
		if err != nil {
			return nil, invalid("query.record_id", "isn't an ID of the object's records")
		}
		params.ObjectKey, params.RecordID = &ref.Object, &ref.ID
	}
	return s.list(ctx, t, in.Page, in.Status, params)
}

func (s *Service) listRecordTasks(ctx context.Context, in *listRecordTasksInput) (*listTasksOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := in.Ref(s.directory)
	if err != nil {
		return nil, err
	}
	ok, err := s.readable(ctx, t, ref)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, recordref.ErrNoRecord
	}
	return s.list(ctx, t, in.Page, in.Status, store.ListTasksParams{ObjectKey: &ref.Object, RecordID: &ref.ID})
}

func (s *Service) list(ctx context.Context, t uuid.UUID, page httpapi.Page, status string,
	params store.ListTasksParams) (*listTasksOutput, error) {
	stages, err := statuses(status)
	if err != nil {
		return nil, err
	}
	params.Statuses = append([]string{}, stages...)
	var after taskKey
	ok, err := page.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	if ok {
		params.AfterDue, params.AfterID = &after.Due, &after.ID
	}
	params.RowLimit = page.Fetch()
	var rows []store.TasksTask
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListTasks(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, page, rows, func(r store.TasksTask) any {
		return taskKey{Due: r.DueKey, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out, err := s.show(ctx, t, rows)
	if err != nil {
		return nil, err
	}
	return &listTasksOutput{Link: link, Body: out}, nil
}

// InTask is the path of an operation on one task: exported, so Huma reads its parameters.
type InTask struct {
	httpapi.InWorkspace
	TaskID typeid.TaskID `path:"taskId" doc:"The task's ID."`
}

func (s *Service) getTask(ctx context.Context, in *InTask) (*taskOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var row store.TasksTask
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).GetTask(ctx, in.TaskID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	shown, err := s.show(ctx, t, []store.TasksTask{row})
	if err != nil {
		return nil, err
	}
	if len(shown) == 0 {
		return nil, errNotFound
	}
	return &taskOutput{ETag: httpapi.VersionTag(shown[0].Version), Body: shown[0]}, nil
}

// Change is a change to a task, as a merge patch: each field sent changes, null clearing what may be cleared.
type Change struct {
	Title       httpapi.Patch[string]        `json:"title" required:"false" minLength:"1" maxLength:"200" doc:"What's to be done." example:"Call about the back gate"`
	Description httpapi.Patch[string]        `json:"description" required:"false" maxLength:"10000" doc:"More about it, or null for nothing." example:"They want it replaced."`
	Status      httpapi.Patch[string]        `json:"status" required:"false" enum:"todo,doing,done,wont_do" doc:"Its stage: done or won't do closes it, to do or doing opens it again." example:"done"`
	AssigneeID  httpapi.Patch[typeid.UserID] `json:"assignee_id" required:"false" doc:"The member it's for, or null for nobody."`
	DueOn       httpapi.Patch[string]        `json:"due_on" required:"false" format:"date" doc:"The day it's due by, or null: setting it clears due_at." example:"2026-12-15"`
	DueAt       httpapi.Patch[time.Time]     `json:"due_at" required:"false" doc:"The time it's due by, or null: setting it clears due_on." example:"2026-12-15T17:00:00Z"`
}

type updateTaskInput struct {
	InTask
	httpapi.Precondition
	Body Change `contentType:"application/merge-patch+json"`
}

type deleteTaskInput struct {
	InTask
	httpapi.Precondition
}

// apply is row with c applied, as SaveTask writes it, or a 422 at prefix's fields.
func (s *Service) apply(ctx context.Context, t uuid.UUID, row store.TasksTask, c Change, prefix string) (
	store.SaveTaskParams, error) {
	p := store.SaveTaskParams{ID: row.ID, Title: row.Title, Description: row.Description, Status: row.Status,
		OwnerID: row.OwnerID, DueOn: row.DueOn, DueAt: row.DueAt, CompletedAt: row.CompletedAt,
		CompletedBy: row.CompletedBy, UpdatedBy: who(ctx)}
	for field, cleared := range map[string]bool{"title": c.Title.Sent && c.Title.Null,
		"status": c.Status.Sent && c.Status.Null} {
		if cleared {
			return p, invalid(prefix+field, "can't be cleared")
		}
	}
	if c.Title.Set() {
		if p.Title = strings.TrimSpace(c.Title.Value); p.Title == "" {
			return p, invalid(prefix+"title", "is required")
		}
	}
	if c.Description.Sent {
		p.Description = strings.TrimSpace(c.Description.Value)
	}
	if c.DueOn.Set() && c.DueAt.Set() {
		return p, invalid(prefix+"due_at", "can't be given with due_on: a task is due by a day or by a time")
	}
	if c.DueOn.Sent {
		p.DueOn = pgtype.Date{}
		if c.DueOn.Set() {
			day, err := time.Parse(time.DateOnly, c.DueOn.Value)
			if err != nil {
				return p, invalid(prefix+"due_on", "must be a day: 2026-12-14")
			}
			p.DueOn, p.DueAt = pgtype.Date{Time: day, Valid: true}, nil
		}
	}
	if c.DueAt.Sent {
		p.DueAt = nil
		if c.DueAt.Set() {
			p.DueAt, p.DueOn = utc(&c.DueAt.Value), pgtype.Date{}
		}
	}
	p.DueKey = dueKey(p.DueOn, p.DueAt)
	if c.AssigneeID.Sent {
		p.OwnerID = nil
		if c.AssigneeID.Set() {
			u := c.AssigneeID.Value.UUID()
			p.OwnerID = &u
			if row.OwnerID == nil || *row.OwnerID != u {
				if err := s.checkAssignee(ctx, t, p.OwnerID, prefix+"assignee_id"); err != nil {
					return p, err
				}
			}
		}
	}
	if c.Status.Set() {
		was := closed(p.Status)
		p.Status = c.Status.Value
		switch {
		case closed(p.Status) && !was:
			now := time.Now().UTC()
			p.CompletedAt, p.CompletedBy = &now, who(ctx)
		case !closed(p.Status):
			p.CompletedAt, p.CompletedBy = nil, nil
		}
	}
	return p, nil
}

// visible is whether the caller may see row: it's on no record, or on one they may read, or it's theirs to do, or
// they made it.
func (s *Service) visible(ctx context.Context, t uuid.UUID, row store.TasksTask) (bool, error) {
	shown, err := s.show(ctx, t, []store.TasksTask{row})
	return len(shown) == 1, err
}

func (s *Service) updateTask(ctx context.Context, in *updateTaskInput) (*taskOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	var row store.TasksTask
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		row, err = s.change(ctx, t, tx, in.TaskID.UUID(), in.Body, "body.", func(version int32) error {
			if check && version != want {
				return httpapi.PreconditionFailed()
			}
			return nil
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	shown, err := s.show(ctx, t, []store.TasksTask{row})
	if err != nil {
		return nil, err
	}
	if len(shown) == 0 {
		return nil, errNotFound
	}
	return &taskOutput{ETag: httpapi.VersionTag(shown[0].Version), Body: shown[0]}, nil
}

// change applies c to a task in tx, its row locked, once pre accepts its version, and records what it did.
func (s *Service) change(ctx context.Context, t uuid.UUID, tx pgx.Tx, id uuid.UUID, c Change, prefix string,
	pre func(version int32) error) (store.TasksTask, error) {
	q := store.New(tx)
	before, err := q.LockTask(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return before, errNotFound
	}
	if err != nil {
		return before, err
	}
	if ok, err := s.visible(ctx, t, before); err != nil || !ok {
		return before, hidden(err)
	}
	if err := pre(before.Version); err != nil {
		return before, err
	}
	params, err := s.apply(ctx, t, before, c, prefix)
	if err != nil {
		return before, err
	}
	after, err := q.SaveTask(ctx, params)
	if err != nil {
		return after, err
	}
	return after, s.recordEvents(ctx, tx, before, after, false)
}

// hidden is the answer for a task the caller may not see: err, when finding that out failed, else errNotFound.
func hidden(err error) error {
	if err != nil {
		return err
	}
	return errNotFound
}

func (s *Service) deleteTask(ctx context.Context, in *deleteTaskInput) (*struct{}, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockTask(ctx, in.TaskID.UUID())
		if err != nil {
			return err
		}
		if ok, err := s.visible(ctx, t, row); err != nil || !ok {
			return hidden(err)
		}
		if check && row.Version != want {
			return httpapi.PreconditionFailed()
		}
		_, err = q.DeleteTask(ctx, store.DeleteTaskParams{ID: row.ID, UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errNotFound) {
		return nil, nil // idempotent: already gone, never there, or another workspace's, alike
	}
	return nil, err
}

// feedKey is where a reader is in the changes feed: the last row's writing transaction, and its ID.
type feedKey struct {
	Xid uint64    `json:"x"`
	ID  uuid.UUID `json:"i"`
}

type taskChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

// TaskChange is one entry in the tasks' changes feed: a task as it is now, or, with deleted_at set, its tombstone.
type TaskChange struct {
	Task
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy." example:"2026-12-10T16:00:00Z"`
}

type taskChangesOutput struct {
	Link string       `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []TaskChange `nullable:"false"`
}

func (s *Service) taskChanges(ctx context.Context, in *taskChangesInput) (*taskChangesOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after feedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.TaskChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.TasksTask
	var link string
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		rows, err = store.New(tx).TaskChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.TasksTask) any {
			return feedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]TaskChange, 0, len(rows))
	for _, r := range rows {
		if r.DeletedAt != nil {
			// A tombstone says only that it's gone: what it was is no longer anyone's to read.
			out = append(out, TaskChange{ID: typeid.TaskID(r.ID), Version: r.Version,
				CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utc(r.DeletedAt)})
			continue
		}
		shown, err := s.show(ctx, t, []store.TasksTask{r})
		if err != nil {
			return nil, err
		}
		for _, task := range shown {
			out = append(out, TaskChange{Task: task})
		}
	}
	return &taskChangesOutput{Link: link, Body: out}, nil
}

type createBatchInput struct {
	httpapi.InWorkspace
	Body struct {
		TaskIDs    []typeid.TaskID              `json:"task_ids" minItems:"1" maxItems:"100" doc:"The tasks to change, up to 100."`
		Status     string                       `json:"status,omitempty" required:"false" enum:"todo,doing,done,wont_do" doc:"The stage to put them in." example:"done"`
		AssigneeID httpapi.Patch[typeid.UserID] `json:"assignee_id" required:"false" doc:"The member to give them to, or null for nobody."`
	}
}

// BatchResult is how one task of a batch went.
type BatchResult struct {
	ID     typeid.TaskID  `json:"id" doc:"The task's ID."`
	Status int            `json:"status" doc:"Its HTTP status, as changing it alone would answer." example:"200"`
	Task   *Task          `json:"task" doc:"The task as it is after, or null when it failed."`
	Error  *httpapi.Error `json:"error" doc:"Why it failed, or null when it didn't."`
}

type createBatchOutput struct {
	Body struct {
		Results []BatchResult `json:"results" nullable:"false" doc:"Each task's result, in the order they were named."`
	}
}

// createBatch changes each task in a savepoint of one transaction: one refused rolls back alone, and the request's
// idempotency key, claimed once, commits with the rest.
func (s *Service) createBatch(ctx context.Context, in *createBatchInput) (*createBatchOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	c := Change{AssigneeID: in.Body.AssigneeID}
	if in.Body.Status != "" {
		c.Status = httpapi.Patch[string]{Sent: true, Value: in.Body.Status}
	}
	if !c.Status.Sent && !c.AssigneeID.Sent {
		return nil, invalid("body.status", "is required unless assignee_id is sent: there's nothing to change")
	}
	rows := make([]*store.TasksTask, len(in.Body.TaskIDs))
	results := make([]BatchResult, len(in.Body.TaskIDs))
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		for i, id := range in.Body.TaskIDs {
			results[i] = BatchResult{ID: id, Status: http.StatusOK}
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			row, err := s.change(ctx, t, sp, id.UUID(), c, "body.", func(int32) error { return nil })
			var refused *httpapi.Error
			switch {
			case err == nil:
				if err := sp.Commit(ctx); err != nil {
					return err
				}
				rows[i] = &row
			case errors.As(err, &refused) && refused.GetStatus() < http.StatusInternalServerError:
				if err := sp.Rollback(ctx); err != nil {
					return err
				}
				results[i] = BatchResult{ID: id, Status: refused.GetStatus(), Error: refused}
			default:
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		if row == nil {
			continue
		}
		shown, err := s.show(ctx, t, []store.TasksTask{*row})
		if err != nil {
			return nil, err
		}
		if len(shown) == 1 {
			results[i].Task = &shown[0]
		}
	}
	out := &createBatchOutput{}
	out.Body.Results = results
	return out, nil
}

// taskURL is the task's path, in its workspace.
func taskURL(t, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(t).String() + "/tasks/" + typeid.TaskID(id).String()
}
