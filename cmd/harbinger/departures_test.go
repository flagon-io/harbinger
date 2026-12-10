package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// appToken is an OAuth access token for the local client, from the person signed in with session approving its
// request for the default scopes, reaching workspaces: the whole flow, as the client and www would run it.
func (a *platformAPI) appToken(session string, workspaces ...uuid.UUID) string {
	a.t.Helper()
	const redirect = "http://127.0.0.1:53682/callback"
	verifier := strings.Repeat("v", 43)
	sum := sha256.Sum256([]byte(verifier))
	req, _ := json.Marshal(map[string]string{"response_type": "code", "client_id": "harbinger-local",
		"redirect_uri": redirect, "state": "xyz", "code_challenge_method": "S256",
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:])})
	rec := a.do(session, http.MethodPost, "/authorization-requests", string(req))
	var request struct {
		ID string `json:"id"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &request) != nil || request.ID == "" {
		a.t.Fatalf("asking: %d %s", rec.Code, rec.Body)
	}
	decision, _ := json.Marshal(map[string]any{"decision": "approve", "workspace_mode": "selected",
		"workspaces": typeid.IDs[typeid.WorkspaceID](workspaces)})
	rec = a.do(session, http.MethodPost, "/authorization-requests/"+request.ID+"/decisions", string(decision))
	var out struct {
		RedirectTo string `json:"redirect_to"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	u, _ := url.Parse(out.RedirectTo)
	if rec.Code != http.StatusCreated || u == nil || u.Query().Get("code") == "" {
		a.t.Fatalf("approving: %d %s", rec.Code, rec.Body)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {"harbinger-local"},
		"code": {u.Query().Get("code")}, "code_verifier": {verifier}, "redirect_uri": {redirect}}
	exchange := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	exchange.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	a.h.ServeHTTP(res, exchange)
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &tokens) != nil || tokens.AccessToken == "" {
		a.t.Fatalf("exchanging: %d %s", res.Code, res.Body)
	}
	return tokens.AccessToken
}

// Removing someone cuts their apps' access to the workspace for good: Dan's app token, granted Acme and Globex, is
// 404 in Acme once he's removed, and still 404 after he's invited back and rejoins, while it goes on working in
// Globex. Leaving Globex too leaves the grant reaching nothing, and the token stops proving him at all.
func TestRemovalCutsAppAccessForGood(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}, {Workspace: globex, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, dan := ps["Alice"].Token, ps["Dan"]
	app := a.appToken(dan.Token, acme.ID.UUID(), globex.ID.UUID())
	reach := func(when string, token string, want map[seed.Workspace]int) {
		t.Helper()
		for w, code := range want {
			if rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID.String(), ""); rec.Code != code {
				t.Errorf("%s, %s: %d %s, want %d", when, w.Name, rec.Code, rec.Body, code)
			}
		}
	}
	reach("granted", app, map[seed.Workspace]int{acme: 200, globex: 200})

	if rec := a.do(alice, http.MethodDelete, "/workspaces/"+acme.ID.String()+"/members/"+dan.ID.String(),
		""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing Dan: %d %s", rec.Code, rec.Body)
	}
	reach("removed", app, map[seed.Workspace]int{acme: 404, globex: 200})

	code, inv := a.invite(alice, acme, `{"user_id":"`+dan.ID.String()+`","role":"member"}`)
	if code != http.StatusCreated {
		t.Fatalf("inviting Dan back: %d", code)
	}
	if rec := a.do(dan.Token, http.MethodPost, "/invitations/"+inv.ID.String()+"/acceptances", ""); rec.Code != 201 {
		t.Fatalf("Dan rejoining: %d %s", rec.Code, rec.Body)
	}
	reach("rejoined, with his session", dan.Token, map[seed.Workspace]int{acme: 200})
	reach("rejoined, with the app's old token", app, map[seed.Workspace]int{acme: 404, globex: 200})

	if rec := a.do(dan.Token, http.MethodDelete, "/workspaces/"+globex.ID.String()+"/members/"+dan.ID.String(),
		""); rec.Code != http.StatusNoContent {
		t.Fatalf("Dan leaving Globex: %d %s", rec.Code, rec.Body)
	}
	reach("left the last workspace it reached", app, map[seed.Workspace]int{acme: 401, globex: 401})
}
