package apps

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
)

func init() {
	httpapi.Resources = append(slices.Clone(httpapi.Resources),
		httpapi.Resource{Space: httpapi.Root, Name: "probes", Service: "probe"},
		httpapi.Resource{Space: httpapi.Workspace, Name: "probes", Service: "probe"})
}

// probe is a service with one operation of the person's and one of a workspace's, each taking an OAuth token holding
// workspaces:read: what the edge lets an access token reach.
type probe struct{}

type probeOutput struct {
	Body struct {
		OK bool `json:"ok" doc:"Reached." example:"true"`
	}
}

func (probe) Name() string          { return "probe" }
func (probe) Migrations() fs.FS     { return nil }
func (probe) reached() *probeOutput { o := &probeOutput{}; o.Body.OK = true; return o }
func (p probe) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-probe", Method: http.MethodGet, Path: "/probes",
		Security: auth.User(scope.WorkspacesRead), Summary: "Probe", Description: "The person's."},
		func(context.Context, *struct{}) (*probeOutput, error) { return p.reached(), nil })
	huma.Register(api, huma.Operation{OperationID: "get-workspace-probe", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/probes", Security: auth.User(scope.WorkspacesRead), Summary: "Probe",
		Description: "A workspace's.", Extensions: httpapi.AnyMember()},
		func(context.Context, *struct{ httpapi.InWorkspace }) (*probeOutput, error) { return p.reached(), nil })
}

// members makes its person a member of every workspace listed.
type members struct {
	user       uuid.UUID
	workspaces []uuid.UUID
}

func (m members) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	for _, w := range m.workspaces {
		if user == m.user && w == workspace {
			return auth.Membership{Workspace: w, Role: auth.RoleMember}, nil
		}
	}
	return auth.Membership{}, auth.ErrNoWorkspace
}

// The edge proves an access token through the apps client, in process: alice, a member of acme and globex, grants the
// coding agent acme alone. Its API token reaches her and acme, never globex; her MCP token reaches neither; a token
// whose family is revoked, or that was never issued, reaches nothing.
func TestTheEdgeProvesAccessTokens(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	alice := uuid.NewV7()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	edge := server.Edge{Credentials: appsclient.New(rpc.InProcess("apps", c.svc.Internal(), servicetoken.Ephemeral())),
		Workspaces: members{user: alice, workspaces: []uuid.UUID{acme, globex}}}
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest,
		PublicURL: testAPI}, edge, probe{})
	get := func(token, path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	tokenFor := func(code, resource string) (string, url.Values) {
		t.Helper()
		form := exchange(code, map[string]string{"resource": resource})
		status, out := c.token(form)
		access, _ := out["access_token"].(string)
		if status != http.StatusOK || access == "" {
			t.Fatalf("exchanging: %d %v", status, out)
		}
		return access, form
	}

	code := c.code(alice, nil, acme)
	api, form := tokenFor(code, "")
	for path, want := range map[string]int{
		"/probes": 200,
		"/workspaces/" + typeid.WorkspaceID(acme).String() + "/probes":   200,
		"/workspaces/" + typeid.WorkspaceID(globex).String() + "/probes": 404,
	} {
		if rec := get(api, path); rec.Code != want {
			t.Errorf("the API token at %s: %d %s, want %d", path, rec.Code, rec.Body, want)
		}
	}

	mcp, _ := tokenFor(c.code(alice, map[string]any{"resource": []string{testMCP}}), testMCP)
	if rec := get(mcp, "/probes"); rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Errorf("an MCP token at the API: %d %v", rec.Code, rec.Header())
	}

	c.token(form) // replayed: the API token's family is revoked
	for name, token := range map[string]string{"a revoked token": api, "an unknown token": "hba_x"} {
		if rec := get(token, "/probes"); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s, want 401", name, rec.Code, rec.Body)
		}
	}
}
