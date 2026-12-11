package ai

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// AI usage in billing's ledger (docs/engineering/assistant.md#what-it-costs): each billable call (metered, priced,
// costing something) is recorded as what it used, never what it cost: one event a kind of token it used (input,
// output, cache read, cache write), under billing's AI meters, its quantity the tokens, its model a dimension, and,
// where its prompt was past its model's long-context threshold, that too, since some models price long prompts higher.
// Billing prices the tokens when it works a month out, into the catalog's `ai` meter (services/billing/rating.go).
// Through billing's client: the one way in, as the service never writes billing's tables.
//
// A trigger on ai.usage queues a job for the call, ai.usage_metering, in the statement that records it (the migrations
// that made it say why), so the call and its billing commit together, or neither does. The job reads the call, sends
// each of its events with the call's ID as its identifier, so a retry is the same events and each counts once, and
// marks the call billed once billing has taken them all. Billing unreachable, or refusing, the job waits and tries
// again, longer the older the call, never giving up: the turn that made the call never waits on billing.

// billingKind is the job kind recording a call in billing's ledger.
const billingKind = "ai.usage_metering"

// official is the model registry as this repository keeps it: what a call's model is looked up in where the
// installation has no models of its own (WithModels).
var official = sync.OnceValue(models.Official)

// registry is the installation's model registry.
func (s *Service) registry() *models.Registry {
	if s.models != nil {
		return s.models.registry
	}
	return official()
}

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
	for _, e := range s.usageEvents(p.Workspace, call) {
		if err := s.billing.Record(ctx, e); err != nil {
			slog.WarnContext(ctx, "recording AI usage in billing's ledger: trying again later", "error", err.Error(),
				"retry_in", wait.String())
			return jobs.Again(wait)
		}
	}
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		return store.New(tx).MarkUsageBilled(ctx, call.ID)
	})
}

// retryAfter is how long a call of age waits before it's sent again: a quarter of its age, from 30 seconds to an hour.
func retryAfter(age time.Duration) time.Duration {
	return min(max(age/4, 30*time.Second), time.Hour)
}

// usageEvents are a call's events in workspace's ledger: one a kind of token it used, none for a kind it didn't, each
// with its model, as the registry names it, and whether its prompt was past the model's long-context threshold.
func (s *Service) usageEvents(workspace uuid.UUID, call store.UsageToBillRow) []billingclient.UsageEvent {
	ref := models.Ref{Provider: call.Provider, ID: call.Model}
	dimensions := map[string]string{billingclient.DimensionModel: ref.String()}
	if m, ok := s.registry().Lookup(ref); ok && m.LongContext != nil &&
		call.InputTokens+call.CacheReadTokens+call.CacheWriteTokens > m.LongContext.AboveInputTokens {
		dimensions[billingclient.DimensionContext] = billingclient.ContextLong
	}
	var out []billingclient.UsageEvent
	for _, kind := range []struct {
		meter  string
		tokens int64
	}{{billingclient.MeterAIInputTokens, call.InputTokens}, {billingclient.MeterAIOutputTokens, call.OutputTokens},
		{billingclient.MeterAICacheReadTokens, call.CacheReadTokens},
		{billingclient.MeterAICacheWriteTokens, call.CacheWriteTokens}} {
		if kind.tokens <= 0 {
			continue
		}
		out = append(out, billingclient.UsageEvent{Workspace: typeid.WorkspaceID(workspace), Meter: kind.meter,
			Quantity: strconv.FormatInt(kind.tokens, 10), Dimensions: dimensions, Key: call.ID.String(),
			At: call.CreatedAt})
	}
	return out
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

// modelPricesEndpoint answers billing with the prices of every model the installation knows that has one: what it
// rates AI's tokens at when it works a month out, so a model's price is kept in one place, the registry.
func (s *Service) modelPricesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in aiclient.ModelPricesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	out := aiclient.ModelPrices{Models: []aiclient.ModelPrice{}}
	for _, m := range s.registry().All() {
		if m.Price == nil {
			continue
		}
		p := aiclient.ModelPrice{Model: m.Ref().String(), Price: tokenPrice(*m.Price)}
		if lc := m.LongContext; lc != nil {
			p.LongContext = &aiclient.LongContextPrice{AboveInputTokens: lc.AboveInputTokens, Price: tokenPrice(lc.Price)}
		}
		out.Models = append(out.Models, p)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.MarshalWrite(w, out); err != nil {
		slog.ErrorContext(r.Context(), "answering with the models' prices", "error", err.Error())
	}
}

// tokenPrice is a registry price as the client's wire format has it.
func tokenPrice(p models.Price) aiclient.TokenPrice {
	return aiclient.TokenPrice{Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite}
}
