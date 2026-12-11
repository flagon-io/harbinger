package main

import (
	"net/http"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
)

// What a workspace's AI costs reaches its owners and admins, never its other members or another workspace's; the
// install's ranking, and one workspace's month, reach operators with billing (and admins), never support or a
// product session.
func TestAICostsReachWhoTheyShould(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	a.withOperators()
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Ann":   {{Workspace: acme, Role: auth.RoleAdmin}},
		"Carol": {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	month := "/workspaces/" + acme.ID.String() + "/ai-usage-periods/current"
	for name, want := range map[string]int{"Alice": http.StatusOK, "Ann": http.StatusOK,
		"Carol": http.StatusForbidden, "Bob": http.StatusNotFound} {
		if rec := a.do(ps[name].Token, http.MethodGet, month, ""); rec.Code != want {
			t.Errorf("%s reading acme's AI this month: %d, want %d %s", name, rec.Code, want, rec.Body)
		}
	}

	operator := uuid.NewV7().String()
	support, billing, admin := "hbo_test_support_"+operator, "hbo_test_billing_"+operator, "hbo_test_admin_"+operator
	operatorMonth := "/operator/workspaces/" + acme.ID.String() + "/ai-usage-periods/current"
	for _, path := range []string{"/operator/ai-costs", operatorMonth} {
		for token, want := range map[string]int{billing: http.StatusOK, admin: http.StatusOK,
			support: http.StatusForbidden, ps["Alice"].Token: http.StatusUnauthorized} {
			if rec := a.do(token, http.MethodGet, path, ""); rec.Code != want {
				t.Errorf("%s as %.16s: %d, want %d %s", path, token, rec.Code, want, rec.Body)
			}
		}
	}
	if rec := a.do(billing, http.MethodGet, month, ""); rec.Code != http.StatusForbidden &&
		rec.Code != http.StatusUnauthorized {
		t.Errorf("an operator at the members' operation: %d", rec.Code)
	}
	nowhere := "/operator/workspaces/" + workspace("Nowhere").ID.String() + "/ai-usage-periods/current"
	if rec := a.do(billing, http.MethodGet, nowhere, ""); rec.Code != http.StatusNotFound {
		t.Errorf("a workspace that doesn't exist: %d %s", rec.Code, rec.Body)
	}
}
