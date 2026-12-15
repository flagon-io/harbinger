package main

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// A workspace's own role: made as a draft nobody holds, published, given to a member, who then may do what it grants
// and nothing else, from their next request; a new version published changes it for them; and it's deleted only once
// nobody holds it. Another workspace sees none of it.
func TestCustomRoles(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	base := "/workspaces/" + acme.ID.String()
	roleOf := func(rec *http.Response, body string) tenants.Role {
		t.Helper()
		var r tenants.Role
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatalf("a role: %d %s: %v", rec.StatusCode, body, err)
		}
		return r
	}
	do := func(who, method, path, body string) (int, string) {
		t.Helper()
		rec := a.do(ps[who].Token, method, base+path, body)
		return rec.Code, rec.Body.String()
	}
	team := func(name string) int {
		code, _ := do("Dan", http.MethodPost, "/teams", `{"name":"`+name+`"}`)
		return code
	}

	if code, body := do("Alice", http.MethodPost, "/roles", `{"key":"member","name":"Member"}`); code != 422 {
		t.Errorf("a built-in role's key: %d %s, want 422", code, body)
	}
	code, body := do("Alice", http.MethodPost, "/roles", `{"key":"organizer","name":"Organizer",`+
		`"grants":[{"permission":"teams:manage","reach":"all"}]}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	role := roleOf(&http.Response{StatusCode: code}, body)
	if role.ID == nil || role.PublishedVersion != nil || role.Draft == nil || len(role.Grants) != 0 {
		t.Fatalf("made: %+v, want a draft and nothing published", role)
	}
	path := "/roles/" + role.ID.String()
	if code, body := do("Alice", http.MethodPost, "/roles", `{"key":"organizer","name":"Again"}`); code != 422 {
		t.Errorf("a key taken: %d %s, want 422", code, body)
	}
	if code, body := do("Alice", http.MethodPatch, "/members/"+ps["Dan"].ID.String(), `{"role":"organizer"}`); code != 422 {
		t.Errorf("giving a role not yet published: %d %s, want 422", code, body)
	}
	if code, body := do("Alice", http.MethodPost, path+"/publications", ""); code != http.StatusOK {
		t.Fatalf("publish: %d %s", code, body)
	}
	if code := team("Before"); code != http.StatusForbidden {
		t.Errorf("a member making a team: %d, want 403", code)
	}
	if code, body := do("Alice", http.MethodPatch, "/members/"+ps["Dan"].ID.String(), `{"role":"organizer"}`); code != http.StatusOK {
		t.Fatalf("giving Dan the role: %d %s", code, body)
	}
	if code := team("Planning"); code != http.StatusCreated {
		t.Errorf("Dan, an organizer, making a team: %d, want 201", code)
	}
	if code, body := do("Dan", http.MethodGet, "/records/x", ""); code != http.StatusForbidden &&
		code != http.StatusNotFound {
		t.Errorf("Dan, an organizer, reading what the role doesn't grant: %d %s", code, body)
	}
	if code, body := do("Dan", http.MethodGet, "/invitations", ""); code != http.StatusForbidden ||
		!strings.Contains(body, "invitations:see") {
		t.Errorf("Dan, an organizer, listing invitations: %d %s, want 403 naming invitations:see", code, body)
	}
	if code, body := do("Dan", http.MethodGet, "/members/"+ps["Dan"].ID.String()+"/access", ""); code != 200 ||
		!strings.Contains(body, `"teams:manage"`) || strings.Contains(body, `"invitations:see"`) {
		t.Errorf("Dan's own access: %d %s", code, body)
	}
	if code, _ := do("Erin", http.MethodGet, "/members/"+ps["Dan"].ID.String()+"/access", ""); code != 403 {
		t.Errorf("Erin seeing Dan's access: %d, want 403", code)
	}

	// A new version, published: Dan holds it on his next request.
	if code, body := do("Alice", http.MethodPatch, path, `{"grants":[{"permission":"members:manage","reach":"all"}]}`); code != 200 {
		t.Fatalf("a new draft: %d %s", code, body)
	}
	if code := team("Draft only"); code != http.StatusCreated {
		t.Errorf("Dan with the role's draft changed, unpublished: %d, want 201", code)
	}
	if code, body := do("Alice", http.MethodPost, path+"/publications", ""); code != http.StatusOK {
		t.Fatalf("publish again: %d %s", code, body)
	}
	if code := team("After"); code != http.StatusForbidden {
		t.Errorf("Dan after the version without teams:manage: %d, want 403", code)
	}

	// Nobody grants what they don't hold, nor changes someone who holds what they don't: Dan, managing members,
	// can't make Erin an admin, nor change Erin, a member, who reads records Dan can't.
	if code, body := do("Dan", http.MethodPatch, "/members/"+ps["Erin"].ID.String(), `{"role":"admin"}`); code != 403 {
		t.Errorf("Dan making Erin an admin: %d %s, want 403", code, body)
	}
	if code, body := do("Dan", http.MethodPatch, "/members/"+ps["Erin"].ID.String(), `{"role":"organizer"}`); code != 403 ||
		!strings.Contains(body, "They hold") {
		t.Errorf("Dan changing Erin, who holds more: %d %s, want 403", code, body)
	}

	// Another workspace's owner sees none of it.
	for _, p := range []string{path, path + "/publications"} {
		method := http.MethodGet
		if strings.HasSuffix(p, "publications") {
			method = http.MethodPost
		}
		if rec := a.do(ps["Bob"].Token, method, base+p, ""); rec.Code != 404 {
			t.Errorf("Bob, %s Acme's %s: %d, want 404", method, p, rec.Code)
		}
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, "/workspaces/"+globex.ID.String()+"/roles", ""); rec.Code != 200 ||
		strings.Contains(rec.Body.String(), "organizer") {
		t.Errorf("Globex's roles: %d %s, want the built-in ones alone", rec.Code, rec.Body)
	}

	// Held, it stays; given up, it goes.
	if code, body := do("Alice", http.MethodDelete, path, ""); code != 422 || !strings.Contains(body, "1 member") {
		t.Errorf("deleting a role someone holds: %d %s, want 422 saying so", code, body)
	}
	if code, body := do("Alice", http.MethodPatch, "/members/"+ps["Dan"].ID.String(), `{"role":"member"}`); code != 200 {
		t.Fatalf("Dan back to member: %d %s", code, body)
	}
	if code, body := do("Alice", http.MethodDelete, path, ""); code != http.StatusNoContent {
		t.Errorf("deleting it: %d %s", code, body)
	}
	if code, _ := do("Alice", http.MethodGet, path, ""); code != 404 {
		t.Errorf("a deleted role: %d, want 404", code)
	}
}

// An admin can't publish a role granting what only owners hold.
func TestNobodyPublishesAboveThemselves(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
	})
	base := "/workspaces/" + acme.ID.String()
	rec := a.do(ps["Carol"].Token, http.MethodPost, base+"/roles", `{"key":"keeper","name":"Keeper",`+
		`"grants":[{"permission":"owners:manage","reach":"all"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var role tenants.Role
	if err := json.Unmarshal(rec.Body.Bytes(), &role); err != nil {
		t.Fatal(err)
	}
	publish := base + "/roles/" + role.ID.String() + "/publications"
	if rec := a.do(ps["Carol"].Token, http.MethodPost, publish, ""); rec.Code != 403 ||
		!strings.Contains(rec.Body.String(), "owners:manage") {
		t.Errorf("an admin publishing owners:manage: %d %s, want 403 naming it", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodPost, publish, ""); rec.Code != 200 {
		t.Errorf("an owner publishing it: %d %s", rec.Code, rec.Body)
	}
	rec = a.do("", http.MethodGet, "/permissions?limit=100", "")
	var catalog []tenants.PermissionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil || rec.Code != 200 || len(catalog) != 100 ||
		rec.Header().Get("Link") == "" {
		t.Errorf("the catalog's first page, signed out: %d, %d of them, %v", rec.Code, len(catalog), err)
	}
	if !slices.ContainsFunc(catalog, func(p tenants.PermissionBody) bool { return p.Name == "members:manage" }) {
		t.Errorf("the catalog's first page, by name, lacks members:manage")
	}
}
