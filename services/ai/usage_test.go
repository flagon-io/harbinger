package ai_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// call is one model call's usage, as recordUsage keeps it.
type call struct {
	provider, model string
	input, output   int64
	cacheRead       int64
	cost            int64
	priced, metered bool
	at              time.Time
}

// record keeps calls in workspace's usage, as the app role, in the workspace.
func (a *api) record(workspace uuid.UUID, calls ...call) {
	a.t.Helper()
	err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		for _, c := range calls {
			if _, err := tx.Exec(a.t.Context(), `INSERT INTO ai.usage (user_id, provider, model, input_tokens,
				output_tokens, cache_read_tokens, cache_write_tokens, cost_micros, priced, metered, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, $9, $10)`, uuid.NewV7(), c.provider, c.model, c.input,
				c.output, c.cacheRead, c.cost, c.priced, c.metered, c.at); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		a.t.Fatal(err)
	}
}

func (a *api) usageMonth(m member) (int, ai.UsageMonth) {
	a.t.Helper()
	path := "/workspaces/" + typeid.WorkspaceID(m.workspace).String() + "/ai-usage-periods/current"
	req := httptest.NewRequestWithContext(m.context(a.t.Context()), http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	var out ai.UsageMonth
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec.Code, out
}

// asOperator sends a GET to path as an operator with roles.
func (a *api) asOperator(operator uuid.UUID, path string, roles ...auth.OperatorRole) *httptest.ResponseRecorder {
	a.t.Helper()
	ctx := auth.WithPrincipal(a.t.Context(), auth.Principal{User: operator, Kind: credential.OperatorSession,
		CredentialID: uuid.NewV7(), OperatorRoles: roles})
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

// A workspace's owners and admins see its AI this month, its own work apart from setup and help, by model and by
// day; nobody else in it does, and another workspace's usage, or last month's, is never in it.
func TestUsageMonth(t *testing.T) {
	t.Parallel()
	a := newAPI(t, ai.NewScripted())
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	fast, _ := models.Official().Default("anthropic", models.Fast)
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	a.record(acme,
		call{provider: "anthropic", model: fast.ID, input: 100, output: 20, cacheRead: 500, cost: 1500, priced: true,
			metered: true, at: now},
		call{provider: "anthropic", model: fast.ID, input: 50, output: 10, cost: 700, priced: true, metered: true,
			at: now},
		call{provider: "anthropic", model: fast.ID, input: 200, output: 40, cost: 3000, priced: true, at: now},
		call{provider: "local", model: "served-here", input: 10, output: 5, metered: true, at: now},
		// Last month's: not this month's.
		call{provider: "anthropic", model: fast.ID, input: 1, output: 1, cost: 999999, priced: true, metered: true,
			at: start.Add(-time.Hour)})
	a.record(globex, call{provider: "anthropic", model: fast.ID, input: 9, output: 9, cost: 88888, priced: true,
		metered: true, at: now})

	for _, role := range []auth.Role{auth.RoleOwner, auth.RoleAdmin} {
		code, m := a.usageMonth(newMember(acme, role))
		if code != http.StatusOK {
			t.Fatalf("%s: %d", role, code)
		}
		if !m.PeriodStart.Equal(start) || !m.PeriodEnd.Equal(start.AddDate(0, 1, 0)) {
			t.Errorf("%s: the period %v to %v", role, m.PeriodStart, m.PeriodEnd)
		}
		want := ai.UsageTotals{Calls: 4, InputTokens: 360, OutputTokens: 75, CacheReadTokens: 500, CostMicros: 5200,
			UnpricedCalls: 1}
		if m.Total != want {
			t.Errorf("%s: the total %+v, want %+v", role, m.Total, want)
		}
		if m.Metered.Calls != 3 || m.Metered.CostMicros != 2200 || m.Metered.UnpricedCalls != 1 ||
			m.NotMetered.Calls != 1 || m.NotMetered.CostMicros != 3000 {
			t.Errorf("%s: metered %+v, not metered %+v", role, m.Metered, m.NotMetered)
		}
		if len(m.Models) != 3 || m.Models[0].Model != "anthropic:"+fast.ID || m.Models[0].Metered ||
			m.Models[0].Name != fast.Name || m.Models[0].Usage.CostMicros != 3000 ||
			m.Models[1].Usage.CostMicros != 2200 || m.Models[2].Name != "served-here" ||
			m.Models[2].Usage.UnpricedCalls != 1 {
			t.Errorf("%s: by model %+v", role, m.Models)
		}
		if len(m.Days) != now.Day() || m.Days[0].Day != start.Format(time.DateOnly) {
			t.Fatalf("%s: days %+v, want each from the 1st to today", role, m.Days)
		}
		today := m.Days[len(m.Days)-1]
		if today.Day != now.Format(time.DateOnly) || today.Calls != 4 || today.MeteredCostMicros != 2200 ||
			today.NotMeteredCostMicros != 3000 {
			t.Errorf("%s: today %+v", role, today)
		}
	}
	if code, _ := a.usageMonth(newMember(acme, auth.RoleMember)); code != http.StatusForbidden {
		t.Errorf("a member: %d, want 403", code)
	}
	if code, m := a.usageMonth(newMember(globex, auth.RoleOwner)); code != http.StatusOK || m.Total.Calls != 1 ||
		m.Total.CostMicros != 88888 || len(m.Models) != 1 {
		t.Errorf("globex: %d %+v", code, m.Total)
	}
	if code, m := a.usageMonth(newMember(databasetest.NewTenant(), auth.RoleOwner)); code != http.StatusOK ||
		m.Total.Calls != 0 || m.Models == nil || len(m.Days) != now.Day() {
		t.Errorf("a workspace with no AI: %d %+v", code, m)
	}
}

// Operators with billing see each workspace's AI this month ranked by cost, from the aggregate, and one workspace's
// month as its owners do; each read is in the operator log. The aggregate follows usage as it's recorded and as it's
// deleted (a workspace's purge), one workspace's never touching another's.
func TestOperatorAICosts(t *testing.T) {
	t.Parallel()
	a := newAPI(t, ai.NewScripted())
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	a.workspaces.name(acme, "Acme")
	a.workspaces.name(globex, "Globex")
	now := time.Now().UTC()
	// Costs no other test's workspace has, so the two are told apart from the rest of the shared database's.
	big := int64(7_000_000_000_000) + time.Now().UnixNano()%1_000_000
	a.record(acme,
		call{provider: "anthropic", model: "m", cost: big, priced: true, metered: true, at: now},
		call{provider: "anthropic", model: "m", cost: 3, priced: true, at: now},
		call{provider: "local", model: "x", metered: true, at: now})
	a.record(globex, call{provider: "anthropic", model: "m", cost: big - 1, priced: true, metered: true, at: now})
	a.record(globex, call{provider: "anthropic", model: "m", cost: 5, priced: true, metered: true,
		at: now.AddDate(0, -1, 0)})
	operator := uuid.NewV7()

	found := map[uuid.UUID]ai.WorkspaceAICost{}
	var order []uuid.UUID
	path := "/operator/ai-costs?limit=100"
	for range 1000 {
		rec := a.asOperator(operator, path, auth.OperatorBilling)
		if rec.Code != http.StatusOK {
			t.Fatalf("listing: %d %s", rec.Code, rec.Body)
		}
		var page []ai.WorkspaceAICost
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, c := range page {
			if w := c.WorkspaceID.UUID(); w == acme || w == globex {
				found[w] = c
				order = append(order, w)
			}
		}
		link := rec.Header().Get("Link")
		if link == "" || len(found) == 2 {
			break
		}
		u, err := url.Parse(strings.Trim(strings.Split(link, ";")[0], "<>"))
		if err != nil {
			t.Fatal(err)
		}
		path = u.RequestURI()
	}
	if len(order) != 2 || order[0] != acme || order[1] != globex {
		t.Fatalf("the ranking: %v, want acme then globex", order)
	}
	if c := found[acme]; c.WorkspaceName == nil || *c.WorkspaceName != "Acme" || c.Calls != 3 || c.MeteredCalls != 2 ||
		c.UnpricedCalls != 1 || c.CostMicros != big+3 || c.MeteredCostMicros != big || c.NotMeteredCostMicros != 3 {
		t.Errorf("acme: %+v", c)
	}
	if c := found[globex]; c.Calls != 1 || c.CostMicros != big-1 {
		t.Errorf("globex, without last month's: %+v", c)
	}

	path = "/operator/workspaces/" + typeid.WorkspaceID(acme).String() + "/ai-usage-periods/current"
	rec := a.asOperator(operator, path, auth.OperatorBilling)
	var m ai.CostMonth
	if err := json.Unmarshal(rec.Body.Bytes(), &m); rec.Code != http.StatusOK || err != nil || m.Total.Calls != 3 ||
		m.Metered.CostMicros != big || m.NotMetered.CostMicros != 3 || len(m.Models) != 3 ||
		strings.Contains(rec.Body.String(), "tokens") {
		t.Errorf("acme's month, as an operator: %d %s", rec.Code, rec.Body)
	}
	nowhere := "/operator/workspaces/" + typeid.WorkspaceID(uuid.NewV7()).String() + "/ai-usage-periods/current"
	if rec := a.asOperator(operator, nowhere, auth.OperatorBilling); rec.Code != http.StatusNotFound {
		t.Errorf("a workspace that doesn't exist: %d", rec.Code)
	}
	var viewed, listed int
	err := pgx.BeginFunc(t.Context(), a.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events WHERE operator_id = $1
			AND action = 'operator.workspace.ai_usage_viewed' AND subjects->>'workspace_id' = $2`, operator,
			acme.String()).Scan(&viewed); err != nil {
			return err
		}
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events WHERE operator_id = $1
			AND action = 'operator.ai_costs.listed' AND subjects->>'workspace_id' IN ($2, $3)`, operator,
			acme.String(), globex.String()).Scan(&listed)
	})
	if err != nil || viewed != 1 || listed != 2 {
		t.Errorf("the operator log: viewed %d, listed %d, %v", viewed, listed, err)
	}

	// Acme's usage deleted, as its purge deletes it: its months go with it; globex's stay.
	err = database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `DELETE FROM ai.usage WHERE metered`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.costs(acme); len(got) != 1 || got[0] != "1|0|3" {
		t.Errorf("acme's months, its metered usage deleted: %v", got)
	}
	err = database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `DELETE FROM ai.usage`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.costs(acme); len(got) != 0 {
		t.Errorf("acme's months, its usage deleted: %v", got)
	}
	if got := a.costs(globex); len(got) != 2 {
		t.Errorf("globex's months, after acme's were deleted: %v", got)
	}
}

// costs are the workspace's rows in the aggregate, as calls|metered cost|not metered cost, by month.
func (a *api) costs(workspace uuid.UUID) []string {
	a.t.Helper()
	var out []string
	rows, err := a.pool.Query(a.t.Context(), `SELECT calls || '|' || metered_cost_micros || '|' || unmetered_cost_micros
		FROM ai.monthly_costs WHERE workspace_id = $1 ORDER BY month`, workspace)
	if err == nil {
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return out
}
