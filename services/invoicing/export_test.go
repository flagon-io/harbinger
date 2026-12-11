package invoicing

import (
	"context"
	"encoding/json/v2"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
)

// RunAutopay runs autopay's job once for an invoice, as the runner would.
func (s *Service) RunAutopay(ctx context.Context, workspace, invoice uuid.UUID) error {
	raw, _ := json.Marshal(autopayPayload{Workspace: workspace, Invoice: invoice})
	return s.autopayJob(ctx, jobs.Job{Kind: autopayKind, Payload: raw, Attempt: 1, MaxAttempts: 20})
}

// RunSettle runs the settle job once for each processing charge on an invoice.
func (s *Service) RunSettle(ctx context.Context, workspace, attempt uuid.UUID) error {
	raw, _ := json.Marshal(settlePayload{Workspace: workspace, Attempt: attempt})
	return s.settleJob(ctx, jobs.Job{Kind: settleKind, Payload: raw, Attempt: 1, MaxAttempts: 60})
}

// Bucket is bucket.
func Bucket(dueOn, asOf time.Time) string { return bucket(dueOn, asOf) }

// NextAutopay is nextAutopay.
func NextAutopay(attempt int, decline string, schedule []int32) (time.Duration, bool) {
	return nextAutopay(attempt, decline, schedule)
}

// PeriodStarts are the starts of periods.
func PeriodStarts(startsOn, endsOn, per string, from, until time.Time) []time.Time {
	var out []time.Time
	for _, p := range periods(startsOn, endsOn, per, from, until) {
		out = append(out, p.start)
	}
	return out
}
