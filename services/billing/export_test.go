package billing

import (
	"context"
	"encoding/json/v2"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/retention"
)

// RetentionJob runs a workspace's retention turn as the job runner would, for tests: the runner itself is
// internal/jobs', tested there, and would take other tests' jobs from the shared database.
func (s *Service) RetentionJob(ctx context.Context, workspace uuid.UUID) error {
	payload, _ := json.Marshal(retentionPayload{Workspace: workspace})
	return s.retentionJob(ctx, jobs.Job{Kind: retentionKind, Key: workspace.String(), Payload: payload, Attempt: 1,
		MaxAttempts: jobs.DefaultMaxAttempts, Every: retentionEvery})
}

// SweepUsage is one sweep of the workspace's usage as of now, for tests.
func (s *Service) SweepUsage(ctx context.Context, workspace uuid.UUID, now time.Time) (retention.Result, error) {
	return s.sweepUsage(ctx, workspace, now)
}
