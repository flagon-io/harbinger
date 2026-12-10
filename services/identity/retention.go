package identity

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// Retention (docs/engineering/compliance.md#retention-and-legal-hold) of what a person owns, which no workspace's
// legal hold reaches: a daily job, identity.retention, the install's one, removes sessions once they've expired and
// each person's security log past its time (retention.PersonSecurityLog), walking everyone a page at a time; and a
// deleted account's log, which nobody can read any more, goes 91 days after the deletion, by a one-off job made in the
// deletion's transaction (identity.forget_log), since the walk no longer finds them.

const (
	// retentionKind is the job kind removing expired sessions and people's logs past their time.
	retentionKind = "identity.retention"
	// retentionKey is its one job's key: it's the install's, not a workspace's.
	retentionKey = "install"
	// retentionEvery is how often its turn comes.
	retentionEvery = 24 * time.Hour
	// forgetLogKind is the job kind removing a deleted account's log once it's past its time.
	forgetLogKind = "identity.forget_log"
	// peoplePage is how many people's logs a turn looks at between pauses.
	peoplePage = 500
)

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// runJobs runs the service's jobs, paced to its database, removing expired sessions and people's logs past their
// time, its daily job made sure of first.
func (s *Service) runJobs(ctx context.Context) error {
	if err := queue.Ensure(ctx, s.pool, retentionKind, retentionKey, struct{}{}, retentionEvery); err != nil {
		return err
	}
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: retentionKind, Handler: s.retentionJob, Lease: time.Minute},
		jobs.Kind{Name: forgetLogKind, Handler: s.forgetLogJob, Lease: time.Minute})
	return r.Run(ctx)
}

// forgetLog is a deleted account's log's job payload: the person's ID alone.
type forgetLog struct {
	User uuid.UUID `json:"user_id"`
}

// scheduleForgetLog makes the job removing a deleted account's log once it's past its time, in the deletion's
// transaction.
func scheduleForgetLog(ctx context.Context, db jobs.DB, user uuid.UUID, deleted time.Time) error {
	_, err := queue.Enqueue(ctx, db, forgetLogKind, forgetLog{User: user}, jobs.Key(user.String()),
		jobs.RunAt(deleted.Add(retention.SecurityLogKeep+24*time.Hour)))
	return err
}

func (s *Service) retentionJob(ctx context.Context, _ jobs.Job) error {
	now := time.Now()
	sessions, _ := retention.Lookup(retention.Sessions)
	if _, err := retention.Run(ctx, retention.Sweep{Policy: sessions, Now: now,
		Remove: func(ctx context.Context, before time.Time, limit int) (int, error) {
			n, err := store.New(s.pool).ExpireSessions(ctx, store.ExpireSessionsParams{Cutoff: before,
				RowLimit: int32(limit)}) //nolint:gosec // a batch, never past 500
			return int(n), err
		}}); err != nil {
		return err
	}
	var after uuid.UUID
	for {
		ids, err := store.New(s.pool).UserIDsAfter(ctx, store.UserIDsAfterParams{After: after, RowLimit: peoplePage})
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := s.sweepPersonLog(ctx, id, now); err != nil {
				return err
			}
			after = id
		}
		if len(ids) < peoplePage {
			return nil
		}
		if err := jobs.Pace(ctx); err != nil {
			return err
		}
	}
}

func (s *Service) forgetLogJob(ctx context.Context, j jobs.Job) error {
	var p forgetLog
	if err := j.Decode(&p); err != nil || p.User == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	_, err := s.sweepPersonLog(ctx, p.User, time.Now())
	return err
}

// sweepPersonLog removes a person's security log entries past their time, as of now.
func (s *Service) sweepPersonLog(ctx context.Context, user uuid.UUID, now time.Time) (retention.Result, error) {
	policy, _ := retention.Lookup(retention.PersonSecurityLog)
	return retention.Run(ctx, retention.Sweep{Policy: policy, Now: now,
		Remove: func(ctx context.Context, before time.Time, limit int) (int, error) {
			return securitylog.ExpireUser(ctx, s.pool, user, before, limit)
		}})
}
