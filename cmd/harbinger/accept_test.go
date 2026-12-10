package main

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

func (a *platformAPI) myInvitations(token string) []tenants.MyInvitation {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/invitations", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("listing invitations: %d %s", rec.Code, rec.Body)
	}
	var list []tenants.MyInvitation
	decodeJSON(a.t, rec, &list)
	return list
}

// An invitation is shown to, and answered by, only the person it's for: the account it names, or someone who has
// verified its address, whether they had the account already or signed up with the address since. Anyone else, an
// address waiting for its code included, gets 404. Accepting makes them a member with its role; declining takes it
// away; neither touches another workspace's invitation to them.
func TestOnlyTheInvitedAnswer(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
		"Eve":   nil,
		"Dan":   nil,
	})
	alice, bob, eve, dan := ps["Alice"], ps["Bob"], ps["Eve"], ps["Dan"]
	waiting, later := address("waiting"), address("later")
	if rec := a.do(dan.Token, http.MethodPost, "/users/me/emails", `{"email":"`+waiting+`"}`); rec.Code != 201 {
		t.Fatalf("Dan adding an address: %d %s", rec.Code, rec.Body)
	}
	_, toEve := a.invite(alice.Token, acme, `{"email":"`+eve.Email+`","role":"admin"}`)
	_, globexToEve := a.invite(bob.Token, globex, `{"email":"`+eve.Email+`","role":"member"}`)
	_, toBob := a.invite(alice.Token, acme, `{"user_id":"`+bob.ID.String()+`","role":"member"}`)
	_, toWaiting := a.invite(alice.Token, acme, `{"email":"`+waiting+`","role":"member"}`)
	_, toLater := a.invite(alice.Token, acme, `{"email":"`+later+`","role":"member"}`)

	if list := a.myInvitations(eve.Token); len(list) != 2 || list[0].ID != globexToEve.ID || list[1].ID != toEve.ID {
		t.Errorf("Eve's invitations: %+v, want Globex's and Acme's", list)
	}
	if list := a.myInvitations(bob.Token); len(list) != 1 || list[0].ID != toBob.ID {
		t.Errorf("Bob's invitations: %+v, want Acme's to his account", list)
	}
	if list := a.myInvitations(dan.Token); len(list) != 0 {
		t.Errorf("Dan's invitations: %+v, want none: his address isn't verified", list)
	}
	for name, tc := range map[string]struct{ token, id string }{
		"Dan, to Eve's":            {dan.Token, toEve.ID.String()},
		"Bob, to Eve's":            {bob.Token, toEve.ID.String()},
		"Eve, to Bob's account":    {eve.Token, toBob.ID.String()},
		"Dan, to his unverified":   {dan.Token, toWaiting.ID.String()},
		"Alice, who sent it":       {alice.Token, toEve.ID.String()},
		"Eve, to an address later": {eve.Token, toLater.ID.String()},
	} {
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			if rec := a.do(tc.token, method, "/invitations/"+tc.id, ""); rec.Code != 404 {
				t.Errorf("%s, %s: %d, want 404", name, method, rec.Code)
			}
		}
		if rec := a.do(tc.token, http.MethodPost, "/invitations/"+tc.id+"/acceptances", ""); rec.Code != 404 {
			t.Errorf("%s, accepting: %d, want 404", name, rec.Code)
		}
	}

	rec := a.do(eve.Token, http.MethodGet, "/invitations/"+toEve.ID.String(), "")
	var got tenants.MyInvitation
	decodeJSON(t, rec, &got)
	if rec.Code != 200 || got.WorkspaceName != "Acme" || got.InvitedByName == nil || *got.InvitedByName != "Alice" ||
		got.InvitedByEmail == nil || *got.InvitedByEmail != alice.Email || got.Role != auth.RoleAdmin {
		t.Errorf("Eve's invitation: %d %+v", rec.Code, got)
	}
	// An app acting as Eve can't see or answer it: a session alone.
	if rec := a.do("hba_"+eve.ID.String(), http.MethodGet, "/invitations/"+toEve.ID.String(), ""); rec.Code != 403 {
		t.Errorf("an app's token reading an invitation: %d, want 403", rec.Code)
	}

	rec = a.do(eve.Token, http.MethodPost, "/invitations/"+toEve.ID.String()+"/acceptances", "")
	var w tenants.Workspace
	decodeJSON(t, rec, &w)
	if rec.Code != 201 || w.ID != acme.ID || w.Role != auth.RoleAdmin ||
		rec.Header().Get("Location") != "/workspaces/"+acme.ID.String() {
		t.Fatalf("Eve accepting: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(eve.Token, http.MethodGet, "/workspaces/"+acme.ID.String(), ""); rec.Code != 200 {
		t.Errorf("Eve in Acme after accepting: %d", rec.Code)
	}
	if rec := a.do(eve.Token, http.MethodPost, "/invitations/"+toEve.ID.String()+"/acceptances", ""); rec.Code != 404 {
		t.Errorf("accepting it again: %d, want 404", rec.Code)
	}
	if list := a.myInvitations(eve.Token); len(list) != 1 || list[0].ID != globexToEve.ID {
		t.Errorf("Eve's invitations after: %+v, want Globex's still", list)
	}

	if rec := a.do(bob.Token, http.MethodDelete, "/invitations/"+toBob.ID.String(), ""); rec.Code != 204 {
		t.Errorf("Bob declining: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(bob.Token, http.MethodGet, "/workspaces/"+acme.ID.String(), ""); rec.Code != 404 {
		t.Errorf("Bob in Acme after declining: %d, want 404", rec.Code)
	}
	if _, list := a.invitations(alice.Token, acme); len(list) != 2 {
		t.Errorf("Acme's invitations after: %+v, want the two to addresses", list)
	}

	// Signing up with an address is proving it: the invitation is theirs.
	newcomer := a.seedAccount(t, "Newcomer", later)
	if rec := a.do(newcomer.Token, http.MethodPost, "/invitations/"+toLater.ID.String()+"/acceptances", ""); rec.Code != 201 {
		t.Errorf("signing up with the address and accepting: %d %s", rec.Code, rec.Body)
	}
}

// An expired invitation is still shown to its person, said to be expired, and can't be accepted until it's resent.
func TestAnExpiredInvitation(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}, "Eve": nil})
	_, inv := a.invite(ps["Alice"].Token, acme, `{"email":"`+ps["Eve"].Email+`","role":"member"}`)
	err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.invitations SET expires_at = now() - interval '1 second'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if list := a.myInvitations(ps["Eve"].Token); len(list) != 0 {
		t.Errorf("listed while expired: %+v", list)
	}
	if rec := a.do(ps["Eve"].Token, http.MethodGet, "/invitations/"+inv.ID.String(), ""); rec.Code != 200 {
		t.Errorf("reading it expired: %d, want 200", rec.Code)
	}
	if rec := a.do(ps["Eve"].Token, http.MethodPost, "/invitations/"+inv.ID.String()+"/acceptances", ""); rec.Code != 422 {
		t.Errorf("accepting it expired: %d, want 422", rec.Code)
	}
	a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/invitations/"+inv.ID.String()+"/sends", "")
	if rec := a.do(ps["Eve"].Token, http.MethodPost, "/invitations/"+inv.ID.String()+"/acceptances", ""); rec.Code != 201 {
		t.Errorf("accepting it resent: %d %s", rec.Code, rec.Body)
	}
}
