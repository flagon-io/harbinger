package tenants

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
)

// CheckDomain runs a verified domain's check as the job runner would, for tests: the runner itself is
// internal/jobs', tested there, and would take other tests' jobs from the shared database.
func (s *Service) CheckDomain(ctx context.Context, workspace, domain uuid.UUID) error {
	payload, _ := json.Marshal(domainJob{Workspace: workspace, Domain: domain})
	return s.checkDomain(ctx, jobs.Job{Kind: domainCheck, Key: domain.String(), Payload: payload, Attempt: 1, MaxAttempts: checkAttempts,
		Every: checkEvery})
}
