package main

import (
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps"
	"github.com/flagon-io/harbinger/services/tenants"
)

// installed registers an app in w by session, declaring a permission under members:read, publishes it, makes it a
// client secret and installs it on w, answering the app, its secret and the installation's ID.
func (a *platformAPI) installed(session string, w seed.Workspace) (app apps.App, secret, installation string) {
	a.t.Helper()
	path := "/workspaces/" + w.ID.String()
	name := "scheduler-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	body, _ := json.Marshal(map[string]any{"slug": name, "name": "Field Scheduler", "description": "Plans visits.",
		"homepage_url": "https://scheduler.example", "redirect_uris": []string{"https://scheduler.example/callback"},
		"oauth_scopes":        []map[string]string{{"name": "user:read", "reason": "Shows your name."}},
		"installation_scopes": []map[string]string{{"name": "members:read", "reason": "Assigns visits."}},
		"permissions": []map[string]any{{"name": name + ".visit:plan", "description": "Plan visits.",
			"scope": "members:read", "admins": true}}})
	rec := a.do(session, http.MethodPost, path+"/apps", string(body))
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("registering: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(a.t, rec, &app)
	rec = a.do(session, http.MethodGet, "/apps/"+app.ID.String(), "")
	decodeJSON(a.t, rec, &app)
	if app.Draft == nil {
		a.t.Fatalf("no draft: %s", rec.Body)
	}
	rec = a.doWith(session, http.MethodPatch, "/apps/"+app.ID.String()+"/versions/"+app.Draft.ID.String(),
		`{"state":"published"}`, http.Header{"Content-Type": {"application/merge-patch+json"}})
	if rec.Code != http.StatusOK {
		a.t.Fatalf("publishing: %d %s", rec.Code, rec.Body)
	}
	version := app.Draft.ID.String()
	rec = a.do(session, http.MethodPost, "/apps/"+app.ID.String()+"/client-secrets", "")
	var made struct {
		Secret string `json:"secret"`
	}
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("making a secret: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(a.t, rec, &made)
	rec = a.do(session, http.MethodPost, path+"/installations", `{"app_id":"`+app.ID.String()+`","app_version_id":"`+
		version+`"}`)
	var in apps.Installation
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("installing: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(a.t, rec, &in)
	return app, made.Secret, in.ID.String()
}

// mintInstallationToken asks the token endpoint for an installation token, as the app's client with secret.
func (a *platformAPI) mintInstallationToken(app apps.App, secret, installation string) (int, map[string]any) {
	a.t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}, "installation_id": {installation}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(a.client), 40000).String()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(app.ClientID)+
		":"+url.QueryEscape(secret))))
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// An installed app's token acts as the app, with no person, in the one workspace it's installed on: it reaches what
// its scopes' permissions allow there, and is refused beyond them, 403; every other workspace is 404, as if it didn't
// exist. The permissions the app declares are listed in its workspace, and a role there may grant them; in another
// workspace they're neither, and a role granting one is 422.
func TestInstallationTokensReachTheirScopesAlone(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()
	app, secret, installation := a.installed(ps["Alice"].Token, acme)

	status, out := a.mintInstallationToken(app, secret, installation)
	token, _ := out["access_token"].(string)
	if status != http.StatusOK || !strings.HasPrefix(token, "hbi_") || out["scope"] != "members:read" {
		t.Fatalf("minting: %d %v", status, out)
	}

	// In Acme, what members:read allows; anywhere else, 404.
	if got := members(t, a, token, acme); len(got) != 2 {
		t.Errorf("Acme's members, by the installation's token: %d, want 2", len(got))
	}
	for _, path := range []string{globexPath + "/members", "/workspaces/" + typeid.WorkspaceID(uuid.NewV7()).String() +
		"/members"} {
		if rec := a.do(token, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("the installation's token at %s: %d, want 404", path, rec.Code)
		}
	}
	// Beyond its scopes, and what a person or a session does: 403.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, acmePath + "/members/" + ps["Dan"].ID.String(), `{"role":"admin"}`},
		{http.MethodGet, acmePath + "/invitations", ""},
		{http.MethodGet, acmePath + "/teams", ""},
		{http.MethodGet, acmePath + "/access-tokens", ""},
		{http.MethodGet, acmePath + "/installations", ""},
		{http.MethodGet, "/users/me", ""},
		{http.MethodGet, "/workspaces", ""},
		{http.MethodGet, "/sessions", ""},
	} {
		if rec := a.do(token, tc.method, tc.path, tc.body); rec.Code != http.StatusForbidden {
			t.Errorf("the installation's token, %s %s: %d %s, want 403", tc.method, tc.path, rec.Code, rec.Body)
		}
	}

	// Acme's permissions list the app's, by its slug; Globex's don't.
	declared := app.Slug + ".visit:plan"
	listed := func(session string, path string) *tenants.PermissionBody {
		t.Helper()
		for next := path + "/permissions?limit=100"; next != ""; {
			rec := a.do(session, http.MethodGet, next, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("listing %s's permissions: %d %s", path, rec.Code, rec.Body)
			}
			var list []tenants.PermissionBody
			decodeJSON(t, rec, &list)
			for _, p := range list {
				if p.Name == declared {
					return &p
				}
			}
			next = ""
			if link, _, ok := strings.Cut(rec.Header().Get("Link"), `>; rel="next"`); ok {
				u, _ := url.Parse(strings.TrimPrefix(link, "<"))
				next = u.RequestURI()
			}
		}
		return nil
	}
	if p := listed(ps["Dan"].Token, acmePath); p == nil || p.App == nil || *p.App != app.Slug || p.Scope != "members:read" ||
		p.Admins != "all" || p.Members != "none" {
		t.Errorf("Acme's listing of %s: %+v", declared, p)
	}
	if p := listed(ps["Bob"].Token, globexPath); p != nil {
		t.Errorf("Globex lists %s: %+v", declared, p)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, acmePath+"/permissions", ""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob listing Acme's permissions: %d, want 404", rec.Code)
	}

	// A role in Acme may grant it; one in Globex may not.
	grant := `{"key":"planner","name":"Planner","grants":[{"permission":"` + declared + `","reach":"all"}]}`
	if rec := a.do(ps["Alice"].Token, http.MethodPost, acmePath+"/roles", grant); rec.Code != http.StatusCreated {
		t.Errorf("a role in Acme granting %s: %d %s", declared, rec.Code, rec.Body)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodPost, globexPath+"/roles", grant); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a role in Globex granting %s: %d %s, want 422", declared, rec.Code, rec.Body)
	}

	// Uninstalled, its token is 401 at once.
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, acmePath+"/installations/"+installation, ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("uninstalling: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(token, http.MethodGet, acmePath+"/members", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("an uninstalled app's token: %d, want 401", rec.Code)
	}
}
