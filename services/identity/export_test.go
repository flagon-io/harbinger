package identity

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
)

// RetentionJob runs the install's retention turn as the job runner would, for tests: the runner itself is
// internal/jobs', tested there, and would take other tests' jobs from the shared database.
func (s *Service) RetentionJob(ctx context.Context) error {
	return s.retentionJob(ctx, jobs.Job{Kind: retentionKind, Key: retentionKey, Payload: []byte(`{}`), Attempt: 1,
		MaxAttempts: jobs.DefaultMaxAttempts, Every: retentionEvery})
}

// ForgetLogJob runs a deleted account's log's job as the job runner would, for tests.
func (s *Service) ForgetLogJob(ctx context.Context, user uuid.UUID) error {
	payload, _ := json.Marshal(forgetLog{User: user})
	return s.forgetLogJob(ctx, jobs.Job{Kind: forgetLogKind, Key: user.String(), Payload: payload, Attempt: 1,
		MaxAttempts: jobs.DefaultMaxAttempts})
}
