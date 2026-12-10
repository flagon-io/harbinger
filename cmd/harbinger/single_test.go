package main

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// Single-workspace mode is about the whole install (how many workspaces it has, who may sign up to it), so each test
// here runs on a database of its own (databasetest.OpenAlone): the shared one holds every other test's workspaces.

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// signUp signs up with the address as a person would, from a client of its own: a sign-up, then the code it emails
// traded for a session. The answer is the session's, 201 with its token, or whatever refused it.
func (a *platformAPI) signUp(t *testing.T, email string) (int, string) {
	t.Helper()
	client := newClient()
	rec := a.from(client, "", http.MethodPost, "/sign-ups",
		`{"email":"`+email+`","password":"a-test-password-of-length","name":"Someone"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("signing up %s: %d %s", email, rec.Code, rec.Body)
	}
	sent := a.inbox.to(email)
	if len(sent) == 0 {
		t.Fatalf("no code sent to %s", email)
	}
	code := sixDigits.FindString(sent[len(sent)-1].Text)
	rec = a.from(client, "", http.MethodPost, "/sessions", `{"email":"`+email+`","code":"`+code+`"}`)
	return rec.Code, sessionToken(t, rec)
}

func sessionToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusCreated {
		return ""
	}
	var s struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("decoding a session: %v", err)
	}
	return s.Token
}

// hasAccount says whether the address has an account: a password signs it in only if it has.
func (a *platformAPI) hasAccount(email string) bool {
	return a.from(newClient(), "", http.MethodPost, "/sessions",
		`{"email":"`+email+`","password":"a-test-password-of-length"}`).Code == http.StatusCreated
}

func (a *platformAPI) myWorkspaces(t *testing.T, token string) []tenants.Workspace {
	t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("listing workspaces: %d %s", rec.Code, rec.Body)
	}
	var list []tenants.Workspace
	decodeJSON(t, rec, &list)
	return list
}

// In single-workspace mode, the first person to sign up makes the one workspace and owns it. After that, making
// another is refused, to its owner and to everyone else, and signing up is by invitation: an address with none is
// refused once its code proves it (no account is made), and one invited signs up and joins. Deleting the workspace
// leaves the install as it began: the next person makes it.
func TestSingleWorkspaceMode(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIOn(t, databasetest.OpenAlone(t, sources()...), remoteServices(t), config.SingleWorkspace)

	ada := address("ada")
	status, adaToken := a.signUp(t, ada)
	if status != http.StatusCreated {
		t.Fatalf("the first person signing up: %d, want 201", status)
	}
	status, acme := a.create(adaToken, "Acme", "")
	if status != http.StatusCreated || acme.Role != auth.RoleOwner {
		t.Fatalf("the first person making the workspace: %d, %q, want 201 as its owner", status, acme.Role)
	}
	if status, _ := a.create(adaToken, "Another", ""); status != http.StatusForbidden {
		t.Errorf("its owner making another: %d, want 403", status)
	}

	stranger := address("stranger")
	if status, _ := a.signUp(t, stranger); status != http.StatusForbidden {
		t.Errorf("signing up uninvited: %d, want 403", status)
	}
	if a.hasAccount(stranger) {
		t.Error("signing up uninvited made an account")
	}

	bea := address("bea")
	if status, _ := a.invite(adaToken, asSeed(acme), `{"email":"`+bea+`","role":"member"}`); status != http.StatusCreated {
		t.Fatalf("inviting Bea: %d", status)
	}
	status, beaToken := a.signUp(t, bea)
	if status != http.StatusCreated {
		t.Fatalf("signing up invited: %d, want 201", status)
	}
	invitations := a.myInvitations(beaToken)
	if len(invitations) != 1 {
		t.Fatalf("Bea's invitations: %+v, want Acme's", invitations)
	}
	if rec := a.do(beaToken, http.MethodPost, "/invitations/"+invitations[0].ID.String()+"/acceptances", ""); rec.Code !=
		http.StatusCreated {
		t.Fatalf("Bea accepting: %d %s", rec.Code, rec.Body)
	}
	if list := a.myWorkspaces(t, beaToken); len(list) != 1 || list[0].ID != acme.ID {
		t.Errorf("Bea's workspaces: %+v, want Acme alone", list)
	}
	if status, _ := a.create(beaToken, "Mine", ""); status != http.StatusForbidden {
		t.Errorf("a member making another: %d, want 403", status)
	}
	// Signing in is as ever for anyone with an account, by a code as by a password.
	if status, _ := a.signUp(t, bea); status != http.StatusCreated {
		t.Errorf("a code for an account that exists: %d, want 201", status)
	}

	if code := a.do(adaToken, http.MethodDelete, "/workspaces/"+acme.ID.String()+"?confirm="+acme.Slug, "").Code; code !=
		http.StatusNoContent {
		t.Fatalf("deleting the workspace: %d", code)
	}
	if status, _ := a.signUp(t, stranger); status != http.StatusCreated {
		t.Errorf("signing up once there's no workspace: %d, want 201", status)
	}
	if status, _ := a.create(beaToken, "Again", ""); status != http.StatusCreated {
		t.Errorf("making the workspace again once there's none: %d, want 201", status)
	}
}

// People making the one workspace at once take turns: exactly one is made.
func TestSingleWorkspaceModeAtOnce(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIOn(t, databasetest.OpenAlone(t, sources()...), remoteServices(t), config.SingleWorkspace)
	tokens := make([]string, 4)
	for i := range tokens {
		status, token := a.signUp(t, address("early"))
		if status != http.StatusCreated {
			t.Fatalf("signing up before there's a workspace: %d", status)
		}
		tokens[i] = token
	}
	statuses := make([]int, len(tokens))
	var wg sync.WaitGroup
	for i, token := range tokens {
		wg.Go(func() { statuses[i], _ = a.create(token, "Race", "") })
	}
	wg.Wait()
	made := 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			made++
		case http.StatusForbidden:
		default:
			t.Errorf("making it at once: %d, want 201 or 403", s)
		}
	}
	if made != 1 {
		t.Errorf("made at once: %d workspaces, want 1 (%v)", made, statuses)
	}
}

// An install that turns single-workspace mode on with workspaces already counts them: it makes no more, and signing
// up needs an invitation, from any of them. Each workspace stays its own: someone invited to one sees it alone, and
// the other is 404 to them.
func TestSingleWorkspaceModeTurnedOnLater(t *testing.T) {
	t.Parallel()
	pool := databasetest.OpenAlone(t, sources()...)
	multi := newPlatformAPIOn(t, pool, remoteServices(t), config.MultiWorkspace)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := multi.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	if status, _ := multi.signUp(t, address("anyone")); status != http.StatusCreated {
		t.Fatalf("signing up in multi mode: %d, want 201", status)
	}

	a := newPlatformAPIOn(t, pool, remoteServices(t), config.SingleWorkspace)
	if status, _ := a.create(ps["Alice"].Token, "Third", ""); status != http.StatusForbidden {
		t.Errorf("making a third: %d, want 403", status)
	}
	if status, _ := a.signUp(t, address("uninvited")); status != http.StatusForbidden {
		t.Errorf("signing up uninvited: %d, want 403", status)
	}
	carol := address("carol")
	if status, _ := a.invite(ps["Bob"].Token, globex, `{"email":"`+carol+`","role":"member"}`); status !=
		http.StatusCreated {
		t.Fatalf("Bob inviting Carol to Globex: %d", status)
	}
	status, carolToken := a.signUp(t, carol)
	if status != http.StatusCreated {
		t.Fatalf("signing up invited to Globex: %d, want 201", status)
	}
	if list := a.myInvitations(carolToken); len(list) != 1 || list[0].WorkspaceID != globex.ID {
		t.Errorf("Carol's invitations: %+v, want Globex's alone", list)
	}
	if code := a.do(carolToken, http.MethodGet, "/workspaces/"+acme.ID.String(), "").Code; code != http.StatusNotFound {
		t.Errorf("Carol asking for Acme: %d, want 404", code)
	}
	if list := a.myWorkspaces(t, ps["Alice"].Token); len(list) != 1 || list[0].ID != acme.ID {
		t.Errorf("Alice's workspaces: %+v, want Acme alone", list)
	}
}
