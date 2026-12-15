package auth

import (
	"context"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/credential"
)

// A session or a personal access token reaches every workspace, for the membership to decide; an OAuth access token
// those its grant does; and a kind that doesn't say how it reaches one reaches none.
func TestInWorkspace(t *testing.T) {
	t.Parallel()
	acme, globex := uuid.NewV7(), uuid.NewV7()
	for _, tc := range []struct {
		name         string
		p            Principal
		acme, globex bool
	}{
		{"a session", Principal{Kind: credential.Session}, true, true},
		{"a personal access token", Principal{Kind: credential.PersonalAccessToken}, true, true},
		{"an OAuth token granted acme", Principal{Kind: credential.OAuthAccessToken, Workspaces: []uuid.UUID{acme}},
			true, false},
		{"an OAuth token granted all", Principal{Kind: credential.OAuthAccessToken, AllWorkspaces: true}, true, true},
		{"an OAuth token granted none", Principal{Kind: credential.OAuthAccessToken}, false, false},
		{"a kind it doesn't know", Principal{Kind: "carrier_pigeon", AllWorkspaces: true,
			Workspaces: []uuid.UUID{acme}}, false, false},
		{"acme's installation token", Principal{Kind: credential.InstallationToken, Workspace: acme,
			Installation: uuid.NewV7(), App: uuid.NewV7()}, true, false},
		{"an installation token with no installation", Principal{Kind: credential.InstallationToken,
			Workspace: acme, App: uuid.NewV7()}, false, false},
		{"an installation token with a role", Principal{Kind: credential.InstallationToken, Workspace: acme,
			Installation: uuid.NewV7(), App: uuid.NewV7(), Role: RoleAdmin}, false, false},
		{"an installation token with a user", Principal{Kind: credential.InstallationToken, User: uuid.NewV7(),
			Workspace: acme, Installation: uuid.NewV7(), App: uuid.NewV7()}, false, false},
		{"acme's workspace access token", Principal{Kind: credential.WorkspaceAccessToken, Workspace: acme,
			Role: RoleAdmin}, true, false},
		{"a workspace access token with no role", Principal{Kind: credential.WorkspaceAccessToken,
			Workspace: acme}, false, false},
		{"a workspace access token with a user", Principal{Kind: credential.WorkspaceAccessToken,
			User: uuid.NewV7(), Workspace: acme, Role: RoleAdmin}, false, false},
		{"a workspace access token with no workspace", Principal{Kind: credential.WorkspaceAccessToken,
			Role: RoleAdmin}, false, false},
		{"another kind naming a workspace", Principal{Kind: "carrier_pigeon", Workspace: acme,
			Role: RoleAdmin}, false, false},
		{"no kind", Principal{}, false, false},
	} {
		if got := tc.p.InWorkspace(acme); got != tc.acme {
			t.Errorf("%s, in acme: %v, want %v", tc.name, got, tc.acme)
		}
		if got := tc.p.InWorkspace(globex); got != tc.globex {
			t.Errorf("%s, in globex: %v, want %v", tc.name, got, tc.globex)
		}
	}
}

// Whatever a personal access token may be asked for, an OAuth access token may be too, with the same scopes.
func TestUserTakesOAuthAccessTokens(t *testing.T) {
	t.Parallel()
	req := Required(User("workspaces:read"))
	if !req.Takes(credential.Session) || !req.Takes(credential.PersonalAccessToken) ||
		!req.Takes(credential.OAuthAccessToken) {
		t.Fatalf("%+v, want a session, a personal access token or an OAuth access token", req)
	}
	if got := req.Scopes[credential.OAuthAccessToken]; len(got) != 1 || got[0] != "workspaces:read" {
		t.Errorf("an OAuth access token needs %v, want workspaces:read", got)
	}
	p := Principal{Kind: credential.OAuthAccessToken, Scopes: []string{"user:read"}}
	if missing := req.Missing(p); len(missing) != 1 || missing[0] != "workspaces:read" {
		t.Errorf("an OAuth access token without the scope misses %v", missing)
	}
}

// A workspace acting as itself is a principal, with no user: UserFrom answers false for it, so nothing that needs a
// person mistakes it for one. Anything else without a user is no one.
func TestPrincipalWithNoUser(t *testing.T) {
	t.Parallel()
	acme := uuid.NewV7()
	token := Principal{Kind: credential.WorkspaceAccessToken, Workspace: acme, Role: RoleAdmin}
	ctx := WithPrincipal(context.Background(), token)
	if p, ok := PrincipalFrom(ctx); !ok || !p.AsWorkspace() || p.Workspace != acme {
		t.Errorf("a workspace access token: %+v, %v, want acme's principal", p, ok)
	}
	if user, ok := UserFrom(ctx); ok {
		t.Errorf("a workspace access token's user: %v, want none", user)
	}
	app := Principal{Kind: credential.InstallationToken, Workspace: acme, Installation: uuid.NewV7(),
		App: uuid.NewV7()}
	ctx = WithPrincipal(context.Background(), app)
	if p, ok := PrincipalFrom(ctx); !ok || !p.AsWorkspace() || !p.AsInstallation() || p.Workspace != acme {
		t.Errorf("an installation token: %+v, %v, want acme's installation", p, ok)
	}
	if user, ok := UserFrom(ctx); ok || token.AsInstallation() {
		t.Errorf("an installation token's user: %v, want none; a workspace access token is no installation", user)
	}
	for _, p := range []Principal{{Kind: credential.WorkspaceAccessToken}, {Kind: credential.Session},
		{Kind: "carrier_pigeon", Workspace: acme, Role: RoleAdmin},
		{Kind: credential.InstallationToken, Workspace: acme, Role: RoleAdmin}} {
		if _, ok := PrincipalFrom(WithPrincipal(context.Background(), p)); ok {
			t.Errorf("%+v is someone, want no one", p)
		}
	}
}

// Workspace takes everything User does, and a workspace access token with the same scopes; one it can't hold stops
// the API from starting.
func TestWorkspaceTakesWorkspaceAccessTokens(t *testing.T) {
	t.Parallel()
	req := Required(Workspace("members:read"))
	for _, kind := range credential.Kinds {
		if kind == credential.OperatorSession {
			if req.Takes(kind) {
				t.Error("Workspace takes an operator session: only an operator operation does")
			}
			continue
		}
		if !req.Takes(kind) {
			t.Errorf("Workspace doesn't take a %s", kind)
		}
	}
	if u := Required(User("members:read")); u.Takes(credential.WorkspaceAccessToken) ||
		u.Takes(credential.InstallationToken) {
		t.Error("User takes a token with no person: it acts as a person")
	}
	p := Principal{Kind: credential.WorkspaceAccessToken, Scopes: []string{"members:write"}}
	if missing := req.Missing(p); len(missing) != 1 || missing[0] != "members:read" {
		t.Errorf("a workspace access token without the scope misses %v", missing)
	}
	for _, name := range []string{"user:read", "workspaces:read", "invitations:write"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Workspace(%q) didn't panic: a workspace access token can't hold it", name)
				}
			}()
			Workspace(name)
		}()
	}
}

// Lower is the lesser of two roles, and no role when either is one nobody has, so a workflow never acts above its
// owner, and an unknown role never lets anyone by.
func TestLower(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ a, b, want Role }{
		{RoleOwner, RoleOwner, RoleOwner}, {RoleAdmin, RoleOwner, RoleAdmin}, {RoleOwner, RoleAdmin, RoleAdmin},
		{RoleAdmin, RoleMember, RoleMember}, {RoleMember, RoleAdmin, RoleMember}, {RoleAdmin, "", ""},
		{"root", RoleOwner, ""},
	} {
		if got := Lower(c.a, c.b); got != c.want {
			t.Errorf("Lower(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

// A workflow acting is a workspace's principal naming its workflow, the workflow's owner and its run; without any of
// them it's no workflow.
func TestAsWorkflow(t *testing.T) {
	t.Parallel()
	w := Principal{Kind: credential.WorkspaceAccessToken, CredentialID: uuid.NewV7(), Workspace: uuid.NewV7(),
		Role: RoleAdmin, Workflow: WorkflowActor{ID: uuid.NewV7(), Owner: uuid.NewV7(), Run: uuid.NewV7()}}
	if !w.AsWorkflow() {
		t.Errorf("a workflow: %+v", w)
	}
	for _, p := range []Principal{
		{Kind: w.Kind, CredentialID: w.CredentialID, Workspace: w.Workspace, Role: w.Role},
		{Kind: w.Kind, CredentialID: w.CredentialID, Workspace: w.Workspace, Role: w.Role,
			Workflow: WorkflowActor{ID: w.Workflow.ID, Run: w.Workflow.Run}},
		{Kind: w.Kind, CredentialID: w.CredentialID, Workspace: w.Workspace, Role: w.Role,
			Workflow: WorkflowActor{ID: w.Workflow.ID, Owner: w.Workflow.Owner}},
	} {
		if p.AsWorkflow() {
			t.Errorf("no workflow: %+v", p)
		}
	}
}
