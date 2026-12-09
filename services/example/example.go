// Package example is the reference service: the one every other is copied from, small enough to read in one sitting.
// It keeps notes, a tenant's short texts, and does each thing a service does once, the way every service does it:
//
//   - Its own schema, named after it, built by its own goose migrations (migrations/), embedded here and applied by
//     `harbinger migrate`, recorded in its own version table.
//   - Tenant-owned rows under forced row-level security (migrations/00001_notes.sql, its policy as
//     migrations/00002_tenant_required.sql left it): its queries never name a tenant, and a query run without one
//     errors.
//   - Queries written in SQL and compiled by sqlc (queries.sql into internal/store: make generate).
//   - Its operations, registered with Huma (package httpapi), which validates their requests and writes the API's
//     OpenAPI document from their types, summaries, descriptions and examples. They're a workspace's, so they're under
//     /workspaces/{workspaceId}/ (their inputs embed httpapi.InWorkspace) and need a signed-in caller: the edge
//     (internal/server) makes the workspace the request's tenant through the caller's membership, or answers 404,
//     before one runs. Each acts for the tenant in the request's context (package tenancy), never for the path's ID.
//     Another tenant's note is 404, never 403: 403 would confirm it exists.
//   - A create that's safe to retry (package idempotency): it claims the request's Idempotency-Key in the transaction
//     of its write, in a table of the service's own, its rows the tenant's (migrations/00003_idempotency_keys.sql).
//   - A list paginated by cursor (httpapi.Page, httpapi.Paginate) over a keyset query: a page at a time, the next
//     page's URL in Link.
//   - Tests against real Postgres, each with two tenants (example_test.go).
//
// It's never hosted or deployed: the API doesn't wire it, and no environment has its schema. Its tests run locally
// and in CI.
package example

import (
	"context"
	"embed"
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
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/example/internal/store"
)

// Name is the service's name and its schema's.
const Name = "example"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the example service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool, keys: idempotency.New(pool, Name)} }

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
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a note",
		Description: "Creates a note in the workspace. Its `Location` header is the new note's path. Send an " +
			"`Idempotency-Key` to retry safely: a retry with the same key gets the first answer again.",
	}), s.createNote)
	huma.Register(api, huma.Operation{
		OperationID: "list-notes", Method: http.MethodGet, Path: notes, Tags: tags, Security: auth.SessionOnly(),
		Summary: "List notes",
		Description: "The workspace's notes, newest first, a page at a time: `limit` of them (25 unless it " +
			"says, 100 at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listNotes)
	huma.Register(api, huma.Operation{
		OperationID: "get-note", Method: http.MethodGet, Path: notes + "/{noteId}", Tags: tags,
		Security:    auth.SessionOnly(),
		Summary:     "Get a note",
		Description: "One of the workspace's notes. Any other, another workspace's included, is 404.",
	}, s.getNote)
	huma.Register(api, huma.Operation{
		OperationID: "delete-note", Method: http.MethodDelete, Path: notes + "/{noteId}", Tags: tags,
		Security: auth.SessionOnly(), DefaultStatus: http.StatusNoContent,
		Summary: "Delete a note",
		Description: "Deletes one of the workspace's notes. It's idempotent: a note that's already gone, or " +
			"never was, is 204 too, and another workspace's is left alone, the answer the same.",
	}, s.deleteNote)
}

// notes is where a workspace's notes are: a tenant's resources are always under its workspace, named by its ID.
const notes = "/workspaces/{" + httpapi.WorkspaceParam + "}/notes"

// MaxBody is the longest a note can be, in characters; the table's notes_body_check holds it too.
const MaxBody = 10000

// Note is a note as the API shows it: snake_case fields, times in UTC.
type Note struct {
	ID        string    `json:"id" format:"uuid" doc:"The note's ID, a UUIDv7." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Body      string    `json:"body" doc:"The note's text." example:"Gate code is 4412."`
	CreatedAt time.Time `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt time.Time `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

func toNote(n store.ExampleNote) Note {
	return Note{ID: n.ID.String(), Body: n.Body, CreatedAt: n.CreatedAt.UTC(), UpdatedAt: n.UpdatedAt.UTC()}
}

type createNoteInput struct {
	httpapi.InWorkspace
	Body struct {
		Body string `json:"body" minLength:"1" maxLength:"10000" doc:"The note's text, 1 to 10000 characters." example:"Gate code is 4412."`
	}
}

type noteOutput struct {
	Location string `header:"Location" doc:"The note's path."`
	Body     Note
}

type listNotesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listNotesOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Note `nullable:"false"`
}

type noteInput struct {
	httpapi.InWorkspace
	NoteID string `path:"noteId" doc:"The note's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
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
	tenant, _ := tenancy.FromContext(ctx) // the workspace, for Location; inTenant refuses a request without one
	var note store.ExampleNote
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		note, err = store.New(tx).CreateNote(ctx, in.Body.Body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &noteOutput{Location: notePath(tenant, note.ID), Body: toNote(note)}, nil
}

// listNotes is a paginated list (httpapi.Page): it fetches a row past the page, to know whether there's another, and
// the next page starts after the last note's ID, the key the list is sorted by.
func (s *Service) listNotes(ctx context.Context, in *listNotesInput) (*listNotesOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListNotesParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var notes []store.ExampleNote
	err = s.run(ctx, func(q *store.Queries) (err error) {
		notes, err = q.ListNotes(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	notes, link, err := httpapi.Paginate(ctx, in.Page, notes, func(n store.ExampleNote) any { return n.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Note, 0, len(notes)) // an empty list is [], never null
	for _, n := range notes {
		out = append(out, toNote(n))
	}
	return &listNotesOutput{Link: link, Body: out}, nil
}

func (s *Service) getNote(ctx context.Context, in *noteInput) (*noteOutput, error) {
	id, err := noteID(in.NoteID)
	if err != nil {
		return nil, err
	}
	var note store.ExampleNote
	err = s.run(ctx, func(q *store.Queries) (err error) {
		note, err = q.GetNote(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &noteOutput{Body: toNote(note)}, nil
}

func (s *Service) deleteNote(ctx context.Context, in *noteInput) (*struct{}, error) {
	id, err := noteID(in.NoteID)
	if err != nil {
		return nil, err
	}
	// Idempotent: a note already gone, never there, or another tenant's (which row-level security hides) is 204 all
	// the same. What the caller asked for, no such note, is so; a retry after a dropped connection mustn't read as a
	// failure of the delete that worked.
	err = s.run(ctx, func(q *store.Queries) error {
		_, err := q.DeleteNote(ctx, id)
		return err
	})
	return nil, err
}

// notePath is the note's path, in its workspace, the tenant.
func notePath(tenant, note uuid.UUID) string {
	return "/workspaces/" + tenant.String() + "/notes/" + note.String()
}

// errNotFound is the answer for a note that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("There's no such note.")

// noteID reads the path's note ID. One that isn't a UUID names no note: 404, as for any other that doesn't exist.
func noteID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.UUID{}, errNotFound
	}
	return id, nil
}
