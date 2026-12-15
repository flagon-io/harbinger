// Package fieldservice is the Field service app: jobs (work orders) done for a customer at one of its places, priced
// from the catalog, and the visits that perform them, each a time, a window and a technician on their schedule. It's
// installable, never on by default: its operations answer 404 in a workspace that hasn't installed it (httpapi.App).
//
// A job is what's to be done, priced and proven: asked for on its own (a request), or made from an agreement's
// occurrence through this service's client (occurrences.go), one job per occurrence, ever. A visit is when and by
// whom: a job has one under way at a time and keeps the ended ones, so a second trip (nobody home, a part that wasn't
// on the truck) is another visit of the same job. Dispatch, the schedule, a technician's day and route planning all
// read the visits. How each visit ends is recorded as an event (events.go), which Agreements follows to keep its
// occurrences' state.
//
// It owns its jobs and their visits and nothing else. The customer and the place are the Customers app's, read through its client; the
// items the Catalog's; the technician and the visit Scheduling's, booked through its client with an ID the job keeps,
// so booking again is safe. What a work order must keep as it was (the customer's name, the address, each line's name
// and price) is copied when it's set. Invoicing bills a done job's lines through this service's client
// (services/fieldservice/client).
//
// Every write follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a create takes
// the ID its caller made, every write an Idempotency-Key and If-Match, a delete leaves a tombstone, jobs have a
// changes feed, and a status change keeps when the technician's device says it happened beside when the server
// took it.
package fieldservice

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// Name is the service's name and its schema's.
const Name = "fieldservice"

// App is the first-party app its operations are part of: installed, they're on.
const App = "field-service"

// JobObject is the job's object key, as bookings and feeds name it.
const JobObject = "fieldservice.job"

//go:embed migrations/*.sql
var migrations embed.FS

// The services it reads and books through, by their clients.
type (
	// Customers is the Customers app's client: who the customer is and where its places are.
	Customers interface {
		Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
			error)
		Places(ctx context.Context, workspace uuid.UUID, ids, customers []uuid.UUID) ([]customersclient.Place, error)
	}
	// Catalog is the Catalog's client: what a line sells, and its price.
	Catalog interface {
		Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error)
	}
	// Scheduling is Scheduling's client: the technicians, and their visits.
	Scheduling interface {
		Book(ctx context.Context, b schedulingclient.Book) (schedulingclient.Booking, error)
		Move(ctx context.Context, m schedulingclient.Move) (schedulingclient.Booking, error)
		Cancel(ctx context.Context, id typeid.BookingID) error
		Bookings(ctx context.Context, ids []typeid.BookingID) (map[typeid.BookingID]schedulingclient.Booking, error)
		Resources(ctx context.Context, ids []typeid.ResourceID) (map[typeid.ResourceID]schedulingclient.Resource,
			error)
		SubjectBookings(ctx context.Context, object string, from, until time.Time) ([]schedulingclient.Booking, error)
	}
	// Definitions is the objects service's client: a job's definitions in a workspace, its built-in fields and the
	// workspace's own, and those of the objects its references reach.
	Definitions interface {
		Schema(ctx context.Context, workspace uuid.UUID, object string) (objectsclient.Schema, error)
	}
	// customerIDs is the Customers app's client once it answers other services' lists about its customers
	// (filter.RemoteIDs): a job's filter then reaches its customer's fields (customer.<field>).
	customerIDs interface {
		IDs(ctx context.Context, q filter.IDsQuery) ([]uuid.UUID, error)
	}
)

// Service is the field service.
type Service struct {
	pool       *pgxpool.Pool
	keys       *idempotency.Keys
	events     *events.Log
	customers  Customers
	catalog    Catalog
	scheduling Scheduling
	// values keeps a job's custom values; objects and check are where their definitions come from and how what they
	// point at is checked (WithObjects): with none, a job takes no custom fields.
	values  fields.Store
	objects Definitions
	check   fields.Checker
}

// New returns the service, querying through pool as the app role. Its clients come with Using.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), values: fields.NewStore(Name),
		events: events.NewLog(pool, Name, fieldserviceclient.EventTypes()...)}
}

// WithObjects sets where a job's definitions in a workspace come from, the workspace's fields on it among them, and
// how their values' references are checked: the objects service's client, and the records service's checker
// (services/records/client).
func (s *Service) WithObjects(o Definitions, check fields.Checker) *Service {
	s.objects, s.check = o, check
	return s
}

// Using gives the service the clients of the services it calls.
func (s *Service) Using(customers Customers, catalog Catalog, scheduling Scheduling) *Service {
	s.customers, s.catalog, s.scheduling = customers, catalog, scheduling
	return s
}

// Objects implements service.Objects: the job, so files and a record's life attach to jobs by reference.
func (s *Service) Objects() (string, []fields.Object) {
	return fieldserviceclient.App, fieldserviceclient.Objects()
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

// jobs is where a workspace's jobs are.
const jobs = "/workspaces/{" + httpapi.WorkspaceParam + "}/jobs"

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Field service",
		Description: "Jobs done for customers at their places, priced from the catalog, and the visits that do " +
			"them: assigned to technicians, booked on their schedules, and recorded on site. On once the workspace " +
			"installs Field service."})
	s.registerJobs(api)
	s.registerDayVisits(api)
	s.registerVisitEvents(api)
	s.registerLines(api)
	s.registerVisits(api)
	s.registerStatus(api)
}

func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return s.inWorkspace(ctx, t, fn)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// write runs fn on the job in the tenant's transaction, with the request's Idempotency-Key claimed, the job locked and
// its version checked against If-Match.
func (s *Service) write(ctx context.Context, job uuid.UUID, pre httpapi.Precondition,
	fn func(*store.Queries, store.FieldserviceJob) error) error {
	return s.writeTx(ctx, job, pre, func(_ pgx.Tx, q *store.Queries, row store.FieldserviceJob) error {
		return fn(q, row)
	})
}

// writeTx is write, its fn given the transaction too, for the events it records.
func (s *Service) writeTx(ctx context.Context, job uuid.UUID, pre httpapi.Precondition,
	fn func(pgx.Tx, *store.Queries, store.FieldserviceJob) error) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockJob(ctx, job)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && row.Version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(tx, q, row)
	})
}

// who is the person acting, for created_by and updated_by: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// errNoVisit is the answer for a visit that doesn't exist and for another tenant's, alike.
var errNoVisit = huma.Error404NotFound("We couldn't find that visit. It may be another workspace's.")

// errNotFound is the answer for a job that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("We couldn't find that job. It may have been deleted, or it's in another " +
	"workspace.")
