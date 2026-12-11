package payments

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
)

// Check runs the check job once for a payment, as the runner would.
func (s *Service) Check(ctx context.Context, workspace, payment uuid.UUID, attempt int) error {
	raw, err := json.Marshal(checkPayload{Workspace: workspace, Payment: payment})
	if err != nil {
		return err
	}
	return s.checkJob(ctx, jobs.Job{Kind: checkKind, Payload: raw, Attempt: attempt, MaxAttempts: 50})
}

// StripeAmount is stripeAmount, for its table test.
func StripeAmount(a money.Amount) (int64, string, error) { return stripeAmount(a) }

// CheckBackoff is checkBackoff.
func CheckBackoff(attempt int) int64 { return int64(checkBackoff(attempt).Hours()) }

// RefOfTestPayment is the test provider's ID for a payment from the test method named.
func RefOfTestPayment(payment uuid.UUID, method string) string {
	return "py_test_" + digestOf(providerKey(payment)) + "_" + method
}

// DeclineOf is declineOf.
func DeclineOf(code string) string { return declineOf(code) }
