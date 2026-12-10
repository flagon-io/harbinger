package tenants

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// WithBilling says whether the installation bills its workspaces (BILLING_PROVIDER isn't none). Without it, which is
// how the service starts, every workspace has the unlimited entitlements, no plan is offered or shown, and nothing is
// capped: what a self-hosted installation gets.
func (s *Service) WithBilling(on bool) *Service {
	s.billing = on
	return s
}

// WithPayments is the service telling billing, through its client, when a workspace is deleted.
func (s *Service) WithPayments(c *billingclient.Client) *Service {
	s.payments = c
	return s
}

// entitlementsOf is a workspace's entitlements: the one place the service decides them.
func (s *Service) entitlementsOf(w store.TenantsWorkspace) entitlements.Entitlements {
	return entitlements.For(s.standing(w.Plan, w.PlanStatus, w.Complimentary))
}

func (s *Service) standing(plan, status string, complimentary *string) entitlements.Workspace {
	w := entitlements.Workspace{Billing: s.billing, Plan: entitlements.PlanID(plan),
		Status: entitlements.Status(status)}
	if complimentary != nil {
		w.Grant = entitlements.Grant(*complimentary)
	}
	return w
}

// WorkspacePlan is a workspace's plan, as the API shows it where the installation bills.
type WorkspacePlan struct {
	ID     entitlements.PlanID `json:"id" enum:"free,pay_as_you_go" doc:"The plan: free, or pay_as_you_go." example:"pay_as_you_go"`
	Status entitlements.Status `json:"status" enum:"active,pending" doc:"Where it stands: active, or pending, Pay as you go chosen and its payment method not yet on file. A pending workspace has just enough to add one: its owner alone, and nothing metered." example:"active"`
	// Complimentary is an operator's grant, which wins over the plan.
	Complimentary entitlements.Grant `json:"complimentary,omitempty" required:"false" enum:"pay_as_you_go,unlimited" doc:"Capacity the installation's operators granted it without payment, over its plan: pay_as_you_go, or unlimited. Absent when there's none." example:"unlimited"`
}

// planOf is a workspace's plan as the API shows it: nil where the installation doesn't bill, so no plan is shown.
func (s *Service) planOf(plan, status string, complimentary *string) *WorkspacePlan {
	if !s.billing {
		return nil
	}
	p := &WorkspacePlan{ID: entitlements.PlanID(plan), Status: entitlements.Status(status)}
	if complimentary != nil {
		p.Complimentary = entitlements.Grant(*complimentary)
	}
	return p
}

func (s *Service) registerPlans(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-plans", Security: auth.User(scope.WorkspacesWrite),
		Method: http.MethodGet, Path: "/plans", Tags: tags,
		Summary: "List the plans for a new workspace",
		Description: "The plans the caller may choose from for a workspace they create (`plan` on " +
			"`POST /workspaces`), each with whether it's open to them, and why not. Free is one per person, counted by " +
			"the workspaces they own on it, never those they belong to. Where the installation doesn't bill, there are " +
			"none: `[]`, and every workspace is unlimited. A page at a time: `limit` of them (25 unless it says, 100 " +
			"at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
		Extensions: httpapi.Tool(),
	}, s.listPlans)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-entitlements", Security: auth.User(scope.WorkspacesRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/entitlements", Tags: tags,
		Summary: "Get a workspace's entitlements",
		Description: "What the workspace may do, and how much: each limit, with how much of it is used where it's " +
			"counted, each meter's monthly allowance, and what happens past an allowance (`unlimited`, `pause` or " +
			"`bill`). Every check the API makes asks these. Where the installation doesn't bill, every limit and " +
			"allowance is null: unlimited. A workspace over a limit keeps what it has; only adding more is refused.",
		Extensions: httpapi.Tool(),
	}, s.getEntitlements)
}

// PlanChoice is a plan as a new workspace's creator may choose it.
type PlanChoice struct {
	ID        entitlements.PlanID `json:"id" enum:"free,pay_as_you_go" doc:"The plan." example:"free"`
	Available bool                `json:"available" doc:"Whether the caller may choose it." example:"false"`
	Reason    string              `json:"reason,omitempty" required:"false" doc:"Why not, when it isn't available." example:"You own a Free workspace already: acme."`
	// NeedsPaymentMethod says choosing it sends its creator to add one.
	NeedsPaymentMethod bool `json:"needs_payment_method" doc:"Whether it needs a payment method on file: a workspace made on it is pending until one is." example:"false"`
}

type listPlansInput struct{ httpapi.Page }

type listPlansOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []PlanChoice `nullable:"false"`
}

func (s *Service) listPlans(ctx context.Context, in *listPlansInput) (*listPlansOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var after string
	more, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	out := []PlanChoice{}
	if !s.billing {
		return &listPlansOutput{Body: out}, nil
	}
	var owned []string
	err = database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		owned, err = store.New(tx).OwnedFreeWorkspaces(ctx, store.OwnedFreeWorkspacesParams{UserID: user,
			OtherThan: uuid.Nil()})
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, p := range entitlements.Catalog.Plans {
		if more && string(p.ID) <= after {
			continue
		}
		c := PlanChoice{ID: p.ID, Available: true, NeedsPaymentMethod: p.NeedsCard}
		if p.ID == entitlements.Free && len(owned) > 0 {
			c.Available, c.Reason = false, freeTakenReason(owned[0])
		}
		out = append(out, c)
	}
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(c PlanChoice) any { return string(c.ID) })
	if err != nil {
		return nil, err
	}
	return &listPlansOutput{Link: link, Body: out}, nil
}

func freeTakenReason(slug string) string {
	return "You own a Free workspace already: " + slug + ". A person can own one."
}

// errFreeTaken refuses Free where someone owns one already.
var errFreeTaken = errors.New("tenants: an owner has a Free workspace already")

// LimitValue is one of a workspace's limits.
type LimitValue struct {
	ID    string `json:"id" doc:"The limit: members, requests_per_second, automations_at_once, audit_history_days, backup_days or point_in_time_days." example:"members"`
	Limit *int64 `json:"limit" nullable:"true" doc:"Its cap, or null: none." example:"3"`
	Used  *int64 `json:"used,omitempty" required:"false" doc:"How much of it is in use, where it's counted: for members, the members and the invitations still open." example:"2"`
}

// AllowanceValue is one meter's monthly allowance.
type AllowanceValue struct {
	Meter   string   `json:"meter" doc:"The meter: requests, records, storage, runs, audit, email or ai." example:"records"`
	Monthly *float64 `json:"monthly" nullable:"true" doc:"How much each month, in the meter's own measure (records, GB, requests, US dollars of model cost), or null: no allowance to stop at." example:"25000"`
}

// EntitlementsBody is a workspace's entitlements, as the API shows them.
type EntitlementsBody struct {
	PastAllowance entitlements.PastAllowance `json:"past_allowance" enum:"unlimited,pause,bill" doc:"What happens past an allowance: unlimited, neither paused nor billed; pause, until the month turns over; bill, at the printed rates within the spend cap." example:"pause"`
	Limits        []LimitValue               `json:"limits" nullable:"false" doc:"Each limit."`
	Allowances    []AllowanceValue           `json:"allowances" nullable:"false" doc:"Each meter's allowance."`
	Apps          []string                   `json:"apps" nullable:"false" doc:"The apps it has on, by slug: every foundation app, which every workspace has, and its active installations. What an app's pages and operations ask, as apps' client answers. Harbinger's own apps cost nothing to have: this is never a plan's." example:"[\"contacts\",\"pipeline\"]"`
}

type entitlementsOutput struct{ Body EntitlementsBody }

func (s *Service) getEntitlements(ctx context.Context, _ *workspaceInput) (*entitlementsOutput, error) {
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !inWorkspace {
		return nil, errSignIn
	}
	var w store.TenantsWorkspace
	var count store.HeadcountRow
	err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if w, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		count, err = q.Headcount(ctx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	e := s.entitlementsOf(w)
	body := EntitlementsBody{PastAllowance: e.PastAllowance, Limits: []LimitValue{}, Allowances: []AllowanceValue{},
		Apps: []string{}}
	if s.apps == nil {
		return nil, errors.New("tenants: no apps client to ask which apps are on (WithApps)")
	}
	if body.Apps, err = s.apps.InstalledApps(ctx, m.Workspace); err != nil {
		return nil, err
	}
	for _, l := range entitlements.Catalog.Limits {
		v := LimitValue{ID: l.ID}
		if n, ok := e.Limit(l.ID); ok {
			v.Limit = &n
		}
		if used, ok := limitsUsed(count)[l.ID]; ok {
			v.Used = &used
		}
		body.Limits = append(body.Limits, v)
	}
	for _, meter := range entitlements.Catalog.Meters {
		v := AllowanceValue{Meter: meter.ID}
		if raw, ok := e.Allowances[meter.ID]; ok {
			if f, err := strconv.ParseFloat(string(raw), 64); err == nil {
				v.Monthly = &f
			}
		}
		body.Allowances = append(body.Allowances, v)
	}
	return &entitlementsOutput{Body: body}, nil
}

// newPlan is the plan a new workspace starts on, from what its creator asked: nothing, where the installation doesn't
// bill (where asking for one is 422); otherwise what they chose, or, choosing nothing, Free if it's open to them and
// Pay as you go if not. Pay as you go starts pending, until its payment method is on file. The Free check is made in
// the creating transaction (claimFree), under the owner's lock.
func (s *Service) newPlan(asked string) (entitlements.PlanID, entitlements.Status, error) {
	switch {
	case !s.billing && asked != "":
		return "", "", invalid("body.plan", "isn't offered: this installation has no plans, and every workspace is "+
			"unlimited")
	case !s.billing, asked == string(entitlements.Free), asked == "":
		return entitlements.Free, entitlements.Active, nil
	default:
		return entitlements.PayAsYouGo, entitlements.Pending, nil
	}
}

// claimFree checks, in tx and under the person's lock, that they may own one more workspace on Free: none other they
// own is. The slug of the one they own, when they do.
func claimFree(ctx context.Context, q *store.Queries, user, workspace uuid.UUID) (string, error) {
	if err := q.ActAsUser(ctx, user); err != nil {
		return "", err
	}
	if err := q.LockOwnerPlans(ctx, user); err != nil {
		return "", err
	}
	owned, err := q.OwnedFreeWorkspaces(ctx, store.OwnedFreeWorkspacesParams{UserID: user, OtherThan: workspace})
	if err != nil || len(owned) == 0 {
		return "", err
	}
	return owned[0], nil
}

// onFree says whether a workspace counts as one on Free toward its owners' one: where the installation bills, on
// Free, with no operator's grant.
func (s *Service) onFree(w store.TenantsWorkspace) bool {
	return s.billing && w.Plan == string(entitlements.Free) && w.Complimentary == nil
}

// waiting says whether a workspace is waiting for its payment method, with only Waiting's entitlements: where the
// installation bills, Pay as you go pending, with no operator's grant.
func (s *Service) waiting(w store.TenantsWorkspace) bool {
	return s.billing && w.PlanStatus == string(entitlements.Pending) && w.Complimentary == nil
}

// checkNewOwner refuses making someone an owner of a workspace on Free when they own one on Free already: one of the
// two moves to Pay as you go first. In the members' transaction, last before the change.
func (s *Service) checkNewOwner(ctx context.Context, q *store.Queries, w store.TenantsWorkspace, user uuid.UUID) error {
	if !s.onFree(w) {
		return nil
	}
	slug, err := claimFree(ctx, q, user, w.ID)
	if err != nil || slug == "" {
		return err
	}
	return huma.Error422UnprocessableEntity("They own a Free workspace already, and a person can own one: move this " +
		"workspace or theirs to Pay as you go first.")
}

// limitsUsed is how much of each limit a workspace uses, by the catalog's limit ID, where that's counted: members,
// its members and its open invitations together, as inviting checks them (checkHeadcount). The entitlements operation
// shows it, and billing's month asks for it (the standings endpoint), so both say what the check would.
func limitsUsed(n store.HeadcountRow) map[string]int64 {
	return map[string]int64{"members": n.Members + n.Invitations}
}

// checkHeadcount refuses one more person, a member or an invitation, past the workspace's members limit: members and
// open invitations together, plus adding. A workspace over it keeps everyone; only adding is refused.
func (s *Service) checkHeadcount(ctx context.Context, q *store.Queries, w store.TenantsWorkspace,
	countInvitations bool) error {
	e := s.entitlementsOf(w)
	limit, capped := e.Limit("members")
	if !capped {
		return nil
	}
	n, err := q.Headcount(ctx)
	if err != nil {
		return err
	}
	used := n.Members
	if countInvitations {
		used = limitsUsed(n)["members"]
	}
	if e.Allows("members", used+1) {
		return nil
	}
	if s.waiting(w) {
		return huma.Error422UnprocessableEntity("This workspace is waiting for a payment method: its owners can add " +
			"one in its billing settings to start it, and then invite people.")
	}
	return huma.Error422UnprocessableEntity(fmt.Sprintf("This workspace has room for %d members, open invitations "+
		"included, and it's full. Its owners can add a payment method in its billing settings for unlimited "+
		"members.", limit))
}

// MovePlan moves a workspace's plan, or where it stands: the billing service's, through the internal endpoint, when a
// payment method goes on file or comes off. Moving to Free checks each owner may own one more on Free; when one owns
// one already, it's errFreeTaken, unless orPending, when it moves to Pay as you go pending instead: no card, so just
// enough to add one, and nothing lost. by is who asked, or nil for the provider's word. The workspace as it is after.
func (s *Service) MovePlan(ctx context.Context, workspace uuid.UUID, plan entitlements.PlanID,
	status entitlements.Status, orPending bool, by uuid.UUID) (store.TenantsWorkspace, error) {
	if _, ok := entitlements.PlanByID(plan); !ok || (status != entitlements.Active && status != entitlements.Pending) ||
		(status == entitlements.Pending && plan != entitlements.PayAsYouGo) {
		return store.TenantsWorkspace{}, fmt.Errorf("tenants: no plan %q, %q", plan, status)
	}
	var after store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		before, err := q.CurrentWorkspace(ctx)
		if err != nil {
			return err
		}
		if plan == entitlements.Free && before.Complimentary == nil {
			open, err := freeOpenToOwners(ctx, q, workspace)
			if err != nil {
				return err
			}
			if !open && !orPending {
				return errFreeTaken
			}
			if !open {
				plan, status = entitlements.PayAsYouGo, entitlements.Pending
			}
		}
		after, err = q.SetPlan(ctx, store.SetPlanParams{Plan: string(plan), PlanStatus: string(status)})
		if err != nil || (after.Plan == before.Plan && after.PlanStatus == before.PlanStatus) {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.PlanChanged, User: by})
	})
	return after, err
}

// freeOpenToOwners says whether every owner of the transaction's workspace may own it on Free: none owns another on
// Free. Under the members' lock (the caller's) and each owner's (claimFree's), so two moves at once can't both pass.
func freeOpenToOwners(ctx context.Context, q *store.Queries, workspace uuid.UUID) (bool, error) {
	owners, err := q.Owners(ctx)
	if err != nil {
		return false, err
	}
	for _, owner := range owners {
		slug, err := claimFree(ctx, q, owner, workspace)
		if err != nil || slug != "" {
			return false, err
		}
	}
	return true, nil
}

// SetComplimentary grants a workspace capacity without payment, or takes it back (entitlements.GrantNone): an
// installation's operator's, from the command line (harbinger complimentary), never the workspace's own. Recorded in
// its security log with no person as the actor. Taking a grant back from a workspace on Free makes it count toward
// its owners' one again: where one of them owns another on Free already, it moves to Pay as you go pending instead,
// as MovePlan does, so no one is left owning two. The workspace as it is after.
func (s *Service) SetComplimentary(ctx context.Context, workspace uuid.UUID, g entitlements.Grant) (
	store.TenantsWorkspace, error) {
	if g != entitlements.GrantNone && g != entitlements.GrantPayAsYouGo && g != entitlements.GrantUnlimited {
		return store.TenantsWorkspace{}, fmt.Errorf("no grant %q: pay_as_you_go, unlimited or none", g)
	}
	var value *string
	action := securitylog.ComplimentaryRemoved
	if g != entitlements.GrantNone {
		v := string(g)
		value, action = &v, securitylog.ComplimentaryGranted
	}
	var after store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		before, err := q.CurrentWorkspace(ctx)
		if err != nil {
			return err
		}
		if after, err = q.SetComplimentary(ctx, value); err != nil {
			return err
		}
		if err := record(ctx, tx, workspace, securitylog.Event{Action: action,
			Subjects: map[string]uuid.UUID{"workspace_id": workspace}}); err != nil {
			return err
		}
		if value != nil || before.Complimentary == nil || before.Plan != string(entitlements.Free) {
			return nil
		}
		open, err := freeOpenToOwners(ctx, q, workspace)
		if err != nil || open {
			return err
		}
		if after, err = q.SetPlan(ctx, store.SetPlanParams{Plan: string(entitlements.PayAsYouGo),
			PlanStatus: string(entitlements.Pending)}); err != nil {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.PlanChanged})
	})
	return after, err
}
