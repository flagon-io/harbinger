// Package agreements is the Agreements foundation app (docs/product/core-and-apps.md#foundation-apps): recurring
// commitments to a customer at a place. An agreement says what's provided (a Catalog service, how long a visit takes),
// for whom and where (a Customers customer and one of its places), how often (a recurrence: every so many weeks or
// months, on chosen weekdays, in a season's months), at what price (per visit, or per period), from when and until
// when, with an optional first visit apart from the rest at a price of its own.
//
// An agreement keeps the promise apart from the trip. Its recurrence makes occurrences ahead, over a horizon (a year
// unless it says), one per occurrence, keyed by the agreement and the occurrence's original local time, so making them
// again, on every change and every day's roll forward, never makes one twice
// (docs/engineering/time-place-money.md#recurrence). Each occurrence keeps its own state: upcoming, open, booked,
// completed, skipped or missed (cancelled when the agreement takes it back).
//
// Inside a shorter horizon (job_horizon_days, four weeks unless it says) each occurrence becomes a work order: a job
// in Field service, made through its client (fieldserviceclient.Occurrences) with an ID reserved here, so asking again
// never makes two. The job's visits there hold the time, the window, who does it and how the trip went; Agreements
// never reads them. How each ended comes back as Field service's visit events, which a follower applies to the
// occurrence (booked, completed, skipped, or open again for a make-up), and the daily roll asks about any it might have
// missed and marks missed those whose make-up window closed. Pausing or cancelling keeps the reason in the agreement's
// history and cancels the occurrences not yet done, and their jobs; resuming brings them back.
//
// Every record is offline-ready (internal/offline): client-made IDs, versions and If-Match, soft deletes, and a
// changes feed.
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
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
)

// The services it reads and makes work through, by their clients.
type (
	// Customers is the Customers app's client: who the customer is, and its places.
	Customers interface {
		Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
			error)
		Places(ctx context.Context, workspace uuid.UUID, ids, customers []uuid.UUID) ([]customersclient.Place, error)
	}
	// Catalog is the Catalog's client: the service provided.
	Catalog interface {
		Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error)
	}
	// FieldService is Field service's client: occurrences' jobs, and the events their visits record.
	FieldService interface {
		Occurrences(ctx context.Context, jobs []fieldserviceclient.OccurrenceJob) ([]fieldserviceclient.OccurrenceJobState,
			error)
		Events() events.Source
	}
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

	customers    Customers
	catalog      Catalog
	fieldservice FieldService
	followerOnce sync.Once
	follower     *events.Follower
}

// Using hands the service the clients of those it calls: Customers' and the Catalog's to check what an agreement
// names, and Field service's to make its occurrences' jobs and hear how their visits went.
func (s *Service) Using(customers Customers, catalog Catalog, fieldservice FieldService) *Service {
	s.customers, s.catalog, s.fieldservice = customers, catalog, fieldservice
	return s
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

// Components implements service.Components: its job queue, its event log, and its follower's cursors.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.Migrations(Name), events.FollowerMigrations(Name)}
}

var queue = jobs.NewQueue(Name)

// rollKind is a workspace's daily roll forward: each active agreement's occurrences made out to its horizon and its
// jobs inside its job horizon, those whose make-up window closed marked missed, and paused agreements whose pause has
// ended resumed.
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
	r.Register(jobs.Kind{Name: rollKind, Handler: s.rollJob, Lease: 2 * time.Minute},
		jobs.Kind{Name: syncKind, Handler: s.syncJob, Lease: time.Minute})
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

// Roll makes the occurrences of every active agreement in the context's workspace out to its horizon, resuming those
// whose pause has ended first, marks missed those whose make-up window closed, and has Field service make the jobs
// coming inside each one's job horizon. It says how many occurrences it made. Safe to run again: it makes nothing
// twice.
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
			// How the past-due ones went first, so none done is marked missed; Field service unreachable leaves
			// them to the next roll, and its jobs to the agreement's sync, queued.
			if err := s.checkPastDue(ctx, a.ID); err != nil {
				slog.WarnContext(ctx, "asking Field service how occurrences went", "error", err.Error())
			}
			n, err := s.rollOne(ctx, a.ID)
			if err != nil {
				return made, err
			}
			made += n
			if err := s.SyncJobs(ctx, a.ID); err != nil {
				slog.WarnContext(ctx, "making occurrences' jobs", "error", err.Error())
				if err := s.queueSyncNow(ctx, a.ID); err != nil {
					return made, err
				}
			}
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
			if _, err := q.RestoreOccurrences(ctx, store.RestoreOccurrencesParams{AgreementID: a.ID, FromAt: now}); err != nil {
				return err
			}
		}
		if _, err := q.MarkMissed(ctx, store.MarkMissedParams{AgreementID: a.ID, NowAt: now}); err != nil {
			return err
		}
		made, err = s.makeOccurrences(ctx, q, a)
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
