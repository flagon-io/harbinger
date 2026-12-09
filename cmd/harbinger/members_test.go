package main

import (
	"net/http"
	"slices"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// A workspace's members are its own: each member sees everyone in it, with what identity says of them, and someone
// in another workspace sees none of it, nor can change it.
func TestMembersAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	list := members(t, a, ps["Dan"].Token, acme)
	if len(list) != 3 {
		t.Fatalf("Acme's members: %+v, want 3", list)
	}
	for _, m := range list {
		var name string
		for n, p := range ps {
			if p.ID.String() == m.ID {
				name = n
			}
		}
		if name == "" || m.Email != ps[name].Email || m.Name == nil || *m.Name != name || m.JoinedAt.IsZero() {
			t.Errorf("a member: %+v", m)
		}
	}
	if got := members(t, a, ps["Bob"].Token, globex); len(got) != 1 || got[0].ID != ps["Bob"].ID.String() {
		t.Errorf("Globex's members: %+v, want Bob alone", got)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/members", ""},
		{http.MethodPatch, "/members/" + ps["Dan"].ID.String(), `{"role":"admin"}`},
		{http.MethodDelete, "/members/" + ps["Dan"].ID.String(), ""},
	} {
		if rec := a.do(ps["Bob"].Token, tc.method, "/workspaces/"+acme.ID.String()+tc.path, tc.body); rec.Code != 404 {
			t.Errorf("Bob, %s Acme's %s: %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
}

// What each role may do to whom: members change nobody, admins change admins and members, and only owners touch
// owners. Anyone may lower their own role or leave, except the last owner, who first makes someone else an owner:
// ownership is handed over in two steps.
func TestRolesDecideWhoChangesWhom(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
	})
	path := func(who string) string { return "/workspaces/" + acme.ID.String() + "/members/" + ps[who].ID.String() }
	patch := func(by, who, role string) int {
		return a.do(ps[by].Token, http.MethodPatch, path(who), `{"role":"`+role+`"}`).Code
	}
	for _, tc := range []struct {
		by, who, role string
		want          int
	}{
		{"Dan", "Erin", "admin", 403},    // a member changes nobody
		{"Dan", "Dan", "admin", 403},     // nor raises themselves
		{"Carol", "Alice", "admin", 403}, // an admin can't touch an owner
		{"Carol", "Dan", "owner", 403},   // nor make one
		{"Carol", "Dan", "admin", 200},   // but manages admins and members
		{"Carol", "Dan", "member", 200},
		{"Carol", "Dan", "boss", 422},
		{"Alice", "Alice", "member", 422}, // the last owner
		{"Dan", "Dan", "member", 200},     // lowering yourself to where you are changes nothing
	} {
		if got := patch(tc.by, tc.who, tc.role); got != tc.want {
			t.Errorf("%s making %s %s: %d, want %d", tc.by, tc.who, tc.role, got, tc.want)
		}
	}
	if rec := a.do(ps["Dan"].Token, http.MethodDelete, path("Erin"), ""); rec.Code != 403 {
		t.Errorf("a member removing another: %d, want 403", rec.Code)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, path("Alice"), ""); rec.Code != 422 {
		t.Errorf("the last owner leaving: %d %s, want 422", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"/members/"+
		"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b", ""); rec.Code != 404 {
		t.Errorf("removing someone who isn't in it: %d, want 404", rec.Code)
	}

	// Handing it over: Alice makes Carol an owner and steps down; then Carol, an owner, may remove Alice.
	if got := patch("Alice", "Carol", "owner"); got != 200 {
		t.Fatalf("making Carol an owner: %d", got)
	}
	if got := patch("Alice", "Alice", "admin"); got != 200 {
		t.Fatalf("Alice stepping down: %d", got)
	}
	if got := patch("Alice", "Alice", "owner"); got != 403 {
		t.Errorf("Alice, an admin now, making herself an owner again: %d, want 403", got)
	}
	if rec := a.do(ps["Carol"].Token, http.MethodDelete, path("Alice"), ""); rec.Code != 204 {
		t.Errorf("Carol removing Alice: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Erin"].Token, http.MethodDelete, path("Erin"), ""); rec.Code != 204 {
		t.Errorf("Erin leaving: %d %s", rec.Code, rec.Body)
	}
	roles := map[string]auth.Role{}
	for _, m := range members(t, a, ps["Carol"].Token, acme) {
		roles[m.ID] = m.Role
	}
	if len(roles) != 2 || roles[ps["Carol"].ID.String()] != auth.RoleOwner || roles[ps["Dan"].ID.String()] != auth.RoleMember {
		t.Errorf("Acme's members at the end: %v, want Carol the owner and Dan", roles)
	}
}

// Removing someone takes the workspace from them at once, by every credential, and nothing else: their session still
// works in their account and their other workspaces, and so does an app's token they granted, everywhere but here.
func TestRemovingAMemberRevokesWhatReachesTheWorkspace(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}, {Workspace: globex, Role: auth.RoleOwner}},
	})
	dan := ps["Dan"]
	app := "hba_" + dan.ID.String() // an app's token Dan granted every workspace he's in
	reach := func(token string, w seed.Workspace) int {
		return a.do(token, http.MethodGet, "/workspaces/"+w.ID.String()+"/members", "").Code
	}
	for _, token := range []string{dan.Token, app} {
		if reach(token, acme) != 200 || reach(token, globex) != 200 {
			t.Fatalf("before: Acme %d, Globex %d, want both", reach(token, acme), reach(token, globex))
		}
	}
	rec := a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"/members/"+dan.ID.String(), "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("removing Dan: %d %s", rec.Code, rec.Body)
	}
	for name, token := range map[string]string{"his session": dan.Token, "his app's token": app} {
		if got := reach(token, acme); got != 404 {
			t.Errorf("%s in Acme after: %d, want 404", name, got)
		}
		if got := reach(token, globex); got != 200 {
			t.Errorf("%s in Globex after: %d, want 200", name, got)
		}
	}
	if rec := a.do(dan.Token, http.MethodGet, "/users/me", ""); rec.Code != 200 {
		t.Errorf("his session, at his account: %d, want 200", rec.Code)
	}
	var list []tenants.Workspace
	decodeJSON(t, a.do(dan.Token, http.MethodGet, "/workspaces", ""), &list)
	if len(list) != 1 || list[0].ID != globex.ID.String() || slices.ContainsFunc(list, func(w tenants.Workspace) bool {
		return w.ID == acme.ID.String()
	}) {
		t.Errorf("his workspaces after: %+v, want Globex alone", list)
	}
}
