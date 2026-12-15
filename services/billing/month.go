package billing

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/httpapi"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// A workspace's month: its usage so far from the ledger, rated with the invoice arithmetic (entitlements.Bill) both
// ways, on Free and on Pay as you go, and projected to the month's end; and each limit, checked as enforcement checks
// it. Where the installation doesn't bill, it's what the month would cost, and nothing is charged; where it does,
// it's the month so far. One shape for both, so the Billing page shows the same view either way.

// Month is a workspace's month, as the API shows it.
type Month struct {
	Billing     string          `json:"billing" enum:"off,on" doc:"Whether the installation bills its workspaces. off: nothing here is charged; it's what the month would cost if billing were on. on: it's the month so far." example:"off"`
	PeriodStart time.Time       `json:"period_start" doc:"When the month began, in UTC." example:"2026-12-01T00:00:00Z"`
	PeriodEnd   time.Time       `json:"period_end" doc:"When it ends, in UTC: the next one begins." example:"2027-01-01T00:00:00Z"`
	AsOf        time.Time       `json:"as_of" doc:"When it was worked out, in UTC: usage so far is up to here." example:"2026-12-10T15:04:05Z"`
	Plan        MonthPlan       `json:"plan" doc:"The workspace's plan as it's kept: what applies once billing is on."`
	Meters      []MeterMonth    `json:"meters" nullable:"false" doc:"Each of the catalog's meters: its usage so far, its projection to the month's end, and whether it's counted yet."`
	Free        FreeMonth       `json:"free" doc:"The month on Free: each meter against its allowance, as a ceiling, and each limit."`
	PayAsYouGo  PayAsYouGoMonth `json:"pay_as_you_go" doc:"The month on Pay as you go: the invoice so far and projected, max($25, usage) with the $25 as usage credit, and each limit."`
}

// MonthPlan is a workspace's plan as it's kept.
type MonthPlan struct {
	ID            entitlements.PlanID `json:"id" enum:"free,pay_as_you_go" doc:"The plan." example:"free"`
	Status        entitlements.Status `json:"status" enum:"active,pending" doc:"Where it stands: pending is Pay as you go waiting for its payment method." example:"active"`
	Complimentary entitlements.Grant  `json:"complimentary,omitempty" required:"false" enum:"pay_as_you_go,unlimited" doc:"Capacity the installation's operators granted it without payment: while it stands, nothing is billed. Absent when there's none." example:"unlimited"`
	// ComplimentaryEndsAt is when the grant lapses; its reason is the operators' alone, and never here.
	ComplimentaryEndsAt *time.Time `json:"complimentary_ends_at,omitempty" required:"false" doc:"When the operators' grant lapses, in UTC: the month is billed as its plan says from then. Absent when it has no end, or there's none." example:"2027-06-30T00:00:00Z"`
}

// MeterMonth is one meter's month.
type MeterMonth struct {
	Meter     string  `json:"meter" doc:"The catalog's meter." example:"requests"`
	Name      string  `json:"name" doc:"What it's called." example:"API and MCP requests"`
	Unit      string  `json:"unit" doc:"What its rate is per." example:"per million requests"`
	Counted   bool    `json:"counted" doc:"Whether its usage is counted yet. One that isn't reads zero: nothing it measures exists yet." example:"true"`
	Note      string  `json:"note" doc:"What it counts, or why it isn't counted yet." example:"Not counted yet: automations aren't built yet."`
	Used      float64 `json:"used" doc:"Its usage so far this month, in its raw measure (requests, GB, US dollars of model cost)." example:"48210"`
	Projected float64 `json:"projected" doc:"Its usage at this pace by the month's end." example:"149451"`
	Allowance float64 `json:"allowance" doc:"Its monthly allowance, on either plan, in the same measure." example:"250000"`
	Unrated   bool    `json:"unrated" doc:"Whether some of its usage couldn't be priced, and is left out of used and of every amount until it can: AI's tokens on a model the installation has no price for any more. Never counted as free; the tokens are kept, and priced once the model has its price again." example:"false"`
}

// FreeMonth is the month on Free.
type FreeMonth struct {
	Meters []FreeMeter  `json:"meters" nullable:"false" doc:"Each meter against its allowance."`
	Limits []LimitMonth `json:"limits" nullable:"false" doc:"Each limit on Free, and where the workspace stands."`
}

// FreeMeter is one meter's month on Free, where the allowance is a ceiling.
type FreeMeter struct {
	Meter string `json:"meter" doc:"The catalog's meter." example:"requests"`
	// Left is the allowance still unused; Over, how far past it the usage went, which Free would have paused.
	Left   float64 `json:"left" doc:"How much of the allowance is left." example:"201790"`
	Over   float64 `json:"over" doc:"How far past the allowance the usage went: what Free's ceiling would have paused." example:"0"`
	Paused bool    `json:"paused" doc:"Whether it's at the ceiling, so more of it would pause until the month turns over." example:"false"`
	// PausesByMonthEnd says the projection reaches the ceiling.
	PausesByMonthEnd bool `json:"pauses_by_month_end" doc:"Whether, at this pace, it reaches the ceiling before the month ends." example:"false"`
}

// PayAsYouGoMonth is the month on Pay as you go.
type PayAsYouGoMonth struct {
	MinimumUSD  int          `json:"minimum_usd" doc:"The least a month costs, all of it usage credit." example:"25"`
	SpendCapUSD *int         `json:"spend_cap_usd" nullable:"true" doc:"The spend cap the invoice stops at: the workspace's, or a new workspace's default where it has none of its own; null for none." example:"100"`
	SoFar       Invoice      `json:"so_far" doc:"The invoice for the usage so far."`
	Projected   Invoice      `json:"projected" doc:"The invoice at this pace by the month's end."`
	Limits      []LimitMonth `json:"limits" nullable:"false" doc:"Each limit on Pay as you go, and where the workspace stands."`
}

// Invoice is a month's invoice, worked out by the invoice arithmetic.
type Invoice struct {
	Lines       []InvoiceLine `json:"lines" nullable:"false" doc:"Each meter's line."`
	UsageCents  int64         `json:"usage_cents" doc:"Every line added up, in US cents, at most the spend cap." example:"1000"`
	FeeCents    int64         `json:"fee_cents" doc:"The month's minimum, charged whatever the usage, all of it usage credit." example:"2500"`
	CreditCents int64         `json:"credit_cents" doc:"The part of that credit the usage spent: the lesser of the two." example:"1000"`
	TotalCents  int64         `json:"total_cents" doc:"What's due: the fee, plus the usage, less the credit, which is max(fee, usage)." example:"2500"`
	Capped      bool          `json:"capped" doc:"Whether the spend cap stopped the usage: past it, metered extras pause." example:"false"`
}

// InvoiceLine is one meter's line.
type InvoiceLine struct {
	Meter         string  `json:"meter" doc:"The catalog's meter." example:"email"`
	Used          float64 `json:"used" doc:"Its usage, in its raw measure." example:"11000"`
	Allowance     float64 `json:"allowance" doc:"The part of it the allowance covers, free." example:"1000"`
	PastAllowance float64 `json:"past_allowance" doc:"The part past the allowance, which is billed." example:"10000"`
	Cents         int64   `json:"cents" doc:"What the part past the allowance comes to, in US cents, each tier at its own rate." example:"1000"`
}

// LimitMonth is one limit on a plan, and where the workspace stands against it.
type LimitMonth struct {
	ID    string `json:"id" doc:"The catalog's limit." example:"members"`
	Name  string `json:"name" doc:"What it's called." example:"Members"`
	Limit *int64 `json:"limit" nullable:"true" doc:"Its cap on the plan, or null: none." example:"3"`
	Used  *int64 `json:"used" nullable:"true" doc:"How much of it the workspace uses, where that's counted; else null." example:"2"`
	// Room is the enforcement's own check of adding one more (entitlements.Allows), where use is counted.
	Room     *bool  `json:"room" nullable:"true" doc:"Whether the plan's check would let one more in, as enforcement asks it; null where use isn't counted." example:"true"`
	Enforced bool   `json:"enforced" doc:"Whether it's enforced once the installation bills." example:"true"`
	Note     string `json:"note" doc:"How it's checked, or why it isn't yet." example:"Checked as someone is invited, open invitations included, and as an invitation is accepted."`
}

// limitNotes say how each limit is checked, or why it isn't yet, by its ID; enforced are those checked.
var (
	limitNotes = map[string]string{
		"members": "Checked as someone is invited, open invitations included, and as an invitation is accepted.",
		"requests_per_second": "Not enforced yet: every caller has the general limit of 5,000 requests an hour " +
			"instead.",
		"automations_at_once": "Not enforced yet: automations aren't built yet.",
		"audit_history_days":  "How long the security log's history is kept, included: nothing to count.",
		"backup_days":         "How far back the installation's backups reach: nothing to count.",
		"point_in_time_days":  "How far back point-in-time restore reaches: nothing to count.",
	}
	enforced = map[string]bool{"members": true}
)

// utcOrNil is t in UTC, or nil.
func utcOrNil(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// MonthOf is the month that at falls in: a calendar month, in UTC. A paying workspace's periods will start when its
// card went on file; until the subscription is built, every workspace's month is the calendar's.
func MonthOf(at time.Time) (start, end time.Time) {
	at = at.UTC()
	start = time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// Rate works a month out: usage so far (the ledger's, up to now) on Free and on Pay as you go, projected to end at
// this pace, and the limits, as standing says the workspace stands. billing says whether the installation bills. Pure
// arithmetic, exact until it's shown: every amount is entitlements.Bill's.
func Rate(standing tenantsclient.Standing, usage entitlements.Usage, start, end, now time.Time, billing bool) (
	Month, error) {
	m := Month{Billing: "off", PeriodStart: start.UTC(), PeriodEnd: end.UTC(), AsOf: now.UTC(),
		Plan: MonthPlan{ID: entitlements.PlanID(standing.Plan), Status: entitlements.Status(standing.Status),
			Complimentary: entitlements.Grant(standing.Complimentary), ComplimentaryEndsAt: utcOrNil(standing.ComplimentaryEndsAt)},
		Meters: []MeterMonth{}, Free: FreeMonth{Meters: []FreeMeter{}}}
	if billing {
		m.Billing = "on"
	}
	used, projected := entitlements.Usage{}, entitlements.Usage{}
	pace := projection(start, end, now)
	for _, meter := range entitlements.Catalog.Meters {
		so, ok := new(big.Rat).SetString(usage[meter.ID])
		if !ok {
			so = new(big.Rat)
		}
		allowance, _ := new(big.Rat).SetString(string(meter.Allowance))
		at := new(big.Rat).Mul(so, pace)
		used[meter.ID], projected[meter.ID] = so.RatString(), at.RatString()
		note, counted := Counting[meter.ID]
		if !counted {
			note = Waiting[meter.ID]
		}
		m.Meters = append(m.Meters, MeterMonth{Meter: meter.ID, Name: meter.Name, Unit: meter.Unit, Counted: counted,
			Note: note, Used: shown(so), Projected: shown(at), Allowance: shown(allowance)})
		left, over := new(big.Rat).Sub(allowance, so), new(big.Rat).Sub(so, allowance)
		m.Free.Meters = append(m.Free.Meters, FreeMeter{Meter: meter.ID, Left: shown(nonNegative(left)),
			Over: shown(nonNegative(over)), Paused: so.Sign() > 0 && so.Cmp(allowance) >= 0,
			PausesByMonthEnd: at.Sign() > 0 && at.Cmp(allowance) >= 0})
	}
	plan, _ := entitlements.PlanByID(entitlements.PayAsYouGo)
	// The workspace's own cap once spend caps are kept; until then, a new workspace's.
	m.PayAsYouGo = PayAsYouGoMonth{MinimumUSD: plan.MinimumUSD, SpendCapUSD: plan.DefaultSpendCapUSD}
	var err error
	if m.PayAsYouGo.SoFar, err = invoice(used, plan.DefaultSpendCapUSD); err != nil {
		return Month{}, err
	}
	if m.PayAsYouGo.Projected, err = invoice(projected, plan.DefaultSpendCapUSD); err != nil {
		return Month{}, err
	}
	m.Free.Limits = limits(entitlements.Free, standing)
	m.PayAsYouGo.Limits = limits(entitlements.PayAsYouGo, standing)
	return m, nil
}

// projection is how much a month's usage so far grows by its end at the same pace: its length over the time gone,
// counting at least a day gone, so the first hours of a month don't project a burst across all of it.
func projection(start, end, now time.Time) *big.Rat {
	length, gone := end.Sub(start), now.Sub(start)
	gone = min(max(gone, 24*time.Hour), length)
	return new(big.Rat).SetFrac64(int64(length/time.Second), int64(gone/time.Second))
}

// invoice is entitlements.Bill's invoice for usage, as the API shows it.
func invoice(usage entitlements.Usage, capUSD *int) (Invoice, error) {
	bill, err := entitlements.Bill(usage, capUSD)
	if err != nil {
		return Invoice{}, err
	}
	inv := Invoice{Lines: []InvoiceLine{}, UsageCents: bill.UsageCents, FeeCents: bill.FeeCents,
		CreditCents: bill.CreditCents, TotalCents: bill.TotalCents, Capped: bill.Capped}
	for _, line := range bill.Lines {
		meter, _ := entitlements.MeterByID(line.Meter)
		u, _ := new(big.Rat).SetString(usage[line.Meter])
		allowance, _ := new(big.Rat).SetString(string(meter.Allowance))
		covered := allowance
		if u.Cmp(allowance) < 0 {
			covered = u
		}
		inv.Lines = append(inv.Lines, InvoiceLine{Meter: line.Meter, Used: shown(u), Allowance: shown(covered),
			PastAllowance: shown(nonNegative(new(big.Rat).Sub(u, allowance))), Cents: line.Cents})
	}
	return inv, nil
}

// limits are each of the catalog's limits on plan, with where the workspace stands: its use, where it's counted,
// and whether the plan's check would let one more in, asked of the entitlements as enforcement asks them, never a
// copy of the rule.
func limits(plan entitlements.PlanID, standing tenantsclient.Standing) []LimitMonth {
	e := entitlements.For(entitlements.Workspace{Billing: true, Plan: plan, Status: entitlements.Active})
	out := []LimitMonth{}
	for _, l := range entitlements.Catalog.Limits {
		v := LimitMonth{ID: l.ID, Name: l.Name, Enforced: enforced[l.ID], Note: limitNotes[l.ID]}
		if n, ok := e.Limit(l.ID); ok {
			v.Limit = &n
		}
		if n, ok := standing.Used[l.ID]; ok {
			room := e.Allows(l.ID, n+1)
			v.Used, v.Room = &n, &room
		}
		out = append(out, v)
	}
	return out
}

func nonNegative(r *big.Rat) *big.Rat {
	if r.Sign() < 0 {
		return new(big.Rat)
	}
	return r
}

// shown is r for showing: rating is exact, and only what's shown is rounded.
func shown(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}

// MonthFor works out workspace's month as of now: its standing from tenants, through its client, and its usage from
// the ledger. auth.ErrNoWorkspace when there's no such workspace.
func (s *Service) MonthFor(ctx context.Context, workspace uuid.UUID, now time.Time) (Month, error) {
	if s.tenants == nil {
		return Month{}, errors.New("billing: no tenants client (WithTenants)")
	}
	standing, err := s.tenants.Standing(ctx, workspace)
	if err != nil {
		return Month{}, err
	}
	start, end := MonthOf(now)
	usage, unrated, err := s.Usage(ctx, workspace, start, end)
	if err != nil {
		return Month{}, err
	}
	m, err := Rate(standing, usage, start, end, now, s.provider != nil)
	for i := range m.Meters {
		if unrated[m.Meters[i].Meter] {
			m.Meters[i].Unrated = true
			m.Meters[i].Note += " Some of this month's is on a model with no price now: it's left out until it has one."
		}
	}
	return m, err
}

func (s *Service) registerMonth(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-current-billing-period", Security: auth.SessionOnly(),
		Extensions: httpapi.Permission("billing:see"),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/billing-periods/current", Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "Get a workspace's month so far",
		Description: "The workspace's usage this month, meter by meter, from its own count, and what it comes to, for " +
			"its owners: on Free, each meter against its allowance as a ceiling, and what would pause there; on Pay " +
			"as you go, the invoice so far and at this pace by the month's end, max($25, usage) with the $25 as usage " +
			"credit, within the spend cap. With each plan's limits and where the workspace stands, checked as " +
			"enforcement checks them. Where the installation doesn't bill (`billing` is `off`), nothing is charged: " +
			"it's what the month would cost if it did. A meter whose usage isn't counted yet says so, and reads zero.",
	}, s.getMonth)
}

type monthInput struct{ httpapi.InWorkspace }

type monthOutput struct{ Body Month }

func (s *Service) getMonth(ctx context.Context, _ *monthInput) (*monthOutput, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	switch {
	case !ok || !inWorkspace || user == uuid.Nil():
		return nil, errSignIn
	case !access.Can(ctx, billingclient.SeeBilling):
		return nil, errOwners
	}
	month, err := s.MonthFor(ctx, m.Workspace, time.Now())
	if errors.Is(err, auth.ErrNoWorkspace) {
		return nil, huma.Error404NotFound("There's no such workspace.")
	}
	if err != nil {
		return nil, err
	}
	return &monthOutput{Body: month}, nil
}
