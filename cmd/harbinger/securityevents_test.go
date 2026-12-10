package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
)

// securityEvents reads a log, page by page as its Link headers say, and fails the test on anything but 200.
func (a *platformAPI) securityEvents(token, path string) []securitylog.EventBody {
	a.t.Helper()
	var all []securitylog.EventBody
	for path != "" {
		rec := a.do(token, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			a.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "network") {
			a.t.Errorf("GET %s: the client's network is shown: %s", path, rec.Body)
		}
		var page []securitylog.EventBody
		decodeJSON(a.t, rec, &page)
		all = append(all, page...)
		path = nextPath(a.t, rec.Header().Get("Link"))
	}
	return all
}

// nextPath is the path and query of a Link header's next page, or "" on the last.
func nextPath(t *testing.T, link string) string {
	t.Helper()
	if link == "" {
		return ""
	}
	start, end := strings.Index(link, "<"), strings.Index(link, ">")
	u, err := url.Parse(link[start+1 : end])
	if err != nil || !strings.Contains(link, `rel="next"`) {
		t.Fatalf("Link %q", link)
	}
	return u.RequestURI()
}

func actions(events []securitylog.EventBody) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.Action
	}
	return out
}

// Two people and two workspaces: a person reads their own log and no one else's, a workspace's owners read its log
// and no other workspace's, and its admins and members read neither. Each entry names who acted and the member it
// was done to, newest first, and never shows the client's network.
func TestSecurityLogsAreReadByTheirOwnersAlone(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"].Token, ps["Bob"].Token
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()
	a.invite(alice, acme, `{"email":"`+address("eve")+`","role":"member"}`)
	if rec := a.do(alice, http.MethodPatch, acmePath+"/members/"+ps["Dan"].ID.String(), `{"role":"admin"}`); rec.Code != 200 {
		t.Fatalf("making Dan an admin: %d %s", rec.Code, rec.Body)
	}
	if code, _ := a.patchWorkspace(bob, globex, `{"name":"Globex Two"}`); code != 200 {
		t.Fatalf("renaming Globex: %d", code)
	}

	got := a.securityEvents(alice, acmePath+"/security-events")
	if want := []string{securitylog.MemberRoleChanged, securitylog.InvitationCreated}; strings.Join(actions(got), " ") !=
		strings.Join(want, " ") {
		t.Fatalf("Acme's log: %v, want %v, newest first", actions(got), want)
	}
	changed := got[0]
	if changed.Actor.UserID == nil || *changed.Actor.UserID != ps["Alice"].ID || changed.Actor.Name == nil ||
		*changed.Actor.Name != "Alice" || changed.Actor.AppID != nil || changed.RequestID == "" ||
		changed.CreatedAt.IsZero() || changed.CreatedAt.Location() != time.UTC {
		t.Errorf("the role change: %+v", changed)
	}
	if len(changed.Subjects) != 1 || changed.Subjects[0].Type != "member" ||
		changed.Subjects[0].ID != ps["Dan"].ID.String() || changed.Subjects[0].Name == nil ||
		*changed.Subjects[0].Name != "Dan" {
		t.Errorf("the role change's subjects: %+v", changed.Subjects)
	}
	if inv := got[1]; len(inv.Subjects) != 1 || inv.Subjects[0].Type != "invitation" || inv.Subjects[0].Name != nil {
		t.Errorf("the invitation's subjects: %+v", inv.Subjects)
	}
	if got := a.securityEvents(bob, globexPath+"/security-events"); strings.Join(actions(got), " ") !=
		securitylog.WorkspaceRenamed {
		t.Errorf("Globex's log: %v, want its rename alone", actions(got))
	}

	// A person's own: Dan's role changed, by Alice; Alice's and Bob's hold nothing of it.
	dans := a.securityEvents(ps["Dan"].Token, "/users/me/security-events")
	if len(dans) != 1 || dans[0].Action != securitylog.MemberRoleChanged || dans[0].Actor.Name == nil ||
		*dans[0].Actor.Name != "Alice" {
		t.Errorf("Dan's log: %+v", dans)
	}
	for name, token := range map[string]string{"Alice": alice, "Bob": bob} {
		if got := a.securityEvents(token, "/users/me/security-events"); len(got) != 0 {
			t.Errorf("%s's log: %v, want nothing", name, actions(got))
		}
	}

	// Acme's admins and members are refused, as people who know it's there; Bob, outside it, finds nothing.
	for _, tc := range []struct {
		who, token string
		want       int
	}{
		{"Carol, an admin", ps["Carol"].Token, http.StatusForbidden},
		{"Dan, now an admin", ps["Dan"].Token, http.StatusForbidden},
		{"Bob, outside it", bob, http.StatusNotFound},
		{"no one", "", http.StatusUnauthorized},
	} {
		if rec := a.do(tc.token, http.MethodGet, acmePath+"/security-events", ""); rec.Code != tc.want {
			t.Errorf("%s reading Acme's log: %d, want %d", tc.who, rec.Code, tc.want)
		}
	}
	if rec := a.do("", http.MethodGet, "/users/me/security-events", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no one reading their own log: %d, want 401", rec.Code)
	}
}

// A log is narrowed by an action, or the start of one at a dot, and by a time range, and read a page at a time, newest
// first, by a cursor that's only good for the filters it was given with.
func TestSecurityLogsAreFilteredAndPaged(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
	})
	alice := ps["Alice"].Token
	path := "/workspaces/" + acme.ID.String() + "/security-events"
	before := time.Now().UTC().Add(-time.Minute)
	for _, who := range []string{"eve", "frank", "grace"} {
		a.invite(alice, acme, `{"email":"`+address(who)+`","role":"member"}`)
	}
	if rec := a.do(alice, http.MethodPatch, "/workspaces/"+acme.ID.String()+"/members/"+ps["Dan"].ID.String(),
		`{"role":"admin"}`); rec.Code != 200 {
		t.Fatalf("making Dan an admin: %d %s", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"", 4},
		{"?action=workspace.invitation", 3},
		{"?action=workspace.invitation.created", 3},
		{"?action=workspace.member", 1},
		{"?action=workspace.mem", 0},
		{"?action=oauth", 0},
		{"?since=" + before.Format(time.RFC3339), 4},
		{"?since=" + before.Add(time.Hour).Format(time.RFC3339), 0},
		{"?until=" + before.Format(time.RFC3339), 0},
	} {
		if got := a.securityEvents(alice, path+tc.query); len(got) != tc.want {
			t.Errorf("Acme's log%s: %v, want %d", tc.query, actions(got), tc.want)
		}
	}

	// Two at a time, as many pages as it takes, each newest first.
	rec := a.do(alice, http.MethodGet, path+"?limit=2&action=workspace.invitation", "")
	var first []securitylog.EventBody
	decodeJSON(t, rec, &first)
	next := nextPath(t, rec.Header().Get("Link"))
	if rec.Code != 200 || len(first) != 2 || next == "" {
		t.Fatalf("the first page: %d %v, next %q", rec.Code, actions(first), next)
	}
	rest := a.securityEvents(alice, next)
	if len(rest) != 1 || rest[0].ID.String() >= first[1].ID.String() || first[1].ID.String() >= first[0].ID.String() {
		t.Errorf("the pages: %v then %v, want newest first", first, rest)
	}
	// The cursor, with other filters, or on the person's own log, is refused.
	cursor, _, _ := strings.Cut(strings.SplitN(next, "cursor=", 2)[1], "&")
	for _, p := range []string{path + "?cursor=" + cursor, "/users/me/security-events?cursor=" + cursor} {
		if rec := a.do(alice, http.MethodGet, p, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("GET %s: %d, want 422", p, rec.Code)
		}
	}
	for _, q := range []string{"?action=Workspace", "?action=workspace.", "?action=workspace..member",
		"?since=yesterday", "?since=" + before.Format(time.RFC3339) + "&until=" + before.Format(time.RFC3339),
		"?limit=101"} {
		if rec := a.do(alice, http.MethodGet, path+q, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("GET %s: %d, want 422", q, rec.Code)
		}
	}
}

// A workspace's log names its own access token as who acted, by its ID and its name, revoked or not, and never as a
// person; a person's own log shows the token's ID alone, since a token's name is its workspace's. Another workspace's
// log shows none of it.
func TestTheWorkspaceLogNamesItsTokens(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	_, made := a.makeToken(ps["Alice"].Token, acme, "Offboarding", "members:write")
	if rec := a.do(made.Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"/members/"+ps["Erin"].ID.String(),
		""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing Erin by the token: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete,
		"/workspaces/"+acme.ID.String()+"/access-tokens/"+made.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoking the token: %d %s", rec.Code, rec.Body)
	}

	byAction := map[string]securitylog.EventBody{}
	for _, e := range a.securityEvents(ps["Alice"].Token, "/workspaces/"+acme.ID.String()+"/security-events") {
		byAction[e.Action] = e
	}
	removed := byAction[securitylog.MemberRemoved].Actor
	if removed.WorkspaceAccessTokenID == nil || *removed.WorkspaceAccessTokenID != made.ID || removed.Name == nil ||
		*removed.Name != "Offboarding" || removed.UserID != nil || removed.AppID != nil {
		t.Errorf("Erin's removal, in Acme's log, by %+v: want the token, by name", removed)
	}
	for _, action := range []string{securitylog.WorkspaceTokenCreated, securitylog.WorkspaceTokenRevoked} {
		if by := byAction[action].Actor; by.UserID == nil || *by.UserID != ps["Alice"].ID ||
			by.WorkspaceAccessTokenID != nil {
			t.Errorf("%s, in Acme's log, by %+v: want Alice", action, by)
		}
	}

	var erins *securitylog.Actor
	for _, e := range a.securityEvents(ps["Erin"].Token, "/users/me/security-events") {
		if e.Action == securitylog.MemberRemoved {
			erins = &e.Actor
		}
	}
	if erins == nil || erins.WorkspaceAccessTokenID == nil || *erins.WorkspaceAccessTokenID != made.ID ||
		erins.Name != nil {
		t.Errorf("Erin's removal, in her own log, by %+v: want the token, unnamed", erins)
	}

	for _, e := range a.securityEvents(ps["Bob"].Token, "/workspaces/"+globex.ID.String()+"/security-events") {
		if e.Actor.WorkspaceAccessTokenID != nil || strings.HasPrefix(e.Action, "workspace.access_token.") {
			t.Errorf("Globex's log holds Acme's token: %+v", e)
		}
	}
}
