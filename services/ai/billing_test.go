package ai_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/ai"
)

// queued is how many billing jobs workspace has waiting.
func (a *api) queued(workspace uuid.UUID) int {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRow(a.t.Context(), `SELECT count(*) FROM ai.jobs
		WHERE kind = 'ai.usage_metering' AND status = 'queued' AND payload->>'workspace_id' = $1`,
		workspace.String()).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// Recording a call queues its billing with it, whatever records it, only where it's billable: metered, priced and
// costing something. Setup and help, a model with no price, and a call that cost nothing are never billed; another
// workspace's calls are its own.
func TestBillableUsageIsQueued(t *testing.T) {
	t.Parallel()
	a := newAPI(t, ai.NewScripted())
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	now := time.Now()
	a.record(acme,
		call{provider: "anthropic", model: "m", input: 1, cost: 1500, priced: true, metered: true, at: now},
		call{provider: "anthropic", model: "m", input: 1, cost: 700, priced: true, metered: true, at: now},
		call{provider: "anthropic", model: "m", input: 1, cost: 3000, priced: true, at: now}, // help
		call{provider: "local", model: "served-here", input: 1, metered: true, at: now},      // no price
		call{provider: "anthropic", model: "m", priced: true, metered: true, at: now})        // cost nothing
	a.record(globex, call{provider: "anthropic", model: "m", input: 1, cost: 9, priced: true, metered: true, at: now})
	if got := a.queued(acme); got != 2 {
		t.Errorf("Acme's billing queued: %d, want its 2 billable calls", got)
	}
	if got := a.queued(globex); got != 1 {
		t.Errorf("Globex's billing queued: %d, want its own 1", got)
	}
}
