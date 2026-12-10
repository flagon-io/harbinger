package entitlements

// Grant is what an installation's operators may give a workspace without payment: a plan's capacity, or no limits at
// all. Set only by an operator (harbinger complimentary), never by the workspace, and recorded in its security log.
type Grant string

const (
	// GrantNone is no grant: the workspace's own plan applies.
	GrantNone Grant = ""
	// GrantPayAsYouGo is Pay as you go's capacity, never billed.
	GrantPayAsYouGo Grant = "pay_as_you_go"
	// GrantUnlimited is no limits at all, as an installation without billing gives every workspace.
	GrantUnlimited Grant = "unlimited"
)

// Status is where a workspace's plan stands with the payment provider.
type Status string

const (
	// Active is in force: Free, or Pay as you go with a payment method on file.
	Active Status = "active"
	// Pending is Pay as you go chosen, its payment method not yet on file: Waiting's entitlements, just enough to add
	// one, and nothing billed, until it is.
	Pending Status = "pending"
)

// Entitlements are what a workspace may do, and how much. The zero value is unlimited.
type Entitlements struct {
	// Limits are its caps by the catalog's limit ID; absent or nil is no limit.
	Limits map[string]*int64
	// Allowances are each meter's monthly allowance by its ID, as a decimal; absent is no allowance to stop at.
	Allowances map[string]Decimal
	// PastAllowance is what happens past an allowance: unlimited, pause or bill.
	PastAllowance PastAllowance
	// AIDefaultModelRole is the model role metered AI work runs on where the workspace's owners haven't chosen one:
	// the plan's (Plan.AIDefaultModelRole), never decided by checking which plan it is.
	AIDefaultModelRole string
}

// UnlimitedAIDefaultModelRole is the default model role where nothing is billed: an installation that doesn't bill,
// or a complimentary unlimited workspace.
const UnlimitedAIDefaultModelRole = "standard"

// None is the unlimited entitlements: what every workspace has where the installation doesn't bill (BILLING_PROVIDER
// none), and a complimentary unlimited one has anywhere. Nothing is ever capped or paused.
func None() Entitlements {
	return Entitlements{PastAllowance: Unlimited, AIDefaultModelRole: UnlimitedAIDefaultModelRole}
}

// ForPlan is a plan's entitlements, from the catalog.
func ForPlan(id PlanID) Entitlements {
	plan, ok := PlanByID(id)
	if !ok {
		plan, _ = PlanByID(Free) // an unknown plan has the least, never the most
		id = Free
	}
	e := Entitlements{Limits: map[string]*int64{}, Allowances: map[string]Decimal{},
		PastAllowance: plan.PastAllowance, AIDefaultModelRole: plan.AIDefaultModelRole}
	for _, l := range Catalog.Limits {
		e.Limits[l.ID] = l.Plans[id]
	}
	for _, m := range Catalog.Meters {
		e.Allowances[m.ID] = m.Allowance
	}
	return e
}

// Waiting is a pending workspace's entitlements: enough for its owner to open it and add a payment method, and no
// more. Its owner alone, no automations, no allowance of any meter (nothing metered runs, and nothing is billed), and
// Free's rate limit. Never a way to Free's capacity around Free's one per owner.
func Waiting() Entitlements {
	e := ForPlan(Free)
	e.Limits["members"] = new(int64(1))
	e.Limits["automations_at_once"] = new(int64(0))
	for id := range e.Allowances {
		e.Allowances[id] = "0"
	}
	return e
}

// Workspace is what decides a workspace's entitlements.
type Workspace struct {
	// Billing says whether the installation bills its workspaces at all.
	Billing bool
	Plan    PlanID
	Status  Status
	Grant   Grant
}

// For is a workspace's entitlements, the one place they're decided:
//
//   - an installation without billing: unlimited, whatever is stored;
//   - an operator's grant: unlimited, or Pay as you go's capacity, never billed;
//   - Pay as you go with its payment method on file: Pay as you go's;
//   - Pay as you go still pending: Waiting's, enough to add the payment method and no more;
//   - anything else (Free, or a plan it doesn't know): Free's.
func For(w Workspace) Entitlements {
	switch {
	case !w.Billing || w.Grant == GrantUnlimited:
		return None()
	case w.Grant == GrantPayAsYouGo:
		e := ForPlan(PayAsYouGo)
		e.PastAllowance = Unlimited
		return e
	case w.Plan == PayAsYouGo && w.Status == Active:
		return ForPlan(PayAsYouGo)
	case w.Plan == PayAsYouGo && w.Status == Pending:
		return Waiting()
	default:
		return ForPlan(Free)
	}
}

// Limit is the cap on id, and whether there is one.
func (e Entitlements) Limit(id string) (int64, bool) {
	if v := e.Limits[id]; v != nil {
		return *v, true
	}
	return 0, false
}

// Allows says whether having n of id is within its cap: adding one more where n would be the count after it. A
// workspace already over a cap (one moved to Free, an installation that began billing) keeps what it has; only adding
// is refused.
func (e Entitlements) Allows(id string, n int64) bool {
	limit, ok := e.Limit(id)
	return !ok || n <= limit
}
