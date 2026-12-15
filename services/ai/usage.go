package ai

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// What the workspace's AI cost (docs/engineering/assistant.md#what-it-costs). Every model call is recorded in ai.usage
// with what it used and cost and whether it's metered; this reads it back. A workspace's owners and admins see its
// month, metered (its own work) apart from what isn't (setup and help, which the install covers), by model and by day;
// the install's operators see what any one workspace's cost, without its tokens, and every workspace's month ranked
// by what it cost,
// from ai.monthly_costs, the aggregate the service keeps for them, never a read across workspaces' own rows.

// UsageTotals is what some of a month's model calls used and cost.
type UsageTotals struct {
	Calls            int64 `json:"calls" doc:"How many model calls." example:"42"`
	InputTokens      int64 `json:"input_tokens" doc:"The tokens they sent, past the provider's cache." example:"120000"`
	OutputTokens     int64 `json:"output_tokens" doc:"The tokens the models wrote." example:"9000"`
	CacheReadTokens  int64 `json:"cache_read_tokens" doc:"The tokens they read from the provider's cache." example:"300000"`
	CacheWriteTokens int64 `json:"cache_write_tokens" doc:"The tokens they wrote to the provider's cache." example:"40000"`
	CostMicros       int64 `json:"cost_micros" doc:"What they cost, in millionths of a US dollar, at the providers' published prices: model cost, before any markup. 1250000 is $1.25." example:"1250000"`
	UnpricedCalls    int64 `json:"unpriced_calls" doc:"How many of them were on a model with no price (one the installation serves itself): their cost is unknown, and not in cost_micros." example:"0"`
}

func (t *UsageTotals) add(o UsageTotals) {
	t.Calls += o.Calls
	t.InputTokens += o.InputTokens
	t.OutputTokens += o.OutputTokens
	t.CacheReadTokens += o.CacheReadTokens
	t.CacheWriteTokens += o.CacheWriteTokens
	t.CostMicros += o.CostMicros
	t.UnpricedCalls += o.UnpricedCalls
}

// ModelUsage is what one model's calls used and cost, metered or not.
type ModelUsage struct {
	Model   string      `json:"model" doc:"The model that answered, as provider:id." example:"anthropic:claude-example"`
	Name    string      `json:"name" doc:"Its name, from the installation's model registry, or its ID where the registry no longer has it." example:"Claude Example"`
	Metered bool        `json:"metered" doc:"Whether these calls were the workspace's own work (metered), or setup and help (not metered)." example:"true"`
	Usage   UsageTotals `json:"usage" doc:"What they used and cost."`
}

// DayUsage is one day's model calls and cost.
type DayUsage struct {
	Day                  string `json:"day" doc:"The day, in UTC, as YYYY-MM-DD." example:"2026-12-01"`
	Calls                int64  `json:"calls" doc:"How many model calls." example:"6"`
	MeteredCostMicros    int64  `json:"metered_cost_micros" doc:"What the workspace's own work cost, in millionths of a US dollar." example:"180000"`
	NotMeteredCostMicros int64  `json:"not_metered_cost_micros" doc:"What setup and help cost, in millionths of a US dollar: the install's, never the workspace's." example:"40000"`
}

// UsageMonth is a workspace's AI this month.
type UsageMonth struct {
	PeriodStart time.Time    `json:"period_start" doc:"When the month began, in UTC: a calendar month, as billing's." example:"2026-12-01T00:00:00Z"`
	PeriodEnd   time.Time    `json:"period_end" doc:"When it ends, in UTC: the next one begins." example:"2027-01-01T00:00:00Z"`
	AsOf        time.Time    `json:"as_of" doc:"When it was read, in UTC: usage so far is up to here." example:"2026-12-10T15:04:05Z"`
	Total       UsageTotals  `json:"total" doc:"Every model call this month."`
	Metered     UsageTotals  `json:"metered" doc:"The workspace's own AI work: metered, as AI usage, against its AI allowance."`
	NotMetered  UsageTotals  `json:"not_metered" doc:"Setup and help: never metered, free to the workspace on every plan; the install covers what it costs."`
	Models      []ModelUsage `json:"models" nullable:"false" doc:"By model, metered apart from not, costing most first; [] for none."`
	Days        []DayUsage   `json:"days" nullable:"false" doc:"Each day of the month so far, from its first to today, in UTC, with nothing used as zero."`
}

// CostTotals is what some of a month's model calls cost, without their tokens: as operators see it, since no
// operator response names a field the secrets' deny list matches (docs/engineering/operators.md#never).
type CostTotals struct {
	Calls         int64 `json:"calls" doc:"How many model calls." example:"42"`
	CostMicros    int64 `json:"cost_micros" doc:"What they cost, in millionths of a US dollar, at the providers' published prices." example:"1250000"`
	UnpricedCalls int64 `json:"unpriced_calls" doc:"How many were on a model with no price: their cost is unknown, and not in cost_micros." example:"0"`
}

func costOf(t UsageTotals) CostTotals {
	return CostTotals{Calls: t.Calls, CostMicros: t.CostMicros, UnpricedCalls: t.UnpricedCalls}
}

// ModelCost is what one model's calls cost, metered or not, as operators see it.
type ModelCost struct {
	Model   string     `json:"model" doc:"The model that answered, as provider:id." example:"anthropic:claude-example"`
	Name    string     `json:"name" doc:"Its name, or its ID where the registry no longer has it." example:"Claude Example"`
	Metered bool       `json:"metered" doc:"Whether these calls were the workspace's own work (metered), or setup and help." example:"true"`
	Cost    CostTotals `json:"cost" doc:"What they cost."`
}

// CostMonth is a workspace's AI this month as operators see it: what it cost, never what was sent.
type CostMonth struct {
	PeriodStart time.Time   `json:"period_start" doc:"When the month began, in UTC." example:"2026-12-01T00:00:00Z"`
	PeriodEnd   time.Time   `json:"period_end" doc:"When it ends, in UTC." example:"2027-01-01T00:00:00Z"`
	AsOf        time.Time   `json:"as_of" doc:"When it was read, in UTC." example:"2026-12-10T15:04:05Z"`
	Total       CostTotals  `json:"total" doc:"Every model call this month."`
	Metered     CostTotals  `json:"metered" doc:"The workspace's own AI work: metered."`
	NotMetered  CostTotals  `json:"not_metered" doc:"Setup and help: not metered, the install's cost."`
	Models      []ModelCost `json:"models" nullable:"false" doc:"By model, metered apart from not, costing most first."`
	Days        []DayUsage  `json:"days" nullable:"false" doc:"Each day of the month so far, in UTC."`
}

func costMonthOf(m UsageMonth) CostMonth {
	c := CostMonth{PeriodStart: m.PeriodStart, PeriodEnd: m.PeriodEnd, AsOf: m.AsOf, Total: costOf(m.Total),
		Metered: costOf(m.Metered), NotMetered: costOf(m.NotMetered), Models: make([]ModelCost, 0, len(m.Models)),
		Days: m.Days}
	for _, u := range m.Models {
		c.Models = append(c.Models, ModelCost{Model: u.Model, Name: u.Name, Metered: u.Metered, Cost: costOf(u.Usage)})
	}
	return c
}

// WorkspaceAICost is one workspace's AI this month, as the operators' ranking shows it.
type WorkspaceAICost struct {
	WorkspaceID          typeid.WorkspaceID `json:"workspace_id" doc:"The workspace's ID."`
	WorkspaceName        *string            `json:"workspace_name" nullable:"true" doc:"Its name, or null: it's being deleted." example:"Acme"`
	Calls                int64              `json:"calls" doc:"How many model calls it made this month." example:"42"`
	MeteredCalls         int64              `json:"metered_calls" doc:"How many of them were its own work, metered." example:"30"`
	UnpricedCalls        int64              `json:"unpriced_calls" doc:"How many were on a model with no price: their cost is unknown, and not counted." example:"0"`
	CostMicros           int64              `json:"cost_micros" doc:"What its calls cost this month, metered or not, in millionths of a US dollar, at the providers' published prices." example:"1250000"`
	MeteredCostMicros    int64              `json:"metered_cost_micros" doc:"What its own work cost: metered." example:"1000000"`
	NotMeteredCostMicros int64              `json:"not_metered_cost_micros" doc:"What its setup and help cost: the install's." example:"250000"`
}

// usageMonthOf is the month that at falls in: a calendar month, in UTC, as billing's month is
// (services/billing/month.go), so the AI page and the Billing page count the same month.
func usageMonthOf(at time.Time) (start, end time.Time) {
	at = at.UTC()
	start = time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// usagePeriodsPath is a workspace's AI this month.
const usagePeriodsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/ai-usage-periods/current"

func (s *Service) registerUsage(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-current-ai-usage-period", Method: http.MethodGet, Path: usagePeriodsPath,
		Tags: tags, Security: auth.SessionOnly(), Middlewares: httpapi.NoStore(),
		Extensions: httpapi.Permission("ai-usage:read"),
		Summary:    "Get the workspace's AI this month",
		Description: "What the workspace's AI used and cost this month (a calendar month, in UTC, as billing's), for " +
			"its owners and admins: every model call's tokens and cost at the providers' published prices, the " +
			"workspace's own work (metered) apart from setup and help (not metered: free to the workspace on every " +
			"plan, its cost the install's), by model, and by day. A call on a model with no price is counted, and " +
			"its cost isn't: unknown, never zero. Anyone else in the workspace is 403.",
	}, s.getUsageMonth)
	operatorTags := []string{"Operators"}
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-ai-costs", Method: http.MethodGet, Path: "/operator/ai-costs",
		Tags: operatorTags, Security: auth.Operator(auth.OperatorBilling), Middlewares: httpapi.NoStore(),
		Summary: "List the workspaces' AI costs this month",
		Description: "Each workspace that used AI this month (a calendar month, in UTC), costing most first, with " +
			"what its calls cost at the providers' published prices: its own work (metered) and its setup and help " +
			"(not metered: the install's), from the aggregate the assistant keeps, holding only counts and costs. " +
			"A page at a time; the ranking is live, so a workspace's place can move between pages. Each workspace " +
			"listed is in the operator log. For billing.",
	}, s.listAICosts)
	huma.Register(api, huma.Operation{
		OperationID: "get-operator-workspace-current-ai-usage-period", Method: http.MethodGet,
		Path: "/operator/workspaces/{" + httpapi.WorkspaceParam + "}/ai-usage-periods/current", Tags: operatorTags,
		Security: auth.Operator(auth.OperatorBilling), Middlewares: httpapi.NoStore(),
		Summary: "Get a workspace's AI this month",
		Description: "What a workspace's AI cost this month: its own work (metered) apart from setup and help, by " +
			"model, and by day. Calls and costs alone, never a conversation. In the operator log. A workspace that " +
			"doesn't exist is 404. For billing.",
	}, s.getOperatorUsageMonth)
}

type usageMonthInput struct{ httpapi.InWorkspace }

type usageMonthOutput struct{ Body UsageMonth }

func (s *Service) getUsageMonth(ctx context.Context, _ *usageMonthInput) (*usageMonthOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	user, signedIn := auth.UserFrom(ctx)
	switch {
	case !ok || !signedIn || user == uuid.Nil():
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	case !access.Can(ctx, aiclient.ReadAIUsage):
		return nil, huma.Error403Forbidden("Only the workspace's owners and admins can see what its AI costs.")
	}
	month, err := s.UsageMonth(ctx, m.Workspace, time.Now())
	if err != nil {
		return nil, err
	}
	return &usageMonthOutput{Body: month}, nil
}

type costMonthOutput struct{ Body CostMonth }

func (s *Service) getOperatorUsageMonth(ctx context.Context, in *usageMonthInput) (*costMonthOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	workspace := in.WorkspaceID.UUID()
	if s.workspace == nil {
		return nil, errors.New("ai: no tenants client (WithWorkspaces)")
	}
	if _, _, err := s.workspace.WorkspaceName(ctx, workspace); errors.Is(err, auth.ErrNoWorkspace) {
		return nil, huma.Error404NotFound("There's no such workspace.")
	} else if err != nil {
		return nil, err
	}
	month, err := s.UsageMonth(ctx, workspace, time.Now())
	if err != nil {
		return nil, err
	}
	err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
		Action: securitylog.OperatorAIUsageViewed, Subjects: map[string]uuid.UUID{"workspace_id": workspace}})
	if err != nil {
		return nil, err
	}
	return &costMonthOutput{Body: costMonthOf(month)}, nil
}

// operatorFrom is the operator ctx acts for, by their operator session.
func operatorFrom(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || p.Kind != credential.OperatorSession || p.User == uuid.Nil() {
		return auth.Principal{}, huma.Error401Unauthorized("Sign in to the operators' console to continue.")
	}
	return p, nil
}

// UsageMonth is what workspace's AI used and cost in the month now falls in, up to now, read in the workspace.
func (s *Service) UsageMonth(ctx context.Context, workspace uuid.UUID, now time.Time) (UsageMonth, error) {
	start, end := usageMonthOf(now)
	var (
		byModel []store.UsageByModelRow
		byDay   []store.UsageByDayRow
	)
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if byModel, err = q.UsageByModel(ctx, store.UsageByModelParams{Since: start, Until: end}); err != nil {
			return err
		}
		byDay, err = q.UsageByDay(ctx, store.UsageByDayParams{Since: start, Until: end})
		return err
	})
	if err != nil {
		return UsageMonth{}, err
	}
	m := UsageMonth{PeriodStart: start, PeriodEnd: end, AsOf: now.UTC(), Models: make([]ModelUsage, 0, len(byModel))}
	for _, r := range byModel {
		t := UsageTotals{Calls: r.Calls, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens,
			CacheReadTokens: r.CacheReadTokens, CacheWriteTokens: r.CacheWriteTokens, CostMicros: r.CostMicros,
			UnpricedCalls: r.UnpricedCalls}
		ref := models.Ref{Provider: r.Provider, ID: r.Model}
		m.Models = append(m.Models, ModelUsage{Model: ref.String(), Name: s.modelName(ref), Metered: r.Metered,
			Usage: t})
		m.Total.add(t)
		if r.Metered {
			m.Metered.add(t)
		} else {
			m.NotMetered.add(t)
		}
	}
	m.Days = days(start, now, byDay)
	return m, nil
}

// days is each day from start to now's, in UTC, with rows' calls and costs, nothing used as zero.
func days(start, now time.Time, rows []store.UsageByDayRow) []DayUsage {
	const layout = time.DateOnly
	out := []DayUsage{}
	at := map[string]int{}
	last := now.UTC().Format(layout)
	for d := start; d.Format(layout) <= last; d = d.AddDate(0, 0, 1) {
		at[d.Format(layout)] = len(out)
		out = append(out, DayUsage{Day: d.Format(layout)})
	}
	for _, r := range rows {
		i, ok := at[r.Day.Time.Format(layout)]
		if !ok {
			continue // a call stamped past now: the clocks disagree, and the next read has it
		}
		out[i].Calls += r.Calls
		if r.Metered {
			out[i].MeteredCostMicros += r.CostMicros
		} else {
			out[i].NotMeteredCostMicros += r.CostMicros
		}
	}
	return out
}

// modelName is the model's name in the registry, or its ID where the installation has no models or the registry no
// longer has it.
func (s *Service) modelName(ref models.Ref) string {
	if s.models != nil {
		if m, ok := s.models.registry.Lookup(ref); ok {
			return m.Name
		}
	}
	return ref.ID
}

type listAICostsInput struct {
	httpapi.Page
}

type listAICostsOutput struct {
	Link string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []WorkspaceAICost `nullable:"false"`
}

// costCursor is where a page of the ranking starts after: the last workspace's cost and ID.
type costCursor struct {
	Cost      int64     `json:"c"`
	Workspace uuid.UUID `json:"w"`
}

func (s *Service) listAICosts(ctx context.Context, in *listAICostsInput) (*listAICostsOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if s.workspace == nil {
		return nil, errors.New("ai: no tenants client (WithWorkspaces)")
	}
	var after costCursor
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	start, _ := usageMonthOf(time.Now())
	params := store.MonthlyCostsParams{Month: pgtype.Date{Time: start, Valid: true}, RowLimit: in.Fetch()}
	if ok {
		params.AfterCost, params.AfterWorkspace = &after.Cost, &after.Workspace
	}
	rows, err := store.New(s.pool).MonthlyCosts(ctx, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.AiMonthlyCost) any {
		return costCursor{Cost: r.CostMicros, Workspace: r.WorkspaceID}
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.WorkspaceID)
	}
	names, err := s.workspace.WorkspaceNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceAICost, 0, len(rows))
	for _, r := range rows {
		c := WorkspaceAICost{WorkspaceID: typeid.WorkspaceID(r.WorkspaceID), Calls: r.Calls,
			MeteredCalls: r.MeteredCalls, UnpricedCalls: r.UnpricedCalls, CostMicros: r.CostMicros,
			MeteredCostMicros: r.MeteredCostMicros, NotMeteredCostMicros: r.UnmeteredCostMicros}
		if name, ok := names[r.WorkspaceID]; ok {
			c.WorkspaceName = &name
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorAICostsListed})
	}
	for _, c := range out {
		if err != nil {
			break
		}
		err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorAICostsListed, Subjects: map[string]uuid.UUID{"workspace_id": c.WorkspaceID.UUID()}})
	}
	if err != nil {
		return nil, err
	}
	return &listAICostsOutput{Link: link, Body: out}, nil
}
