// Package example is the reference service: the one every other is copied from, small enough to read in one sitting.
// It keeps notes, a tenant's short texts, and does each thing a service does once, the way every service does it:
//
//   - Its own schema, named after it, built by its own goose migrations (migrations/), embedded here and applied by
//     `harbinger migrate`, recorded in its own version table.
//   - Tenant-owned rows under forced row-level security (migrations/00001_baseline.sql, its policy as
//     migrations/00001_baseline.sql left it): its queries never name a tenant, and a query run without one
//     errors.
//   - Queries written in SQL and compiled by sqlc (queries.sql into internal/store: make generate).
//   - Its operations, registered with Huma (package httpapi), which validates their requests and writes the API's
//     OpenAPI document from their types, summaries, descriptions and examples. They're a workspace's, so they're under
//     /workspaces/{workspaceId}/ (their inputs embed httpapi.InWorkspace) and need a signed-in caller: the edge
//     (internal/server) makes the workspace the request's tenant through the caller's membership, or answers 404,
//     before one runs. Each acts for the tenant in the request's context (package tenancy), never for the path's ID.
//     Another tenant's note is 404, never 403: 403 would confirm it exists.
//   - A permission named by each operation (httpapi.Permission), declared in its client package
//     (client/permissions.go) with what the built-in roles hold: the edge checks it before the operation runs.
//   - A create that's safe to retry (package idempotency): it claims the request's Idempotency-Key in the transaction
//     of its write, in a table of the service's own, its rows the tenant's (migrations/00001_baseline.sql).
//   - Its object's list through internal/filter (filter.List), as every object's is: the filter language by QUERY,
//     the query string's shorthand by GET, and the POST override, one handler; a stored query for each QUERY, in a
//     table of the platform's in its schema; any sort of its filterable fields; keyset pages, the next page's URL in
//     Link; a count when asked; and a budget. It gives the list its base query (its table and columns) and how to
//     show a page's notes; the list adds the rest. A filter may reach one hop to related records: a note's own
//     references within the service, by an EXISTS in the same transaction, and another service's object through its
//     owner's client (WithOwners), as the caller; and the service answers other services' lists about its notes the
//     same way, on its internal handler (Internal).
//   - Custom fields (docs/engineering/objects-and-fields.md#how-a-service-defines-its-objects): it declares its
//     object in its client package (client.Note), takes the workspace's fields on it from the objects service's client,
//     and keeps their values in a jsonb column through internal/fields (Store.Write and Store.Read), validated on every
//     write, with the index table and the periods as components in its schema: the way every app keeps them. A
//     restricted one is shown only to whoever may read it (fields.Project) and set only by whoever may edit it.
//   - Tests against real Postgres, each with two tenants (example_test.go).
//
// It's never hosted or deployed: the API doesn't wire it, and no environment has its schema. Its tests run locally
// and in CI.
package example

import (
	"context"
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordaccess"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	"github.com/flagon-io/harbinger/services/example/internal/store"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

// Name is the service's name and its schema's.
const Name = "example"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the example service.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	values  fields.Store
	objects Objects
	check   fields.Checker
	owners  map[string]filter.IDs
}

// Objects is where an object's definitions in a workspace come from: the objects service's client.
type Objects interface {
	Schema(ctx context.Context, workspace uuid.UUID, object string) (objectsclient.Schema, error)
}

// New returns the service, querying through pool as the app role. With no objects (WithObjects), a note takes no
// custom fields.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), values: fields.NewStore(Name)}
}

// WithObjects sets where the workspace's fields on a note come from, and check what their values point at: the
// objects service's client, and the records service's checker (services/records/client).
func (s *Service) WithObjects(o Objects, check fields.Checker) *Service {
	s.objects, s.check = o, check
	return s
}

// WithOwners sets how a list's related conditions ask another service about its objects: by the app owning them, the
// IDs its client answers (each client package's IDs, over internal/rpc). An object whose owner isn't here can't be
// reached from a note's filter.
func (s *Service) WithOwners(owners map[string]filter.IDs) *Service {
	s.owners = owners
	return s
}

// Internal is the service's internal endpoints, for other services through its client (services/example/client):
// their lists' related conditions on notes, answered as their caller.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+filter.IDsPath, filter.ServeIDs(map[string]filter.IDs{exampleclient.Note.Key: s.notes().Answer}))
	return mux
}

// Objects implements service.Objects: the objects it declares, owned by it.
func (s *Service) Objects() (string, []fields.Object) {
	return exampleclient.App, exampleclient.Objects()
}

// Components implements service.Components: internal/fields' index table and periods, for notes' custom values;
// the record level's functions and shares (internal/recordaccess); and internal/filter's stored queries.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{fields.Migrations(Name), recordaccess.Migrations(Name), filter.Migrations(Name)}
}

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

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Notes", Description: "A tenant's short texts."})
	tags := []string{"Notes"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-note", Method: http.MethodPost, Path: notes, Tags: tags, Security: auth.SessionOnly(),
		Extensions: httpapi.Permission(exampleclient.CreateNotes), DefaultStatus: http.StatusCreated,
		Summary: "Create a note",
		Description: "Creates a note in the workspace. Its `Location` header is the new note's path. Send an " +
			"`Idempotency-Key` to retry safely: a retry with the same key gets the first answer again.",
	}), s.createNote)
	filter.List(api, s.notes())
	huma.Register(api, huma.Operation{
		OperationID: "get-note", Method: http.MethodGet, Path: notes + "/{noteId}", Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.Permission(exampleclient.ReadNotes),
		Summary:     "Get a note",
		Description: "One of the workspace's notes. Any other, another workspace's included, is 404.",
	}, s.getNote)
	huma.Register(api, huma.Operation{
		OperationID: "update-note", Method: http.MethodPatch, Path: notes + "/{noteId}", Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.Permission(exampleclient.EditNotes),
		Summary: "Update a note",
		Description: "Changes a note's body and its custom values, as a merge patch: a custom field sent as null is " +
			"cleared, one left out is left alone. A dated custom field changes from `as_of`, today unless it says.",
	}, s.updateNote)
	huma.Register(api, huma.Operation{
		OperationID: "delete-note", Method: http.MethodDelete, Path: notes + "/{noteId}", Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.Permission(exampleclient.DeleteNotes),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a note",
		Description: "Deletes one of the workspace's notes. It's idempotent: a note that's already gone, or " +
			"never was, is 204 too, and another workspace's is left alone, the answer the same.",
	}, s.deleteNote)

	// Sharing a note (internal/recordaccess): who it's shared with, beyond their reach, to read or to edit.
	shares := recordaccess.For(s.pool, exampleclient.Note.Key)
	list, create, remove := shares.Operations("note", notes+"/{noteId}", tags, auth.SessionOnly(),
		auth.SessionOnly())
	huma.Register(api, list, func(ctx context.Context, in *noteSharesInput) (*noteSharesOutput, error) {
		tenant, _ := tenancy.FromContext(ctx)
		out, link, err := shares.List(ctx, tenant, in.NoteID.UUID(), "note", in.Page)
		if err != nil {
			return nil, err
		}
		return &noteSharesOutput{Link: link, Body: out}, nil
	})
	huma.Register(api, s.keys.Accept(api, create), func(ctx context.Context, in *shareNoteInput) (*noteShareOutput,
		error) {
		tenant, _ := tenancy.FromContext(ctx)
		by, _ := auth.UserFrom(ctx)
		out, err := shares.Create(ctx, tenant, in.NoteID.UUID(), by, "note", in.Body)
		if err != nil {
			return nil, err
		}
		return &noteShareOutput{Location: notePath(tenant, in.NoteID.UUID()) + "/shares/" + out.ID.String(),
			Body: out}, nil
	})
	huma.Register(api, remove, func(ctx context.Context, in *noteSharePath) (*struct{}, error) {
		tenant, _ := tenancy.FromContext(ctx)
		return nil, shares.Delete(ctx, tenant, in.NoteID.UUID(), in.ShareID.UUID(), "note")
	})
}

type noteSharesInput struct {
	InNote
	httpapi.Page
}

type noteSharesOutput struct {
	Link string               `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []recordaccess.Share `nullable:"false"`
}

type shareNoteInput struct {
	InNote
	Body recordaccess.NewShare
}

type noteShareOutput struct {
	Location string `header:"Location" doc:"The share's path."`
	Body     recordaccess.Share
}

type noteSharePath struct {
	InNote
	ShareID typeid.ShareID `path:"shareId" doc:"The share's ID."`
}

// notes is where a workspace's notes are: a tenant's resources are always under its workspace, named by its ID.
const notes = "/workspaces/{" + httpapi.WorkspaceParam + "}/notes"

// notesFrom and notesTable are where a list reads notes, and how their fields compile.
const notesFrom = "example.notes"

var notesTable = fields.Table{Alias: "t", Object: exampleclient.Note.Key, Index: Name, Values: "custom_fields",
	Columns: map[string]fields.Column{"created_at": {Name: "created_at"}, "updated_at": {Name: "updated_at"}}}

// notes is the notes' list: what filter.List registers, and what answers other services' lists about notes.
func (s *Service) notes() filter.Listing[Note] {
	return filter.Listing[Note]{
		Operation: huma.Operation{
			OperationID: "list-notes", Path: notes, Tags: []string{"Notes"}, Security: auth.SessionOnly(),
			Extensions: httpapi.Permission(exampleclient.ReadNotes),
			Summary:    "List notes",
			Description: "The workspace's notes, a page at a time: `limit` of them (25 unless it says, 100 at most), " +
				"and, when there are more, the next page's URL in `Link` (rel=\"next\").",
		},
		Definition: s.definition,
		From:       notesFrom,
		Table:      notesTable,
		Schema:     Name,
		InTenant:   s.inTenant,
		Load:       s.load,
		ID:         func(n Note) uuid.UUID { return n.ID.UUID() },
		Related:    s.related,
	}
}

// related is where a note's filter finds another object's records: notes are this service's, read in the list's own
// transaction; any other object's are its owning app's, asked through its client (WithOwners).
func (s *Service) related(ctx context.Context, object string) (filter.Related, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return filter.Related{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	var sc objectsclient.Schema
	var err error
	switch {
	case s.objects != nil:
		sc, err = s.objects.Schema(ctx, tenant, object)
	case object == exampleclient.Note.Key:
		sc = objectsclient.Schema{Object: exampleclient.Note}
	default:
		err = objectsclient.ErrNoObject
	}
	switch {
	case errors.Is(err, objectsclient.ErrNoObject):
		return filter.Related{}, filter.ErrUnreachable
	case err != nil:
		return filter.Related{}, err
	}
	d := filter.Definition{Object: sc.Object, Prefix: sc.Prefix}
	if object == exampleclient.Note.Key {
		return filter.Related{Definition: d, From: notesFrom, Table: notesTable}, nil
	}
	ids, ok := s.owners[sc.Object.Owner]
	if !ok {
		return filter.Related{}, filter.ErrUnreachable
	}
	return filter.Related{Definition: d, IDs: ids}, nil
}

// MaxBody is the longest a note can be, in characters; the table's notes_body_check holds it too.
const MaxBody = 10000

// Note is a note as the API shows it: snake_case fields, times in UTC, and the workspace's fields' values apart from
// its own, where a key the workspace chooses never meets one the app adds later.
type Note struct {
	ID           typeid.NoteID `json:"id" doc:"The note's ID."`
	Body         string        `json:"body" doc:"The note's text." example:"Gate code is 4412."`
	CustomFields fields.Values `json:"custom_fields" doc:"The workspace's fields' values, by key (GET /workspaces/{workspaceId}/objects/example.note)."`
	CreatedAt    time.Time     `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt    time.Time     `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

func toNote(n store.ExampleNote, custom fields.Values) Note {
	if custom == nil {
		custom = fields.Values{}
	}
	return Note{ID: typeid.NoteID(n.ID), Body: n.Body, CustomFields: custom, CreatedAt: n.CreatedAt.UTC(),
		UpdatedAt: n.UpdatedAt.UTC()}
}

// schema is the note's definitions in the workspace: its built-in field and the workspace's.
func (s *Service) schema(ctx context.Context, t uuid.UUID) (objectsclient.Schema, error) {
	if s.objects == nil {
		return objectsclient.Schema{Object: exampleclient.Note}, nil
	}
	return s.objects.Schema(ctx, t, exampleclient.Note.Key)
}

// definition is the note's definitions in the request's workspace, for its list.
func (s *Service) definition(ctx context.Context) (filter.Definition, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return filter.Definition{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	sc, err := s.schema(ctx, tenant)
	return filter.Definition{Object: sc.Object, Prefix: sc.Prefix}, err
}

// load is a list's page of notes, by ID, as the API shows them, their dated custom fields as of asOf.
func (s *Service) load(ctx context.Context, tx pgx.Tx, d filter.Definition, ids []uuid.UUID, asOf string) ([]Note,
	error) {
	notes, err := store.New(tx).ListNotesByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	return s.showAsOf(ctx, tx, d.Object.Custom, d.Prefix, notes, asOf)
}

// show is notes as the API shows them, their dated custom fields as of today.
func (s *Service) show(ctx context.Context, tx pgx.Tx, sc objectsclient.Schema, notes []store.ExampleNote) ([]Note,
	error) {
	return s.showAsOf(ctx, tx, sc.Object.Custom, sc.Prefix, notes, "")
}

// showAsOf is notes as the API shows them, their dated custom fields as of asOf, today when "", and without the
// restricted ones the caller may not read.
func (s *Service) showAsOf(ctx context.Context, tx pgx.Tx, custom []fields.Field, prefix func(string) string,
	notes []store.ExampleNote, asOf string) ([]Note, error) {
	if asOf == "" {
		asOf = today()
	}
	rows := make(map[uuid.UUID]fields.Values, len(notes))
	for _, n := range notes {
		v, err := fields.Stored(n.CustomFields)
		if err != nil {
			return nil, err
		}
		rows[n.ID] = v
	}
	wire, err := s.values.Read(ctx, tx, exampleclient.Note.Key, custom, rows, asOf, nil, prefix)
	if err != nil {
		return nil, err
	}
	// What the caller may not read of a note's restricted fields is left out (docs/engineering/permissions.md#the-field-level).
	obj := exampleclient.Note
	obj.Custom = custom
	out := make([]Note, 0, len(notes))
	for _, n := range notes {
		out = append(out, toNote(n, fields.Project(ctx, obj, wire[n.ID])))
	}
	return out, nil
}

// problems is a write's fields.Problems as a 422, each at body.<path>.
func problems(err error) error {
	if ps, ok := errors.AsType[fields.Problems](err); ok {
		return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed", ps.Errors()...)
	}
	return err
}

type createNoteInput struct {
	httpapi.InWorkspace
	Body struct {
		Body         string        `json:"body" minLength:"1" maxLength:"10000" doc:"The note's text, 1 to 10000 characters." example:"Gate code is 4412."`
		CustomFields fields.Values `json:"custom_fields,omitzero" doc:"Values of the workspace's fields on notes, by key: every required one."`
	}
}

type noteOutput struct {
	Location string `header:"Location" doc:"The note's path."`
	Body     Note
}

// InNote is the path of an operation on one note: exported, so Huma reads its parameters.
type InNote struct {
	httpapi.InWorkspace
	NoteID typeid.NoteID `path:"noteId" doc:"The note's ID."`
}

// run runs fn with the queries in the context's tenant's transaction, and refuses a request acting for none: the
// tenant is never guessed.
func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// inTenant runs fn in the context's tenant's transaction, as run does, for work that needs the transaction itself.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// createNote claims the request's Idempotency-Key in the transaction that writes the note, so the key is kept exactly
// when the note is: a retry with it gets this answer again rather than a second note.
func (s *Service) createNote(ctx context.Context, in *createNoteInput) (*noteOutput, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	sc, err := s.schema(ctx, tenant)
	if err != nil {
		return nil, err
	}
	var out Note
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		id := uuid.NewV7()
		custom, err := s.values.Write(ctx, tx, fields.Env{Prefix: sc.Prefix, Check: s.check}, exampleclient.Note.Key,
			id, sc.Object.Custom, "custom_fields", in.Body.CustomFields, nil, today(), actor(ctx))
		if err != nil {
			return err
		}
		raw, err := json.Marshal(custom, json.Deterministic(true))
		if err != nil {
			return err
		}
		// The note is its writer's: the record level reaches it by its owner (docs/engineering/permissions.md).
		var owner *uuid.UUID
		if user, ok := auth.UserFrom(ctx); ok && user != uuid.Nil() {
			owner = &user
		}
		note, err := store.New(tx).CreateNote(ctx, store.CreateNoteParams{ID: id, Body: in.Body.Body,
			CustomFields: raw, OwnerID: owner})
		if err != nil {
			return err
		}
		shown, err := s.show(ctx, tx, sc, []store.ExampleNote{note})
		if err == nil {
			out = shown[0]
		}
		return err
	})
	if err != nil {
		return nil, problems(err)
	}
	return &noteOutput{Location: notePath(tenant, out.ID.UUID()), Body: out}, nil
}

func (s *Service) getNote(ctx context.Context, in *InNote) (*noteOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	sc, err := s.schema(ctx, tenant)
	if err != nil {
		return nil, err
	}
	var out Note
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		note, err := store.New(tx).GetNote(ctx, in.NoteID.UUID())
		if err != nil {
			return err
		}
		shown, err := s.show(ctx, tx, sc, []store.ExampleNote{note})
		if err == nil {
			out = shown[0]
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &noteOutput{Body: out}, nil
}

type updateNoteInput struct {
	InNote
	AsOf string `query:"as_of" format:"date" doc:"The day a dated custom field's new value holds from: today unless given." example:"2027-01-04"`
	Body struct {
		Body         httpapi.Patch[string] `json:"body" required:"false" minLength:"1" maxLength:"10000" doc:"The note's text, 1 to 10000 characters." example:"Gate code is 4413."`
		CustomFields fields.Values         `json:"custom_fields,omitzero" doc:"The custom values to change, by key: null clears one, one left out is left alone."`
	} `contentType:"application/merge-patch+json"`
}

// updateNote changes a note with its row locked, so a change to its custom values and their periods never
// interleaves with another's.
func (s *Service) updateNote(ctx context.Context, in *updateNoteInput) (*noteOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	sc, err := s.schema(ctx, tenant)
	if err != nil {
		return nil, err
	}
	if in.Body.Body.Sent && in.Body.Body.Null {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
			&huma.ErrorDetail{Location: "body.body", Message: "is required"})
	}
	day := in.AsOf
	if day == "" {
		day = today()
	}
	var out Note
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		note, err := q.LockNote(ctx, in.NoteID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return beyondReach(ctx, q, in.NoteID.UUID(), "change")
		}
		if err != nil {
			return err
		}
		before, err := fields.Stored(note.CustomFields)
		if err != nil {
			return err
		}
		custom, err := s.values.Write(ctx, tx, fields.Env{Prefix: sc.Prefix, Check: s.check}, exampleclient.Note.Key,
			note.ID, sc.Object.Custom, "custom_fields", in.Body.CustomFields, before, day, actor(ctx))
		if err != nil {
			return err
		}
		raw, err := json.Marshal(custom, json.Deterministic(true))
		if err != nil {
			return err
		}
		body := note.Body
		if in.Body.Body.Set() {
			body = in.Body.Body.Value
		}
		note, err = q.UpdateNote(ctx, store.UpdateNoteParams{ID: note.ID, Body: body, CustomFields: raw})
		if err != nil {
			return err
		}
		shown, err := s.show(ctx, tx, sc, []store.ExampleNote{note})
		if err == nil {
			out = shown[0]
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, problems(err)
	}
	return &noteOutput{Body: out}, nil
}

// today is the day it is, in UTC: the day a dated value changes from unless a request says.
func today() string { return time.Now().UTC().Format(time.DateOnly) }

// actor is who's acting: a person, or nil for a workspace's token.
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func (s *Service) deleteNote(ctx context.Context, in *InNote) (*struct{}, error) {
	// Idempotent: a note already gone, never there, or another tenant's (which row-level security hides) is 204 all
	// the same. What the caller asked for, no such note, is so; a retry after a dropped connection mustn't read as a
	// failure of the delete that worked.
	err := s.run(ctx, func(q *store.Queries) error {
		n, err := q.DeleteNote(ctx, in.NoteID.UUID())
		if err == nil && n == 0 {
			return beyondReach(ctx, q, in.NoteID.UUID(), "delete")
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // no such note, as far as the caller knows: gone, as they asked
	}
	return nil, err
}

// beyondReach is the answer for a note an update or a delete didn't reach: 403 when the caller may read it, so they
// know it's there, and pgx.ErrNoRows otherwise, for the caller's own answer to a note there isn't.
func beyondReach(ctx context.Context, q *store.Queries, id uuid.UUID, what string) error {
	_, err := q.GetNote(ctx, id)
	if err != nil {
		return err
	}
	return huma.Error403Forbidden("You may read this note, but not " + what + " it: it's beyond your reach.")
}

// notePath is the note's path, in its workspace, the tenant.
func notePath(tenant, note uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/notes/" + typeid.NoteID(note).String()
}

// errNotFound is the answer for a note that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("There's no such note.")
