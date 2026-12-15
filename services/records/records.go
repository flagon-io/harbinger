// Package records keeps the records of a workspace's custom objects, and, later, of configured apps' objects
// (docs/engineering/objects-and-fields.md): their values by field key, validated against the object's definitions in
// the objects service (through its client) with internal/fields; their filterable and unique values in the typed index
// table, their dated values by period, and their numbers from internal/sequence's counters, all in this schema. Its
// directory names every record a reference may point at, and its client checks references for every app.
package records

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/sequence"
	"github.com/flagon-io/harbinger/internal/tenancy"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// Name is the service's name and its schema's.
const Name = "records"

//go:embed migrations/*.sql
var migrations embed.FS

// Objects is where an object's definitions come from: the objects service's client.
type Objects interface {
	Schema(ctx context.Context, workspace uuid.UUID, object string) (objectsclient.Schema, error)
}

// Service is the records service.
type Service struct {
	// pool is where its transactions begin: the pool, or a batch's transaction, each write a savepoint of it.
	pool     database.Beginner
	keys     *idempotency.Keys
	objects  Objects
	people   recordsclient.People
	values   fields.Store
	counters sequence.Counters
	now      func() time.Time
	// directory is the objects a record's life reaches, and their owners: what a tag is put on (tags.go).
	directory *recordref.Directory
}

// New returns the service, querying through pool as the app role. It needs WithObjects and WithPeople before it
// serves.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), values: fields.NewStore(Name),
		counters: sequence.New(Name), now: time.Now}
}

// WithObjects sets where objects' definitions come from.
func (s *Service) WithObjects(o Objects) *Service { s.objects = o; return s }

// WithPeople sets who checks the members and teams values name.
func (s *Service) WithPeople(p recordsclient.People) *Service { s.people = p; return s }

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // embedded above
	}
	return sub
}

// Components implements service.Components: the index table and the periods (internal/fields), the counters
// (internal/sequence), and the custom objects' lists' stored queries (internal/filter), in this schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{fields.Migrations(Name), sequence.Migrations(Name), filter.Migrations(Name)}
}

var (
	errNoRecord = huma.Error404NotFound("There's no such record.")
	errNoObject = huma.Error404NotFound("There's no such object.")
	errNoField  = huma.Error404NotFound("There's no such field.")
)

func tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return uuid.Nil(), huma.Error401Unauthorized("Sign in to continue.")
	}
	return t, nil
}

// schema is object's definitions in the workspace, when its records are this service's: a custom object, or a
// configured app's. An app's own object's records are its app's, so they're 404 here, as an object that isn't.
func (s *Service) schema(ctx context.Context, t uuid.UUID, object string) (objectsclient.Schema, error) {
	if !fields.ValidObjectKey(object) {
		return objectsclient.Schema{}, errNoObject
	}
	sc, err := s.objects.Schema(ctx, t, object)
	if errors.Is(err, objectsclient.ErrNoObject) || (err == nil && sc.Object.Prefix != fields.Records) {
		return objectsclient.Schema{}, errNoObject
	}
	return sc, err
}

// writable refuses a write to an archived object's records.
func writable(sc objectsclient.Schema) error {
	if sc.Object.Archived {
		return huma.Error409Conflict("The object is archived: its records are read-only until it's restored.")
	}
	return nil
}

// inTenant runs fn in the workspace's transaction.
func (s *Service) inTenant(ctx context.Context, t uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// checker checks values' references against the directory in tx, sharing each row's lock until it ends, so a
// record referred to can't go to the trash before the reference is written; members and teams through tenants.
type checker struct {
	q      *store.Queries
	people recordsclient.People
	tenant uuid.UUID
}

func (c checker) MissingRecords(ctx context.Context, refs []fields.Ref) ([]fields.Ref, error) {
	return missing(ctx, c.q, refs)
}

func missing(ctx context.Context, q *store.Queries, refs []fields.Ref) ([]fields.Ref, error) {
	var objects []string
	var ids []uuid.UUID
	for _, r := range refs {
		if !slices.Contains(objects, r.Object) {
			objects = append(objects, r.Object)
		}
		ids = append(ids, r.ID)
	}
	rows, err := q.PresentRecords(ctx, store.PresentRecordsParams{Objects: objects, Ids: ids})
	if err != nil {
		return nil, err
	}
	var out []fields.Ref
	for _, r := range refs {
		if !slices.ContainsFunc(rows, func(p store.PresentRecordsRow) bool { return p.Object == r.Object && p.ID == r.ID }) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (c checker) MissingMembers(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if c.people == nil {
		return nil, fields.ErrUnchecked
	}
	users, _, err := c.people.Absent(ctx, c.tenant, ids, nil)
	return users, err
}

func (c checker) MissingTeams(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if c.people == nil {
		return nil, fields.ErrUnchecked
	}
	_, teams, err := c.people.Absent(ctx, c.tenant, nil, ids)
	return teams, err
}

// displayName is what names a record in the directory: its display field's value, as text, at most 200 characters.
func displayName(o fields.Object, values fields.Values) string {
	f, ok := o.Field(o.DisplayField)
	if !ok {
		return ""
	}
	name := fields.PlainText(f, values[f.Key])
	if utf8.RuneCountInString(name) > 200 {
		name = string([]rune(name)[:200])
	}
	return name
}

// problems is a write's Problems as a 422, each at body.<path>.
func problems(err error) error {
	if ps, ok := errors.AsType[fields.Problems](err); ok {
		return httpapi.NewError(422, "validation failed", ps.Errors()...)
	}
	return err
}
