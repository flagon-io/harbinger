package httpapi

import (
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The assistant may call what an app may do as a person in a workspace, and nothing that asks more of the caller.
func TestForAssistant(t *testing.T) {
	t.Parallel()
	ws := "/workspaces/{" + WorkspaceParam + "}/teams"
	for _, tc := range []struct {
		name string
		op   huma.Operation
		want bool
	}{
		{"a person's, in a workspace", huma.Operation{Path: ws, Security: auth.User(scope.TeamsRead)}, true},
		{"sessions alone", huma.Operation{Path: ws, Security: auth.SessionOnly()}, false},
		{"outside a workspace", huma.Operation{Path: "/teams", Security: auth.User(scope.TeamsRead)}, false},
		{"hidden", huma.Operation{Path: ws, Security: auth.User(scope.TeamsRead), Hidden: true}, false},
		{"a recent sign-in", huma.Operation{Path: ws, Security: auth.User(scope.TeamsRead),
			Metadata: map[string]any{recentSignIn: true}}, false},
		{"an operator's", huma.Operation{Path: "/operator/teams", Security: auth.Operator()}, false},
	} {
		if got := ForAssistant(&tc.op); got != tc.want {
			t.Errorf("%s: %t, want %t", tc.name, got, tc.want)
		}
	}
}

// A page or a briefing the assistant couldn't use stops the API from starting.
func TestRequireAssistant(t *testing.T) {
	t.Parallel()
	ws := "/workspaces/{" + WorkspaceParam + "}/teams"
	user := auth.User(scope.TeamsRead)
	for _, tc := range []struct {
		name   string
		op     huma.Operation
		panics bool
	}{
		{"a page", huma.Operation{Path: ws + "/{teamId}", Security: user, Extensions: AppPage("teams/{teamId}")}, false},
		{"a page of what it made", huma.Operation{Path: ws, Method: http.MethodPost, Security: user,
			Extensions: AppPage("teams/{id}")}, false},
		{"a page naming what isn't in its path", huma.Operation{Path: ws, Security: user,
			Extensions: AppPage("teams/{teamId}")}, true},
		{"a page from the root", huma.Operation{Path: ws, Security: user, Extensions: AppPage("/teams")}, true},
		{"a page on a session's operation", huma.Operation{Path: ws, Security: auth.SessionOnly(),
			Extensions: AppPage("teams")}, true},
		{"a briefing", huma.Operation{Path: ws, Method: http.MethodGet, Security: user, Extensions: Briefing()}, false},
		{"a briefing that changes something", huma.Operation{Path: ws, Method: http.MethodPost, Security: user,
			Extensions: Briefing()}, true},
		{"a briefing needing a record", huma.Operation{Path: ws + "/{teamId}", Method: http.MethodGet, Security: user,
			Extensions: Briefing(), Parameters: []*huma.Param{{Name: "teamId", In: "path", Required: true}}}, true},
	} {
		func() {
			defer func() {
				if got := recover() != nil; got != tc.panics {
					t.Errorf("%s: panicked %t, want %t", tc.name, got, tc.panics)
				}
			}()
			requireAssistant(nil, &tc.op)
		}()
	}
}
