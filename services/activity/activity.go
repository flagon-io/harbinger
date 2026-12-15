// Package activity keeps what happens around a record of any object (docs/engineering/records-life.md#timeline-and-activity):
// its comments, with replies and mentions, and the entries other services' events put on its timeline (a task made
// or completed on it); and the timeline itself, the two merged, newest first.
//
// A record is reached through the directory of a record's life (internal/recordref): its owner, asked through its
// client, says whether the caller may read it before anything on it is read or written, and one they may not is 404,
// as another workspace's is. A mention names a member or a team; mentioning someone who isn't a member is 422, naming
// them, so nobody believes someone was told who wasn't.
//
// A comment is append-only (docs/engineering/architecture.md#offline-ready-writes): a create takes the caller's ID
// and an Idempotency-Key, an edit is a new revision, a deletion leaves it in its thread, deleted, and GET
// .../comments/changes is the feed. Its events carry IDs and notify, whom to tell, never its body.
package activity

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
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
	activityclient "github.com/flagon-io/harbinger/services/activity/client"
	"github.com/flagon-io/harbinger/services/activity/internal/store"
)

// Name is the service's name and its schema's.
const Name = "activity"

//go:embed migrations/*.sql
var migrations embed.FS

// Members says which of some people and teams aren't a workspace's: the tenants service's client.
type Members interface {
	Absent(ctx context.Context, workspace uuid.UUID, users, teams []uuid.UUID) ([]uuid.UUID, []uuid.UUID, error)
}

// Service is the activity service.
type Service struct {
	pool      *pgxpool.Pool
	keys      *idempotency.Keys
	events    *events.Log
	directory *recordref.Directory
	members   Members
	// tasks is the tasks service's log, whose events about a record go on its timeline (follow.go).
	tasks        events.Source
	followerOnce sync.Once
	follower     *events.Follower
}

// New returns the service, querying through pool as the app role. It needs WithDirectory and WithMembers before it
// serves.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, activityclient.EventTypes()...)}
}

// WithDirectory sets the directory of a record's life: the objects whose records have a timeline, and their owners.
func (s *Service) WithDirectory(d *recordref.Directory) *Service { s.directory = d; return s }

// WithMembers sets who says whether a mentioned member or team is the workspace's: the tenants service's client.
func (s *Service) WithMembers(m Members) *Service { s.members = m; return s }

// WithTasks sets the tasks service's log, from its client, whose events about a record go on its timeline.
func (s *Service) WithTasks(src events.Source) *Service { s.tasks = src; return s }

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

// Components implements service.Components: its log of events and its follower's cursors, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{events.Migrations(Name), events.FollowerMigrations(Name)}
}

// EventNamespaces implements service.Producer: activity's events are named in comment, theirs alone.
func (s *Service) EventNamespaces() []string { return activityclient.EventNamespaces }

// EventLog implements service.Producer: activity's log, of the types its client declares.
func (s *Service) EventLog() *events.Log { return s.events }

// Internal is the service's internal handler, for other services through its client: its log, which followers read.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

const (
	commentsPath       = "/workspaces/{" + httpapi.WorkspaceParam + "}/comments"
	commentPath        = commentsPath + "/{commentId}"
	recordCommentsPath = recordref.RecordPath + "/comments"
	timelinePath       = recordref.RecordPath + "/timeline-entries"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Activity",
		Description: "What happens around a record of any object: its comments, mentions and timeline."})
	tags := []string{"Activity"}
	read, write := auth.Workspace(scope.CommentsRead), auth.User(scope.CommentsWrite)
	huma.Register(api, huma.Operation{
		OperationID: "list-record-comments", Method: http.MethodGet, Path: recordCommentsPath, Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "List a record's comments",
		Description: "The comments on one record, of any object, oldest first, replies carrying their thread's " +
			"`thread_id`, deleted ones in their places with an empty body, a page at a time. A record you may not " +
			"read, or another workspace's, is 404. Reads only; changes nothing.",
	}, s.listRecordComments)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-record-comment", Method: http.MethodPost, Path: recordCommentsPath, Tags: tags,
		Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Comment on a record",
		Description: "Starts a thread on a record of any object you may read. The body is CommonMark; mention a " +
			"member or a team with a link to it, `[@Avery Stone](mention:user_01kc…)`, and they're told. Mentioning " +
			"anyone who isn't the workspace's is 422, naming them. Send `id` to give it the ID you made for it (a " +
			"`comment_` TypeID over a UUIDv7): the same comment sent again answers 200, and another with that ID " +
			"409. Send an `Idempotency-Key` to retry safely.",
	}), s.createRecordComment)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-comment-reply", Method: http.MethodPost, Path: commentPath + "/replies", Tags: tags,
		Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Reply to a comment",
		Description: "Replies in a comment's thread: threads are one level deep, so a reply to a reply joins the " +
			"same thread. Mentions and IDs as a comment's. Send an `Idempotency-Key` to retry safely.",
	}), s.createReply)
	huma.Register(api, huma.Operation{
		OperationID: "get-comment", Method: http.MethodGet, Path: commentPath, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Get a comment",
		Description: "One comment, as it is now: its latest revision. One on a record you may not read, or " +
			"another workspace's, is 404. Reads only; changes nothing.",
	}, s.getComment)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-comment-revision", Method: http.MethodPost, Path: commentPath + "/revisions",
		Tags: tags, Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Edit a comment",
		Description: "Writes a new revision of your own comment: it shows the new body, marked edited, and the old " +
			"one is kept. Only its author edits it (403 otherwise), and a deleted one can't be (409). Send " +
			"`If-Match` with the version you saw to be refused (412) if it changed since, and an " +
			"`Idempotency-Key` to retry safely.",
	}), s.reviseComment)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-comment", Method: http.MethodDelete, Path: commentPath, Tags: tags, Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusNoContent,
		Summary: "Delete a comment",
		Description: "Deletes your own comment: it stays in its thread as deleted, its body and every revision " +
			"cleared. Only its author deletes it (403 otherwise). It's idempotent: one already deleted, or never " +
			"there, is 204 too.",
	}), s.deleteComment)
	huma.Register(api, huma.Operation{
		OperationID: "list-comments", Method: http.MethodGet, Path: commentsPath, Tags: tags, Security: auth.User(scope.CommentsRead),
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List where you were mentioned",
		Description: "The comments mentioning you (`mentions=me`), across every record you may read, newest first, " +
			"a page at a time: what to catch up on. Reads only; changes nothing.",
	}, s.listMentions)
	huma.Register(api, huma.Operation{
		OperationID: "list-comment-changes", Method: http.MethodGet, Path: commentsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the comments",
		Description: "Every comment written, edited or deleted since the cursor on records you may read, in the " +
			"order the changes happened, each once, as it is now: a deleted one with `deleted_at` set and its body " +
			"empty. Follow `Link` (rel=\"next\"), which every page has: an empty page means you're caught up.",
	}, s.commentChanges)
	huma.Register(api, huma.Operation{
		OperationID: "list-record-timeline", Method: http.MethodGet, Path: timelinePath, Tags: tags,
		Security: auth.Workspace(scope.TimelineRead), Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "List a record's timeline",
		Description: "What happened on and around one record, of any object, newest first: its comments and the " +
			"entries other apps' events put on it (a task made, assigned, completed or reopened), narrowed by " +
			"`kind` (`comments`, `entries`, or both, comma-separated), a page at a time. A record you may not read " +
			"is 404. Reads only; changes nothing.",
	}, s.timeline)
}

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

func invalid(field, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
		&huma.ErrorDetail{Location: field, Message: message})
}

// readable is the readable check for refs: those the caller may read, each with its name.
func (s *Service) readable(ctx context.Context, t uuid.UUID, refs ...recordref.Ref) (map[recordref.Ref]string, error) {
	return s.directory.Readable(ctx, t, refs)
}

// record is in's record, once its owner says the caller may read it, and its name.
func (s *Service) record(ctx context.Context, t uuid.UUID, in recordref.InRecord) (recordref.Ref, string, error) {
	ref, err := in.Ref(s.directory)
	if err != nil {
		return ref, "", err
	}
	names, err := s.readable(ctx, t, ref)
	if err != nil {
		return ref, "", err
	}
	name, ok := names[ref]
	if !ok {
		return ref, "", recordref.ErrNoRecord
	}
	return ref, name, nil
}

func (s *Service) inTenant(ctx context.Context, t uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
