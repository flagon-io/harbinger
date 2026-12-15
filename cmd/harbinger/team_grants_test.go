package main

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// A team grants: its members hold what it grants, and so do the members of the teams in it, to any depth, from their
// next request. A team can't be in itself, nor more than 8 teams deep; deleting one moves its teams to its parent.
// Nobody grants through a team what they don't hold, nor changes a team granting more than they hold. Another
// workspace sees none of it.
func TestTeamGrants(t *testing.T) {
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
	do := func(who, method, path, body string) (int, string) {
		t.Helper()
		rec := a.do(ps[who].Token, method, base+path, body)
		return rec.Code, rec.Body.String()
	}
	teamOf := func(code int, body string) tenants.Team {
		t.Helper()
		var team tenants.Team
		if err := json.Unmarshal([]byte(body), &team); err != nil {
			t.Fatalf("a team: %d %s: %v", code, body, err)
		}
		return team
	}
	team := func(name string) string {
		t.Helper()
		code, body := do("Alice", http.MethodPost, "/teams", `{"name":"`+name+`"}`)
		if code != http.StatusCreated {
			t.Fatalf("making %s: %d %s", name, code, body)
		}
		return teamOf(code, body).ID.String()
	}
	join := func(who, team string) {
		t.Helper()
		if code, body := do("Alice", http.MethodPost, "/teams/"+team+"/members",
			`{"user_id":"`+ps[who].ID.String()+`"}`); code != http.StatusCreated {
			t.Fatalf("%s into a team: %d %s", who, code, body)
		}
	}
	move := func(who, team, parent string) (int, string) {
		t.Helper()
		if parent != "null" {
			parent = `"` + parent + `"`
		}
		return do(who, http.MethodPatch, "/teams/"+team, `{"parent_id":`+parent+`}`)
	}
	grant := func(who, team, grants string) (int, string) {
		t.Helper()
		return do(who, http.MethodPut, "/teams/"+team+"/grants", `{"grants":`+grants+`}`)
	}
	invitations := func(who string) int {
		t.Helper()
		code, _ := do(who, http.MethodGet, "/invitations", "")
		return code
	}

	top, sales, east := team("Top"), team("Sales"), team("Sales East")
	join("Dan", east)
	if code := invitations("Dan"); code != http.StatusForbidden {
		t.Fatalf("Dan, a member, listing invitations: %d, want 403", code)
	}
	if code, body := do("Dan", http.MethodPut, "/teams/"+east+"/grants", `{"grants":[]}`); code != 403 ||
		!strings.Contains(body, "teams:manage") {
		t.Errorf("Dan, who manages no teams, setting grants: %d %s, want 403", code, body)
	}

	// Grants flow down: what Sales grants reaches Sales East's members once it's in Sales.
	if code, body := grant("Alice", sales, `[{"permission":"invitations:see","reach":"all"}]`); code != 200 ||
		!strings.Contains(body, `"invitations:see"`) {
		t.Fatalf("Sales granting invitations:see: %d %s", code, body)
	}
	if code := invitations("Dan"); code != http.StatusForbidden {
		t.Errorf("Dan, in Sales East, not yet in Sales: %d, want 403", code)
	}
	code, body := move("Alice", east, sales)
	if code != 200 || teamOf(code, body).ParentID == nil || teamOf(code, body).ParentID.String() != sales {
		t.Fatalf("Sales East into Sales: %d %s", code, body)
	}
	if code, body := do("Dan", http.MethodGet, "/invitations", ""); code != http.StatusOK {
		t.Errorf("Dan, in Sales East, in Sales: %d %s, want 200", code, body)
	}
	if code := invitations("Erin"); code != http.StatusForbidden {
		t.Errorf("Erin, in no team: %d, want 403", code)
	}
	if code, body := do("Dan", http.MethodGet, "/members/"+ps["Dan"].ID.String()+"/access", ""); code != 200 ||
		!strings.Contains(body, `"from":"team","team_id":"`+sales+`"`) {
		t.Errorf("Dan's access, naming the team it's from: %d %s", code, body)
	}

	// No cycles, and not too deep.
	if code, body := move("Alice", sales, east); code != 422 || !strings.Contains(body, "can't be in itself") {
		t.Errorf("Sales into its own Sales East: %d %s, want 422", code, body)
	}
	if code, body := move("Alice", sales, sales); code != 422 {
		t.Errorf("Sales into itself: %d %s, want 422", code, body)
	}
	chain := []string{team("Level 0")}
	for i := 1; i <= 8; i++ {
		chain = append(chain, team("Level "+string(rune('0'+i))))
		if code, body := move("Alice", chain[i], chain[i-1]); code != 200 {
			t.Fatalf("level %d under level %d: %d %s", i, i-1, code, body)
		}
	}
	if code, body := move("Alice", team("Level 9"), chain[8]); code != 422 || !strings.Contains(body, "8 teams deep") {
		t.Errorf("a ninth team above: %d %s, want 422", code, body)
	}
	if code, body := move("Alice", sales, chain[7]); code != 422 {
		t.Errorf("Sales and Sales East under 7 teams and one more: %d %s, want 422", code, body)
	}
	if code, body := move("Alice", sales, chain[6]); code != 200 {
		t.Errorf("Sales and Sales East as the 8th and 9th: %d %s, want 200", code, body)
	}

	// Deleting a team moves its teams to its parent: Sales East goes to Top, and what Top grants reaches Dan.
	if code, body := move("Alice", sales, top); code != 200 {
		t.Fatalf("Sales into Top: %d %s", code, body)
	}
	if code, body := grant("Alice", top, `[{"permission":"invitations:see","reach":"all"}]`); code != 200 {
		t.Fatalf("Top granting invitations:see: %d %s", code, body)
	}
	if code, body := do("Alice", http.MethodDelete, "/teams/"+sales, ""); code != http.StatusNoContent {
		t.Fatalf("deleting Sales: %d %s", code, body)
	}
	code, body = do("Alice", http.MethodGet, "/teams/"+east, "")
	if got := teamOf(code, body).ParentID; got == nil || got.String() != top {
		t.Errorf("Sales East after Sales is deleted: %s, want in Top", body)
	}
	if code := invitations("Dan"); code != http.StatusOK {
		t.Errorf("Dan, through Top: %d, want 200", code)
	}
	if code, body := move("Alice", east, "null"); code != 200 || teamOf(code, body).ParentID != nil {
		t.Errorf("Sales East out to the top: %d %s", code, body)
	}
	if code := invitations("Dan"); code != http.StatusForbidden {
		t.Errorf("Dan, in Sales East alone: %d, want 403", code)
	}

	// Nobody grants what they don't hold: Erin, given teams:manage by a team, can't grant more than that, nor change
	// a team granting it, nor put a team under one granting it.
	organizers := team("Organizers")
	join("Erin", organizers)
	if code, body := grant("Alice", organizers, `[{"permission":"teams:manage","reach":"all"}]`); code != 200 {
		t.Fatalf("Organizers granting teams:manage: %d %s", code, body)
	}
	if code, body := grant("Erin", east, `[{"permission":"teams:manage","reach":"all"}]`); code != 200 {
		t.Errorf("Erin granting what she holds: %d %s, want 200", code, body)
	}
	if code, body := grant("Erin", east, `[{"permission":"domains:see","reach":"all"}]`); code != 403 ||
		!strings.Contains(body, "domains:see") {
		t.Errorf("Erin granting domains:see: %d %s, want 403 naming it", code, body)
	}
	if code, body := grant("Erin", top, `[]`); code != 403 || !strings.Contains(body, "invitations:see") {
		t.Errorf("Erin changing Top, which grants more than she holds: %d %s, want 403", code, body)
	}
	if code, body := move("Erin", east, top); code != 403 || !strings.Contains(body, "invitations:see") {
		t.Errorf("Erin putting Sales East in Top: %d %s, want 403", code, body)
	}
	if code, body := move("Erin", east, organizers); code != 200 {
		t.Errorf("Erin putting Sales East in Organizers: %d %s, want 200", code, body)
	}
	if code, body := grant("Alice", east, `[{"permission":"nobody:declares","reach":"all"}]`); code != 422 {
		t.Errorf("a permission nobody declares: %d %s, want 422", code, body)
	}

	// Another workspace sees none of it, and can't be a parent.
	other := a.do(ps["Bob"].Token, http.MethodPost, "/workspaces/"+globex.ID.String()+"/teams", `{"name":"Elsewhere"}`)
	if other.Code != http.StatusCreated {
		t.Fatalf("Globex's team: %d %s", other.Code, other.Body)
	}
	elsewhere := teamOf(other.Code, other.Body.String()).ID.String()
	if code, body := move("Alice", east, elsewhere); code != 422 {
		t.Errorf("Sales East into Globex's team: %d %s, want 422", code, body)
	}
	for method, path := range map[string]string{http.MethodGet: "/teams/" + east,
		http.MethodPut: "/teams/" + east + "/grants"} {
		if rec := a.do(ps["Bob"].Token, method, base+path, `{"grants":[]}`); rec.Code != 404 {
			t.Errorf("Bob, %s Acme's %s: %d, want 404", method, path, rec.Code)
		}
	}
}
