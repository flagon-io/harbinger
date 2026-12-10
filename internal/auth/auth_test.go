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
		{"a kind it doesn't know", Principal{Kind: "installation_token", AllWorkspaces: true,
			Workspaces: []uuid.UUID{acme}}, false, false},
		{"acme's workspace access token", Principal{Kind: credential.WorkspaceAccessToken, Workspace: acme,
			Role: RoleAdmin}, true, false},
		{"a workspace access token with no role", Principal{Kind: credential.WorkspaceAccessToken,
			Workspace: acme}, false, false},
		{"a workspace access token with a user", Principal{Kind: credential.WorkspaceAccessToken,
			User: uuid.NewV7(), Workspace: acme, Role: RoleAdmin}, false, false},
		{"a workspace access token with no workspace", Principal{Kind: credential.WorkspaceAccessToken,
			Role: RoleAdmin}, false, false},
		{"another kind naming a workspace", Principal{Kind: "installation_token", Workspace: acme,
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
	for _, p := range []Principal{{Kind: credential.WorkspaceAccessToken}, {Kind: credential.Session},
		{Kind: "installation_token", Workspace: acme, Role: RoleAdmin}} {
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
	if Required(User("members:read")).Takes(credential.WorkspaceAccessToken) {
		t.Error("User takes a workspace access token: it acts as a person")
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
