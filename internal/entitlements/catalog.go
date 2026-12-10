// Package entitlements says what a workspace may do, and how much: its limits (members, requests a second,
// automations at once), its monthly allowance of each meter, and what happens past it. Every check in the code asks a
// workspace's entitlements, never whether billing is on or which plan it's on, so enforcement is in one place.
//
// The numbers are the catalog's, the one definition Harbinger Cloud's pricing is read from: pricing.md's tables, the
// pricing page and its estimator (web/config/pricing.json, which go generate writes from it), the plan choice on a
// new workspace, the prices kept at the payment provider and the invoice math (Bill). A new meter or limit is a new
// entry here, with its allowance, rates and caps: never a new plan, and never a code path per plan.
package entitlements

import "encoding/json/jsontext"

// Decimal is a decimal number, exact, as it is spelled ("0.05"): money and allowances never pass through a float.
// JSON writes it as a number, digit for digit.
type Decimal string

// MarshalJSONTo writes d as a JSON number, unchanged; one that isn't a number is an error.
func (d Decimal) MarshalJSONTo(enc *jsontext.Encoder) error { return enc.WriteValue(jsontext.Value(d)) }

// PlanID names a plan: Free, or Pay as you go. Plans differ in capacity, never in features.
type PlanID string

// The plans, every one there is.
const (
	Free       PlanID = "free"
	PayAsYouGo PlanID = "pay_as_you_go"
)

// PastAllowance is what happens to a meter's usage past its monthly allowance.
type PastAllowance string

const (
	// Pause stops metered usage at the allowance until the month turns over: Free's ceiling. Nothing is deleted.
	Pause PastAllowance = "pause"
	// Billed keeps it running, billed at the meter's rates, within the workspace's spend cap: Pay as you go.
	Billed PastAllowance = "bill"
	// Unlimited neither pauses nor bills: an installation without billing, or a complimentary workspace.
	Unlimited PastAllowance = "unlimited"
)

// Plan is one plan's terms beyond its limits.
type Plan struct {
	ID   PlanID `json:"id"`
	Name string `json:"name"`
	// MinimumUSD is the least a month costs on it, all of it usage credit: a month is this or its usage past the
	// allowance, whichever is more, never the two added up.
	MinimumUSD int `json:"minimum_usd"`
	// NeedsCard says whether it needs a payment method on file.
	NeedsCard     bool          `json:"needs_card"`
	PastAllowance PastAllowance `json:"past_allowance"`
	// DefaultSpendCapUSD is the cap a new workspace on it starts with; nil where nothing is billed.
	DefaultSpendCapUSD *int `json:"default_spend_cap_usd"`
	// PerOwner is how many workspaces on it one person may own; nil for no limit. Counted by ownership, never by
	// membership.
	PerOwner *int `json:"per_owner"`
	// AIDefaultModelRole is the model role (fast, standard or deep; services/ai/models) a workspace's metered AI work
	// runs on until its owners choose another, as they may on any plan: only the default differs. Free's is fast, so
	// its allowance goes further.
	AIDefaultModelRole string `json:"ai_default_model_role"`
}

// Limit is a cap on something a workspace has at once: members, requests a second. Its value on each plan; nil for no
// limit.
type Limit struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Plans map[PlanID]*int64 `json:"plans"`
}

// Markup is how a meter's rate relates to our cost: platform usage, what we run, or pass-through, what we resell.
type Markup string

const (
	// Platform is usage of what we run: requests, records, storage, runs, audit history and envelopes for signature.
	Platform Markup = "platform"
	// PassThrough is what we resell at a markup over its provider's price: email and AI.
	PassThrough Markup = "passThrough"
)

// Tier is one step of a meter's graduated rates. UpTo counts billable units past the allowance, in the meter's rate
// unit (a million requests); nil on the last. Rate is US dollars a unit, as a decimal, exact.
type Tier struct {
	UpTo  *int64  `json:"upTo"`
	Range string  `json:"range"`
	Rate  Decimal `json:"rate"`
}

// Meter is something a workspace uses, counted each month: its allowance, and its rates past it.
type Meter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Unit is what one unit of the rate is, as the page says it; UnitSize how much of the raw measure (records,
	// requests, GB, dollars of model cost) makes one.
	Unit     string `json:"unit"`
	UnitSize int64  `json:"unitSize"`
	// Allowance is how much of the raw measure every workspace gets each month, on either plan, as a decimal.
	Allowance Decimal `json:"free"`
	Markup    Markup  `json:"markup"`
	Tiers     []Tier  `json:"tiers"`
}

// Catalog is Harbinger Cloud's pricing, the numbers pricing.md prints.
var Catalog = struct {
	Plans  []Plan  `json:"plans"`
	Limits []Limit `json:"limits"`
	Meters []Meter `json:"meters"`
	// Markups are what we charge over our own cost: platform usage at these multiples, stepping down at volume, and
	// pass-through at cost plus this share.
	Markups struct {
		Platform    []Decimal `json:"platform"`
		PassThrough Decimal   `json:"passThrough"`
	} `json:"markups"`
}{
	Plans: []Plan{
		{ID: Free, Name: "Free", MinimumUSD: 0, NeedsCard: false, PastAllowance: Pause, PerOwner: new(1),
			AIDefaultModelRole: "fast"},
		{ID: PayAsYouGo, Name: "Pay as you go", MinimumUSD: 25, NeedsCard: true, PastAllowance: Billed,
			DefaultSpendCapUSD: new(100), AIDefaultModelRole: "standard"},
	},
	Limits: []Limit{
		// Its owner included, pending invitations counted; apps and MCP connections aren't people, so they don't.
		{ID: "members", Name: "Members", Plans: map[PlanID]*int64{Free: new(int64(3)), PayAsYouGo: nil}},
		{ID: "requests_per_second", Name: "API and MCP requests a second",
			Plans: map[PlanID]*int64{Free: new(int64(10)), PayAsYouGo: new(int64(100))}},
		{ID: "automations_at_once", Name: "Automations running at once",
			Plans: map[PlanID]*int64{Free: new(int64(2)), PayAsYouGo: new(int64(20))}},
		// Included; on Pay as you go, longer is metered (the audit meter).
		{ID: "audit_history_days", Name: "Audit log history, in days",
			Plans: map[PlanID]*int64{Free: new(int64(90)), PayAsYouGo: new(int64(90))}},
		{ID: "backup_days", Name: "Backups to restore from, in days",
			Plans: map[PlanID]*int64{Free: new(int64(7)), PayAsYouGo: new(int64(30))}},
		{ID: "point_in_time_days", Name: "Point-in-time restore, in days",
			Plans: map[PlanID]*int64{Free: new(int64(0)), PayAsYouGo: new(int64(30))}},
	},
	Meters: []Meter{
		{ID: "requests", Name: "API and MCP requests", Unit: "per million requests", UnitSize: 1_000_000,
			Allowance: "250000", Markup: Platform, Tiers: []Tier{
				{UpTo: new(int64(10)), Range: "Up to 10M", Rate: "6"},
				{UpTo: new(int64(100)), Range: "10M to 100M", Rate: "5"},
				{Range: "Past 100M", Rate: "4"},
			}},
		{ID: "records", Name: "Records", Unit: "per 10k records a month", UnitSize: 10_000,
			Allowance: "25000", Markup: Platform, Tiers: []Tier{
				{UpTo: new(int64(100)), Range: "Up to 1M", Rate: "0.05"},
				{UpTo: new(int64(1_000)), Range: "1M to 10M", Rate: "0.04"},
				{Range: "Past 10M", Rate: "0.03"},
			}},
		{ID: "storage", Name: "File storage", Unit: "per GB a month", UnitSize: 1,
			Allowance: "1", Markup: Platform, Tiers: []Tier{
				{UpTo: new(int64(1_000)), Range: "Up to 1 TB", Rate: "0.05"},
				{UpTo: new(int64(10_000)), Range: "1 TB to 10 TB", Rate: "0.04"},
				{Range: "Past 10 TB", Rate: "0.03"},
			}},
		{ID: "runs", Name: "Automation runs", Unit: "per 10k runs", UnitSize: 10_000,
			Allowance: "1000", Markup: Platform, Tiers: []Tier{
				{UpTo: new(int64(100)), Range: "Up to 1M", Rate: "1.25"},
				{UpTo: new(int64(1_000)), Range: "1M to 10M", Rate: "1"},
				{Range: "Past 10M", Rate: "0.8"},
			}},
		{ID: "audit", Name: "Audit history past 90 days", Unit: "per million stored events a month",
			UnitSize: 1_000_000, Allowance: "0", Markup: Platform, Tiers: []Tier{
				{UpTo: new(int64(100)), Range: "Up to 100M", Rate: "1"},
				{UpTo: new(int64(1_000)), Range: "100M to 1B", Rate: "0.8"},
				{Range: "Past 1B", Rate: "0.6"},
			}},
		// An envelope is one document sent for signature, however many people sign it.
		{ID: "envelopes", Name: "Envelopes for signature", Unit: "per envelope", UnitSize: 1,
			Allowance: "25", Markup: Platform, Tiers: []Tier{
				{Range: "Any amount", Rate: "0.5"},
			}},
		{ID: "email", Name: "Notification email", Unit: "per 1,000 emails", UnitSize: 1_000,
			Allowance: "1000", Markup: PassThrough, Tiers: []Tier{
				{UpTo: new(int64(100)), Range: "Up to 100k", Rate: "1"},
				{UpTo: new(int64(1_000)), Range: "100k to 1M", Rate: "0.8"},
				{Range: "Past 1M", Rate: "0.65"},
			}},
		{ID: "ai", Name: "AI", Unit: "per $1 of model cost, at the providers' published prices", UnitSize: 1,
			Allowance: "0.5", Markup: PassThrough, Tiers: []Tier{
				{Range: "Any amount", Rate: "1.4"},
			}},
	},
	Markups: struct {
		Platform    []Decimal `json:"platform"`
		PassThrough Decimal   `json:"passThrough"`
	}{Platform: []Decimal{"2.5", "2", "1.6"}, PassThrough: "0.4"},
}

// PlanByID is the catalog's plan with this ID.
func PlanByID(id PlanID) (Plan, bool) {
	for _, p := range Catalog.Plans {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

// MeterByID is the catalog's meter with this ID.
func MeterByID(id string) (Meter, bool) {
	for _, m := range Catalog.Meters {
		if m.ID == id {
			return m, true
		}
	}
	return Meter{}, false
}
