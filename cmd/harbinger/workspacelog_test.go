package main

import (
	"net/http"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
)

// workspaceLog counts the workspace's security log's entries, by action.
func (a *platformAPI) workspaceLog(w uuid.UUID) map[string]int {
	a.t.Helper()
	return a.countLog(func(fn func(pgx.Tx) error) error { return database.InTenant(a.t.Context(), a.db, w, fn) },
		"securitylog.workspace_events")
}

// userLog counts a person's own security log's entries, by action.
func (a *platformAPI) userLog(user uuid.UUID) map[string]int {
	a.t.Helper()
	return a.countLog(func(fn func(pgx.Tx) error) error { return database.AsUser(a.t.Context(), a.db, user, fn) },
		"securitylog.user_events")
}

func (a *platformAPI) countLog(in func(func(pgx.Tx) error) error, table string) map[string]int {
	a.t.Helper()
	out := map[string]int{}
	if err := in(func(tx pgx.Tx) error {
		rows, err := tx.Query(a.t.Context(), `SELECT action, count(*) FROM `+table+` GROUP BY action`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var action string
			var n int
			if err := rows.Scan(&action, &n); err != nil {
				return err
			}
			out[action] = n
		}
		return rows.Err()
	}); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// Every change to a workspace and its people is written to its security log, once, in the change's transaction, and
// to the people it happened to: never to another workspace's log. A refused change writes nothing.
func TestChangesAreWrittenToTheSecurityLog(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice := ps["Alice"].Token
	frank := a.seedAccount(t, "Frank", address("frank"))
	path := "/workspaces/" + acme.ID.String()
	expect := func(what string, rec int, want int) {
		t.Helper()
		if rec != want {
			t.Fatalf("%s: %d, want %d", what, rec, want)
		}
	}

	_, toEve := a.invite(alice, acme, `{"email":"`+address("eve")+`","role":"member"}`)
	expect("revoking Eve's invitation", a.do(alice, http.MethodDelete, path+"/invitations/"+toEve.ID.String(), "").Code, 204)
	_, toFrank := a.invite(alice, acme, `{"user_id":"`+frank.ID.String()+`","role":"member"}`)
	expect("resending Frank's", a.do(alice, http.MethodPost, path+"/invitations/"+toFrank.ID.String()+"/sends", "").Code, 200)
	expect("Frank accepting", a.do(frank.Token, http.MethodPost, "/invitations/"+toFrank.ID.String()+"/acceptances", "").Code,
		201)
	expect("making Dan an admin", a.do(alice, http.MethodPatch, path+"/members/"+ps["Dan"].ID.String(),
		`{"role":"admin"}`).Code, 200)
	expect("making Carol an owner", a.do(alice, http.MethodPatch, path+"/members/"+ps["Carol"].ID.String(),
		`{"role":"owner"}`).Code, 200)
	expect("Dan making himself an owner", a.do(ps["Dan"].Token, http.MethodPatch,
		path+"/members/"+ps["Dan"].ID.String(), `{"role":"owner"}`).Code, 403)
	expect("removing Dan", a.do(alice, http.MethodDelete, path+"/members/"+ps["Dan"].ID.String(), "").Code, 204)
	expect("Frank leaving", a.do(frank.Token, http.MethodDelete, path+"/members/"+frank.ID.String(), "").Code, 204)
	expect("renaming and re-slugging", a.do(alice, http.MethodPatch, path,
		`{"name":"Acme Two","slug":"`+acme.Slug+`-two"}`).Code, 200)
	expect("deleting", a.do(alice, http.MethodDelete, path+"?confirm="+acme.Slug+"-two", "").Code, 204)

	want := map[string]int{
		securitylog.InvitationCreated:  2,
		securitylog.InvitationRevoked:  1,
		securitylog.InvitationSent:     1,
		securitylog.InvitationAccepted: 1,
		securitylog.MemberAdded:        1,
		securitylog.MemberRoleChanged:  1,
		securitylog.OwnershipGranted:   1,
		securitylog.MemberRemoved:      1,
		securitylog.MemberLeft:         1,
		securitylog.WorkspaceRenamed:   1,
		securitylog.SlugChanged:        1,
		securitylog.WorkspaceDeleted:   1,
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

	for name, tc := range map[string]struct {
		user uuid.UUID
		want map[string]int
	}{
		"Frank's": {frank.ID.UUID(), map[string]int{securitylog.InvitationAccepted: 1, securitylog.MemberLeft: 1}},
		"Dan's":   {ps["Dan"].ID.UUID(), map[string]int{securitylog.MemberRoleChanged: 1, securitylog.MemberRemoved: 1}},
		"Carol's": {ps["Carol"].ID.UUID(), map[string]int{securitylog.OwnershipGranted: 1}},
		"Alice's": {ps["Alice"].ID.UUID(), map[string]int{securitylog.WorkspaceDeleted: 1}},
		"Bob's":   {ps["Bob"].ID.UUID(), map[string]int{}},
	} {
		got := a.userLog(tc.user)
		if len(got) != len(tc.want) {
			t.Errorf("%s log: %v, want %v", name, got, tc.want)
		}
		for action, n := range tc.want {
			if got[action] != n {
				t.Errorf("%s log, %s: %d, want %d", name, action, got[action], n)
			}
		}
	}
}
