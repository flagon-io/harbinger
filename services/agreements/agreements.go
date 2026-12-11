// Package agreements is the Agreements foundation app (docs/product/core-and-apps.md#foundation-apps): recurring
// commitments to a customer at a place. An agreement says what's provided (a service, how long a visit takes), how
// often (a recurrence: every so many weeks or months, on chosen weekdays, in a season's months), at what price (per
// visit, or per period), from when and until when, with an optional first visit apart from the rest at a price of its
// own.
//
// An agreement makes its visits ahead, over a horizon (90 days unless it says), one per occurrence of its recurrence,
// keyed by the agreement and the occurrence's original local time, so making them again, on every change and every
// day's roll forward, never makes one twice (docs/engineering/time-place-money.md#recurrence). Pausing or cancelling
// keeps the reason in the agreement's history and takes back the visits not yet done; resuming brings them back.
//
// Each visit carries what a person in the field needs and what they record: who's to do it and where it falls in
// their day (Routing's to set), and what was recorded there, appended and never edited, with the device's time and
// place beside the server's. Every record is offline-ready (internal/offline): client-made IDs, versions and
// If-Match, soft deletes, and a changes feed.
//
// Its seams: the customer and the place are Customers' (customer_id, place_id), and the service Catalog's
// (service_id), by reference, with their names and the address copied as they stood. When Field service is installed,
// each visit becomes a job in its pool (job_id), through its client. Until each is there, an agreement names its
// customer and service by name.
package agreements

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Name is the service's name and its schema's.
const Name = "agreements"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the Agreements app.
type Service struct {
	pool   *pgxpool.Pool
	keys   *idempotency.Keys
	events *events.Log
	// now is the clock: time.Now, unless a test sets another.
	now func() time.Time
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, agreementsclient.EventTypes()...), now: time.Now}
}

// WithClock sets the service's clock, for tests that need a fixed today.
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

// Components implements service.Components: its job queue and its event log.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.Migrations(Name)}
}

var queue = jobs.NewQueue(Name)

// rollKind is a workspace's daily roll forward: each active agreement's visits made out to its horizon, and paused
// agreements whose pause has ended resumed.
const rollKind = "agreements.roll"

// Background implements service.Background: its job runner, paced to its database, and its event log's relay.
func (s *Service) Background(ctx context.Context) error {
	var relayErr error
	var wg sync.WaitGroup
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := s.runner(jobs.NewPacer(s.pool)).Run(ctx)
	wg.Wait()
	return errors.Join(err, relayErr)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	r.Register(jobs.Kind{Name: rollKind, Handler: s.rollJob, Lease: 2 * time.Minute})
	return r
}

// RunDue runs the queue's due jobs once, for tests and the seed.
func (s *Service) RunDue(ctx context.Context) (int, error) { return s.runner(nil).RunDue(ctx, 100) }

type rollJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// scheduleRoll makes the workspace's daily roll, in tx: idempotent, so every agreement made schedules it.
func scheduleRoll(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	return queue.Schedule(ctx, tx, rollKind, tenant.String(), rollJob{Workspace: tenant}, 24*time.Hour)
}

func (s *Service) rollJob(ctx context.Context, j jobs.Job) error {
	var p rollJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	_, err := s.Roll(tenancy.WithTenant(ctx, p.Workspace))
	return err
}

// Roll makes the visits of every active agreement in the context's workspace out to its horizon, resuming those
// whose pause has ended first, and says how many visits it made. Safe to run again: it makes nothing twice.
func (s *Service) Roll(ctx context.Context) (int, error) {
	made := 0
	after := uuid.Nil()
	for {
		var page []store.AgreementsAgreement
		err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
			page, err = store.New(tx).ActiveAgreements(ctx, store.ActiveAgreementsParams{After: after, RowLimit: 100})
			return err
		})
		if err != nil {
			return made, err
		}
		for _, a := range page {
			n, err := s.rollOne(ctx, a.ID)
			if err != nil {
				return made, err
			}
			made += n
		}
		if len(page) < 100 {
			return made, nil
		}
		after = page[len(page)-1].ID
		if err := jobs.Pace(ctx); err != nil {
			return made, err
		}
	}
}

func (s *Service) rollOne(ctx context.Context, id uuid.UUID) (int, error) {
	made := 0
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		a, err := q.LockAgreement(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		now := s.now()
		if a.Status == statusPaused && a.PausedUntil != nil && today(now, a.Zone).After(*a.PausedUntil) {
			if a, err = s.setStatus(ctx, q, a, statusActive, nil, nil, "resumed", nil); err != nil {
				return err
			}
			if _, err := q.RestoreVisits(ctx, store.RestoreVisitsParams{AgreementID: a.ID, FromAt: now}); err != nil {
				return err
			}
		}
		made, err = s.makeVisits(ctx, q, a)
		return err
	})
	return made, err
}

// run runs fn with the queries in the context's tenant's transaction.
func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none, and records the events
// of what it wrote (inWorkspace).
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return s.inWorkspace(ctx, t, fn)
}

// actor is the person acting, or none (an app acting as the workspace, a job).
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}
