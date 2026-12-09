package auth

import (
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
