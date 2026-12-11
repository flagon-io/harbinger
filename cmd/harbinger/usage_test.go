package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"

	"github.com/flagon-io/harbinger/services/billing"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// The tests here run the usage ledger and a workspace's month as the API does, against real Postgres, with two
// workspaces: one's usage never reaches the other's month.

// month is w's month so far, by token: the answer's status and the month.
func (a *platformAPI) month(token string, w seed.Workspace) (int, billing.Month) {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID.String()+"/billing-periods/current", "")
	var m billing.Month
	if rec.Code == http.StatusOK {
		decodeJSON(a.t, rec, &m)
	}
	return rec.Code, m
}

func meterOf(m billing.Month, id string) billing.MeterMonth {
	for _, meter := range m.Meters {
		if meter.Meter == id {
			return meter
		}
	}
	return billing.MeterMonth{}
}

// The same identifier twice counts once, through the client as any recorder sends it; another workspace's usage, by
// the same identifier, is its own. A meter the catalog doesn't have, or a quantity that isn't one, is refused.
func TestUsageLedgerIsIdempotent(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	now := time.Now()
	send := func(w seed.Workspace, meter, quantity, key string) error {
		return a.p.billingClient.Record(t.Context(), billingclient.UsageEvent{Workspace: w.ID, Meter: meter,
			Quantity: quantity, Key: key, At: now})
	}
	for range 3 {
		if err := send(acme, "email", "11000", "batch-1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := send(acme, "email", "0.5", "batch-2"); err != nil {
		t.Fatal(err)
	}
	if err := send(globex, "email", "7", "batch-1"); err != nil {
		t.Fatal(err)
	}
	counted, err := a.p.billing.Record(t.Context(), acme.ID.UUID(), "email", "11000", nil, "batch-1", now)
	if err != nil || counted {
		t.Errorf("the same identifier again: counted %v, %v; want not counted", counted, err)
	}
	for _, bad := range [][2]string{{"seats", "1"}, {"email", "-1"}, {"email", "1e3"}, {"email", "lots"}} {
		if err := send(acme, bad[0], bad[1], "bad"); err == nil {
			t.Errorf("recording %s %q: no error", bad[0], bad[1])
		}
	}

	code, m := a.month(ps["Alice"].Token, acme)
	if code != http.StatusOK || meterOf(m, "email").Used != 11000.5 {
		t.Fatalf("Acme's month: %d %+v", code, meterOf(m, "email"))
	}
	if _, m := a.month(ps["Bob"].Token, globex); meterOf(m, "email").Used != 7 {
		t.Errorf("Globex's month: %+v, want its own 7", meterOf(m, "email"))
	}
	// Last month's usage is last month's.
	if _, err := a.p.billing.Record(t.Context(), acme.ID.UUID(), "email", "500", nil, "old",
		now.AddDate(0, -1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, m := a.month(ps["Alice"].Token, acme); meterOf(m, "email").Used != 11000.5 {
		t.Errorf("Acme's month after last month's usage: %+v", meterOf(m, "email"))
	}
	// Deleting a workspace forgets its ledger.
	if err := a.p.billing.Forget(t.Context(), acme.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	if u, _, err := a.p.billing.Usage(t.Context(), acme.ID.UUID(), now.AddDate(-1, 0, 0), now.AddDate(0, 1, 0)); err != nil ||
		len(u) != 0 {
		t.Errorf("a forgotten workspace's usage: %v %v", u, err)
	}
}

// The edge counts a request in a workspace by a token, once, against that workspace alone; the app's own requests,
// a person's session, aren't counted.
func TestRequestsAreMetered(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	code, made := a.makeToken(ps["Alice"].Token, acme, "Sync", "members:read")
	if code != http.StatusCreated {
		t.Fatalf("making a token: %d", code)
	}
	for range 4 {
		members(t, a, made.Token, acme)
	}
	members(t, a, ps["Alice"].Token, acme) // a session: not counted
	members(t, a, ps["Bob"].Token, globex)
	if err := a.p.usage.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, m := a.month(ps["Alice"].Token, acme); meterOf(m, "requests").Used != 4 || !meterOf(m, "requests").Counted {
		t.Errorf("Acme's requests: %+v, want 4 counted", meterOf(m, "requests"))
	}
	if _, m := a.month(ps["Bob"].Token, globex); meterOf(m, "requests").Used != 0 {
		t.Errorf("Globex's requests: %+v, want none", meterOf(m, "requests"))
	}
}

// The month is its owners': a member is 403, someone outside it 404. Where the installation doesn't bill, it says so,
// and is what the month would cost: Free's three members checked as inviting checks them, every meter there, those
// not counted yet reading zero.
func TestMonthWithBillingOff(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleMember}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	if code, _ := a.month(ps["Carol"].Token, acme); code != http.StatusForbidden {
		t.Errorf("a member: %d, want 403", code)
	}
	if code, _ := a.month(ps["Bob"].Token, acme); code != http.StatusNotFound {
		t.Errorf("someone outside it: %d, want 404", code)
	}
	code, m := a.month(ps["Alice"].Token, acme)
	if code != http.StatusOK || m.Billing != "off" || m.Plan.ID != "free" || len(m.Meters) == 0 {
		t.Fatalf("Acme's month: %d %+v", code, m)
	}
	for _, meter := range m.Meters {
		if !meter.Counted && (meter.Used != 0 || !strings.HasPrefix(meter.Note, "Not counted yet")) {
			t.Errorf("a meter not counted yet: %+v", meter)
		}
	}
	for _, l := range m.Free.Limits {
		if l.ID == "members" && (l.Used == nil || *l.Used != 3 || l.Room == nil || *l.Room) {
			t.Errorf("Acme's members on Free: %+v; want 3 used, no room", l)
		}
	}
	if p := m.PayAsYouGo.SoFar; p.FeeCents != 2500 || p.TotalCents != 2500 || m.PayAsYouGo.SpendCapUSD == nil {
		t.Errorf("Acme's month on Pay as you go: %+v", m.PayAsYouGo)
	}
}

// With billing on, the same view is the month so far.
func TestMonthWithBillingOn(t *testing.T) {
	t.Parallel()
	a, _ := billed(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	if code, m := a.month(ps["Alice"].Token, acme); code != http.StatusOK || m.Billing != "on" {
		t.Errorf("Acme's month with billing on: %d %+v", code, m)
	}
}

// The operators' preview prints the same month, saying plainly that nothing is charged.
func TestBillingPreviewPrints(t *testing.T) {
	t.Parallel()
	m, err := billing.Rate(tenantsclient.Standing{Plan: "free", Status: "active", Used: map[string]int64{"members": 2}}, map[string]string{"requests": "300000"}, time.Date(2026, 12, 1, 0, 0, 0, 0,
		time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := writeMonth(&out, m); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Billing is off", "Nothing is charged", "requests", "300000", "paused",
		"not counted yet", "$0.30", "total $25.00", "members: 3 / none, using 2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the preview has no %q:\n%s", want, out.String())
		}
	}
	if err := runBilling(t.Context(), func(string) string { return "" }, []string{"preview"}, &out); err == nil {
		t.Error("a preview of no workspace: no error")
	}
}
