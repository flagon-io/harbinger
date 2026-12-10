package tenants

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Each workspace's retention (docs/engineering/compliance.md#retention-and-legal-hold): a daily job,
// tenants.retention, made with the workspace (a trigger, migrations/00019_legal_holds.sql), which removes its security
// log's entries past their time (internal/retention) unless a legal hold keeps them. A deleted workspace's log outlives
// it, so the job goes on until that's gone too.

const (
	// retentionKind is the job kind removing a workspace's security log past its time.
	retentionKind = "tenants.retention"
	// retentionEvery is how often each workspace's turn comes.
	retentionEvery = 24 * time.Hour
)

// retentionPayload is a turn's payload: the workspace's ID alone.
type retentionPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

func (s *Service) retentionJob(ctx context.Context, j jobs.Job) error {
	var p retentionPayload
	if err := j.Decode(&p); err != nil || p.Workspace == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	if _, err := s.sweepSecurityLog(ctx, p.Workspace, time.Now()); err != nil {
		return err
	}
	gone, err := s.goneWithItsLog(ctx, p.Workspace)
	if err != nil {
		return err
	}
	if gone {
		return jobs.ErrStop
	}
	return nil
}

// sweepSecurityLog removes the workspace's security log entries past their time, as of now, unless a legal hold keeps
// them. Each batch reads the holds in its own transaction, under the holds' lock, so a hold placed meanwhile waits for
// the batch underway and stops the next.
func (s *Service) sweepSecurityLog(ctx context.Context, workspace uuid.UUID, now time.Time) (retention.Result, error) {
	policy, _ := retention.Lookup(retention.SecurityLog)
	return retention.Run(ctx, retention.Sweep{Policy: policy, Workspace: workspace, Holds: s, Now: now,
		Remove: func(ctx context.Context, before time.Time, limit int) (int, error) {
			n := 0
			err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
				q := store.New(tx)
				if err := q.LockLegalHolds(ctx); err != nil {
					return err
				}
				holds, err := holdsIn(ctx, q)
				if err != nil {
					return err
				}
				for _, h := range holds {
					if h.Covers(retention.SecurityLog) {
						return nil // placed since Run asked: it sees it before the next batch
					}
				}
				n, err = securitylog.ExpireWorkspace(ctx, tx, workspace, before, limit)
				return err
			})
			return n, err
		}})
}

// goneWithItsLog reports whether the workspace is deleted, and its security log with it: its retention job's end.
func (s *Service) goneWithItsLog(ctx context.Context, workspace uuid.UUID) (bool, error) {
	gone := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		_, err := store.New(tx).CurrentWorkspace(ctx)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var left bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM securitylog.workspace_events)`).Scan(&left); err != nil {
			return err
		}
		gone = !left
		return nil
	})
	return gone, err
}
