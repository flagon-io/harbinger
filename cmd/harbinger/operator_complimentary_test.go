package main

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// digestConfirmations stands in for an operator's key: a confirmation is good when it's the hex of the action's
// digest, so it's bound to the method, path and body as a signature is.
type digestConfirmations struct{}

func (digestConfirmations) Confirm(_ context.Context, _ auth.Principal, header string, digest []byte) error {
	if header != hex.EncodeToString(digest) {
		return auth.ErrUnconfirmed
	}
	return nil
}

// confirmed sends an operator's action with its confirmation (digestConfirmations).
func (a *platformAPI) confirmed(token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	digest, err := auth.ConfirmationDigest(method, path, []byte(body))
	if err != nil {
		a.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(a.client), 40000).String()
	req.Header.Set("Content-Type", "application/json")
	if method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/merge-patch+json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.ConfirmationHeader, hex.EncodeToString(digest))
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

// operatorActions counts the operator log's entries of action naming the workspace.
func (a *platformAPI) operatorActions(t *testing.T, action string, workspace uuid.UUID) int {
	t.Helper()
	var n int
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events
			WHERE action = $1 AND subjects->>'workspace_id' = $2`, action, workspace.String()).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Billing operators grant a workspace capacity without payment, with a reason and an end, change its end and end it,
// each confirmed; support can't. The grant is the workspace's alone, its owners see its kind and end but never why,
// billing's preview and standing read it, and it lapses by the clock at its end, its job then ending it once however
// often it runs.
func TestOperatorsGrantComplimentary(t *testing.T) {
	t.Parallel()
	a, _ := billed(t)
	a.withOperators()
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil, "Bob": nil})
	alice, bob := ps["Alice"].Token, ps["Bob"].Token
	_, acme := a.create(alice, "Acme", "")
	_, globex := a.create(bob, "Globex", "")
	operator := uuid.NewV7()
	billingOp, support := "hbo_test_billing_"+operator.String(), "hbo_test_support_"+operator.String()
	grants := "/operator/workspaces/" + acme.ID.String() + "/complimentary-grants"
	ends := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	body := `{"kind":"unlimited","reason":"Design partner","ends_at":"` + ends.Format(time.RFC3339) + `"}`

	if rec := a.confirmed(support, http.MethodPost, grants, body); rec.Code != http.StatusForbidden {
		t.Errorf("support granting: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(billingOp, http.MethodPost, grants, body); rec.Code == http.StatusCreated {
		t.Error("granting unconfirmed: 201")
	}
	if rec := a.confirmed(billingOp, http.MethodPost, grants,
		`{"kind":"unlimited","reason":"Late","ends_at":"2020-01-01T00:00:00Z"}`); rec.Code != 422 {
		t.Errorf("granting with an end that's passed: %d, want 422", rec.Code)
	}
	rec := a.confirmed(billingOp, http.MethodPost, grants, body)
	var g tenants.ComplimentaryGrant
	decodeJSON(t, rec, &g)
	if rec.Code != http.StatusCreated || g.Kind != entitlements.GrantUnlimited || g.Reason != "Design partner" ||
		g.EndsAt == nil || !g.EndsAt.Equal(ends) || !g.Standing || g.GrantedByID == nil || g.GrantedByID.UUID() != operator {
		t.Fatalf("granting: %d %s", rec.Code, rec.Body)
	}

	// Its owners see what and until when; never why.
	if p := a.planOf(alice, acme); p.Complimentary != entitlements.GrantUnlimited || p.ComplimentaryEndsAt == nil ||
		!p.ComplimentaryEndsAt.Equal(ends) {
		t.Errorf("acme's plan: %+v", p)
	}
	if p := a.planOf(bob, globex); p.Complimentary != "" {
		t.Errorf("globex's plan, beside it: %+v", p)
	}
	_, m := a.month(alice, asSeed(acme))
	if m.Plan.Complimentary != entitlements.GrantUnlimited || m.Plan.ComplimentaryEndsAt == nil ||
		!m.Plan.ComplimentaryEndsAt.Equal(ends) {
		t.Errorf("acme's month: %+v", m.Plan)
	}
	if rec := a.do(alice, http.MethodGet, "/workspaces/"+acme.ID.String()+"/billing-periods/current", ""); strings.Contains(rec.Body.String(), "Design partner") {
		t.Error("the reason, in the owners' month")
	}
	// Billing's standing has the reason, for operators.
	st, err := a.p.tenantsClient.Standing(t.Context(), acme.ID.UUID())
	if err != nil || st.Complimentary != "unlimited" || st.ComplimentaryReason != "Design partner" ||
		st.ComplimentaryEndsAt == nil || !st.ComplimentaryEndsAt.Equal(ends) {
		t.Errorf("acme's standing: %+v (%v)", st, err)
	}
	if st, err := a.p.tenantsClient.Standing(t.Context(), globex.ID.UUID()); err != nil || st.Complimentary != "" ||
		st.ComplimentaryEndsAt != nil {
		t.Errorf("globex's standing: %+v (%v)", st, err)
	}

	// Another workspace's grant is 404 from it; globex's list is empty.
	other := "/operator/workspaces/" + globex.ID.String() + "/complimentary-grants"
	if rec := a.confirmed(billingOp, http.MethodPatch, other+"/"+g.ID.String(), `{"ends_at":null,"reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("changing acme's grant through globex: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(billingOp, http.MethodGet, other, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("globex's grants: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(support, http.MethodGet, grants, ""); rec.Code != http.StatusForbidden {
		t.Errorf("support listing grants: %d", rec.Code)
	}

	// No end, then a new grant replacing it: the first is kept, ended.
	rec = a.confirmed(billingOp, http.MethodPatch, grants+"/"+g.ID.String(), `{"ends_at":null,"reason":"Extended"}`)
	var changed tenants.ComplimentaryGrant
	decodeJSON(t, rec, &changed)
	if rec.Code != http.StatusOK || changed.EndsAt != nil || !changed.Standing {
		t.Errorf("taking its end away: %d %s", rec.Code, rec.Body)
	}
	if p := a.planOf(alice, acme); p.ComplimentaryEndsAt != nil {
		t.Errorf("acme's plan without an end: %+v", p)
	}
	rec = a.confirmed(billingOp, http.MethodPost, grants, `{"kind":"pay_as_you_go","reason":"Scaled back"}`)
	var second tenants.ComplimentaryGrant
	decodeJSON(t, rec, &second)
	if rec.Code != http.StatusCreated {
		t.Fatalf("granting again: %d %s", rec.Code, rec.Body)
	}
	var list []tenants.ComplimentaryGrant
	decodeJSON(t, a.do(billingOp, http.MethodGet, grants, ""), &list)
	if len(list) != 2 || list[0].ID != second.ID || !list[0].Standing || list[1].Standing || list[1].EndedAt == nil {
		t.Errorf("acme's grants: %+v", list)
	}

	// Its end passes: by the clock it's gone at once, and its lapse, run twice, ends it once.
	err = database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		past := time.Now().Add(-time.Minute)
		if _, err := tx.Exec(t.Context(), `UPDATE tenants.complimentary_grants SET starts_at = $1, ends_at = $2
			WHERE id = $3`, past.Add(-time.Hour), past, second.ID.UUID()); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `UPDATE tenants.workspaces SET complimentary_ends_at = $1`, past)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := a.planOf(alice, acme); p.Complimentary != "" {
		t.Errorf("acme's plan past the end, before the lapse: %+v", p)
	}
	if st, _ := a.p.tenantsClient.Standing(t.Context(), acme.ID.UUID()); st.Complimentary != "" {
		t.Errorf("acme's standing past the end: %+v", st)
	}
	for range 2 {
		if err := a.p.tenants.Lapse(t.Context(), acme.ID.UUID(), second.ID.UUID()); err != nil {
			t.Fatal(err)
		}
	}
	var lapsed int
	var kind *string
	err = database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.workspace_events
			WHERE action = 'workspace.complimentary_lapsed'`).Scan(&lapsed); err != nil {
			return err
		}
		return tx.QueryRow(t.Context(), `SELECT complimentary FROM tenants.workspaces`).Scan(&kind)
	})
	if err != nil || lapsed != 1 || kind != nil {
		t.Errorf("after the lapse: %d lapsed, complimentary %v (%v); want 1 and none", lapsed, kind, err)
	}
	decodeJSON(t, a.do(billingOp, http.MethodGet, grants, ""), &list)
	if len(list) != 2 || list[0].Standing || list[0].EndedAt == nil {
		t.Errorf("acme's grants after the lapse: %+v", list)
	}
	if rec := a.confirmed(billingOp, http.MethodPatch, grants+"/"+second.ID.String(), `{"ends_at":null,"reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("changing a lapsed grant: %d", rec.Code)
	}

	// The operator log has each action, with the workspace's grants alone.
	for action, want := range map[string]int{"operator.workspace.complimentary_granted": 2,
		"operator.workspace.complimentary_changed": 1} {
		if got := a.operatorActions(t, action, acme.ID.UUID()); got != want {
			t.Errorf("%s for acme: %d, want %d", action, got, want)
		}
		if got := a.operatorActions(t, action, globex.ID.UUID()); got != 0 {
			t.Errorf("%s for globex: %d", action, got)
		}
	}
}

// Ending a grant now, from the console, moves the workspace as taking it back does, and a past end does too.
func TestOperatorsEndComplimentary(t *testing.T) {
	t.Parallel()
	a, _ := billed(t)
	a.withOperators()
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil})
	alice := ps["Alice"].Token
	_, comp := a.create(alice, "Comp", "")
	billingOp := "hbo_test_billing_" + uuid.NewV7().String()
	grants := "/operator/workspaces/" + comp.ID.String() + "/complimentary-grants"
	rec := a.confirmed(billingOp, http.MethodPost, grants, `{"kind":"unlimited","reason":"Trial"}`)
	var g tenants.ComplimentaryGrant
	decodeJSON(t, rec, &g)
	if rec.Code != http.StatusCreated {
		t.Fatalf("granting: %d %s", rec.Code, rec.Body)
	}
	if code, w := a.create(alice, "Second", "free"); code != 201 || w.Plan.ID != entitlements.Free {
		t.Fatalf("Alice's Free workspace beside the complimentary one: %d", code)
	}
	rec = a.confirmed(billingOp, http.MethodPatch, grants+"/"+g.ID.String(),
		`{"ends_at":"2020-01-01T00:00:00Z","reason":"Trial over"}`)
	var ended tenants.ComplimentaryGrant
	decodeJSON(t, rec, &ended)
	if rec.Code != http.StatusOK || ended.Standing || ended.EndedAt == nil {
		t.Errorf("ending it now: %d %s", rec.Code, rec.Body)
	}
	if p := a.planOf(alice, comp); p.Complimentary != "" || p.ID != entitlements.PayAsYouGo ||
		p.Status != entitlements.Pending {
		t.Errorf("after ending it with Free taken: %+v; want Pay as you go pending", p)
	}
	if got := a.operatorActions(t, "operator.workspace.complimentary_ended", comp.ID.UUID()); got != 1 {
		t.Errorf("the operator log's ending: %d", got)
	}
}

// Where the install doesn't bill, there's nothing to grant: the console's grant is 422.
func TestOperatorsGrantWithoutBilling(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	a.withOperators()
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": nil})
	_, acme := a.create(ps["Alice"].Token, "Acme", "")
	rec := a.confirmed("hbo_test_billing_"+uuid.NewV7().String(), http.MethodPost,
		"/operator/workspaces/"+acme.ID.String()+"/complimentary-grants", `{"kind":"unlimited","reason":"Partner"}`)
	if rec.Code != 422 {
		t.Errorf("granting where the install doesn't bill: %d %s, want 422", rec.Code, rec.Body)
	}
}
