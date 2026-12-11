package billing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/billing/internal/store"
)

// The usage ledger: every meter's usage, recorded through billing's client (UsageEventsPath) by whatever counted it,
// each event with its recorder's identifier, so a retry never counts twice. Recorded whether or not the installation
// bills: a month's usage is what the Billing page and `harbinger billing preview` work the month out from, and, once
// the installation bills, what's reported to the provider (docs/engineering/billing.md#the-usage-ledger).

// ErrUsage is usage that can't be recorded: a meter billing doesn't take (one the catalog doesn't have, or one it
// only rates into), a quantity that isn't an amount, no identifier, or dimensions that aren't the meter's.
var ErrUsage = errors.New("billing: not usage")

// Counting is what each meter's usage is counted from today, by its ID: a meter here has a recorder, and its note
// says what it counts. A meter absent from it reads zero, and Waiting says why: never a number made up.
var Counting = map[string]string{
	"requests": "API and MCP requests acting in the workspace, by a token or an app. The app's own requests, in " +
		"someone's browser, aren't counted.",
	"ai": "The model cost of the assistant's work in the workspace: its tokens, by model, at the providers' " +
		"published prices. Setup and help are free, and never counted.",
}

// Waiting is why a meter with no recorder yet reads zero, by its ID.
var Waiting = map[string]string{
	"records":   "Not counted yet: no module keeps records yet.",
	"storage":   "Not counted yet: workspaces keep no files yet. A person's avatar is theirs, not a workspace's.",
	"runs":      "Not counted yet: automations aren't built yet.",
	"audit":     "Not counted yet: keeping security log history past the included 90 days isn't offered yet.",
	"envelopes": "Not counted yet: signing isn't built yet.",
	"email": "Not counted yet: nothing sends notification email yet. Account email (sign-in codes, invitations, " +
		"security notices) is free, and never counted.",
}

// Record records usage in workspace's ledger: quantity of meter, in its raw measure, with what its price may vary on
// (dimensions: nil for none), at at, by the recorder's identifier key. The same key again, in the same workspace and
// meter, is the same event: counted reports whether this one counted, false for a repeat. The workspace's retention
// job is made sure of after (retention.go).
func (s *Service) Record(ctx context.Context, workspace uuid.UUID, meter, quantity string,
	dimensions map[string]string, key string, at time.Time) (counted bool, err error) {
	if !recordable(meter, dimensions) || workspace == uuid.Nil() || key == "" || len(key) > 200 || at.IsZero() {
		return false, ErrUsage
	}
	q, ok := new(big.Rat).SetString(quantity)
	if !ok || q.Sign() < 0 || strings.ContainsAny(quantity, "/eE") {
		return false, ErrUsage
	}
	if dimensions == nil {
		dimensions = map[string]string{}
	}
	dims, err := json.Marshal(dimensions, json.Deterministic(true))
	if err != nil {
		return false, err
	}
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		n, err := store.New(tx).RecordUsage(ctx, store.RecordUsageParams{Meter: meter, Key: key, Quantity: quantity,
			Dimensions: dims, OccurredAt: at.UTC()})
		counted = n == 1
		return err
	})
	if err == nil {
		s.ensureRetention(ctx, workspace)
	}
	return counted, err
}

// Usage is workspace's usage from since until until, by the catalog's meter, each an exact decimal: what the ledger
// holds, its measurements rated into the meters they're billed under (rating.go). unrated are the meters some of
// whose usage couldn't be rated, and is left out.
func (s *Service) Usage(ctx context.Context, workspace uuid.UUID, since, until time.Time) (
	usage entitlements.Usage, unrated map[string]bool, err error) {
	var rows []measured
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		found, err := store.New(tx).UsageBetween(ctx, store.UsageBetweenParams{Since: since, Until: until})
		for _, r := range found {
			m := measured{meter: r.Meter, dimensions: map[string]string{}}
			if err := json.Unmarshal(r.Dimensions, &m.dimensions); err != nil {
				return fmt.Errorf("billing: %s's dimensions: %w", r.Meter, err)
			}
			var ok bool
			if m.quantity, ok = new(big.Rat).SetString(r.Quantity); !ok {
				return fmt.Errorf("billing: %s's usage %q is not an amount", r.Meter, r.Quantity)
			}
			rows = append(rows, m)
		}
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return s.rate(ctx, workspace, rows)
}

func (s *Service) usageEndpoint(w http.ResponseWriter, r *http.Request) {
	var in billingclient.UsageEvent
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_, err := s.Record(r.Context(), in.Workspace.UUID(), in.Meter, in.Quantity, in.Dimensions, in.Key, in.At)
	switch {
	case errors.Is(err, ErrUsage):
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "recording usage", "meter", in.Meter, "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
