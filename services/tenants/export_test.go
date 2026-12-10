package tenants

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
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
