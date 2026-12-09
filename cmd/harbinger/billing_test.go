package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/billing"
	"github.com/flagon-io/harbinger/services/tenants"
)

// The tests here run billing and plans as the API does, against real Postgres. The payment provider is the one thing
// stood in for (fakeProvider): it's Stripe's, not ours, and services/billing tests the Stripe provider itself against
// stripe-mock, its signatures with real signed payloads.

// fakeProvider stands in for the payment provider: it keeps customers and defaults, and reads events by their ID from
// what a test queued, believing only the signature "signed".
type fakeProvider struct {
	mu        sync.Mutex
	customers map[string]uuid.UUID
	defaults  map[string]string
	detached  []string
	events    map[string]billing.Event
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{customers: map[string]uuid.UUID{}, defaults: map[string]string{},
		events: map[string]billing.Event{}}
}

func (f *fakeProvider) CreateCustomer(_ context.Context, workspace uuid.UUID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := "cus_" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	f.customers[id] = workspace
	return id, nil
}

func (f *fakeProvider) StartSetup(_ context.Context, customer string, _ uuid.UUID, returnURL string) (string, error) {
	return "https://provider.test/setup/" + customer + "?return=" + returnURL, nil
}

func (f *fakeProvider) UseByDefault(_ context.Context, customer, pm string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.defaults[customer] = pm
	return nil
}

func (f *fakeProvider) Detach(_ context.Context, pm string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detached = append(f.detached, pm)
	return nil
}

func (f *fakeProvider) ParseEvent(_ context.Context, payload []byte, signature string) (billing.Event, error) {
	if signature != "signed" {
		return billing.Event{}, billing.ErrSignature
	}
	var e struct{ ID string }
	if err := json.Unmarshal(payload, &e); err != nil {
		return billing.Event{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ev, ok := f.events[e.ID]
	if !ok {
		return billing.Event{ID: e.ID}, nil
	}
	return ev, nil
}

func (f *fakeProvider) customerOf(workspace uuid.UUID) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, w := range f.customers {
		if w == workspace {
			return id
		}
	}
	return ""
}

// send queues ev as the provider's and delivers it, signed or not: the answer's status.
func (a *platformAPI) send(f *fakeProvider, ev billing.Event, signature string) int {
	a.t.Helper()
	if ev.ID == "" {
		ev.ID = "evt_" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	}
	f.mu.Lock()
	f.events[ev.ID] = ev
	f.mu.Unlock()
	req := httptest.NewRequest(http.MethodPost, "/billing-events",
		strings.NewReader(`{"id":"`+ev.ID+`","type":"setup_intent.succeeded","data":{"object":{}}}`))
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(newClient()), 40000).String()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", signature)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec.Code
}

// billed is the platform with billing on, through f.
func billed(t *testing.T) (*platformAPI, *fakeProvider) {
	t.Helper()
	a := newPlatformAPI(t)
	f := newFakeProvider()
	a.p.tenants.WithBilling(true)
	a.p.billing.WithProvider(f).WithSites(config.Sites{App: "https://app.test"})
	return a, f
}

// create makes a workspace as token, on plan ("" for none said): the answer's status and the workspace.
func (a *platformAPI) create(token, name, plan string) (int, tenants.Workspace) {
	a.t.Helper()
	slug := strings.ToLower(name) + "-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	body := `{"name":"` + name + `","slug":"` + slug + `"`
	if plan != "" {
		body += `,"plan":"` + plan + `"`
	}
	rec := a.do(token, http.MethodPost, "/workspaces", body+"}")
	var w tenants.Workspace
	if rec.Code == http.StatusCreated {
		decodeJSON(a.t, rec, &w)
	}
	return rec.Code, w
}

func asSeed(w tenants.Workspace) seed.Workspace {
	return seed.Workspace{ID: uuid.MustParse(w.ID), Name: w.Name}
}

func (a *platformAPI) entitlementsOf(token string, w tenants.Workspace) tenants.EntitlementsBody {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID+"/entitlements", "")
	var e tenants.EntitlementsBody
	if rec.Code != http.StatusOK {
		a.t.Fatalf("entitlements of %s: %d %s", w.Name, rec.Code, rec.Body)
	}
	decodeJSON(a.t, rec, &e)
	return e
}

func membersLimit(e tenants.EntitlementsBody) (limit string, used int64) {
	for _, l := range e.Limits {
		if l.ID == "members" {
			limit = "none"
			if l.Limit != nil {
				limit = fmt.Sprint(*l.Limit)
			}
			if l.Used != nil {
				used = *l.Used
			}
		}
	}
	return limit, used
}

func (a *platformAPI) plans(token string) []tenants.PlanChoice {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/plans", "")
	var out []tenants.PlanChoice
	if rec.Code != http.StatusOK {
		a.t.Fatalf("plans: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(a.t, rec, &out)
	return out
}

// Without billing, there are no plans: none offered, none shown, none taken, every limit and allowance unlimited,
// and billing's operations aren't there. A self-hosted installation is never capped.
func TestBillingOff(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil, "Bob": nil})
	alice := ps["Alice"].Token
	if got := a.plans(alice); len(got) != 0 {
		t.Errorf("plans without billing: %+v, want []", got)
	}
	if code, _ := a.create(alice, "Acme", "free"); code != http.StatusUnprocessableEntity {
		t.Errorf("asking for a plan without billing: %d, want 422", code)
	}
	code, acme := a.create(alice, "Acme", "")
	_, globex := a.create(alice, "Globex", "")
	if code != http.StatusCreated || acme.Plan != nil || globex.Plan != nil {
		t.Fatalf("workspaces without billing: %d %+v %+v; want no plan shown", code, acme.Plan, globex.Plan)
	}
	rec := a.do(alice, http.MethodGet, "/workspaces/"+acme.ID, "")
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"plan"`) {
		t.Errorf("a workspace without billing: %d %s; want no plan field", rec.Code, rec.Body)
	}
	e := a.entitlementsOf(alice, acme)
	if limit, _ := membersLimit(e); limit != "none" || e.PastAllowance != entitlements.Unlimited {
		t.Errorf("entitlements without billing: members %s, past the allowance %s", limit, e.PastAllowance)
	}
	for _, al := range e.Allowances {
		if al.Monthly != nil {
			t.Errorf("allowance %s without billing: %v, want none", al.Meter, *al.Monthly)
		}
	}
	// Far past Free's three, in two workspaces: nothing is refused.
	for _, w := range []tenants.Workspace{acme, globex} {
		for i := range 4 {
			if code, _ := a.invite(alice, asSeed(w), `{"email":"`+address("p")+`","role":"member"}`); code != 201 {
				t.Errorf("inviting person %d to %s without billing: %d", i+2, w.Name, code)
			}
		}
	}
	for _, path := range []string{"/workspaces/" + acme.ID + "/payment-methods"} {
		if rec := a.do(alice, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s without billing: %d, want 404", path, rec.Code)
		}
	}
	if code := a.send(newFakeProvider(), billing.Event{}, "signed"); code != http.StatusNotFound {
		t.Errorf("an event without billing: %d, want 404", code)
	}
}

// Free is one per person, counted by ownership: the first workspace is on Free, a second starts on Pay as you go,
// pending its payment method, and asking for Free again is refused with the reason. Someone else is unaffected, and
// belonging to someone's Free workspace takes nothing of yours.
func TestFreeIsOnePerOwner(t *testing.T) {
	t.Parallel()
	a, _ := billed(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil, "Bob": nil})
	alice, bob := ps["Alice"].Token, ps["Bob"].Token
	if got := a.plans(alice); len(got) != 2 || !got[0].Available || !got[1].Available ||
		got[0].ID != entitlements.Free || !got[1].NeedsPaymentMethod {
		t.Fatalf("plans before any workspace: %+v", got)
	}
	code, first := a.create(alice, "Acme", "")
	if code != 201 || first.Plan == nil || first.Plan.ID != entitlements.Free || first.Plan.Status != entitlements.Active {
		t.Fatalf("a first workspace: %d %+v", code, first.Plan)
	}
	got := a.plans(alice)
	if got[0].Available || !strings.Contains(got[0].Reason, first.Slug) || !got[1].Available {
		t.Errorf("plans with a Free workspace: %+v; want Free unavailable, naming %s", got, first.Slug)
	}
	if code, _ := a.create(alice, "Again", "free"); code != http.StatusUnprocessableEntity {
		t.Errorf("a second Free workspace: %d, want 422", code)
	}
	code, second := a.create(alice, "Initech", "")
	if code != 201 || second.Plan.ID != entitlements.PayAsYouGo || second.Plan.Status != entitlements.Pending {
		t.Errorf("a second workspace, no plan said: %d %+v; want Pay as you go, pending", code, second.Plan)
	}
	// Bob owns nothing yet: Free is his, though he's invited into Alice's.
	if code, inv := a.invite(alice, asSeed(first), `{"user_id":"`+ps["Bob"].ID.String()+`","role":"member"}`); code != 201 {
		t.Fatalf("inviting Bob: %d", code)
	} else if rec := a.do(bob, http.MethodPost, "/invitations/"+inv.ID+"/acceptances", ""); rec.Code != 201 {
		t.Fatalf("Bob accepting: %d %s", rec.Code, rec.Body)
	}
	if got := a.plans(bob); !got[0].Available {
		t.Errorf("Bob's plans, a member of a Free workspace: %+v; want Free open to him", got)
	}
	if code, w := a.create(bob, "Bobco", "free"); code != 201 || w.Plan.ID != entitlements.Free {
		t.Errorf("Bob's own Free workspace: %d", code)
	}
	// Making Bob an owner of Alice's Free workspace would give him two: refused until one moves.
	if rec := a.do(alice, http.MethodPatch, "/workspaces/"+first.ID+"/members/"+ps["Bob"].ID.String(),
		`{"role":"owner"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("making Bob an owner of a second Free workspace: %d %s, want 422", rec.Code, rec.Body)
	}
}

// The members limit, at its edges, under every kind of entitlements, with two workspaces side by side: three people
// on Free (and Pay as you go still pending), members and open invitations counted together; none on Pay as you go,
// complimentary or without billing. Accepting counts only members. Workspaces never count each other's people.
func TestMembersLimit(t *testing.T) {
	t.Parallel()
	a, f := billed(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil, "Bob": nil})
	alice := ps["Alice"].Token
	_, free := a.create(alice, "Free", "")
	_, pending := a.create(alice, "Pending", "pay_as_you_go")
	_, paying := a.create(alice, "Paying", "pay_as_you_go")
	_, comp := a.create(alice, "Comp", "pay_as_you_go")
	_, unlimited := a.create(alice, "Unlimited", "pay_as_you_go")
	_, bobs := a.create(ps["Bob"].Token, "Bobs", "")
	// Paying's payment method goes on file; Comp and Unlimited are granted by an operator.
	if code := a.startSetup(alice, paying); code != http.StatusCreated {
		t.Fatalf("starting a setup: %d", code)
	}
	if code := a.send(f, billing.Event{Kind: billing.EventSetupCompleted, Workspace: uuid.MustParse(paying.ID),
		Customer: f.customerOf(uuid.MustParse(paying.ID)), PaymentMethod: "pm_paying",
		Card: billing.Card{Brand: "visa", Last4: "4242"}}, "signed"); code != http.StatusNoContent {
		t.Fatalf("the setup's event: %d", code)
	}
	for w, g := range map[tenants.Workspace]entitlements.Grant{comp: entitlements.GrantPayAsYouGo,
		unlimited: entitlements.GrantUnlimited} {
		if _, err := a.p.tenants.SetComplimentary(t.Context(), uuid.MustParse(w.ID), g); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		w     tenants.Workspace
		limit string
	}{{free, "3"}, {pending, "3"}, {paying, "none"}, {comp, "none"}, {unlimited, "none"}} {
		if limit, used := membersLimit(a.entitlementsOf(alice, tc.w)); limit != tc.limit || used != 1 {
			t.Errorf("%s: members limit %s, used %d; want %s, 1", tc.w.Name, limit, used, tc.limit)
		}
		// The owner, then two invitations: three, at the limit.
		for i := range 2 {
			if code, _ := a.invite(alice, asSeed(tc.w), `{"email":"`+address("p")+`","role":"member"}`); code != 201 {
				t.Errorf("%s: invitation %d: %d", tc.w.Name, i+1, code)
			}
		}
		code, _ := a.invite(alice, asSeed(tc.w), `{"email":"`+address("p")+`","role":"member"}`)
		if want := map[bool]int{true: 422, false: 201}[tc.limit == "3"]; code != want {
			t.Errorf("%s: a fourth person: %d, want %d", tc.w.Name, code, want)
		}
	}
	// Bob's workspace, beside them, counts only its own.
	if _, used := membersLimit(a.entitlementsOf(ps["Bob"].Token, bobs)); used != 1 {
		t.Errorf("Bob's workspace counts %d people, want 1", used)
	}
	// Accepting into a full Free workspace: the invitation was counted, so it fits.
	carol := a.seedAccount(t, "Carol", address("carol"))
	_, freeInvs := a.invitations(alice, asSeed(free))
	if code, _ := a.invite(alice, asSeed(free), `{"email":"`+carol.Email+`","role":"member"}`); code != 422 {
		t.Errorf("a fourth invitation to Free: %d, want 422", code)
	}
	if rec := a.do(alice, http.MethodDelete, "/workspaces/"+free.ID+"/invitations/"+freeInvs[0].ID, ""); rec.Code != 204 {
		t.Fatalf("revoking: %d", rec.Code)
	}
	code, inv := a.invite(alice, asSeed(free), `{"email":"`+carol.Email+`","role":"member"}`)
	if code != 201 {
		t.Fatalf("inviting Carol into the room made: %d", code)
	}
	if rec := a.do(carol.Token, http.MethodPost, "/invitations/"+inv.ID+"/acceptances", ""); rec.Code != 201 {
		t.Errorf("Carol accepting into a Free workspace at its limit: %d %s", rec.Code, rec.Body)
	}
}

// Turning billing on finds every workspace on Free, keeping everyone past Free's limit and refusing only more;
// turning it off again lifts every limit. Nothing is deleted either way.
func TestBillingTurnedOnAndOff(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil})
	alice := ps["Alice"].Token
	_, acme := a.create(alice, "Acme", "")
	for range 4 {
		if code, _ := a.invite(alice, asSeed(acme), `{"email":"`+address("p")+`","role":"member"}`); code != 201 {
			t.Fatalf("inviting without billing: %d", code)
		}
	}
	a.p.tenants.WithBilling(true)
	a.p.billing.WithProvider(newFakeProvider()).WithSites(config.Sites{App: "https://app.test"})
	rec := a.do(alice, http.MethodGet, "/workspaces/"+acme.ID, "")
	var w tenants.Workspace
	decodeJSON(t, rec, &w)
	if w.Plan == nil || w.Plan.ID != entitlements.Free {
		t.Errorf("after billing turned on: %+v, want Free", w.Plan)
	}
	if _, invs := a.invitations(alice, asSeed(acme)); len(invs) != 4 {
		t.Errorf("after billing turned on: %d invitations, want all 4 kept", len(invs))
	}
	if limit, used := membersLimit(a.entitlementsOf(alice, acme)); limit != "3" || used != 5 {
		t.Errorf("after billing turned on: limit %s, used %d; want 3, 5: over, and kept", limit, used)
	}
	if code, _ := a.invite(alice, asSeed(acme), `{"email":"`+address("p")+`","role":"member"}`); code != 422 {
		t.Errorf("inviting past Free's limit: %d, want 422", code)
	}
	a.p.tenants.WithBilling(false)
	if code, _ := a.invite(alice, asSeed(acme), `{"email":"`+address("p")+`","role":"member"}`); code != 201 {
		t.Errorf("inviting after billing turned off: %d, want 201", code)
	}
}

func (a *platformAPI) startSetup(token string, w tenants.Workspace) int {
	a.t.Helper()
	return a.do(token, http.MethodPost, "/workspaces/"+w.ID+"/payment-method-setups",
		`{"return_path":"/`+w.Slug+`"}`).Code
}

func (a *platformAPI) planOf(token string, w tenants.Workspace) *tenants.WorkspacePlan {
	a.t.Helper()
	var got tenants.Workspace
	decodeJSON(a.t, a.do(token, http.MethodGet, "/workspaces/"+w.ID, ""), &got)
	return got.Plan
}

// A payment method goes on file only by the provider's signed word, for the customer the workspace has, and moves it
// to Pay as you go; removing it moves it to Free, unless Free isn't open to it, when the card stays. Only owners
// manage it; another workspace's is 404.
func TestPaymentMethods(t *testing.T) {
	t.Parallel()
	a, f := billed(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil, "Bob": nil, "Dan": nil})
	alice, bob := ps["Alice"].Token, ps["Bob"].Token
	_, acme := a.create(alice, "Acme", "pay_as_you_go")
	_, globex := a.create(bob, "Globex", "")
	acmeID := uuid.MustParse(acme.ID)
	code, inv := a.invite(alice, asSeed(acme), `{"user_id":"`+ps["Dan"].ID.String()+`","role":"member"}`)
	if code != 201 || a.do(ps["Dan"].Token, http.MethodPost, "/invitations/"+inv.ID+"/acceptances", "").Code != 201 {
		t.Fatal("Dan joining Acme")
	}

	for name, tc := range map[string]struct {
		token, path string
		want        int
	}{
		"a member":            {ps["Dan"].Token, "/workspaces/" + acme.ID + "/payment-method-setups", 403},
		"another's workspace": {bob, "/workspaces/" + acme.ID + "/payment-method-setups", 404},
	} {
		if rec := a.do(tc.token, http.MethodPost, tc.path, `{"return_path":"/acme"}`); rec.Code != tc.want {
			t.Errorf("%s starting a setup: %d, want %d", name, rec.Code, tc.want)
		}
	}
	for _, bad := range []string{"https://elsewhere.test/", "//elsewhere.test", `/\elsewhere.test`, "acme"} {
		if rec := a.do(alice, http.MethodPost, "/workspaces/"+acme.ID+"/payment-method-setups",
			`{"return_path":"`+strings.ReplaceAll(bad, `\`, `\\`)+`"}`); rec.Code != 422 {
			t.Errorf("returning to %q: %d, want 422", bad, rec.Code)
		}
	}
	rec := a.do(alice, http.MethodPost, "/workspaces/"+acme.ID+"/payment-method-setups", `{"return_path":"/acme?billing=returned"}`)
	var setup struct{ URL string }
	decodeJSON(t, rec, &setup)
	customer := f.customerOf(acmeID)
	if rec.Code != 201 || customer == "" || !strings.HasSuffix(setup.URL, "return=https://app.test/acme?billing=returned") {
		t.Fatalf("starting a setup: %d %s", rec.Code, rec.Body)
	}
	a.startSetup(alice, acme)
	if f.customerOf(acmeID) != customer {
		t.Error("a second setup made another customer")
	}
	if p := a.planOf(alice, acme); p.Status != entitlements.Pending {
		t.Errorf("before the provider's word: %+v, want pending", p)
	}

	onFile := billing.Event{Kind: billing.EventSetupCompleted, Workspace: acmeID, Customer: customer,
		PaymentMethod: "pm_one", Card: billing.Card{Brand: "visa", Last4: "4242"}}
	if code := a.send(f, onFile, "forged"); code != http.StatusBadRequest {
		t.Errorf("an unsigned event: %d, want 400", code)
	}
	// Signed, but naming a customer that isn't Acme's: believed of nothing.
	stray := onFile
	stray.Customer, stray.PaymentMethod = "cus_someone_else", "pm_stray"
	if code := a.send(f, stray, "signed"); code != 204 || a.planOf(alice, acme).Status != entitlements.Pending {
		t.Errorf("an event for another customer: %d, %+v", code, a.planOf(alice, acme))
	}
	for range 2 { // the same event twice leaves things as once
		if code := a.send(f, onFile, "signed"); code != 204 {
			t.Fatalf("the setup's event: %d", code)
		}
	}
	if p := a.planOf(alice, acme); p.ID != entitlements.PayAsYouGo || p.Status != entitlements.Active {
		t.Errorf("after the provider's word: %+v, want Pay as you go, active", p)
	}
	var methods []billing.PaymentMethod
	decodeJSON(t, a.do(alice, http.MethodGet, "/workspaces/"+acme.ID+"/payment-methods", ""), &methods)
	if len(methods) != 1 || methods[0].ID != "pm_one" || methods[0].Last4 != "4242" || f.defaults[customer] != "pm_one" {
		t.Errorf("the method on file: %+v, default %q", methods, f.defaults[customer])
	}
	if rec := a.do(bob, http.MethodGet, "/workspaces/"+acme.ID+"/payment-methods", ""); rec.Code != 404 {
		t.Errorf("Bob listing Acme's: %d, want 404", rec.Code)
	}
	if rec := a.do(bob, http.MethodGet, "/workspaces/"+globex.ID+"/payment-methods", ""); rec.Code != 200 ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("Bob's own, with none: %d %s", rec.Code, rec.Body)
	}
	// A replacement detaches the one before.
	replaced := onFile
	replaced.PaymentMethod, replaced.Card.Last4 = "pm_two", "1881"
	if code := a.send(f, replaced, "signed"); code != 204 || !slices.Contains(f.detached, "pm_one") {
		t.Errorf("a replacement: %d, detached %v", code, f.detached)
	}
	// Alice owns no Free workspace, so removing it moves Acme to Free.
	if rec := a.do(ps["Dan"].Token, http.MethodDelete, "/workspaces/"+acme.ID+"/payment-methods/pm_two", ""); rec.Code != 403 {
		t.Errorf("a member removing it: %d, want 403", rec.Code)
	}
	if rec := a.do(alice, http.MethodDelete, "/workspaces/"+acme.ID+"/payment-methods/pm_two", ""); rec.Code != 204 {
		t.Fatalf("removing it: %d %s", rec.Code, rec.Body)
	}
	if p := a.planOf(alice, acme); p.ID != entitlements.Free || !slices.Contains(f.detached, "pm_two") {
		t.Errorf("after removing it: %+v, detached %v", p, f.detached)
	}
	// Back on file, and a second workspace of Alice's on Free: removing Acme's is refused, and the card stays.
	again := onFile
	again.PaymentMethod = "pm_three"
	if code := a.send(f, again, "signed"); code != 204 {
		t.Fatalf("on file again: %d", code)
	}
	if code, w := a.create(alice, "Second", "free"); code != 201 || w.Plan.ID != entitlements.Free {
		t.Fatalf("Alice's Free workspace: %d", code)
	}
	if rec := a.do(alice, http.MethodDelete, "/workspaces/"+acme.ID+"/payment-methods/pm_three", ""); rec.Code != 422 {
		t.Errorf("removing it with Free taken: %d, want 422", rec.Code)
	}
	if p := a.planOf(alice, acme); p.ID != entitlements.PayAsYouGo || slices.Contains(f.detached, "pm_three") {
		t.Errorf("after a refused removal: %+v, detached %v; want it kept", p, f.detached)
	}
	// Taken off at the provider instead: Free isn't open, so Pay as you go pending, and nothing lost.
	if code := a.send(f, billing.Event{Kind: billing.EventPaymentMethodDetached, Workspace: acmeID, Customer: customer,
		PaymentMethod: "pm_three"}, "signed"); code != 204 {
		t.Fatalf("the detachment's event: %d", code)
	}
	if p := a.planOf(alice, acme); p.ID != entitlements.PayAsYouGo || p.Status != entitlements.Pending {
		t.Errorf("detached at the provider with Free taken: %+v, want Pay as you go, pending", p)
	}
	if got := members(t, a, alice, asSeed(acme)); len(got) != 2 {
		t.Errorf("Acme's members after all that: %d, want both kept", len(got))
	}
	// Every change is in Acme's security log.
	var actions []string
	err := database.InTenant(t.Context(), a.db, acmeID, func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT action FROM securitylog.workspace_events ORDER BY id`)
		if err != nil {
			return err
		}
		actions, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"workspace.payment_method.added", "workspace.payment_method.removed",
		"workspace.plan_changed"} {
		if !slices.Contains(actions, want) {
			t.Errorf("Acme's log: %v, missing %s", actions, want)
		}
	}
}

// An operator's grant wins over the plan, is never the workspace's to set, and is in its log with no person acting.
func TestComplimentary(t *testing.T) {
	t.Parallel()
	a, _ := billed(t)
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil})
	alice := ps["Alice"].Token
	_, acme := a.create(alice, "Acme", "")
	_, globex := a.create(alice, "Globex", "")
	id := uuid.MustParse(acme.ID)
	if _, err := a.p.tenants.SetComplimentary(t.Context(), id, entitlements.GrantUnlimited); err != nil {
		t.Fatal(err)
	}
	if p := a.planOf(alice, acme); p.Complimentary != entitlements.GrantUnlimited {
		t.Errorf("granted: %+v", p)
	}
	if limit, _ := membersLimit(a.entitlementsOf(alice, acme)); limit != "none" {
		t.Errorf("granted unlimited: members limit %s", limit)
	}
	if limit, _ := membersLimit(a.entitlementsOf(alice, globex)); limit != "3" {
		t.Errorf("the workspace beside it: members limit %s, want 3", limit)
	}
	// Complimentary isn't Free: Alice may own a Free workspace beside it.
	if got := a.plans(alice); !got[0].Available {
		t.Errorf("plans beside a complimentary workspace: %+v", got)
	}
	// A merge patch can't set it: the field isn't the workspace's.
	if rec := a.do(alice, http.MethodPatch, "/workspaces/"+acme.ID, `{"complimentary":null}`); rec.Code != 422 {
		t.Errorf("patching it: %d, want 422", rec.Code)
	}
	if _, err := a.p.tenants.SetComplimentary(t.Context(), id, entitlements.GrantNone); err != nil {
		t.Fatal(err)
	}
	var actors []*uuid.UUID
	err := database.InTenant(t.Context(), a.db, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT actor_user_id FROM securitylog.workspace_events
			WHERE action LIKE 'workspace.complimentary_%' ORDER BY id`)
		if err != nil {
			return err
		}
		actors, err = pgx.CollectRows(rows, pgx.RowTo[*uuid.UUID])
		return err
	})
	if err != nil || len(actors) != 2 || actors[0] != nil {
		t.Errorf("the log of the grant: %v (%v), want two entries, no person acting", actors, err)
	}
	if _, err := a.p.tenants.SetComplimentary(t.Context(), uuid.NewV7(), entitlements.GrantUnlimited); err == nil {
		t.Error("granting a workspace that isn't there: no error")
	}
}
