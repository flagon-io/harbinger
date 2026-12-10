package webhooks

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// Each workspace's retention (docs/engineering/compliance.md#retention-and-legal-hold): a daily job,
// webhooks.retention, made with its first webhook (a trigger, migrations/00005_retention.sql), which removes its
// deliveries, and their attempts, once they're past their time (retention.WebhookDeliveries), unless a legal hold
// keeps them: it asks tenants for the workspace's holds, through the client, before every batch, and removes nothing
// when tenants can't say. With no webhook left, it has no deliveries either, and the job stops until one is made.

const (
	// retentionKind is the job kind removing a workspace's deliveries past their time.
	retentionKind = "webhooks.retention"
)

// retentionPayload is a turn's payload: the workspace's ID alone.
type retentionPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// WithHolds returns the service asking holds for each workspace's legal holds before its retention removes anything:
// the tenants client. Without it, retention removes nothing.
func (s *Service) WithHolds(holds retention.Holds) *Service {
	s.holds = holds
	return s
}

func (s *Service) retentionJob(ctx context.Context, j jobs.Job) error {
	var p retentionPayload
	if err := j.Decode(&p); err != nil || p.Workspace == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	if _, err := s.sweepDeliveries(ctx, p.Workspace); err != nil {
		return err
	}
	var has bool
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		has, err = store.New(tx).HasEndpoints(ctx)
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

// sweepDeliveries removes the workspace's deliveries past their time, as of the service's clock, unless a legal hold
// keeps them.
func (s *Service) sweepDeliveries(ctx context.Context, workspace uuid.UUID) (retention.Result, error) {
	policy, _ := retention.Lookup(retention.WebhookDeliveries)
	return retention.Run(ctx, retention.Sweep{Policy: policy, Workspace: workspace, Holds: s.holds, Now: s.now(),
		Remove: func(ctx context.Context, before time.Time, limit int) (int, error) {
			var n int64
			err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
				n, err = store.New(tx).ExpireDeliveries(ctx, store.ExpireDeliveriesParams{Cutoff: before,
					RowLimit: int32(limit)}) //nolint:gosec // a batch, never past 500
				return err
			})
			return int(n), err
		}})
}
