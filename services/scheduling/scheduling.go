// Package scheduling is the Scheduling foundation app (docs/product/core-and-apps.md#foundation-apps): what a workspace
// books (its resources: a technician, a van, a room), when each is open (its working calendar), the time booked on
// each, and the open slots left. Every workspace has it; apps that put work on a calendar (Field service's jobs, later
// appointments) book through its client (services/scheduling/client), never its tables.
//
// A booking is a local time range and its zone, what the person meant (internal/localtime), stored with the instants
// derived in Go. Postgres refuses two live bookings of one resource that overlap, with an exclusion constraint, so no
// race double books anyone. Every write follows offline-ready writes
// (docs/engineering/architecture.md#offline-ready-writes): a create takes the ID its caller made, every write an
// Idempotency-Key and If-Match, a delete leaves a tombstone, and each object has its changes feed.
package scheduling

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

// Name is the service's name and its schema's.
const Name = "scheduling"

// The objects' keys, as feeds and references name them.
const (
	ResourceObject = "scheduling.resource"
	BookingObject  = "scheduling.booking"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the scheduling service.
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

// Where a workspace's schedule is.
const (
	resources = "/workspaces/{" + httpapi.WorkspaceParam + "}/resources"
	bookings  = "/workspaces/{" + httpapi.WorkspaceParam + "}/bookings"
	openSlots = "/workspaces/{" + httpapi.WorkspaceParam + "}/open-slots"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Scheduling",
		Description: "What a workspace books (its technicians, equipment and rooms), when each is open, the time " +
			"booked on each, and the open slots left."})
	s.registerResources(api)
	s.registerBookings(api)
	s.registerSlots(api)
}

func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// write runs fn in the tenant's transaction with the request's Idempotency-Key claimed, after lock, which locks the
// record and answers its version, is checked against If-Match.
func (s *Service) write(ctx context.Context, pre httpapi.Precondition, lock func(*store.Queries) (int32, error),
	fn func(*store.Queries) error) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		version, err := lock(q)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(q)
	})
}

// who is the person acting, for created_by and updated_by: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// errNotFound is the answer for a record that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("We couldn't find that. It may have been deleted, or it's in another " +
	"workspace.")

// isConstraint reports whether err is Postgres refusing a write by the named constraint.
func isConstraint(err error, name string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.ConstraintName == name
}
