package billing

import (
	"context"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/services/billing/internal/store"
)

// Each workspace's retention (docs/engineering/compliance.md#retention-and-legal-hold): a daily job,
// billing.retention, which removes its usage events once they're past their time (retention.UsageEvents), unless a
// legal hold keeps them: it asks tenants for the workspace's holds, through the client, before every batch, and
// removes nothing when tenants can't say. Recording usage makes the job, at most once a day a workspace in each
// process; with nothing left in the ledger it stops, until usage is recorded again. Forgetting a deleted workspace
// ends it.

const (
	// retentionKind is the job kind removing a workspace's usage past its time.
	retentionKind = "billing.retention"
	// retentionEvery is how often each workspace's turn comes.
	retentionEvery = 24 * time.Hour
)

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// Components implements service.Components: its job queue's table, in its schema.
func (s *Service) Components() []migrate.Source { return []migrate.Source{jobs.Migrations(Name)} }

// Background implements service.Background: its job runner, paced to its database, removing usage past its time.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	r.Register(jobs.Kind{Name: retentionKind, Handler: s.retentionJob, Concurrency: 2, Lease: time.Minute})
	return r
}

// retentionPayload is a turn's payload: the workspace's ID alone.
type retentionPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// ensured is when each workspace's retention job was last made sure of, in this process.
type ensured struct {
	mu sync.Mutex
	at map[uuid.UUID]time.Time
}

// ensureRetention makes sure the workspace has its retention job, once a day at most in this process: after usage is
// recorded, outside its transaction. A failure is logged: the usage stands, and it's kept longer, not shorter.
func (s *Service) ensureRetention(ctx context.Context, workspace uuid.UUID) {
	s.ensured.mu.Lock()
	last, ok := s.ensured.at[workspace]
	s.ensured.mu.Unlock()
	if ok && time.Since(last) < retentionEvery {
		return
	}
	if err := queue.Ensure(ctx, s.pool, retentionKind, workspace.String(), retentionPayload{Workspace: workspace},
		retentionEvery); err != nil {
		slog.ErrorContext(ctx, "making a workspace's retention job", "error", err.Error())
		return
	}
	s.ensured.mu.Lock()
	if s.ensured.at == nil {
		s.ensured.at = map[uuid.UUID]time.Time{}
	}
	s.ensured.at[workspace] = time.Now()
	s.ensured.mu.Unlock()
}

func (s *Service) retentionJob(ctx context.Context, j jobs.Job) error {
	var p retentionPayload
	if err := j.Decode(&p); err != nil || p.Workspace == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	if _, err := s.sweepUsage(ctx, p.Workspace, time.Now()); err != nil {
		return err
	}
	var has bool
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		has, err = store.New(tx).HasUsage(ctx)
		return err
	})
	if err != nil {
		return err
	}
	if !has {
		return jobs.ErrStop
	}
	return nil
}

// sweepUsage removes the workspace's usage events past their time, as of now, unless a legal hold keeps them.
func (s *Service) sweepUsage(ctx context.Context, workspace uuid.UUID, now time.Time) (retention.Result, error) {
	policy, _ := retention.Lookup(retention.UsageEvents)
	return retention.Run(ctx, retention.Sweep{Policy: policy, Workspace: workspace, Holds: s.holds, Now: now,
		Remove: func(ctx context.Context, before time.Time, limit int) (int, error) {
			var n int64
			err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
				n, err = store.New(tx).ExpireUsage(ctx, store.ExpireUsageParams{Cutoff: before,
					RowLimit: int32(limit)}) //nolint:gosec // a batch, never past 500
				return err
			})
			return int(n), err
		}})
}
