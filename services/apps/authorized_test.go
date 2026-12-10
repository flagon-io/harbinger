package apps

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// call sends method to path as p, with body (nil for none), and decodes the answer into out.
func (c *consent) call(method string, p auth.Principal, path string, body, out any) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(auth.WithPrincipal(req.Context(), p))
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	if out != nil {
		_ = json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec
}

// codeForAll is a code from user's approval of the coding agent's default request, reaching every workspace of theirs.
func (c *consent) codeForAll(user uuid.UUID) string {
	c.t.Helper()
	p := session(user, time.Minute)
	var req AuthorizationRequest
	if rec := c.post(p, "/authorization-requests", params(nil), &req); rec.Code != http.StatusCreated {
		c.t.Fatalf("POST /authorization-requests: %d %s", rec.Code, rec.Body)
	}
	var out Decision
	rec := c.post(p, "/authorization-requests/"+req.ID.String()+"/decisions",
		map[string]any{"decision": "approve", "workspace_mode": "all"}, &out)
	u, _ := url.Parse(out.RedirectTo)
	if rec.Code != http.StatusCreated || u.Query().Get("code") == "" {
		c.t.Fatalf("approving every workspace: %d %s", rec.Code, rec.Body)
	}
	return u.Query().Get("code")
}

// grantOf is the ID of user's one grant, as they list it.
func (c *consent) grantOf(user uuid.UUID) AuthorizedApp {
	c.t.Helper()
	var list []AuthorizedApp
	if rec := c.call(http.MethodGet, session(user, time.Hour), "/authorized-apps", nil, &list); rec.Code !=
		http.StatusOK || len(list) != 1 {
		c.t.Fatalf("GET /authorized-apps: %d %s, want one", rec.Code, rec.Body)
	}
	return list[0]
}

// alice authorizes the coding agent in acme and globex, and narrows it, a scope and then a workspace at a time: each
// applies at once to the tokens it already holds, the refreshed ones too, and is logged to her and to the workspace
// it leaves. Narrowing never widens, and bob can neither see nor change hers.
func TestNarrowingAppliesToLiveTokens(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	aliceID, bobID := uuid.NewV7(), uuid.NewV7()
	alice, bob := session(aliceID, time.Hour), session(bobID, time.Hour)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	tokens := c.pair(c.token(exchange(c.code(aliceID, nil, acme, globex), nil)))
	grant := c.grantOf(aliceID)
	path := "/authorized-apps/" + grant.ID.String()
	if grant.App.Name != "A coding agent" || grant.App.Host != "agent.example" || grant.App.Verified ||
		grant.WorkspaceMode != "selected" || len(grant.Workspaces) != 2 ||
		strings.Join(grant.Scopes, " ") != "user:read workspaces:read" || grant.LastUsedAt != nil {
		t.Errorf("alice's grant: %+v", grant)
	}

	if !c.live(tokens.access) { // its first use, which the grant now shows
		t.Fatal("alice's token doesn't work")
	}
	var got AuthorizedApp
	if rec := c.call(http.MethodGet, alice, path, nil, &got); rec.Code != http.StatusOK || got.LastUsedAt == nil {
		t.Errorf("GET %s after a use: %d %s", path, rec.Code, rec.Body)
	}
	if rec := c.call(http.MethodGet, bob, path, nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("bob getting alice's grant: %d, want 404", rec.Code)
	}
	var bobs []AuthorizedApp
	if rec := c.call(http.MethodGet, bob, "/authorized-apps", nil, &bobs); rec.Code != http.StatusOK ||
		len(bobs) != 0 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("bob's grants: %d %s, want []", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"nothing", map[string]any{}},
		{"a scope it doesn't hold", map[string]any{"scopes": []string{"user:read", "workspaces:write"}}},
		{"no scopes", map[string]any{"scopes": []string{}}},
		{"a workspace it doesn't reach", map[string]any{"workspaces": []string{typeid.WorkspaceID(acme).String(),
			typeid.WorkspaceID(databasetest.NewTenant()).String()}}},
		{"not a workspace", map[string]any{"workspaces": []string{"acme"}}},
	} {
		if rec := c.call(http.MethodPatch, alice, path, tc.body, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("narrowing to %s: %d %s, want 422", tc.name, rec.Code, rec.Body)
		}
	}
	if rec := c.call(http.MethodPatch, bob, path, map[string]any{"scopes": []string{"user:read"}}, nil); rec.Code !=
		http.StatusNotFound {
		t.Errorf("bob narrowing alice's grant: %d, want 404", rec.Code)
	}

	rec := c.call(http.MethodPatch, alice, path, map[string]any{"scopes": []string{"user:read"}}, &got)
	if rec.Code != http.StatusOK || !slices.Equal(got.Scopes, []string{"user:read"}) || len(got.Workspaces) != 2 {
		t.Fatalf("narrowing to user:read: %d %s", rec.Code, rec.Body)
	}
	p, err := c.svc.authenticate(t.Context(), tokens.access)
	if err != nil || !slices.Equal(p.Scopes, []string{"user:read"}) || len(p.Workspaces) != 2 {
		t.Errorf("her live token after narrowing its scopes: %+v %v", p, err)
	}

	rec = c.call(http.MethodPatch, alice, path, map[string]any{"workspaces": []string{typeid.WorkspaceID(globex).String()}}, &got)
	if rec.Code != http.StatusOK || !slices.Equal(got.Workspaces, []typeid.WorkspaceID{typeid.WorkspaceID(globex)}) {
		t.Fatalf("narrowing to globex: %d %s", rec.Code, rec.Body)
	}
	p, err = c.svc.authenticate(t.Context(), tokens.access)
	if err != nil || !slices.Equal(p.Workspaces, []uuid.UUID{globex}) {
		t.Errorf("her live token after narrowing its workspaces: %v %v", p.Workspaces, err)
	}

	// A refresh, after, gets no more than the grant holds now, and growing the grant again doesn't widen the tokens
	// issued before it narrowed.
	refreshed := c.pair(c.token(refreshing(tokens.refresh, nil)))
	if r, err := c.svc.authenticate(t.Context(), refreshed.access); err != nil ||
		!slices.Equal(r.Scopes, []string{"user:read"}) {
		t.Errorf("a refreshed token: %v %v, want user:read alone", r.Scopes, err)
	} else if p.CredentialCreatedAt.IsZero() || !r.CredentialCreatedAt.Equal(p.CredentialCreatedAt) ||
		r.CredentialExpiresAt.Before(p.CredentialExpiresAt) ||
		time.Until(r.CredentialExpiresAt) > AccessTokenLifetime {
		// A workspace's maximum token lifetime holds the line's age to it: made is when the family began.
		t.Errorf("a refreshed token's times: made %v, expires %v; first made %v, expires %v",
			r.CredentialCreatedAt, r.CredentialExpiresAt, p.CredentialCreatedAt, p.CredentialExpiresAt)
	}
	c.code(aliceID, nil, globex) // she grants workspaces:read again
	if p, err := c.svc.authenticate(t.Context(), refreshed.access); err != nil ||
		!slices.Equal(p.Scopes, []string{"user:read"}) {
		t.Errorf("a token issued before she grew the grant again: %v %v, want user:read alone", p.Scopes, err)
	}

	narrowed := securitylog.AuthorizationNarrowed
	if c.logged(aliceID, narrowed) != 2 || c.inWorkspace(acme, narrowed) != 1 || c.inWorkspace(globex, narrowed) != 0 {
		t.Errorf("the logs: alice %d, acme %d, globex %d, want 2, 1 and 0", c.logged(aliceID, narrowed),
			c.inWorkspace(acme, narrowed), c.inWorkspace(globex, narrowed))
	}

	// A grant to every workspace narrowed to some becomes one to those alone, which she must be in.
	carolID := uuid.NewV7()
	carol := session(carolID, time.Hour)
	c.code(carolID, nil, acme)
	c.codeForAll(carolID)
	all := c.grantOf(carolID)
	if all.WorkspaceMode != "all" || len(all.Workspaces) != 0 {
		t.Fatalf("carol's grant to every workspace: %+v", all)
	}
	if rec := c.call(http.MethodPatch, carol, "/authorized-apps/"+all.ID.String(),
		map[string]any{"workspaces": []string{typeid.WorkspaceID(c.outsider).String()}}, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("narrowing to a workspace she isn't in: %d, want 422", rec.Code)
	}
	if rec := c.call(http.MethodPatch, carol, "/authorized-apps/"+all.ID.String(),
		map[string]any{"workspaces": []string{typeid.WorkspaceID(globex).String()}}, &got); rec.Code != http.StatusOK ||
		got.WorkspaceMode != "selected" || !slices.Equal(got.Workspaces, []typeid.WorkspaceID{typeid.WorkspaceID(globex)}) {
		t.Errorf("narrowing every workspace to globex: %d %s", rec.Code, rec.Body)
	}
}

// Revoking ends every token the app holds at once, and is logged to the person and each workspace it reached; it's
// idempotent, and leaves another person's alone.
func TestRevokingEndsTokens(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	aliceID, bobID := uuid.NewV7(), uuid.NewV7()
	alice, bob := session(aliceID, time.Hour), session(bobID, time.Hour)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	first := c.pair(c.token(exchange(c.code(aliceID, nil, acme), nil)))
	second := c.pair(c.token(exchange(c.code(aliceID, nil, acme), nil))) // another device
	path := "/authorized-apps/" + c.grantOf(aliceID).ID.String()

	if rec := c.call(http.MethodDelete, bob, path, nil, nil); rec.Code != http.StatusNoContent || !c.live(first.access) {
		t.Errorf("bob revoking alice's grant: %d, and it's left alone: %v", rec.Code, c.live(first.access))
	}
	for range 2 {
		if rec := c.call(http.MethodDelete, alice, path, nil, nil); rec.Code != http.StatusNoContent {
			t.Errorf("revoking: %d %s, want 204", rec.Code, rec.Body)
		}
	}
	if c.live(first.access) || c.live(second.access) {
		t.Error("a revoked grant's tokens still work")
	}
	if status, _ := c.token(refreshing(first.refresh, nil)); status == http.StatusOK {
		t.Error("a revoked grant's refresh token still works")
	}
	if rec := c.call(http.MethodGet, alice, path, nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("getting a revoked grant: %d, want 404", rec.Code)
	}
	revoked := securitylog.AuthorizationRevoked
	if c.logged(aliceID, revoked) != 1 || c.inWorkspace(acme, revoked) != 1 || c.inWorkspace(globex, revoked) != 0 {
		t.Errorf("the logs: alice %d, acme %d, globex %d, want 1, 1 and 0", c.logged(aliceID, revoked),
			c.inWorkspace(acme, revoked), c.inWorkspace(globex, revoked))
	}
}

// A person's list sorts as asked, a page at a time.
func TestAuthorizedAppsSort(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	aliceID := uuid.NewV7()
	alice := session(aliceID, time.Hour)
	acme := databasetest.NewTenant()
	coding := c.pair(c.token(exchange(c.code(aliceID, nil, acme), nil)))
	c.code(aliceID, map[string]any{"client_id": hostedAgent,
		"redirect_uri": "https://chat.example/api/mcp/auth_callback"}, acme)
	c.live(coding.access) // the coding agent was used; the hosted one never

	for sort, want := range map[string][]string{
		"":          {"A hosted agent", "A coding agent"}, // granted, newest first
		"granted":   {"A hosted agent", "A coding agent"},
		"name":      {"A coding agent", "A hosted agent"},
		"last_used": {"A coding agent", "A hosted agent"},
	} {
		var names []string
		next := "/authorized-apps?limit=1&sort=" + sort
		if sort == "" {
			next = "/authorized-apps?limit=1"
		}
		for next != "" && len(names) < 5 {
			var page []AuthorizedApp
			rec := c.call(http.MethodGet, alice, next, nil, &page)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: %d %s", next, rec.Code, rec.Body)
			}
			for _, a := range page {
				names = append(names, a.App.Name)
			}
			next = ""
			if link := rec.Header().Get("Link"); link != "" {
				u, _ := url.Parse(strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`))
				next = u.RequestURI()
			}
		}
		if !slices.Equal(names, want) {
			t.Errorf("sorted by %q: %v, want %v", sort, names, want)
		}
	}
}

// roster stands in for tenants with named memberships: each workspace's members and their roles.
type roster struct {
	names map[uuid.UUID]string
	roles map[uuid.UUID]map[uuid.UUID]auth.Role
}

func (r roster) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	if role, ok := r.roles[workspace][user]; ok {
		return auth.Membership{Workspace: workspace, Role: role}, nil
	}
	return auth.Membership{}, auth.ErrNoWorkspace
}

func (r roster) Roster(_ context.Context, workspace uuid.UUID) (tenantsclient.Roster, error) {
	members, ok := r.roles[workspace]
	if !ok {
		return tenantsclient.Roster{}, auth.ErrNoWorkspace
	}
	out := tenantsclient.Roster{Name: r.names[workspace], Members: []typeid.UserID{}, Managers: []typeid.UserID{}}
	for u, role := range members {
		out.Members = append(out.Members, typeid.UserID(u))
		if role == auth.RoleOwner || role == auth.RoleAdmin {
			out.Managers = append(out.Managers, typeid.UserID(u))
		}
	}
	return out, nil
}

func (r roster) UserWorkspaces(_ context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for w, members := range r.roles {
		if _, ok := members[user]; ok {
			out = append(out, w)
		}
	}
	return out, nil
}

func (r roster) WorkspaceNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if name, ok := r.names[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

// sessions stands in for identity at the edge: each secret is someone's session.
type sessions map[string]auth.Principal

func (s sessions) Authenticate(_ context.Context, secret string) (auth.Principal, error) {
	if p, ok := s[secret]; ok {
		return p, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

// A workspace's owners and admins see the apps its members let into it, through the edge: a grant reaching it by
// its row, and a grant to every workspace of a member's, never a grant reaching only another workspace. A member is
// 403 in their own workspace and anyone is 404 in a workspace they aren't in. Removing takes the workspace from the
// grant alone: a grant left reaching nothing has its tokens revoked; a grant to every workspace keeps the others its
// person is in. Each removal is logged to the workspace and the person, who's told.
func TestWorkspaceAuthorizedApps(t *testing.T) {
	t.Parallel()
	admin, member, alice, bob, carol, globexAdmin := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(),
		uuid.NewV7(), uuid.NewV7()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	people := roster{names: map[uuid.UUID]string{acme: "Acme Supply", globex: "Globex"},
		roles: map[uuid.UUID]map[uuid.UUID]auth.Role{
			acme: {admin: auth.RoleAdmin, member: auth.RoleMember, alice: auth.RoleMember, carol: auth.RoleMember},
			globex: {globexAdmin: auth.RoleOwner, alice: auth.RoleMember, bob: auth.RoleMember,
				carol: auth.RoleMember},
		}}
	c := newConsentWith(t, people)
	aliceToken := c.pair(c.token(exchange(c.code(alice, nil, acme), nil))).access
	bobToken := c.pair(c.token(exchange(c.code(bob, nil, globex), nil))).access
	carolToken := c.pair(c.token(exchange(c.codeForAll(carol), nil))).access
	aliceGrant, carolGrant := c.grantOf(alice).ID, c.grantOf(carol).ID

	secrets := sessions{}
	for _, u := range []uuid.UUID{admin, member, alice, bob, carol, globexAdmin} {
		secrets["session-"+u.String()] = session(u, time.Hour)
	}
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest, PublicURL: testAPI},
		server.Edge{Credentials: secrets, Workspaces: people}, c.svc)
	send := func(method string, as uuid.UUID, path string, out any) int {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer session-"+as.String())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if out != nil {
			_ = json.Unmarshal(rec.Body.Bytes(), out)
		}
		return rec.Code
	}
	apps := func(w uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(w).String() + "/authorized-apps" }

	var list []WorkspaceAuthorizedApp
	if code := send(http.MethodGet, admin, apps(acme), &list); code != http.StatusOK || len(list) != 2 {
		t.Fatalf("acme's admin listing: %d %+v, want alice's and carol's", code, list)
	}
	byMember := map[string]WorkspaceAuthorizedApp{}
	for _, a := range list {
		byMember[a.Member.ID.UUID().String()] = a
	}
	if a := byMember[alice.String()]; a.ID != aliceGrant || a.WorkspaceMode != "selected" ||
		a.App.Name != "A coding agent" || a.Member.Email != alice.String()+"@example.test" ||
		strings.Join(a.Scopes, " ") != "user:read workspaces:read" {
		t.Errorf("alice's, as acme sees it: %+v", a)
	}
	if a := byMember[carol.String()]; a.ID != carolGrant || a.WorkspaceMode != "all" {
		t.Errorf("carol's, as acme sees it: %+v", a)
	}
	if code := send(http.MethodGet, globexAdmin, apps(globex), &list); code != http.StatusOK || len(list) != 2 ||
		slices.ContainsFunc(list, func(a WorkspaceAuthorizedApp) bool { return a.ID == aliceGrant }) {
		t.Errorf("globex's owner listing: %d %+v, want bob's and carol's, never alice's", code, list)
	}
	for _, tc := range []struct {
		name   string
		as     uuid.UUID
		method string
		path   string
		want   int
	}{
		{"a member listing their own workspace's", member, http.MethodGet, apps(acme), http.StatusForbidden},
		{"a member listing another's", member, http.MethodGet, apps(globex), http.StatusNotFound},
		{"globex's owner listing acme's", globexAdmin, http.MethodGet, apps(acme), http.StatusNotFound},
		{"a member removing", member, http.MethodDelete, apps(acme) + "/" + aliceGrant.String(), http.StatusForbidden},
		{"globex's owner removing from acme", globexAdmin, http.MethodDelete, apps(acme) + "/" + aliceGrant.String(),
			http.StatusNotFound},
		{"globex's owner removing a grant not reaching it", globexAdmin, http.MethodDelete,
			apps(globex) + "/" + aliceGrant.String(), http.StatusNotFound},
		{"removing no grant", admin, http.MethodDelete, apps(acme) + "/" + typeid.AuthorizationID(uuid.NewV7()).String(),
			http.StatusNotFound},
		{"removing not a grant's ID", admin, http.MethodDelete, apps(acme) + "/x", http.StatusUnprocessableEntity},
		{"removing by another type's ID", admin, http.MethodDelete, apps(acme) + "/" + typeid.AppID(aliceGrant.UUID()).String(),
			http.StatusUnprocessableEntity},
	} {
		if code := send(tc.method, tc.as, tc.path, nil); code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, code, tc.want)
		}
	}
	if !c.live(aliceToken) || !c.live(bobToken) || !c.live(carolToken) {
		t.Fatal("a refused request changed a grant")
	}

	// alice's grant reached acme alone: removed, it reaches nothing, and her token stops working.
	if code := send(http.MethodDelete, admin, apps(acme)+"/"+aliceGrant.String(), nil); code != http.StatusNoContent {
		t.Fatalf("acme's admin removing alice's: %d", code)
	}
	if c.live(aliceToken) {
		t.Error("alice's token still works with its one workspace removed")
	}
	if code := send(http.MethodDelete, admin, apps(acme)+"/"+aliceGrant.String(), nil); code != http.StatusNotFound {
		t.Errorf("removing it again: %d, want 404", code)
	}

	// carol's grant to every workspace keeps globex, the other she's in, and her token goes on working there.
	if code := send(http.MethodDelete, admin, apps(acme)+"/"+carolGrant.String(), nil); code != http.StatusNoContent {
		t.Fatalf("acme's admin removing carol's: %d", code)
	}
	p, err := c.svc.authenticate(t.Context(), carolToken)
	if err != nil || p.AllWorkspaces || !slices.Equal(p.Workspaces, []uuid.UUID{globex}) {
		t.Errorf("carol's token after acme took her grant: %+v %v, want globex alone", p, err)
	}
	if code := send(http.MethodGet, admin, apps(acme), &list); code != http.StatusOK || len(list) != 0 {
		t.Errorf("acme's list after both: %d %+v, want none", code, list)
	}
	if code := send(http.MethodGet, globexAdmin, apps(globex), &list); code != http.StatusOK || len(list) != 2 {
		t.Errorf("globex's list after acme's removals: %d %+v, want bob's and carol's", code, list)
	}

	removed := securitylog.AuthorizationWorkspaceRemoved
	if c.inWorkspace(acme, removed) != 2 || c.inWorkspace(globex, removed) != 0 || c.logged(alice, removed) != 1 ||
		c.logged(carol, removed) != 1 || c.logged(bob, removed) != 0 {
		t.Errorf("the logs: acme %d, globex %d, alice %d, carol %d, bob %d", c.inWorkspace(acme, removed),
			c.inWorkspace(globex, removed), c.logged(alice, removed), c.logged(carol, removed), c.logged(bob, removed))
	}
	for _, who := range []uuid.UUID{alice, carol} {
		if sent := c.letters.to(who); !slices.Contains(sent, "An app lost access to one of your workspaces") {
			t.Errorf("%v was told: %v", who, sent)
		}
	}
	if slices.Contains(c.letters.to(bob), "An app lost access to one of your workspaces") {
		t.Error("bob was told of a removal that wasn't his")
	}
}

// A workspace's owners and admins see which servers each app reaching it has signed in to, and can list only those
// that signed in to one: the MCP server's are its agents. An app approved but never exchanged has signed in to none,
// and is in neither. Another workspace's are never listed, whatever the server, and an unknown server is 422.
func TestWorkspaceAuthorizedAppsByServer(t *testing.T) {
	t.Parallel()
	admin, globexOwner, alice, bob, carol, dave := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(),
		uuid.NewV7(), uuid.NewV7()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	people := roster{names: map[uuid.UUID]string{acme: "Acme Supply", globex: "Globex"},
		roles: map[uuid.UUID]map[uuid.UUID]auth.Role{
			acme:   {admin: auth.RoleAdmin, alice: auth.RoleMember, bob: auth.RoleMember, dave: auth.RoleMember},
			globex: {globexOwner: auth.RoleOwner, alice: auth.RoleMember, carol: auth.RoleMember},
		}}
	c := newConsentWith(t, people)
	mcp := map[string]any{"resource": []string{testMCP}}
	toMCP := map[string]string{"resource": testMCP}
	for _, signIn := range []struct {
		who  uuid.UUID
		code string
		with map[string]string
	}{
		{alice, c.code(alice, mcp, acme), toMCP},
		{bob, c.code(bob, nil, acme), nil},
		{carol, c.code(carol, mcp, globex), toMCP},
	} {
		if status, out := c.token(exchange(signIn.code, signIn.with)); status != http.StatusOK {
			t.Fatalf("%v signing in: %d %v", signIn.who, status, out)
		}
	}
	c.code(dave, nil, acme) // approved, never exchanged

	secrets := sessions{}
	for _, u := range []uuid.UUID{admin, globexOwner} {
		secrets["session-"+u.String()] = session(u, time.Hour)
	}
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest, PublicURL: testAPI},
		server.Edge{Credentials: secrets, Workspaces: people}, c.svc)
	list := func(as, w uuid.UUID, query string) (int, map[uuid.UUID][]string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet,
			"/workspaces/"+typeid.WorkspaceID(w).String()+"/authorized-apps"+query, nil)
		req.Header.Set("Authorization", "Bearer session-"+as.String())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var got []WorkspaceAuthorizedApp
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		out := map[uuid.UUID][]string{}
		for _, a := range got {
			out[a.Member.ID.UUID()] = a.Resources
		}
		return rec.Code, out
	}
	for _, tc := range []struct {
		name  string
		as, w uuid.UUID
		query string
		want  map[uuid.UUID][]string
	}{
		{"acme's, every one", admin, acme, "", map[uuid.UUID][]string{alice: {"mcp"}, bob: {"api"}, dave: {}}},
		{"acme's agents", admin, acme, "?resource=mcp", map[uuid.UUID][]string{alice: {"mcp"}}},
		{"acme's through the API", admin, acme, "?resource=api", map[uuid.UUID][]string{bob: {"api"}}},
		{"globex's agents", globexOwner, globex, "?resource=mcp", map[uuid.UUID][]string{carol: {"mcp"}}},
		{"globex's through the API", globexOwner, globex, "?resource=api", map[uuid.UUID][]string{}},
	} {
		code, got := list(tc.as, tc.w, tc.query)
		if code != http.StatusOK || len(got) != len(tc.want) {
			t.Errorf("%s: %d %v, want %v", tc.name, code, got, tc.want)
			continue
		}
		for who, servers := range tc.want {
			if s, ok := got[who]; !ok || !slices.Equal(s, servers) {
				t.Errorf("%s: %v's are %v (listed %v), want %v", tc.name, who, s, ok, servers)
			}
		}
	}
	if code, _ := list(globexOwner, acme, "?resource=mcp"); code != http.StatusNotFound {
		t.Errorf("globex's owner listing acme's agents: %d, want 404", code)
	}
	if code, _ := list(admin, acme, "?resource=sudo"); code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown server: %d, want 422", code)
	}
}
