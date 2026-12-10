package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// madeToken is a workspace access token as making one answers: the token itself, shown this once.
type madeToken struct {
	tenants.WorkspaceAccessToken
	Token string `json:"token"`
}

// makeToken makes a workspace access token in w, by session, holding scopes, for 30 days.
func (a *platformAPI) makeToken(session string, w seed.Workspace, name string, scopes ...string) (int, madeToken) {
	a.t.Helper()
	expires := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	rec := a.do(session, http.MethodPost, "/workspaces/"+w.ID.String()+"/access-tokens",
		`{"name":"`+name+`","scopes":["`+strings.Join(scopes, `","`)+`"],"expires_at":"`+expires+`"}`)
	var t madeToken
	if rec.Code == http.StatusCreated {
		decodeJSON(a.t, rec, &t)
		if want := "/workspaces/" + w.ID.String() + "/access-tokens/" + t.ID.String(); rec.Header().Get("Location") != want {
			a.t.Errorf("Location: %q, want %q", rec.Header().Get("Location"), want)
		}
	}
	return rec.Code, t
}

// accessTokens lists w's tokens, by session.
func (a *platformAPI) accessTokens(session string, w seed.Workspace) []tenants.WorkspaceAccessToken {
	a.t.Helper()
	rec := a.do(session, http.MethodGet, "/workspaces/"+w.ID.String()+"/access-tokens", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("listing %s's access tokens: %d %s", w.Name, rec.Code, rec.Body)
	}
	var list []tenants.WorkspaceAccessToken
	decodeJSON(a.t, rec, &list)
	return list
}

// A workspace's token acts as the workspace, in it alone: it reads what its scopes allow there, and every other
// workspace is 404, as if it didn't exist. It does nothing a person does, nor what only a session may: 403. Owners and
// admins make, list and revoke them, from a session; a member is 403, and anyone outside the workspace 404.
func TestWorkspaceAccessTokensReachTheirWorkspaceAlone(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()

	code, made := a.makeToken(ps["Carol"].Token, acme, "Nightly sync", "members:read", "invitations:read")
	if code != http.StatusCreated || !strings.HasPrefix(made.Token, "hbw_") || made.Hint != "hbw_…"+made.Token[len(
		made.Token)-4:] || made.CreatedBy != ps["Carol"].ID || made.CreatedByName == nil ||
		*made.CreatedByName != "Carol" || len(made.Scopes) != 2 || made.LastUsedAt != nil {
		t.Fatalf("Carol making Acme's token: %d %+v", code, made)
	}
	token := made.Token
	if code, _ := a.makeToken(ps["Dan"].Token, acme, "Mine", "members:read"); code != http.StatusForbidden {
		t.Errorf("Dan, a member, making one: %d, want 403", code)
	}
	if code, _ := a.makeToken(ps["Bob"].Token, acme, "Mine", "members:read"); code != http.StatusNotFound {
		t.Errorf("Bob making one in Acme: %d, want 404", code)
	}

	// In Acme, what its scopes allow; anywhere else, 404.
	if got := members(t, a, token, acme); len(got) != 3 {
		t.Errorf("Acme's members, by its token: %d, want 3", len(got))
	}
	if code, _ := a.invitations(token, acme); code != http.StatusOK {
		t.Errorf("Acme's invitations, by its token: %d", code)
	}
	for _, path := range []string{globexPath + "/members", globexPath + "/invitations",
		"/workspaces/" + typeid.WorkspaceID(uuid.NewV7()).String() + "/members"} {
		if rec := a.do(token, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("Acme's token at %s: %d, want 404", path, rec.Code)
		}
	}
	// A scope it doesn't hold is 403, naming it.
	rec := a.do(token, http.MethodPatch, acmePath+"/members/"+ps["Dan"].ID.String(), `{"role":"admin"}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "members:write") {
		t.Errorf("changing a role without members:write: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	// What a person does, or only a session may: 403, whatever its scopes.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/users/me", ""},
		{http.MethodGet, "/workspaces", ""},
		{http.MethodPost, "/workspaces", `{"name":"Mine","slug":"mine-` + uuid.NewV7().String()[24:] + `"}`},
		{http.MethodGet, acmePath, ""},
		{http.MethodGet, acmePath + "/entitlements", ""},
		{http.MethodPatch, acmePath, `{"name":"Taken"}`},
		{http.MethodPost, acmePath + "/invitations", `{"email":"someone@example.test","role":"member"}`},
		{http.MethodGet, acmePath + "/access-tokens", ""},
		{http.MethodPost, acmePath + "/access-tokens", `{"name":"More","scopes":["members:read"],` +
			`"expires_at":"2027-01-01T00:00:00Z"}`},
		{http.MethodGet, "/personal-access-tokens", ""},
		{http.MethodGet, "/invitations", ""},
		{http.MethodGet, "/sessions", ""},
	} {
		if rec := a.do(token, tc.method, tc.path, tc.body); rec.Code != http.StatusForbidden {
			t.Errorf("Acme's token, %s %s: %d %s, want 403", tc.method, tc.path, rec.Code, rec.Body)
		}
	}

	// Its owners and admins list it, with when it was last used; a member is 403, Globex's owner 404, and Globex's
	// own list is empty.
	list := a.accessTokens(ps["Alice"].Token, acme)
	if len(list) != 1 || list[0].ID != made.ID || list[0].LastUsedAt == nil || list[0].Name != "Nightly sync" {
		t.Errorf("Acme's tokens: %+v, want the one, used", list)
	}
	if rec := a.do(ps["Dan"].Token, http.MethodGet, acmePath+"/access-tokens", ""); rec.Code != 403 {
		t.Errorf("Dan listing Acme's tokens: %d, want 403", rec.Code)
	}
	for _, path := range []string{acmePath + "/access-tokens", acmePath + "/access-tokens/" + made.ID.String()} {
		if rec := a.do(ps["Bob"].Token, http.MethodGet, path, ""); rec.Code != 404 {
			t.Errorf("Bob, GET %s: %d, want 404", path, rec.Code)
		}
	}
	if got := a.accessTokens(ps["Bob"].Token, globex); len(got) != 0 {
		t.Errorf("Globex's tokens: %+v, want none", got)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, globexPath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 404 {
		t.Errorf("Acme's token by Globex's path: %d, want 404", rec.Code)
	}
	// Revoking it from Globex leaves it alone, the answer the same.
	if rec := a.do(ps["Bob"].Token, http.MethodDelete, globexPath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 204 {
		t.Errorf("Bob revoking Acme's token from Globex: %d, want 204", rec.Code)
	}
	if got := members(t, a, token, acme); len(got) != 3 {
		t.Errorf("Acme's token, after Bob's try: %d members", len(got))
	}
	if rec := a.do(ps["Alice"].Token, http.MethodGet, acmePath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 200 {
		t.Errorf("getting it: %d %s", rec.Code, rec.Body)
	}

	// Its maker leaving changes nothing: it's the workspace's, not Carol's.
	if rec := a.do(ps["Carol"].Token, http.MethodDelete, acmePath+"/members/"+ps["Carol"].ID.String(), ""); rec.Code !=
		204 {
		t.Fatalf("Carol leaving: %d %s", rec.Code, rec.Body)
	}
	if got := members(t, a, token, acme); len(got) != 2 {
		t.Errorf("Acme's members, by its token, after its maker left: %d, want 2", len(got))
	}

	// Revoked, it's 401 at once, everywhere; gone from the list; revoking again is 204.
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, acmePath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 204 {
		t.Fatalf("Alice revoking it: %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{acmePath + "/members", globexPath + "/members", "/users/me"} {
		if rec := a.do(token, http.MethodGet, path, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("the revoked token at %s: %d, want 401", path, rec.Code)
		}
	}
	if got := a.accessTokens(ps["Alice"].Token, acme); len(got) != 0 {
		t.Errorf("Acme's tokens after revoking: %+v", got)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodGet, acmePath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 404 {
		t.Errorf("getting the revoked one: %d, want 404", rec.Code)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, acmePath+"/access-tokens/"+made.ID.String(), ""); rec.Code != 204 {
		t.Errorf("revoking it again: %d, want 204", rec.Code)
	}

	// Made and revoked once each, in Acme's log, by the people who did it; nothing in Globex's.
	log := a.workspaceLog(acme.ID.UUID())
	if log[securitylog.WorkspaceTokenCreated] != 1 || log[securitylog.WorkspaceTokenRevoked] != 1 {
		t.Errorf("Acme's log: %v, want a token made and revoked", log)
	}
	if got := a.workspaceLog(globex.ID.UUID()); len(got) != 0 {
		t.Errorf("Globex's log: %v, want nothing", got)
	}
}

// An expired token is 401 the moment it expires, with nothing cached.
func TestExpiredWorkspaceAccessTokensFail(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	_, made := a.makeToken(ps["Alice"].Token, acme, "Short", "members:read")
	if got := members(t, a, made.Token, acme); len(got) != 1 {
		t.Fatalf("before it expires: %d members", len(got))
	}
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.workspace_access_tokens
			SET created_at = now() - interval '2 days', expires_at = now() - interval '1 second' WHERE id = $1`, made.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(made.Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/members", ""); rec.Code != 401 {
		t.Errorf("expired: %d, want 401", rec.Code)
	}
	// Still listed, expired, for its owners to see.
	if got := a.accessTokens(ps["Alice"].Token, acme); len(got) != 1 || got[0].ExpiresAt == nil ||
		!got[0].ExpiresAt.Before(time.Now()) {
		t.Errorf("Acme's tokens: %+v, want the expired one", got)
	}
}

// A token made with expires_at null, explicitly, never expires: it works until it's revoked, and it's shown with no
// expiry. Leaving expires_at out is 422 (TestMakingAWorkspaceAccessToken), so nobody gets one by omission.
func TestWorkspaceAccessTokensThatNeverExpire(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	path := "/workspaces/" + acme.ID.String() + "/access-tokens"
	rec := a.do(ps["Alice"].Token, http.MethodPost, path, `{"name":"Forever","scopes":["members:read"],"expires_at":null}`)
	var made madeToken
	decodeJSON(t, rec, &made)
	if rec.Code != http.StatusCreated || made.ExpiresAt != nil || !strings.Contains(rec.Body.String(), `"expires_at":null`) {
		t.Fatalf("making one that never expires: %d %s", rec.Code, rec.Body)
	}
	// Years on, as far as the database can tell, it still works.
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.workspace_access_tokens
			SET created_at = now() - interval '5 years' WHERE id = $1`, made.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := members(t, a, made.Token, acme); len(got) != 1 {
		t.Errorf("a token that never expires, five years on: %d members", len(got))
	}
	if got := a.accessTokens(ps["Alice"].Token, acme); len(got) != 1 || got[0].ExpiresAt != nil {
		t.Errorf("Acme's tokens: %+v, want the one with no expiry", got)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, path+"/"+made.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoking it: %d", rec.Code)
	}
	if rec := a.do(made.Token, http.MethodGet, path[:len(path)-len("/access-tokens")]+"/members", ""); rec.Code != 401 {
		t.Errorf("revoked: %d, want 401", rec.Code)
	}
}

// Making or revoking a workspace's token emails each of its owners, whoever did it among them: who, the token's name,
// scopes and expiry, and a link to it. Nobody else is told: not its admins, nor the owners of another workspace, even
// one who's a member of this one.
func TestWorkspaceAccessTokensTellTheOwners(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Olive": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}, {Workspace: acme, Role: auth.RoleMember}},
	})
	_, made := a.makeToken(ps["Alice"].Token, acme, "Nightly sync", "members:read")
	for _, who := range []string{"Alice", "Olive"} {
		got := a.inbox.to(ps[who].Email)
		if len(got) != 1 {
			t.Fatalf("%s: %d emails, want 1", who, len(got))
		}
		m := got[0]
		for _, want := range []string{"A workspace access token was made in Acme", "Nightly sync", "members:read",
			ps["Alice"].Email, made.ExpiresAt.UTC().Format("2 January 2006"),
			"https://app.useharbinger.com/" + acme.Slug + "/settings/access-tokens/" + made.ID.String()} {
			if !strings.Contains(m.Subject+"\n"+m.Text, want) {
				t.Errorf("%s's email doesn't say %q:\n%s\n%s", who, want, m.Subject, m.Text)
			}
		}
		if strings.Contains(m.Text, made.Token) || strings.Contains(m.Text, made.Token[4:20]) {
			t.Errorf("%s's email carries the token", who)
		}
	}
	for _, who := range []string{"Carol", "Bob"} {
		if got := a.inbox.to(ps[who].Email); len(got) != 0 {
			t.Errorf("%s, not Acme's owner: %d emails, want none", who, len(got))
		}
	}

	// Never expiring, the email says so, and warns. Revoked, by an admin, the owners are told again.
	var forever madeToken
	rec := a.do(ps["Carol"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/access-tokens",
		`{"name":"Forever","scopes":["members:read"],"expires_at":null}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Carol making one that never expires: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &forever)
	if got := a.inbox.to(ps["Olive"].Email); len(got) != 2 || !strings.Contains(got[1].Text, "Never") ||
		!strings.Contains(got[1].Text, "never expires is a risk") || !strings.Contains(got[1].Text, ps["Carol"].Email) {
		t.Errorf("Olive's emails of one that never expires: %+v", got)
	}
	path := "/workspaces/" + acme.ID.String() + "/access-tokens/" + forever.ID.String()
	for range 2 { // revoking again changes nothing, and tells nobody
		if rec := a.do(ps["Carol"].Token, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("Carol revoking it: %d", rec.Code)
		}
	}
	for _, who := range []string{"Alice", "Olive"} {
		got := a.inbox.to(ps[who].Email)
		if len(got) != 3 || !strings.Contains(got[2].Subject, "A workspace access token was revoked in Acme") ||
			!strings.Contains(got[2].Text, "Forever") {
			t.Errorf("%s's emails after the revoking: %d, the last %+v", who, len(got), got[len(got)-1].Subject)
		}
	}
	// Another workspace's token, revoked through Acme's path, is left alone, and nobody's told.
	_, globexToken := a.makeToken(ps["Bob"].Token, globex, "Globex's", "members:read")
	before := len(a.inbox.to(ps["Bob"].Email))
	_ = a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"/access-tokens/"+globexToken.ID.String(), "")
	if got := len(a.inbox.to(ps["Bob"].Email)); got != before || before != 1 {
		t.Errorf("Bob's emails: %d, then %d, want 1 (his own token's) and nothing more", before, got)
	}
	for _, who := range []string{"Carol", "Bob"} {
		for _, m := range a.inbox.to(ps[who].Email) {
			if strings.Contains(m.Subject, "Acme") {
				t.Errorf("%s was told of Acme's token: %s", who, m.Subject)
			}
		}
	}
}

// Making one: a name, workspace scopes a workspace access token can hold, and an expiry, required, at most 366 days
// ahead; from a session signed in within 10 minutes; a retry with its Idempotency-Key answers the same, without the
// token.
func TestMakingAWorkspaceAccessToken(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	path := "/workspaces/" + acme.ID.String() + "/access-tokens"
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	for name, body := range map[string]string{
		"expires_at left out": `{"name":"x","scopes":["members:read"]}`,
		"past":                `{"name":"x","scopes":["members:read"],"expires_at":"2020-01-01T00:00:00Z"}`,
		"over 366 days":       `{"name":"x","scopes":["members:read"],"expires_at":"` + time.Now().Add(367*24*time.Hour).UTC().Format(time.RFC3339) + `"}`,
		"a user scope":        `{"name":"x","scopes":["user:read"],"expires_at":"` + soon + `"}`,
		"invitations:write":   `{"name":"x","scopes":["invitations:write"],"expires_at":"` + soon + `"}`,
		"no scope":            `{"name":"x","scopes":[],"expires_at":"` + soon + `"}`,
		"a blank name":        `{"name":"  ","scopes":["members:read"],"expires_at":"` + soon + `"}`,
	} {
		if rec := a.do(ps["Alice"].Token, http.MethodPost, path, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", name, rec.Code, rec.Body)
		}
	}

	body := `{"name":"Retried","scopes":["members:read"],"expires_at":"` + soon + `"}`
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.RemoteAddr = "[" + a.client + "]:40000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+ps["Alice"].Token)
		req.Header.Set("Idempotency-Key", "make-"+acme.ID.String())
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		return rec
	}
	var first, again madeToken
	r1 := send()
	decodeJSON(t, r1, &first)
	r2 := send()
	decodeJSON(t, r2, &again)
	if r1.Code != 201 || r2.Code != 201 || first.Token == "" || again.Token != "" || again.ID != first.ID ||
		r2.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("a retry: %d %+v, then %d %+v", r1.Code, first, r2.Code, again)
	}
	if got := a.accessTokens(ps["Alice"].Token, acme); len(got) != 1 {
		t.Errorf("after a retry: %d tokens, want 1", len(got))
	}

	a.stale(ps["Alice"].Token)
	rec := a.do(ps["Alice"].Token, http.MethodPost, path, body)
	if rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Header().Get("WWW-Authenticate"), "insufficient_user_authentication") {
		t.Errorf("from a stale session: %d %q, want 401 asking to sign in again", rec.Code,
			rec.Header().Get("WWW-Authenticate"))
	}
}

// With members:write, the workspace's token changes roles and removes people as an admin would, never an owner: it
// can't make, demote or remove one. What it does is written to the log as done by it, with no person.
func TestWorkspaceAccessTokensActAsAnAdmin(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Erin":  {{Workspace: acme, Role: auth.RoleMember}},
	})
	_, made := a.makeToken(ps["Alice"].Token, acme, "Offboarding", "members:read", "members:write")
	path := func(who string) string { return "/workspaces/" + acme.ID.String() + "/members/" + ps[who].ID.String() }
	for _, tc := range []struct {
		method, who, body string
		want              int
	}{
		{http.MethodPatch, "Dan", `{"role":"admin"}`, 200},
		{http.MethodPatch, "Dan", `{"role":"owner"}`, 403},
		{http.MethodPatch, "Alice", `{"role":"member"}`, 403},
		{http.MethodDelete, "Alice", "", 403},
		{http.MethodDelete, "Erin", "", 204},
	} {
		if rec := a.do(made.Token, tc.method, path(tc.who), tc.body); rec.Code != tc.want {
			t.Errorf("the token, %s %s %s: %d %s, want %d", tc.method, tc.who, tc.body, rec.Code, rec.Body, tc.want)
		}
	}
	var byUser, byToken *uuid.UUID
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT actor_user_id, actor_workspace_access_token_id
			FROM securitylog.workspace_events WHERE action = $1`, securitylog.MemberRemoved).Scan(&byUser, &byToken)
	}); err != nil {
		t.Fatal(err)
	}
	if byUser != nil || byToken == nil || byToken.String() != made.ID.UUID().String() {
		t.Errorf("Erin's removal, by %v and %v: want the token alone", byUser, byToken)
	}
	if got := a.userLog(ps["Erin"].ID.UUID()); got[securitylog.MemberRemoved] != 1 {
		t.Errorf("Erin's log: %v, want her removal", got)
	}
	names, err := a.p.tenantsClient.AccessTokenNames(t.Context(), acme.ID.UUID(), []uuid.UUID{*byToken, uuid.NewV7()})
	if err != nil || len(names) != 1 || names[*byToken] != "Offboarding" {
		t.Errorf("naming it for the log: %v (%v)", names, err)
	}
	if names, err := a.p.tenantsClient.AccessTokenNames(t.Context(), uuid.NewV7(), []uuid.UUID{*byToken}); err != nil ||
		len(names) != 0 {
		t.Errorf("naming it from another workspace: %v (%v), want nothing", names, err)
	}
}

// The table keeps workspaces apart by row-level security: each workspace sees its own tokens alone, a query with no
// workspace errors, and holding a token's hash sees that token alone, whatever its workspace.
func TestWorkspaceAccessTokensAreIsolated(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	_, acmes := a.makeToken(ps["Alice"].Token, acme, "Acme's", "members:read")
	_, globexes := a.makeToken(ps["Bob"].Token, globex, "Globex's", "members:read")
	ids := func(run func(func(pgx.Tx) error) error) ([]string, error) {
		var out []string
		err := run(func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `SELECT id::text FROM tenants.workspace_access_tokens ORDER BY id`)
			if err != nil {
				return err
			}
			out, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		return out, err
	}
	in := func(w uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.InTenant(t.Context(), a.db, w, fn) }
	}
	holding := func(token string) func(func(pgx.Tx) error) error {
		sum := sha256.Sum256([]byte(token))
		return func(fn func(pgx.Tx) error) error {
			return pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
				if _, err := tx.Exec(t.Context(), `SELECT set_config('app.token_hash', $1, true)`,
					hex.EncodeToString(sum[:])); err != nil {
					return err
				}
				return fn(tx)
			})
		}
	}
	for name, tc := range map[string]struct {
		run  func(func(pgx.Tx) error) error
		want string
	}{
		"Acme":                 {in(acme.ID.UUID()), acmes.ID.UUID().String()},
		"Globex":               {in(globex.ID.UUID()), globexes.ID.UUID().String()},
		"holding Acme's token": {holding(acmes.Token), acmes.ID.UUID().String()},
		"holding Globex's":     {holding(globexes.Token), globexes.ID.UUID().String()},
	} {
		if got, err := ids(tc.run); err != nil || len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s sees %v (%v), want %s alone", name, got, err, tc.want)
		}
	}
	if got, err := ids(holding("hbw_notARealTokenAtAll")); err != nil || len(got) != 0 {
		t.Errorf("holding a token that isn't one: %v (%v), want nothing", got, err)
	}
	if _, err := ids(func(fn func(pgx.Tx) error) error { return pgx.BeginFunc(t.Context(), a.db, fn) }); err == nil {
		t.Error("with no workspace and no token: no error")
	}
	// Holding a token reads it, never writes it into another workspace.
	if err := holding(acmes.Token)(func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.workspace_access_tokens SET name = 'Taken'`)
		return err
	}); err == nil {
		t.Error("holding Acme's token, with no workspace, changed it")
	}
}
