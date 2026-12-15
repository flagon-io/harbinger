package securitylog

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Person is someone a log names, as the service that knows people shows them to another: their name (nil until they
// give one), their primary address, and their picture's URL (nil for none).
type Person struct {
	Name      *string
	Email     string
	AvatarURL *string
}

// People finds the people a page of the log names, by ID, leaving out an ID that's nobody's any more. The platform
// knows no one: cmd/harbinger answers it with identity's client, over its contract.
type People interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Tokens names a workspace's own access tokens, by ID, revoked ones included, leaving out an ID that's no token of
// that workspace's. The platform knows no tokens: cmd/harbinger answers it with tenants' client.
type Tokens interface {
	AccessTokenNames(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Reader serves the log to those it belongs to: a person their own, a workspace's owners the workspace's. It's hosted
// beside the services (service.Service), owning the security-events collections under /users/me and under a
// workspace; its migrations are Source's, applied first with the rate limit's.
type Reader struct {
	db     database.Beginner
	people People
	tokens Tokens
}

// NewReader returns the log's reader, querying through db as the app role. Without WithPeople, reading fails.
func NewReader(db database.Beginner) *Reader { return &Reader{db: db} }

// WithPeople is the reader naming who acted and whom it was done to, through people.
func (r *Reader) WithPeople(people People) *Reader {
	r.people = people
	return r
}

// WithTokens is the reader naming the workspace access tokens that acted, through tokens.
func (r *Reader) WithTokens(tokens Tokens) *Reader {
	r.tokens = tokens
	return r
}

// Name implements service.Service: the log's schema.
func (r *Reader) Name() string { return Schema }

// Migrations implements service.Service: none here, since Source is applied with the platform's own, before any
// service's.
func (r *Reader) Migrations() fs.FS { return nil }

// Register implements service.Service.
func (r *Reader) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Security log",
		Description: "What happened to a person's account, and in a workspace: who acted, what they did and to " +
			"what, newest first. Append-only: nothing in it is ever changed or removed."})
	tags := []string{"Security log"}
	filters := "Narrowed by `action`, an action or the start of one (`workspace.member` is every " +
		"`workspace.member.*`), and by `since` and `until`, a time range in RFC 3339. A page at a time: `limit` of " +
		"them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
		"(rel=\"next\")."
	huma.Register(api, huma.Operation{
		OperationID: "list-my-security-events", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/users/me/security-events", Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "List your security events",
		Description: "What happened to your account, newest first: apps you granted and tokens revoked, invitations " +
			"you answered, your role changing in a workspace, being removed from one. Each says who acted, by name " +
			"where they can be named, and the IDs of what it was done to. Yours alone, by your session. " + filters,
	}, r.listMine)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-security-events", Security: auth.User(scope.SecurityEventsRead),
		Extensions: httpapi.Permission(readWorkspace, httpapi.Extensions(httpapi.AppPage("settings/security-log"), httpapi.Briefing(), httpapi.Tool())),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/security-events", Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "List a workspace's security events",
		Description: "What happened in the workspace, newest first: invitations, members joining, leaving and " +
			"changing role, its settings, its plan, apps granted it. Each says who acted, by name where they can " +
			"be named, and the IDs of what it was done to. For its owners: anyone else in it is 403. " + filters,
	}, r.listWorkspace)
	r.registerOperators(api, filters)
}

// Actor is who did something: a person, an app acting for them, both, a workspace's own access token, an operator of
// the install, or none of them (the installation itself, from its command line, or the payment provider's word).
type Actor struct {
	UserID                 *typeid.UserID                 `json:"user_id" nullable:"true" doc:"The person who acted, or null: no person."`
	AppID                  *typeid.AppID                  `json:"app_id" nullable:"true" doc:"The app that acted, for the person or alone, or null: no app."`
	WorkspaceAccessTokenID *typeid.WorkspaceAccessTokenID `json:"workspace_access_token_id" nullable:"true" doc:"The workspace access token that acted, as the workspace itself with no person, or null: none."`
	OperatorID             *typeid.UserID                 `json:"operator_id" nullable:"true" doc:"The operator of the install who acted, as the install, never as a member, or null: none. Their name is in name; why they did it is in the install's own operator log, never here."`
	WorkflowID             *typeid.WorkflowID             `json:"workflow_id" nullable:"true" doc:"The workflow that acted, as itself, with no person pressing anything, or null: none."`
	WorkflowRunID          *typeid.WorkflowRunID          `json:"workflow_run_id" nullable:"true" doc:"The workflow's run that acted, or null: none."`
	WorkflowOwnerID        *typeid.UserID                 `json:"workflow_owner_id" nullable:"true" doc:"The member who owns the workflow that acted, whose role bounded what it could do: they didn't act themselves. Null: no workflow."`
	Name                   *string                        `json:"name" nullable:"true" doc:"The person's or the operator's name, or their primary address while they've given none; for a workspace access token, its name in the workspace's log; for a workflow, its owner's. Null when there's no one or no token to name, or their account is gone." example:"Ada Lovelace"`
	AvatarURL              *string                        `json:"avatar_url" nullable:"true" format:"uri" doc:"The person's picture's URL, or null: none." example:"https://harbingerusercontent.com/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2mv.webp"`
	Via                    *string                        `json:"via" nullable:"true" enum:"assistant" doc:"What the person acted through: assistant, for an action the assistant took for them on their confirmation; null for anything else." example:"assistant"`
}

// Subject is one thing an event was done to.
type Subject struct {
	Type string  `json:"type" doc:"What it is: member, invitation, workspace, authorization, client or token_family." example:"member"`
	ID   string  `json:"id" pattern:"^[a-z](?:[a-z_]{0,61}[a-z])?_[0-7][0-9a-hjkmnp-tv-z]{25}$" patternDescription:"an ID, such as user_01kc54x3swfmn9p7jcbnq7z2mv" doc:"Its ID, of the type its prefix names: a member's is a user ID." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name *string `json:"name" nullable:"true" doc:"A member's name, or their primary address while they've given none; null for anything else, or someone whose account is gone." example:"Alex Rivera"`
}

// EventBody is one entry of a log, as the API shows it: never the client's network, which is kept only as a hash.
type EventBody struct {
	ID        typeid.SecurityEventID `json:"id" doc:"The entry's ID."`
	Action    string                 `json:"action" doc:"What happened, as <area>.<thing>.<what>." example:"workspace.member.role_changed"`
	Actor     Actor                  `json:"actor" doc:"Who did it."`
	Subjects  []Subject              `json:"subjects" nullable:"false" doc:"What it was done to, by type; [] for nothing named."`
	Operation string                 `json:"operation" doc:"The API operation the action was, by its ID, where the entry records a call of one; empty for none." example:"create-webhook"`
	Details   map[string]any         `json:"details" nullable:"false" doc:"What else says what changed, by name; {} for nothing more. An installed app's upgrade (installation.upgraded) holds previous_version and version, and the added_scopes and added_events it took." example:"{\"previous_version\":\"1.0.0\",\"version\":\"1.1.0\",\"added_scopes\":[\"members:write\"],\"added_events\":[]}"`
	RequestID string                 `json:"request_id" doc:"The Request-Id of the request that did it, what support searches its logs by; empty for none." example:"01JF3Q7W5Y4K8P2M6N9R0T1V3X"`
	CreatedAt time.Time              `json:"created_at" doc:"When it happened, in UTC." example:"2026-12-08T09:30:00Z"`
}

// Filter is a list's query: the page, and what narrows it.
type Filter struct {
	httpapi.Page
	Action string    `query:"action" maxLength:"100" pattern:"^[a-z][a-z_]*(\\.[a-z][a-z_]*)*$" doc:"Only this action, or those it starts: workspace.member is every workspace.member.* action." example:"workspace.member"`
	Since  time.Time `query:"since" doc:"Only what happened at or after this time, in RFC 3339." example:"2026-12-01T00:00:00Z"`
	Until  time.Time `query:"until" doc:"Only what happened before this time, in RFC 3339." example:"2026-12-09T00:00:00Z"`
}

type listMineInput struct {
	Filter
}

type listWorkspaceInput struct {
	httpapi.InWorkspace
	Filter
}

type listOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []EventBody `nullable:"false"`
}

// readWorkspace is the permission reading a workspace's log takes, which tenants declares (it owns the workspace's
// permissions; the API hosts the log).
const readWorkspace = "security-log:read"

var (
	errSignIn = huma.Error401Unauthorized("Sign in to continue.")
	errOwners = huma.Error403Forbidden("Only the workspace's owners can read its security log.")
)

func (r *Reader) listMine(ctx context.Context, in *listMineInput) (*listOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	return r.list(ctx, in.Filter, "securitylog.user_events", nil, func(fn func(pgx.Tx) error) error {
		return database.AsUser(ctx, r.db, user, fn)
	})
}

func (r *Reader) listWorkspace(ctx context.Context, in *listWorkspaceInput) (*listOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if !access.Can(ctx, readWorkspace) {
		return nil, errOwners
	}
	return r.list(ctx, in.Filter, "securitylog.workspace_events", &m.Workspace, func(fn func(pgx.Tx) error) error {
		return database.InTenant(ctx, r.db, m.Workspace, fn)
	})
}

// row is an entry as it's stored, but for the network's hash, which is never read.
type row struct {
	ID        uuid.UUID
	Action    string
	User, App *uuid.UUID
	Token     *uuid.UUID
	Operator  *uuid.UUID
	// Workflow, WorkflowRun and WorkflowOwner are a workflow's that acted.
	Workflow, WorkflowRun, WorkflowOwner *uuid.UUID
	Via                                  string
	Operation                            string
	Subjects                             map[string]string
	Details                              map[string]any
	RequestID                            string
	CreatedAt                            time.Time
}

// list reads a page of table, newest first, in the transaction in gives it (as the person, or in the workspace's
// tenant), under its row-level security: it never names whose rows it wants. workspace is the log's workspace, whose
// access tokens it names; nil for a person's own log, where a token that acted goes unnamed.
func (r *Reader) list(ctx context.Context, f Filter, table string, workspace *uuid.UUID,
	in func(func(pgx.Tx) error) error) (*listOutput, error) {
	if !f.Since.IsZero() && !f.Until.IsZero() && !f.Since.Before(f.Until) {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "query.until", Message: "must be after since"})
	}
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := f.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	var rows []row
	err := in(func(tx pgx.Tx) error {
		var err error
		rows, err = query(ctx, tx, table, f, after)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, f.Page, rows, func(e row) any { return e.ID })
	if err != nil {
		return nil, err
	}
	people, err := r.named(ctx, rows)
	if err != nil {
		return nil, err
	}
	tokens, err := r.namedTokens(ctx, workspace, rows)
	if err != nil {
		return nil, err
	}
	out := make([]EventBody, 0, len(rows))
	for _, e := range rows {
		out = append(out, toBody(e, people, tokens))
	}
	return &listOutput{Link: link, Body: out}, nil
}

// query is the page's rows, one more than its limit, newest first.
func query(ctx context.Context, tx pgx.Tx, table string, f Filter, after *uuid.UUID) ([]row, error) {
	var action *string
	if f.Action != "" {
		action = &f.Action
	}
	var since, until *time.Time
	if !f.Since.IsZero() {
		since = &f.Since
	}
	if !f.Until.IsZero() {
		until = &f.Until
	}
	rows, err := tx.Query(ctx, `SELECT id, action, actor_user_id, actor_app_id, actor_workspace_access_token_id,
		actor_operator_id, actor_workflow_id, actor_workflow_run_id, actor_workflow_owner_id, via, operation, subjects,
		details, request_id, created_at
		FROM `+table+`
		WHERE ($1::text IS NULL OR action = $1 OR starts_with(action, $1 || '.'))
		  AND ($2::timestamptz IS NULL OR created_at >= $2)
		  AND ($3::timestamptz IS NULL OR created_at < $3)
		  AND ($4::uuid IS NULL OR id < $4)
		ORDER BY id DESC
		LIMIT $5`, action, since, until, after, f.Fetch())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var e row
		var subjects, details []byte
		if err := r.Scan(&e.ID, &e.Action, &e.User, &e.App, &e.Token, &e.Operator, &e.Workflow, &e.WorkflowRun,
			&e.WorkflowOwner, &e.Via, &e.Operation, &subjects, &details, &e.RequestID, &e.CreatedAt); err != nil {
			return e, err
		}
		if err := json.Unmarshal(details, &e.Details); err != nil {
			return e, err
		}
		return e, json.Unmarshal(subjects, &e.Subjects)
	})
}

// personSubjects are the subjects that are people, by their user IDs: named, as who acted is.
var personSubjects = []string{"member_id"}

// named finds the people a page names: who acted, a person or an operator, and the members it was done to.
func (r *Reader) named(ctx context.Context, rows []row) (map[uuid.UUID]Person, error) {
	var ids []uuid.UUID
	for _, e := range rows {
		if e.User != nil {
			ids = append(ids, *e.User)
		}
		if e.Operator != nil {
			ids = append(ids, *e.Operator)
		}
		if e.WorkflowOwner != nil {
			ids = append(ids, *e.WorkflowOwner)
		}
		for _, name := range personSubjects {
			if id, err := uuid.Parse(e.Subjects[name]); err == nil {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return map[uuid.UUID]Person{}, nil
	}
	if r.people == nil {
		return nil, errNoPeople
	}
	return r.people.People(ctx, ids)
}

var errNoPeople = errors.New("securitylog: no way to name people (WithPeople)")

// namedTokens finds the names of the workspace's access tokens that acted on a page: none for a person's own log.
func (r *Reader) namedTokens(ctx context.Context, workspace *uuid.UUID, rows []row) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, e := range rows {
		if e.Token != nil && !slices.Contains(ids, *e.Token) {
			ids = append(ids, *e.Token)
		}
	}
	if workspace == nil || len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	if r.tokens == nil {
		return nil, errNoTokens
	}
	return r.tokens.AccessTokenNames(ctx, *workspace, ids)
}

var errNoTokens = errors.New("securitylog: no way to name workspace access tokens (WithTokens)")

func toBody(e row, people map[uuid.UUID]Person, tokens map[uuid.UUID]string) EventBody {
	b := EventBody{ID: typeid.SecurityEventID(e.ID), Action: e.Action, Subjects: []Subject{}, Details: e.Details,
		RequestID: e.RequestID, Operation: e.Operation, CreatedAt: e.CreatedAt.UTC()}
	if e.Via != "" {
		b.Actor.Via = &e.Via
	}
	if b.Details == nil {
		b.Details = map[string]any{}
	}
	if e.User != nil {
		b.Actor.UserID = (*typeid.UserID)(e.User)
		if p, ok := people[*e.User]; ok {
			b.Actor.Name, b.Actor.AvatarURL = displayName(p), p.AvatarURL
		}
	}
	if e.App != nil {
		b.Actor.AppID = (*typeid.AppID)(e.App)
	}
	if e.Token != nil {
		b.Actor.WorkspaceAccessTokenID = (*typeid.WorkspaceAccessTokenID)(e.Token)
		if name, ok := tokens[*e.Token]; ok {
			b.Actor.Name = &name
		}
	}
	if e.Operator != nil {
		b.Actor.OperatorID = (*typeid.UserID)(e.Operator)
		if p, ok := people[*e.Operator]; ok {
			b.Actor.Name, b.Actor.AvatarURL = displayName(p), p.AvatarURL
		}
	}
	b.Actor.WorkflowID = (*typeid.WorkflowID)(e.Workflow)
	b.Actor.WorkflowRunID = (*typeid.WorkflowRunID)(e.WorkflowRun)
	b.Actor.WorkflowOwnerID = (*typeid.UserID)(e.WorkflowOwner)
	if e.Workflow != nil && e.WorkflowOwner != nil {
		if p, ok := people[*e.WorkflowOwner]; ok {
			b.Actor.Name = displayName(p) // its owner's: the log can't read workflows' names
		}
	}
	b.Subjects = subjectsOf(e.Subjects, people)
	return b
}

// subjectsOf is an entry's subjects as the API shows them, by type, members named from people.
func subjectsOf(stored map[string]string, people map[uuid.UUID]Person) []Subject {
	out := []Subject{}
	for key, value := range stored {
		s := Subject{Type: strings.TrimSuffix(key, "_id"), ID: SubjectID(key, value)}
		if s.ID == "" {
			continue // never recorded (insert): nothing to name it by
		}
		if slices.Contains(personSubjects, key) {
			if id, err := uuid.Parse(value); err == nil {
				if p, ok := people[id]; ok {
					s.Name = displayName(p)
				}
			}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Subject) int { return strings.Compare(a.Type, b.Type) })
	return out
}

// displayName is how a person is named: their name, or their address while they've given none.
func displayName(p Person) *string {
	if p.Name != nil && *p.Name != "" {
		return p.Name
	}
	email := p.Email
	return &email
}
