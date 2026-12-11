// Package places is the core's places service: a workspace's addresses, one row per place by its match key, each
// with the point we keep for it, its precision and source, the IANA zone there and the jurisdictions whose boundaries
// contain it (docs/engineering/places.md). Every record at an address (a customer's place, a site) is a use of one of
// these, which its own service keeps; they resolve the address through this service's client (services/places/client)
// when they save one.
//
// Two calls reach a geocoder on a request's path: suggestions while someone types (GET .../address-suggestions), and
// one seed geocode when a new address is added, which places the confirm step's map and sizes the pin's radius. The
// rest (validation, the jurisdictions, retries, refreshes and what a provider's license makes us delete) is the
// background's, in this service's job queue. Readers (routing, areas, reports) read stored points and never call a
// geocoder; an address the job hasn't reached yet is a state they handle.
//
// Every write is offline-ready (docs/engineering/architecture.md#offline-ready-writes): a client-made ID, an
// Idempotency-Key, a version with If-Match, and a changes feed. Addresses are never deleted: they outlive their uses
// while documents name them.
package places

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/places/internal/store"
)

// Name is the service's name and its schema's.
const Name = "places"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the places service.
type Service struct {
	pool     *pgxpool.Pool
	keys     *idempotency.Keys
	geocoder geo.Geocoder
	now      func() time.Time
	// seedTimeout bounds the seed geocode on a request's path: past it, the address is saved without a point, and
	// the job places it.
	seedTimeout time.Duration
}

// New returns the service, querying through pool as the app role, with no geocoder until WithGeocoder: addresses are
// then placed by people's pins alone.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), now: time.Now, seedTimeout: 3 * time.Second}
}

// WithGeocoder sets the geocoder addresses are placed with (internal/geo), or nil for none.
func (s *Service) WithGeocoder(g geo.Geocoder) *Service {
	s.geocoder = g
	return s
}

// WithClock sets what the service takes the time to be: for tests of what a license's days make it delete.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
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

// Components implements service.Components: its job queue.
func (s *Service) Components() []migrate.Source { return []migrate.Source{jobs.Migrations(Name)} }

func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

func (s *Service) read(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// actor is the person acting, or none (a workspace's token, a job).
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}
