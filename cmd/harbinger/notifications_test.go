package main

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// verifiedAddress adds an address to someone seeded, and proves it with the code emailed to it.
func (a *platformAPI) verifiedAddress(p person, name string) identity.Email {
	a.t.Helper()
	email := address(name)
	rec := a.do(p.Token, http.MethodPost, "/users/me/emails", `{"email":"`+email+`"}`)
	var added identity.Email
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &added) != nil {
		a.t.Fatalf("adding %s: %d %s", email, rec.Code, rec.Body)
	}
	sent := a.inbox.to(email)
	if len(sent) == 0 {
		a.t.Fatalf("no code sent to %s", email)
	}
	code := strings.Fields(sent[len(sent)-1].Subject)
	rec = a.do(p.Token, http.MethodPost, "/users/me/emails/"+added.ID.String()+"/verifications",
		`{"code":"`+code[len(code)-1]+`"}`)
	if rec.Code != http.StatusOK {
		a.t.Fatalf("verifying %s: %d %s", email, rec.Code, rec.Body)
	}
	return added
}

// A person routes one workspace's notifications to another of their addresses: only for a workspace they're in, and
// only to an address of theirs. What's about that workspace goes there; what's about another, or none, goes to their
// default; security mail goes to their primary, whatever they route.
func TestRoutingAWorkspacesNotifications(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex, umbrella := workspace("Acme"), workspace("Globex"), workspace("Umbrella")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleMember}, {Workspace: globex, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleMember}, {Workspace: umbrella, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"], ps["Bob"]
	work := a.verifiedAddress(alice, "alice-acme")
	bobs := a.verifiedAddress(bob, "bob-work")

	route := func(p person, w seed.Workspace, email string) int {
		t.Helper()
		return a.do(p.Token, http.MethodPut, "/users/me/notification-settings/workspaces/"+w.ID.String(),
			`{"email_id":"`+email+`"}`).Code
	}
	if status := route(alice, acme, work.ID.String()); status != http.StatusOK {
		t.Fatalf("routing acme to her acme address: %d", status)
	}
	if status := route(alice, umbrella, work.ID.String()); status != http.StatusNotFound {
		t.Errorf("routing a workspace she isn't in: %d, want 404", status)
	}
	if status := route(alice, globex, bobs.ID.String()); status != http.StatusUnprocessableEntity {
		t.Errorf("routing to bob's address: %d, want 422", status)
	}
	if status := a.do(alice.Token, http.MethodPut, "/users/me/notification-settings/workspaces/not-a-workspace",
		`{"email_id":"`+work.ID.String()+`"}`).Code; status != http.StatusNotFound && status != http.StatusUnprocessableEntity {
		t.Errorf("routing no workspace at all: %d", status)
	}

	tell := func(p person, category string, w *uuid.UUID, subject string) {
		t.Helper()
		if err := a.p.identityClient.Tell(t.Context(), identityclient.Message{User: p.ID, Category: category,
			Workspace: (*typeid.WorkspaceID)(w), Subject: subject, Text: subject}); err != nil {
			t.Fatalf("telling: %v", err)
		}
		a.p.settle()
	}
	last := func(address string) string {
		sent := a.inbox.to(address)
		if len(sent) == 0 {
			return ""
		}
		return sent[len(sent)-1].Subject
	}
	tell(alice, identityclient.CategoryInvitations, (*uuid.UUID)(&acme.ID), "About acme")
	if got := last(work.Email); got != "About acme" {
		t.Errorf("acme's notification went elsewhere: her acme address's last is %q", got)
	}
	tell(alice, identityclient.CategoryInvitations, (*uuid.UUID)(&globex.ID), "About globex")
	if got := last(alice.Email); got != "About globex" {
		t.Errorf("globex's notification: her primary's last is %q", got)
	}
	tell(alice, identityclient.CategorySecurity, (*uuid.UUID)(&acme.ID), "Security, about acme")
	if got := last(alice.Email); got != "Security, about acme" {
		t.Errorf("security mail followed the route: her primary's last is %q", got)
	}
	tell(bob, identityclient.CategoryInvitations, (*uuid.UUID)(&globex.ID), "Bob, about globex")
	if got := last(bob.Email); got != "Bob, about globex" {
		t.Errorf("bob's: %q, want his primary, untouched by alice's routes", got)
	}

	rec := a.do(alice.Token, http.MethodGet, "/users/me/notification-settings", "")
	var s identity.NotificationSettings
	decodeJSON(t, rec, &s)
	if len(s.Workspaces) != 1 || s.Workspaces[0].WorkspaceID != acme.ID ||
		s.Workspaces[0].EmailID != work.ID {
		t.Errorf("her routes: %+v", s.Workspaces)
	}
	if rec := a.do(alice.Token, http.MethodDelete, "/users/me/notification-settings/workspaces/"+acme.ID.String(),
		""); rec.Code != http.StatusNoContent {
		t.Errorf("removing the route: %d", rec.Code)
	}
	tell(alice, identityclient.CategoryInvitations, (*uuid.UUID)(&acme.ID), "About acme, unrouted")
	if got := last(alice.Email); got != "About acme, unrouted" {
		t.Errorf("after removing the route: her primary's last is %q", got)
	}
}

// An invitation to someone's account is an invitation notification: it reaches their default address, and not at
// all once they turn invitations off, while it still waits for them in the app. An invitation to an address always
// goes to that address.
func TestInvitationsFollowNotificationSettings(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
		"Carol": nil,
	})
	alice, bob, carol := ps["Alice"], ps["Bob"], ps["Carol"]
	other := a.verifiedAddress(carol, "carol-other")
	if rec := a.do(carol.Token, http.MethodPatch, "/users/me/notification-settings",
		`{"email_id":"`+other.ID.String()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("choosing her default: %d %s", rec.Code, rec.Body)
	}

	if status, _ := a.invite(alice.Token, acme, `{"user_id":"`+carol.ID.String()+`","role":"member"}`); status !=
		http.StatusCreated {
		t.Fatalf("inviting carol's account: %d", status)
	}
	if got := a.inbox.to(other.Email); len(got) < 2 || !strings.Contains(got[len(got)-1].Subject, "invited you") {
		t.Errorf("her default address got: %+v, want the invitation", got)
	}

	if rec := a.do(carol.Token, http.MethodPatch, "/users/me/notification-settings/categories/invitations",
		`{"email":false}`); rec.Code != http.StatusOK {
		t.Fatalf("turning invitations off: %d %s", rec.Code, rec.Body)
	}
	before := len(a.inbox.to(other.Email)) + len(a.inbox.to(carol.Email))
	if status, _ := a.invite(bob.Token, globex, `{"user_id":"`+carol.ID.String()+`","role":"member"}`); status !=
		http.StatusCreated {
		t.Fatalf("inviting her account again: %d", status)
	}
	if after := len(a.inbox.to(other.Email)) + len(a.inbox.to(carol.Email)); after != before {
		t.Errorf("an invitation with invitations off was emailed")
	}
	if got := a.myInvitations(carol.Token); len(got) != 2 {
		t.Errorf("her invitations in the app: %d, want both waiting", len(got))
	}

	// To her primary address, by address: always sent, to that address.
	if status, _ := a.invite(bob.Token, globex, `{"email":"`+carol.Email+`","role":"member"}`); status !=
		http.StatusUnprocessableEntity && status != http.StatusCreated {
		t.Fatalf("inviting her address: %d", status)
	}
	fresh := address("dana")
	if status, _ := a.invite(bob.Token, globex, `{"email":"`+fresh+`","role":"member"}`); status !=
		http.StatusCreated || len(a.inbox.to(fresh)) != 1 {
		t.Errorf("inviting an address: %d, %d sent, want it emailed", status, len(a.inbox.to(fresh)))
	}
}
