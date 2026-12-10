package tenants

import (
	"context"
	"encoding/json/v2"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/retention"
)

// ResealJob runs a workspace's re-sealing as the job runner would, for tests, as CheckDomain does a check.
func (s *Service) ResealJob(ctx context.Context, workspace uuid.UUID) error {
	payload, _ := json.Marshal(resealPayload{Workspace: workspace})
	return s.resealJob(ctx, jobs.Job{Kind: resealKind, Key: workspace.String(), Payload: payload, Attempt: 1,
		MaxAttempts: jobs.DefaultMaxAttempts, Every: resealEvery})
}

// CheckDomain runs a verified domain's check as the job runner would, for tests: the runner itself is
// internal/jobs', tested there, and would take other tests' jobs from the shared database.
func (s *Service) CheckDomain(ctx context.Context, workspace, domain uuid.UUID) error {
	payload, _ := json.Marshal(domainJob{Workspace: workspace, Domain: domain})
	return s.checkDomain(ctx, jobs.Job{Kind: domainCheck, Key: domain.String(), Payload: payload, Attempt: 1, MaxAttempts: checkAttempts,
		Every: checkEvery})
}

// RetentionJob runs a workspace's retention turn as the job runner would, for tests.
func (s *Service) RetentionJob(ctx context.Context, workspace uuid.UUID) error {
	payload, _ := json.Marshal(retentionPayload{Workspace: workspace})
	return s.retentionJob(ctx, jobs.Job{Kind: retentionKind, Key: workspace.String(), Payload: payload, Attempt: 1,
		MaxAttempts: jobs.DefaultMaxAttempts, Every: retentionEvery})
}

// SweepSecurityLog is one sweep of the workspace's security log as of now, for tests.
func (s *Service) SweepSecurityLog(ctx context.Context, workspace uuid.UUID, now time.Time) (retention.Result,
	error) {
	return s.sweepSecurityLog(ctx, workspace, now)
}
