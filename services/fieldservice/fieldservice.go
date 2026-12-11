// Package fieldservice is the Field service app: jobs (work orders) done for a customer at one of its places, priced
// from the catalog, and assigned to a technician with a visit on their schedule. It's installable, never on by default:
// its operations answer 404 in a workspace that hasn't installed it (httpapi.App).
//
// It owns its jobs and nothing else. The customer and the place are the Customers app's, read through its client; the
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
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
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
)

// Service is the field service.
type Service struct {
	pool       *pgxpool.Pool
	keys       *idempotency.Keys
	customers  Customers
	catalog    Catalog
	scheduling Scheduling
	events     *events.Log
}

// New returns the service, querying through pool as the app role. Its clients come with Using.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, fieldserviceclient.EventTypes()...)}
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
		Description: "Jobs done for customers at their places: priced from the catalog, assigned to technicians, " +
			"and booked on their schedules. On once the workspace installs Field service."})
	s.registerJobs(api)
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
		return fn(q, row)
	})
}

// who is the person acting, for created_by and updated_by: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// errNotFound is the answer for a job that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("We couldn't find that job. It may have been deleted, or it's in another " +
	"workspace.")
