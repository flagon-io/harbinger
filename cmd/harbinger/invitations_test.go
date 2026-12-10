package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// to is everything sent to address, oldest first.
func (i *inbox) to(address string) []mail.Message {
	i.mu.Lock()
	defer i.mu.Unlock()
	var out []mail.Message
	for _, m := range i.sent {
		if strings.EqualFold(m.To, address) {
			out = append(out, m)
		}
	}
	return out
}

func (a *platformAPI) invite(token string, w seed.Workspace, body string) (int, tenants.Invitation) {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/workspaces/"+w.ID.String()+"/invitations", body)
	var inv tenants.Invitation
	if rec.Code == http.StatusCreated {
		decodeJSON(a.t, rec, &inv)
		if rec.Header().Get("Location") != "/workspaces/"+w.ID.String()+"/invitations/"+inv.ID.String() {
			a.t.Errorf("Location: %q", rec.Header().Get("Location"))
		}
	}
	return rec.Code, inv
}

func (a *platformAPI) invitations(token string, w seed.Workspace) (int, []tenants.Invitation) {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID.String()+"/invitations", "")
	var list []tenants.Invitation
	if rec.Code == http.StatusOK {
		decodeJSON(a.t, rec, &list)
	}
	return rec.Code, list
}

func address(name string) string { return name + "-" + uuid.NewV7().String() + "@example.test" }

// Owners and admins invite, by address or account, and each invitation is emailed with its link; members can't, and
// another workspace sees and touches none of it. Inviting an address answers alike whether or not it has an account.
func TestInvitingPeople(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	carol := ps["Carol"].Token
	nobody := address("nobody")

	if code, _ := a.invite(ps["Dan"].Token, acme, `{"email":"`+nobody+`","role":"member"}`); code != 403 {
		t.Errorf("a member inviting: %d, want 403", code)
	}
	if code, _ := a.invite(carol, acme, `{"email":"`+nobody+`","role":"owner"}`); code != 403 {
		t.Errorf("an admin inviting an owner: %d, want 403", code)
	}
	code, byEmail := a.invite(carol, acme, `{"email":"`+nobody+`","role":"member"}`)
	if code != 201 || byEmail.Email == nil || *byEmail.Email != nobody || byEmail.InvitedBy != ps["Carol"].ID ||
		byEmail.InvitedByName == nil || *byEmail.InvitedByName != "Carol" ||
		byEmail.ExpiresAt.Sub(byEmail.SentAt) != 7*24*time.Hour {
		t.Fatalf("inviting an address: %d %+v", code, byEmail)
	}
	sent := a.inbox.to(nobody)
	if len(sent) != 1 || !strings.Contains(sent[0].Subject, "Carol invited you to Acme") ||
		!strings.Contains(sent[0].Text, "https://app.useharbinger.com/invitations/"+byEmail.ID.String()) {
		t.Errorf("the email to %s: %+v", nobody, sent)
	}
	// An address with an account: the same answer, the same email.
	code, toBob := a.invite(carol, acme, `{"email":"`+ps["Bob"].Email+`","role":"member"}`)
	if code != 201 || toBob.UserID != nil || toBob.InviteeName != nil || len(a.inbox.to(ps["Bob"].Email)) != 1 {
		t.Errorf("inviting an address with an account: %d %+v", code, toBob)
	}
	upper := strings.ToUpper(nobody)
	for name, body := range map[string]string{
		"the address again, cased otherwise": `{"email":"` + upper + `","role":"member"}`,
		"a member's account":                 `{"user_id":"` + ps["Dan"].ID.String() + `","role":"member"}`,
		"nobody's account":                   `{"user_id":"` + uuid.NewV7().String() + `","role":"member"}`,
		"neither":                            `{"role":"member"}`,
		"both":                               `{"email":"` + address("x") + `","user_id":"` + ps["Bob"].ID.String() + `","role":"member"}`,
		"not an address":                     `{"email":"nope","role":"member"}`,
	} {
		if code, _ := a.invite(carol, acme, body); code != 422 {
			t.Errorf("%s: %d, want 422", name, code)
		}
	}
	code, byAccount := a.invite(ps["Alice"].Token, acme, `{"user_id":"`+ps["Bob"].ID.String()+`","role":"owner"}`)
	if code != 201 || byAccount.UserID == nil || byAccount.InviteeName == nil || *byAccount.InviteeName != "Bob" ||
		byAccount.Email != nil || len(a.inbox.to(ps["Bob"].Email)) != 2 {
		t.Errorf("inviting an account: %d %+v", code, byAccount)
	}

	if code, list := a.invitations(carol, acme); code != 200 || len(list) != 3 || list[0].ID != byAccount.ID {
		t.Errorf("Acme's invitations: %d %+v, want 3, newest first", code, list)
	}
	if code, _ := a.invitations(ps["Dan"].Token, acme); code != 403 {
		t.Errorf("a member listing them: %d, want 403", code)
	}
	if code, list := a.invitations(ps["Bob"].Token, globex); code != 200 || len(list) != 0 {
		t.Errorf("Globex's invitations: %d %+v, want none", code, list)
	}
	base := "/workspaces/" + acme.ID.String() + "/invitations/"
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodPost, byEmail.ID.String() + "/sends"}, {http.MethodDelete, byEmail.ID.String()},
	} {
		if rec := a.do(ps["Bob"].Token, tc.method, base+tc.path, ""); rec.Code != 404 {
			t.Errorf("Bob, %s Acme's invitations/%s: %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
	// Globex can't reach Acme's invitation through its own path either.
	if rec := a.do(ps["Bob"].Token, http.MethodDelete, "/workspaces/"+globex.ID.String()+"/invitations/"+byEmail.ID.String(),
		""); rec.Code != 404 {
		t.Errorf("Bob revoking Acme's invitation from Globex: %d, want 404", rec.Code)
	}

	// Resending emails it again; an admin can't touch an owner's; revoking takes it away.
	if rec := a.do(carol, http.MethodPost, base+byEmail.ID.String()+"/sends", ""); rec.Code != 200 || len(a.inbox.to(nobody)) != 2 {
		t.Errorf("resending: %d %s, %d emails", rec.Code, rec.Body, len(a.inbox.to(nobody)))
	}
	if rec := a.do(carol, http.MethodDelete, base+byAccount.ID.String(), ""); rec.Code != 403 {
		t.Errorf("an admin revoking an owner's invitation: %d, want 403", rec.Code)
	}
	if rec := a.do(carol, http.MethodDelete, base+byEmail.ID.String(), ""); rec.Code != 204 {
		t.Errorf("revoking: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(carol, http.MethodDelete, base+byEmail.ID.String(), ""); rec.Code != 404 {
		t.Errorf("revoking it again: %d, want 404", rec.Code)
	}
	if _, list := a.invitations(carol, acme); len(list) != 2 {
		t.Errorf("after revoking: %d invitations, want 2", len(list))
	}
}

// A workspace sends at most 50 invitations a day, resends counted: past that, 429. An address gets at most 5 a day:
// past that it's answered the same and not emailed.
func TestInvitationsAreLimited(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	alice := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})["Alice"]
	flooded := address("flooded")
	code, inv := a.invite(alice.Token, acme, `{"email":"`+flooded+`","role":"member"}`)
	if code != 201 {
		t.Fatalf("inviting: %d", code)
	}
	for i := range 5 {
		if rec := a.do(alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/invitations/"+inv.ID.String()+"/sends",
			""); rec.Code != 200 {
			t.Fatalf("resend %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if got := len(a.inbox.to(flooded)); got != 5 {
		t.Errorf("%d emails to one address after 6 sends, want 5", got)
	}
	for i := 6; i < 50; i++ {
		if code, _ := a.invite(alice.Token, acme, fmt.Sprintf(`{"email":%q,"role":"member"}`, address("p"))); code != 201 {
			t.Fatalf("invitation %d: %d", i+1, code)
		}
	}
	rec := a.do(alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/invitations",
		`{"email":"`+address("late")+`","role":"member"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("the 51st: %d %v, want 429 with Retry-After", rec.Code, rec.Header())
	}
}
