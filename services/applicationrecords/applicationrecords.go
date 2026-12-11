// Package applicationrecords keeps application records: that a regulated product was applied at a place, kept as
// regulators require. A record is a snapshot of everything as it was when the application was done (the product and
// what identifies it, how much was applied and at what rate over what area, against what, by what method, in what
// weather, when, by whom under what license, for whom and where), copied in and never looked up again, beside the
// device's own time and place and the server's time of arrival.
//
// Records are append-only (docs/engineering/architecture.md#offline-ready-writes): created, never changed or deleted,
// which a trigger holds whoever asks. A correction is a new record naming the one it corrects (corrects_id); lists and
// reports show the latest of each chain, and a record something corrects names its newest correction
// (corrected_by_id).
//
// Jurisdictions are the workspace's data, not code: each has a code records name it by (US-DE), the snapshot's fields
// a record must have there, and how many years its records are kept. A record is checked against its jurisdiction's
// required fields when it's made, and a report of a jurisdiction's records over a window is a CSV, one row each.
//
// Its seams are references alone: the product's catalog item, the applicator's user, the customer and the place, and
// the visit it was applied at (an agreements visit), each an ID kept beside what was copied, never called.
package applicationrecords

import (
	"context"
	"embed"
	"io/fs"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	applicationrecordsclient "github.com/flagon-io/harbinger/services/applicationrecords/client"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

// Name is the service's name and its schema's.
const Name = "applicationrecords"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the application records service.
type Service struct {
	pool   *pgxpool.Pool
	keys   *idempotency.Keys
	events *events.Log
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, applicationrecordsclient.EventTypes()...)}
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

var (
	read  = auth.User(scope.ApplicationRecordsRead)
	write = auth.User(scope.ApplicationRecordsWrite)
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Application records", Description: "Regulated products applied at a place, kept as they " +
			"were and never changed."},
		&huma.Tag{Name: "Jurisdictions", Description: "What a workspace's application records must hold, and how " +
			"long they're kept, by jurisdiction."})
	s.registerRecords(api)
	s.registerJurisdictions(api)
}

// run runs fn with the queries in the context's tenant's transaction.
func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// actor is the person acting, or none (an app acting as the workspace).
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}
