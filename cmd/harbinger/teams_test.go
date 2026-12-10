package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// newTeam creates a team in w as token, and fails the test unless it's made.
func (a *platformAPI) newTeam(token string, w seed.Workspace, body string) tenants.Team {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/workspaces/"+w.ID.String()+"/teams", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("creating a team in %s: %d %s", w.Name, rec.Code, rec.Body)
	}
	var team tenants.Team
	decodeJSON(a.t, rec, &team)
	if rec.Header().Get("Location") != "/workspaces/"+w.ID.String()+"/teams/"+team.ID.String() {
		a.t.Errorf("a new team's Location: %q", rec.Header().Get("Location"))
	}
	return team
}

func (a *platformAPI) teamMembers(token string, w seed.Workspace, team string) map[string]string {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID.String()+"/teams/"+team+"/members", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("listing a team's members: %d %s", rec.Code, rec.Body)
	}
	var list []tenants.TeamMember
	decodeJSON(a.t, rec, &list)
	out := map[string]string{}
	for _, m := range list {
		out[m.ID.String()] = m.Role
	}
	return out
}

// A workspace's teams are its own: every member sees them, with who's in each, and someone in another workspace sees
// none of them, nor changes them, by that workspace's path or their own.
func TestTeamsAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, dan, bob := ps["Alice"], ps["Dan"], ps["Bob"]
	design := a.newTeam(alice.Token, acme, `{"name":"  Product Design!  ","description":"Who draws it."}`)
	if design.Slug != "product-design" || design.Name != "Product Design!" || design.MemberCount != 0 ||
		design.Role != nil || design.Description == nil || *design.Description != "Who draws it." {
		t.Errorf("the new team: %+v", design)
	}
	theirs := a.newTeam(bob.Token, globex, `{"name":"Product design"}`) // the same address, in another workspace
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()
	if rec := a.do(alice.Token, http.MethodPost, acmePath+"/teams/"+design.ID.String()+"/members",
		`{"user_id":"`+dan.ID.String()+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("adding Dan: %d %s", rec.Code, rec.Body)
	}

	var list []tenants.Team
	decodeJSON(t, a.do(dan.Token, http.MethodGet, acmePath+"/teams", ""), &list)
	if len(list) != 1 || list[0].ID != design.ID || list[0].MemberCount != 1 || list[0].Role == nil ||
		*list[0].Role != "member" {
		t.Errorf("Acme's teams, as Dan: %+v, want Design, with him in it", list)
	}
	if got := a.teamMembers(dan.Token, acme, design.ID.String()); len(got) != 1 || got[dan.ID.String()] != "member" {
		t.Errorf("Design's members: %v, want Dan", got)
	}

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, acmePath + "/teams", ""},
		{http.MethodPost, acmePath + "/teams", `{"name":"Sneaky"}`},
		{http.MethodGet, acmePath + "/teams/" + design.ID.String(), ""},
		{http.MethodPatch, acmePath + "/teams/" + design.ID.String(), `{"name":"Taken"}`},
		{http.MethodDelete, acmePath + "/teams/" + design.ID.String(), ""},
		{http.MethodGet, acmePath + "/teams/" + design.ID.String() + "/members", ""},
		{http.MethodPost, acmePath + "/teams/" + design.ID.String() + "/members", `{"user_id":"` + bob.ID.String() + `"}`},
		{http.MethodDelete, acmePath + "/teams/" + design.ID.String() + "/members/" + dan.ID.String(), ""},
		// Acme's team, by Bob's own workspace's path: it isn't there.
		{http.MethodGet, globexPath + "/teams/" + design.ID.String(), ""},
		{http.MethodPatch, globexPath + "/teams/" + design.ID.String(), `{"name":"Taken"}`},
		{http.MethodDelete, globexPath + "/teams/" + design.ID.String(), ""},
		{http.MethodGet, globexPath + "/teams/" + design.ID.String() + "/members", ""},
		{http.MethodPost, globexPath + "/teams/" + design.ID.String() + "/members", `{"user_id":"` + bob.ID.String() + `"}`},
		{http.MethodDelete, globexPath + "/teams/" + design.ID.String() + "/members/" + dan.ID.String(), ""},
	} {
		if rec := a.do(bob.Token, tc.method, tc.path, tc.body); rec.Code != http.StatusNotFound {
			t.Errorf("Bob, %s %s: %d %s, want 404", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	// Dan isn't in Globex: he can't be put in its team, and the answer doesn't say whether he exists.
	rec := a.do(bob.Token, http.MethodPost, globexPath+"/teams/"+theirs.ID.String()+"/members",
		`{"user_id":"`+dan.ID.String()+`"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "isn't a member") {
		t.Errorf("Bob adding Dan to Globex's team: %d %s, want 422", rec.Code, rec.Body)
	}
	decodeJSON(t, a.do(bob.Token, http.MethodGet, globexPath+"/teams", ""), &list)
	if len(list) != 1 || list[0].ID != theirs.ID || list[0].MemberCount != 0 {
		t.Errorf("Globex's teams: %+v, want its own alone, empty", list)
	}
}

// What each may do with a team: owners and admins anything; its maintainers change it and choose who's in it, but
// don't delete it; anyone in it may leave; other members only look. Each refusal in their own workspace is 403.
func TestTeamRolesDecideWhoChangesATeam(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
		"Fay":   {{Workspace: acme, Role: auth.RoleMember}},
	})
	base := "/workspaces/" + acme.ID.String() + "/teams"
	if rec := a.do(ps["Dan"].Token, http.MethodPost, base, `{"name":"Mine"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a member creating a team: %d, want 403", rec.Code)
	}
	team := a.newTeam(ps["Carol"].Token, acme, `{"name":"Platform","slug":"platform-team"}`)
	if team.Slug != "platform-team" {
		t.Errorf("a given slug: %q", team.Slug)
	}
	path := base + "/" + team.ID.String()
	member := func(who string) string { return path + "/members/" + ps[who].ID.String() }
	add := func(by, who, role string) int {
		return a.do(ps[by].Token, http.MethodPost, path+"/members",
			`{"user_id":"`+ps[who].ID.String()+`","role":"`+role+`"}`).Code
	}
	for _, tc := range []struct {
		what string
		got  int
		want int
	}{
		{"Carol, an admin, adding Dan as a maintainer", add("Carol", "Dan", "maintainer"), 201},
		{"and Erin as a member", add("Carol", "Erin", "member"), 201},
		{"adding Erin again", add("Carol", "Erin", "member"), 422},
		{"Erin, a member of the team, adding Fay", add("Erin", "Fay", "member"), 403},
		{"Fay, in no team, adding herself", add("Fay", "Fay", "member"), 403},
		{"Erin renaming it", a.do(ps["Erin"].Token, http.MethodPatch, path, `{"name":"Mine"}`).Code, 403},
		{"Erin making herself a maintainer", a.do(ps["Erin"].Token, http.MethodPatch, member("Erin"),
			`{"role":"maintainer"}`).Code, 403},
		{"Erin removing Dan", a.do(ps["Erin"].Token, http.MethodDelete, member("Dan"), "").Code, 403},
		{"Dan, its maintainer, renaming it", a.do(ps["Dan"].Token, http.MethodPatch, path,
			`{"name":"Platform engineering","description":"Runs it."}`).Code, 200},
		{"Dan adding Fay", add("Dan", "Fay", "member"), 201},
		{"Dan making Erin a maintainer", a.do(ps["Dan"].Token, http.MethodPatch, member("Erin"),
			`{"role":"maintainer"}`).Code, 200},
		{"Dan giving a role that isn't one", a.do(ps["Dan"].Token, http.MethodPatch, member("Erin"),
			`{"role":"boss"}`).Code, 422},
		{"Dan removing Fay", a.do(ps["Dan"].Token, http.MethodDelete, member("Fay"), "").Code, 204},
		{"Dan removing Fay again", a.do(ps["Dan"].Token, http.MethodDelete, member("Fay"), "").Code, 404},
		{"Dan changing Alice, who isn't in it", a.do(ps["Dan"].Token, http.MethodPatch, member("Alice"),
			`{"role":"member"}`).Code, 404},
		{"Dan deleting it", a.do(ps["Dan"].Token, http.MethodDelete, path, "").Code, 403},
		{"Erin leaving", a.do(ps["Erin"].Token, http.MethodDelete, member("Erin"), "").Code, 204},
		{"Erin removing Dan, once she's left", a.do(ps["Erin"].Token, http.MethodDelete, member("Dan"), "").Code,
			403},
		{"another team taking its slug", a.do(ps["Alice"].Token, http.MethodPost, base,
			`{"name":"Other","slug":"platform-team"}`).Code, 422},
		{"a name that makes its slug", a.do(ps["Alice"].Token, http.MethodPost, base,
			`{"name":"Platform: Team"}`).Code, 422},
		{"a name with nothing to make a slug from", a.do(ps["Alice"].Token, http.MethodPost, base,
			`{"name":"!!!"}`).Code, 422},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %d, want %d", tc.what, tc.got, tc.want)
		}
	}
	if got := a.teamMembers(ps["Fay"].Token, acme, team.ID.String()); len(got) != 1 || got[ps["Dan"].ID.String()] != "maintainer" {
		t.Errorf("the team at the end, as Fay sees it: %v, want Dan, its maintainer", got)
	}
	var got tenants.Team
	decodeJSON(t, a.do(ps["Dan"].Token, http.MethodGet, path, ""), &got)
	if got.Name != "Platform engineering" || got.Slug != "platform-team" || got.Description == nil ||
		got.Role == nil || *got.Role != "maintainer" {
		t.Errorf("the team, renamed: %+v", got)
	}
	if rec := a.do(ps["Dan"].Token, http.MethodPatch, path, `{"description":null}`); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "Runs it.") {
		t.Errorf("removing its description: %d %s", rec.Code, rec.Body)
	}

	// Filtering: by part of a name or slug, however it's cased, and by slug.
	a.newTeam(ps["Alice"].Token, acme, `{"name":"Design"}`)
	for q, want := range map[string]int{"?q=ENGIN": 1, "?q=platform-t": 1, "?q=zzz": 0, "?slug=design": 1, "": 2} {
		var list []tenants.Team
		decodeJSON(t, a.do(ps["Fay"].Token, http.MethodGet, base+q, ""), &list)
		if len(list) != want {
			t.Errorf("teams%s: %d, want %d", q, len(list), want)
		}
	}

	if rec := a.do(ps["Carol"].Token, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("Carol deleting it: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Dan"].Token, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the deleted team: %d, want 404", rec.Code)
	}
	if got := members(t, a, ps["Alice"].Token, acme); len(got) != 5 {
		t.Errorf("Acme's members once the team's gone: %d, want all 5", len(got))
	}
}

// Removing someone from the workspace, or their leaving it, takes them out of its teams at once.
func TestRemovingAMemberTakesThemOutOfItsTeams(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}, {Workspace: globex, Role: auth.RoleMember}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	ours := a.newTeam(ps["Alice"].Token, acme, `{"name":"Ours"}`)
	theirs := a.newTeam(ps["Bob"].Token, globex, `{"name":"Theirs"}`)
	for _, tc := range []struct {
		token string
		w     seed.Workspace
		team  string
		who   string
	}{
		{ps["Alice"].Token, acme, ours.ID.String(), "Dan"},
		{ps["Alice"].Token, acme, ours.ID.String(), "Erin"},
		{ps["Bob"].Token, globex, theirs.ID.String(), "Dan"},
	} {
		if rec := a.do(tc.token, http.MethodPost, "/workspaces/"+tc.w.ID.String()+"/teams/"+tc.team+"/members",
			`{"user_id":"`+ps[tc.who].ID.String()+`","role":"maintainer"}`); rec.Code != http.StatusCreated {
			t.Fatalf("adding %s to %s's team: %d %s", tc.who, tc.w.Name, rec.Code, rec.Body)
		}
	}
	acmePath := "/workspaces/" + acme.ID.String()
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, acmePath+"/members/"+ps["Dan"].ID.String(), ""); rec.Code != 204 {
		t.Fatalf("removing Dan: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Erin"].Token, http.MethodDelete, acmePath+"/members/"+ps["Erin"].ID.String(), ""); rec.Code != 204 {
		t.Fatalf("Erin leaving: %d %s", rec.Code, rec.Body)
	}
	if got := a.teamMembers(ps["Alice"].Token, acme, ours.ID.String()); len(got) != 0 {
		t.Errorf("Acme's team once they're gone: %v, want nobody", got)
	}
	if got := a.teamMembers(ps["Bob"].Token, globex, theirs.ID.String()); got[ps["Dan"].ID.String()] != "maintainer" {
		t.Errorf("Globex's team: %v, want Dan still in it", got)
	}
}

// A retried create, with its Idempotency-Key, is the same team, made once.
func TestCreatingATeamTwiceWithAKeyMakesOne(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	var first string
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/workspaces/"+acme.ID.String()+"/teams",
			strings.NewReader(`{"name":"Design"}`))
		req.RemoteAddr = "[" + a.client + "]:40000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+ps["Alice"].Token)
		req.Header.Set(idempotency.Header, "make-design-once")
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("creating: %d %s", rec.Code, rec.Body)
		}
		if first == "" {
			first = rec.Body.String()
		} else if rec.Body.String() != first || rec.Header().Get(idempotency.ReplayedHeader) != "true" {
			t.Errorf("the retry: %s %v, want the first answer, replayed", rec.Body, rec.Header())
		}
	}
	var list []tenants.Team
	decodeJSON(t, a.do(ps["Alice"].Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/teams", ""), &list)
	if len(list) != 1 {
		t.Errorf("teams: %d, want 1", len(list))
	}
}

// A client that works offline names the team it creates: sent again, the same ID is the same team, answered as it is
// with 200 when its body is the same too, and 409 when it isn't; never a second. The ID is the workspace's own: another
// workspace may make a team with it, unaware of the first. An ID that isn't a UUIDv7's, or a team's, is refused. Each
// change is the team's next version, its ETag, and a change or delete at a version it no longer has is 412.
func TestCreatingATeamWithItsIDMakesOne(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	id := typeid.TeamID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","name":"Design"}`
	made := a.newTeam(ps["Alice"].Token, acme, body)
	if made.ID != id || made.Version != 1 {
		t.Fatalf("made: %+v, want %s at version 1", made, id)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/teams",
		`{"id":"`+id.String()+`","name":"Design, again"}`); rec.Code != http.StatusConflict {
		t.Errorf("sent again, changed: %d %s, want 409", rec.Code, rec.Body)
	}
	rec := a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/teams", body)
	var again tenants.Team
	decodeJSON(t, rec, &again)
	if rec.Code != http.StatusOK || again.ID != id || again.Name != "Design" ||
		rec.Header().Get("Location") != "/workspaces/"+acme.ID.String()+"/teams/"+id.String() {
		t.Errorf("sent again: %d %+v, want 200 and the team as it is", rec.Code, again)
	}
	var list []tenants.Team
	decodeJSON(t, a.do(ps["Alice"].Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/teams", ""), &list)
	if len(list) != 1 {
		t.Errorf("Acme's teams: %d, want 1", len(list))
	}
	if theirs := a.newTeam(ps["Bob"].Token, globex, body); theirs.ID != id {
		t.Errorf("Globex's team with the same ID: %+v", theirs)
	}
	path := "/workspaces/" + acme.ID.String() + "/teams/" + id.String()
	if rec := a.doWith(ps["Alice"].Token, http.MethodPatch, path, `{"name":"Product design"}`,
		http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"version":2`) || rec.Header().Get("ETag") != `"2"` {
		t.Errorf("renamed at version 1: %d %s %q, want version 2", rec.Code, rec.Body, rec.Header().Get("ETag"))
	}
	// The create, sent again after the change, is still the create that made it.
	if rec := a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/teams",
		body); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Product design"`) {
		t.Errorf("sent again after a change: %d %s, want 200 and the team as it is", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodGet, path, ""); rec.Header().Get("ETag") != `"2"` {
		t.Errorf("its ETag: %q, want \"2\"", rec.Header().Get("ETag"))
	}
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		if rec := a.doWith(ps["Alice"].Token, method, path, `{"name":"Stale"}`,
			http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusPreconditionFailed {
			t.Errorf("%s at a version it no longer has: %d %s, want 412", method, rec.Code, rec.Body)
		}
	}
	if rec := a.doWith(ps["Alice"].Token, http.MethodDelete, path, "",
		http.Header{"If-Match": {`"2"`}}); rec.Code != http.StatusNoContent {
		t.Errorf("deleted at its version: %d %s, want 204", rec.Code, rec.Body)
	}
	for _, bad := range []string{typeid.TeamID(uuid.NewV4()).String(), typeid.UserID(uuid.NewV7()).String()} {
		if rec := a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/teams",
			`{"id":"`+bad+`","name":"Ops"}`); rec.Code != http.StatusUnprocessableEntity ||
			!strings.Contains(rec.Body.String(), `"errors":{"id":`) {
			t.Errorf("an ID of %s: %d %s, want 422 on id", bad, rec.Code, rec.Body)
		}
	}
}

// Every change to a team is written to its workspace's log, once, and never to another's; a refused one writes nothing.
func TestTeamChangesAreWrittenToTheSecurityLog(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, dan := ps["Alice"].Token, ps["Dan"]
	team := a.newTeam(alice, acme, `{"name":"Design"}`)
	path := "/workspaces/" + acme.ID.String() + "/teams/" + team.ID.String()
	for _, tc := range []struct {
		token, method, path, body string
		want                      int
	}{
		{alice, http.MethodPost, path + "/members", `{"user_id":"` + dan.ID.String() + `"}`, 201},
		{dan.Token, http.MethodPatch, path, `{"name":"Nope"}`, 403},
		{alice, http.MethodPatch, path + "/members/" + dan.ID.String(), `{"role":"maintainer"}`, 200},
		{alice, http.MethodPatch, path + "/members/" + dan.ID.String(), `{"role":"maintainer"}`, 200}, // no change
		{dan.Token, http.MethodPatch, path, `{"description":"Who draws it."}`, 200},                   // not a rename
		{dan.Token, http.MethodPatch, path, `{"slug":"product-design"}`, 200},
		{dan.Token, http.MethodDelete, path + "/members/" + dan.ID.String(), "", 204},
		{alice, http.MethodDelete, path, "", 204},
	} {
		if rec := a.do(tc.token, tc.method, tc.path, tc.body); rec.Code != tc.want {
			t.Fatalf("%s %s: %d %s, want %d", tc.method, tc.path, rec.Code, rec.Body, tc.want)
		}
	}
	want := map[string]int{
		securitylog.TeamCreated:           1,
		securitylog.TeamMemberAdded:       1,
		securitylog.TeamMemberRoleChanged: 1,
		securitylog.TeamRenamed:           1,
		securitylog.TeamMemberRemoved:     1,
		securitylog.TeamDeleted:           1,
	}
	got := a.workspaceLog(acme.ID.UUID())
	for action, n := range want {
		if got[action] != n {
			t.Errorf("Acme's log, %s: %d, want %d", action, got[action], n)
		}
	}
	if len(got) != len(want) {
		t.Errorf("Acme's log: %v, want exactly %v", got, want)
	}
	if got := a.workspaceLog(globex.ID.UUID()); len(got) != 0 {
		t.Errorf("Globex's log: %v, want nothing", got)
	}
}
