package ai

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// AI usage in billing's ledger (docs/engineering/assistant.md#what-it-costs): each billable call (metered, priced,
// costing something) is recorded under the catalog's `ai` meter (internal/entitlements), its quantity the call's model
// cost in US dollars, exact, through billing's client: the one way in, as the service never writes billing's tables.
//
// A trigger on ai.usage queues a job for the call, ai.usage_billing, in the statement that records it (the migration
// that made it says why), so the call and its billing commit together, or neither does. The job reads the call, sends
// it with the call's ID as the event's identifier, so a retry is the same event and counts once, and marks the call
// billed once billing answers. Billing unreachable, or refusing, the job waits and tries again, longer the older the
// call, never giving up: the turn that made the call never waits on billing.

const (
	// billingKind is the job kind recording a call in billing's ledger.
	billingKind = "ai.usage_billing"
	// meterAI is the catalog's meter for AI usage.
	meterAI = "ai"
)

// Billing records usage in a workspace's ledger: billing's client, wired in cmd/harbinger.
type Billing interface {
	Record(ctx context.Context, e billingclient.UsageEvent) error
}

// WithBilling sets where the service records its billable usage: billing's client.
func (s *Service) WithBilling(b Billing) *Service {
	s.billing = b
	return s
}

// billingPayload is the job's payload, as the trigger writes it: the workspace's and the call's IDs.
type billingPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Usage     uuid.UUID `json:"usage_id"`
}

// billJob records one call in its workspace's ledger.
func (s *Service) billJob(ctx context.Context, j jobs.Job) error {
	var p billingPayload
	if err := j.Decode(&p); err != nil || p.Workspace == (uuid.UUID{}) || p.Usage == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	var call store.UsageToBillRow
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		call, err = store.New(tx).UsageToBill(ctx, p.Usage)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return jobs.ErrStop // its workspace was deleted, and its usage with it
	case err != nil:
		return err
	case call.BilledAt != nil:
		return jobs.ErrStop
	}
	wait := retryAfter(time.Since(call.CreatedAt))
	if s.billing == nil {
		slog.WarnContext(ctx, "no billing to record AI usage in (WithBilling): it waits")
		return jobs.Again(wait)
	}
	if err := s.billing.Record(ctx, billingclient.UsageEvent{Workspace: typeid.WorkspaceID(p.Workspace),
		Meter: meterAI, Quantity: dollars(call.CostMicros), Key: call.ID.String(), At: call.CreatedAt}); err != nil {
		slog.WarnContext(ctx, "recording AI usage in billing's ledger: trying again later", "error", err.Error(),
			"retry_in", wait.String())
		return jobs.Again(wait)
	}
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		return store.New(tx).MarkUsageBilled(ctx, call.ID)
	})
}

// retryAfter is how long a call of age waits before it's sent again: a quarter of its age, from 30 seconds to an hour.
func retryAfter(age time.Duration) time.Duration {
	return min(max(age/4, 30*time.Second), time.Hour)
}

// dollars is micros, millionths of a US dollar, never negative, as the exact decimal billing's ledger takes: 1500 is
// "0.0015".
func dollars(micros int64) string {
	whole, frac := strconv.FormatInt(micros/1_000_000, 10), micros%1_000_000
	if frac == 0 {
		return whole
	}
	return whole + "." + strings.TrimRight(strconv.FormatInt(1_000_000+frac, 10)[1:], "0")
}

// BillDue runs the billing jobs due for workspaces, one after another, and says how many ran: for tests, which share
// one database, so each bills its own workspaces alone.
func (s *Service) BillDue(ctx context.Context, workspaces ...uuid.UUID) (int, error) {
	r := jobs.NewRunner(queue, s.pool, nil, slog.Default())
	r.Register(jobs.Kind{Name: billingKind, Handler: s.billJob})
	for _, w := range workspaces {
		r.Only = append(r.Only, map[string]string{"workspace_id": w.String()})
	}
	return r.RunDue(ctx, 100)
}
