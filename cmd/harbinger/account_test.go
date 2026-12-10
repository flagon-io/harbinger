package main

import (
	"crypto/sha256"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/identity"
	"github.com/flagon-io/harbinger/services/tenants"
)

// deletionCheck is what deleting the account signed in with token would do.
func (a *platformAPI) deletionCheck(token string) identity.AccountDeletion {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/users/me/deletion-checks", "")
	var d identity.AccountDeletion
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &d) != nil {
		a.t.Fatalf("checking a deletion: %d %s", rec.Code, rec.Body)
	}
	return d
}

func outcomes(d identity.AccountDeletion) map[string]string {
	out := map[string]string{}
	for _, w := range d.Workspaces {
		out[w.ID.String()] = w.Outcome
	}
	return out
}

// deleteAccount deletes the account signed in with token, confirmed with confirm.
func (a *platformAPI) deleteAccount(token, confirm string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do(token, http.MethodDelete, "/users/me?confirm="+url.QueryEscape(confirm), "")
}

// staleSession makes a session's sign-in an hour old: past what confirming it's you takes.
func (a *platformAPI) staleSession(token string) {
	a.t.Helper()
	sum := sha256.Sum256([]byte(token))
	if err := pgx.BeginFunc(a.t.Context(), a.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(a.t.Context(), `UPDATE identity.sessions SET created_at = now() - interval '1 hour'
			WHERE token_hash = $1`, sum[:])
		return err
	}); err != nil {
		a.t.Fatal(err)
	}
}

// Deleting an account waits on every workspace its person is the only owner of with others in it, saying which, and
// changes nothing meanwhile; once they've handed it on, it takes them out of every workspace, deletes the one they
// were alone in, ends their app's access and their sessions, and leaves everyone else as they were.
func TestDeletingYourAccount(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex, initech, umbrella := workspace("Acme"), workspace("Globex"), workspace("Initech"),
		workspace("Umbrella")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: globex, Role: auth.RoleOwner},
			{Workspace: initech, Role: auth.RoleAdmin}},
		"Bob":   {{Workspace: acme, Role: auth.RoleMember}},
		"Carol": {{Workspace: initech, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: umbrella, Role: auth.RoleOwner}},
	})
	alice, bob, carol, dan := ps["Alice"], ps["Bob"], ps["Carol"], ps["Dan"]
	app := a.appToken(alice.Token, initech.ID.UUID())
	if status, _ := a.invite(dan.Token, umbrella, `{"user_id":"`+alice.ID.String()+`","role":"member"}`); status !=
		http.StatusCreated {
		t.Fatalf("inviting alice to umbrella: %d", status)
	}

	d := a.deletionCheck(alice.Token)
	want := map[string]string{acme.ID.String(): "blocks", globex.ID.String(): "deleted", initech.ID.String(): "left"}
	if d.Ready || !sameOutcomes(outcomes(d), want) {
		t.Errorf("alice's check: %+v, want %v and not ready", d, want)
	}
	if d := a.deletionCheck(dan.Token); !d.Ready || !sameOutcomes(outcomes(d), map[string]string{umbrella.ID.String(): "deleted"}) {
		t.Errorf("dan's check: %+v", d)
	}

	if res := a.deleteAccount(alice.Token, "someone@example.test"); res.Code != http.StatusUnprocessableEntity {
		t.Errorf("confirmed with another address: %d, want 422", res.Code)
	}
	rec := a.do(alice.Token, http.MethodDelete, "/users/me?confirm="+url.QueryEscape(strings.ToUpper(alice.Email)), "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Acme") ||
		strings.Contains(rec.Body.String(), "Globex") {
		t.Errorf("while she's acme's only owner: %d %s, want 409 naming acme alone", rec.Code, rec.Body)
	}
	for _, w := range []seed.Workspace{acme, globex, initech} {
		if rec := a.do(alice.Token, http.MethodGet, "/workspaces/"+w.ID.String(), ""); rec.Code != http.StatusOK {
			t.Errorf("%s after the refusal: %d, want hers still", w.Name, rec.Code)
		}
	}

	// She hands acme to bob, and confirms it's her.
	if rec := a.do(alice.Token, http.MethodPatch, "/workspaces/"+acme.ID.String()+"/members/"+bob.ID.String(),
		`{"role":"owner"}`); rec.Code != http.StatusOK {
		t.Fatalf("making bob an owner: %d %s", rec.Code, rec.Body)
	}
	if d := a.deletionCheck(alice.Token); !d.Ready || outcomes(d)[acme.ID.String()] != "left" {
		t.Errorf("once bob owns acme too: %+v", d)
	}
	stale := a.signInAgain(alice)
	a.staleSession(stale)
	if res := a.deleteAccount(stale, alice.Email); res.Code != http.StatusUnauthorized ||
		!strings.Contains(res.Header().Get("WWW-Authenticate"), "insufficient_user_authentication") {
		t.Errorf("from an old session: %d %q, want 401 asking to confirm", res.Code,
			res.Header().Get("WWW-Authenticate"))
	}
	if res := a.deleteAccount(alice.Token, " "+alice.Email+" "); res.Code != http.StatusNoContent {
		t.Fatalf("deleting her account: %d", res.Code)
	}

	for _, token := range []string{alice.Token, stale, app} {
		if rec := a.do(token, http.MethodGet, "/workspaces", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("her credential after: %d, want 401", rec.Code)
		}
	}
	if rec := a.from(newClient(), "", http.MethodPost, "/sessions",
		`{"email":"`+alice.Email+`","password":"a-test-password-of-length"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("signing in as her: %d, want 401", rec.Code)
	}
	sent := a.inbox.to(alice.Email)
	if len(sent) == 0 || sent[len(sent)-1].Subject != "Your Harbinger account was deleted" {
		t.Errorf("her last email: %+v", sent)
	}
	for who, w := range map[person]seed.Workspace{bob: acme, carol: initech} {
		var members []tenants.Member
		rec := a.do(who.Token, http.MethodGet, "/workspaces/"+w.ID.String()+"/members", "")
		decodeJSON(t, rec, &members)
		if rec.Code != http.StatusOK || slices.ContainsFunc(members, func(m tenants.Member) bool {
			return m.ID == alice.ID
		}) || len(members) != 1 {
			t.Errorf("%s's members after: %d %s, want its other member alone", w.Name, rec.Code, rec.Body)
		}
	}
	entries, err := securitylog.UserExport(t.Context(), a.db, alice.ID.UUID())
	if err != nil || !slices.ContainsFunc(entries, func(e securitylog.UserEntry) bool {
		return e.Action == securitylog.AccountDeleted
	}) {
		t.Errorf("her log after: %v %+v, want the deletion in it", err, entries)
	}
	if n, status := a.invitationCount(dan.Token, umbrella); status != http.StatusOK || n != 0 {
		t.Errorf("umbrella's invitations after: %d (%d), want hers gone", n, status)
	}
	if rec := a.do(dan.Token, http.MethodGet, "/workspaces/"+umbrella.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("dan's workspace after: %d", rec.Code)
	}
	for w, want := range map[seed.Workspace]int{globex: 0, acme: 1, initech: 1} {
		var n int
		if err := database.InTenant(t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.workspaces WHERE id = $1`, w.ID).Scan(&n)
		}); err != nil || n != want {
			t.Errorf("%s's row after: %d %v, want %d", w.Name, n, err, want)
		}
	}
}

// invitationCount is how many invitations a workspace has waiting.
func (a *platformAPI) invitationCount(token string, w seed.Workspace) (count, status int) {
	a.t.Helper()
	status, list := a.invitations(token, w)
	return len(list), status
}

// signInAgain starts another session for someone seeded, by their password.
func (a *platformAPI) signInAgain(p person) string {
	a.t.Helper()
	rec := a.from(newClient(), "", http.MethodPost, "/sessions",
		`{"email":"`+p.Email+`","password":"a-test-password-of-length"}`)
	var s struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
		a.t.Fatalf("signing in again: %d %s", rec.Code, rec.Body)
	}
	return s.Token
}

func sameOutcomes(got, want map[string]string) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

// An export holds everything a person's account does, from every service, and never a secret: two people's exports
// each hold their own alone, and asking writes to the person's security log.
func TestExportingYourAccount(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"], ps["Bob"]
	app := a.appToken(alice.Token, acme.ID.UUID())
	rec := a.do(alice.Token, http.MethodPost, "/personal-access-tokens",
		`{"name":"Deploy script","scopes":["user:read"],"expires_at":null}`)
	var made struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &made) != nil {
		t.Fatalf("making a token: %d %s", rec.Code, rec.Body)
	}
	if status, _ := a.invite(bob.Token, globex, `{"user_id":"`+alice.ID.String()+`","role":"admin"}`); status !=
		http.StatusCreated {
		t.Fatalf("inviting alice: %d", status)
	}

	export := func(p person) (identity.AccountExport, string) {
		t.Helper()
		rec := a.do(p.Token, http.MethodPost, "/users/me/exports", "")
		var e identity.AccountExport
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &e) != nil ||
			!strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="harbinger-account-`) {
			t.Fatalf("exporting: %d %q %s", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body)
		}
		return e, rec.Body.String()
	}
	e, body := export(alice)
	if e.User.ID != alice.ID || e.User.Email != alice.Email || len(e.Sessions) == 0 ||
		len(e.PersonalAccessTokens) != 1 || e.PasswordSetAt == nil {
		t.Errorf("her account: %+v", e)
	}
	if len(e.Workspaces) != 1 || e.Workspaces[0].ID != acme.ID || e.Workspaces[0].Role != "owner" {
		t.Errorf("her workspaces: %+v", e.Workspaces)
	}
	if len(e.Invitations) != 1 || e.Invitations[0].WorkspaceID != globex.ID {
		t.Errorf("her invitations: %+v", e.Invitations)
	}
	if len(e.Authorizations) != 1 || len(e.Authorizations[0].Workspaces) != 1 ||
		e.Authorizations[0].Workspaces[0] != acme.ID {
		t.Errorf("her apps: %+v", e.Authorizations)
	}
	if !slices.ContainsFunc(e.SecurityLog, func(ev identity.ExportedEvent) bool {
		return ev.Action == "account.exported"
	}) {
		t.Errorf("her log: %+v, want the export in it", e.SecurityLog)
	}
	for _, secret := range []string{alice.Token, made.Token, app, "a-test-password-of-length", "$argon2id$"} {
		if strings.Contains(body, secret) {
			t.Errorf("her export holds a secret")
		}
	}
	b, body := export(bob)
	if len(b.Workspaces) != 1 || b.Workspaces[0].ID != globex.ID || len(b.Authorizations) != 0 ||
		len(b.PersonalAccessTokens) != 0 || len(b.Invitations) != 0 {
		t.Errorf("bob's export: %+v", b)
	}
	if strings.Contains(body, alice.Email) || strings.Contains(body, acme.ID.String()) {
		t.Errorf("bob's export holds something of alice's")
	}

	a.staleSession(alice.Token)
	if rec := a.do(alice.Token, http.MethodPost, "/users/me/exports", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("from an old session: %d, want 401", rec.Code)
	}
	if rec := a.do(made.Token, http.MethodPost, "/users/me/exports", ""); rec.Code != http.StatusForbidden {
		t.Errorf("by a token: %d, want 403", rec.Code)
	}
}
