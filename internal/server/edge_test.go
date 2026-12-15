package server

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Two users and three workspaces: alice belongs to acme and supply, bob to globex alone.
var (
	alice, bob           = uuid.NewV7(), uuid.NewV7()
	acme, globex, supply = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
)

// fakeSessions stands in for identity: each token a session of its user's; also, whatever the map, the tokens in
// fakeTokens, and "down", which identity can't check.
type fakeSessions map[string]uuid.UUID

// fakeTokens are alice's personal access tokens, by their scopes.
var fakeTokens = map[string]auth.Principal{
	"hbp_reader": {User: alice, Kind: credential.PersonalAccessToken, Scopes: []string{scope.WorkspacesRead}},
	"hbp_me":     {User: alice, Kind: credential.PersonalAccessToken, Scopes: []string{scope.UserRead}},
	// Apps' OAuth access tokens, acting as alice: granted acme alone, granted every workspace, issued for the MCP
	// server, and of a kind the edge doesn't know.
	"hba_acme": {User: alice, Kind: credential.OAuthAccessToken, Scopes: []string{scope.WorkspacesRead},
		Resource: auth.ResourceAPI, Workspaces: []uuid.UUID{acme}},
	"hba_all": {User: alice, Kind: credential.OAuthAccessToken, Scopes: []string{scope.WorkspacesRead},
		Resource: auth.ResourceAPI, AllWorkspaces: true},
	"hba_mcp": {User: alice, Kind: credential.OAuthAccessToken, Scopes: []string{scope.WorkspacesRead},
		Resource: auth.ResourceMCP, AllWorkspaces: true},
	"hba_mcp_acme": {User: alice, Kind: credential.OAuthAccessToken, Scopes: []string{scope.WorkspacesRead},
		Resource: auth.ResourceMCP, Workspaces: []uuid.UUID{acme}},
	"hbi_bot": {User: alice, Kind: "installation_token", Scopes: []string{scope.WorkspacesRead}},
	// Acme's own access token, acting as acme itself, with no user; and one with no role to act with, which reaches
	// nothing.
	"hbw_acme": {Kind: credential.WorkspaceAccessToken, Workspace: acme, Role: auth.RoleAdmin,
		Scopes: []string{scope.MembersRead}},
	"hbw_norole": {Kind: credential.WorkspaceAccessToken, Workspace: acme, Scopes: []string{scope.MembersRead}},
}

func (f fakeSessions) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if user, ok := f[token]; ok {
		return auth.Principal{User: user, Kind: credential.Session, CredentialID: uuid.NewV7()}, nil
	}
	if p, ok := fakeTokens[token]; ok {
		p.CredentialID = uuid.NewV7()
		return p, nil
	}
	if token == "down" {
		return auth.Principal{}, errors.New("the database is down")
	}
	return auth.Principal{}, auth.ErrNoCredential
}

type fakeWorkspaces struct{}

func (fakeWorkspaces) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	switch {
	case user == alice && workspace == acme:
		return auth.Membership{Workspace: acme, Role: auth.RoleOwner}, nil
	case user == alice && workspace == supply:
		return auth.Membership{Workspace: supply, Role: auth.RoleMember}, nil
	case user == bob && workspace == globex:
		return auth.Membership{Workspace: globex, Role: auth.RoleMember}, nil
	}
	return auth.Membership{}, auth.ErrNoWorkspace
}

// whoService answers with who the request is from and which tenant it acts for, as the edge resolved them.
type whoService struct{}

type whoOutput struct {
	Body struct {
		User   string `json:"user" example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
		Tenant string `json:"tenant" example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c"`
		Role   string `json:"role" example:"owner"`
	}
}

func (whoService) Name() string      { return "who" }
func (whoService) Migrations() fs.FS { return nil }
func (whoService) Register(api huma.API) {
	who := func(ctx context.Context, _ *struct{}) (*whoOutput, error) {
		out := &whoOutput{}
		if user, ok := auth.UserFrom(ctx); ok {
			out.Body.User = user.String()
		}
		if t, ok := tenancy.FromContext(ctx); ok {
			out.Body.Tenant = t.String()
		}
		if m, ok := auth.MembershipFrom(ctx); ok {
			out.Body.Role = string(m.Role)
		}
		return out, nil
	}
	huma.Register(api, huma.Operation{OperationID: "get-who", Method: http.MethodGet, Path: "/who",
		Summary: "Who", Description: "For a test."}, who)
	type wsInput struct {
		httpapi.InWorkspace
	}
	huma.Register(api, huma.Operation{OperationID: "get-me-who", Method: http.MethodGet, Path: "/me/who",
		Security: auth.SessionOnly(), Summary: "Who, signed in", Description: "For a test."}, who)
	huma.Register(api, huma.Operation{OperationID: "get-scoped-who", Method: http.MethodGet, Path: "/scoped/who",
		Security: auth.User(scope.UserRead, scope.WorkspacesRead), Summary: "Who, by a token with scopes",
		Description: "For a test.", Extensions: httpapi.Tool()}, who)
	huma.Register(api, huma.Operation{OperationID: "get-workspace-who", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/who", Security: auth.User(scope.WorkspacesRead), Summary: "Who, in a workspace",
		Description: "For a test.", Extensions: httpapi.AnyMember(httpapi.Tool())},
		func(ctx context.Context, _ *wsInput) (*whoOutput, error) { return who(ctx, nil) })
	huma.Register(api, huma.Operation{OperationID: "get-pipeline-who", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/pipeline/who", Security: auth.User(scope.WorkspacesRead),
		Summary: "Who, in an app", Description: "For a test.", Extensions: httpapi.App("pipeline", httpapi.AnyMember())},
		func(ctx context.Context, _ *wsInput) (*whoOutput, error) { return who(ctx, nil) })
	huma.Register(api, huma.Operation{OperationID: "get-workspace-member-who", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/members/who", Security: auth.Workspace(scope.MembersRead),
		Summary: "Who, in a workspace, or the workspace itself", Description: "For a test.",
		Extensions: httpapi.AnyMember()},
		func(ctx context.Context, _ *wsInput) (*whoOutput, error) { return who(ctx, nil) })
}

func TestEdge(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{
		Credentials: fakeSessions{"alice-token": alice, "bob-token": bob},
		Workspaces:  fakeWorkspaces{},
	}, whoService{})
	as := func(token string) http.Header {
		if token == "" {
			return nil
		}
		return http.Header{"Authorization": {"Bearer " + token}}
	}
	for _, tc := range []struct {
		name, path, token string
		status            int
		user, tenant      uuid.UUID
		role              string
	}{
		{"no token: no user", "/who", "", 200, uuid.Nil(), uuid.Nil(), ""},
		{"a dead token: no user, not an error", "/who", "stolen", 200, uuid.Nil(), uuid.Nil(), ""},
		{"a session: its user", "/who", "alice-token", 200, alice, uuid.Nil(), ""},
		{"signed in, declared, signed out: 401", "/me/who", "", 401, uuid.Nil(), uuid.Nil(), ""},
		{"signed in, declared, a dead token: 401", "/me/who", "stolen", 401, uuid.Nil(), uuid.Nil(), ""},
		{"signed in, declared, a session: its user", "/me/who", "alice-token", 200, alice, uuid.Nil(), ""},
		{"a workspace, signed out", ws(acme), "", 401, uuid.Nil(), uuid.Nil(), ""},
		{"not an ID, signed out: still 401", "/workspaces/acme/who", "", 401, uuid.Nil(), uuid.Nil(), ""},
		{"her workspace: its tenant", ws(acme), "alice-token", 200, alice, acme, "owner"},
		{"his workspace: his tenant", ws(globex), "bob-token", 200, bob, globex, "member"},
		{"another's workspace: 404", ws(globex), "alice-token", 404, uuid.Nil(), uuid.Nil(), ""},
		{"hers, to him: 404", ws(acme), "bob-token", 404, uuid.Nil(), uuid.Nil(), ""},
		{"no such workspace: the same 404", ws(uuid.NewV7()), "alice-token", 404, uuid.Nil(), uuid.Nil(), ""},
		{"a slug, not an ID: 422", "/workspaces/acme/who", "alice-token", 422, uuid.Nil(), uuid.Nil(), ""},
		{"her ID, spelled otherwise: 422", "/workspaces/" + strings.ToUpper(typeid.WorkspaceID(acme).String()) + "/who", "alice-token",
			422, uuid.Nil(), uuid.Nil(), ""},
		{"her ID, in braces: 422", "/workspaces/%7B" + typeid.WorkspaceID(acme).String() + "%7D/who", "alice-token", 422, uuid.Nil(),
			uuid.Nil(), ""},
		// A workspace's own token: acme itself, no user, with an admin's role, in acme alone.
		{"acme's token, in acme: acme, no user", members(acme), "hbw_acme", 200, uuid.Nil(), acme, "admin"},
		{"alice, in acme, where it takes both", members(acme), "alice-token", 200, alice, acme, "owner"},
		{"acme's token, in globex: 404", members(globex), "hbw_acme", 404, uuid.Nil(), uuid.Nil(), ""},
		{"acme's token, in a workspace that isn't: 404", members(uuid.NewV7()), "hbw_acme", 404, uuid.Nil(),
			uuid.Nil(), ""},
		{"acme's token, where a person acts: 403", ws(acme), "hbw_acme", 403, uuid.Nil(), uuid.Nil(), ""},
		{"acme's token, a session's: 403", "/me/who", "hbw_acme", 403, uuid.Nil(), uuid.Nil(), ""},
		{"acme's token, a person's scopes: 403", "/scoped/who", "hbw_acme", 403, uuid.Nil(), uuid.Nil(), ""},
		{"acme's token, open to anyone: no user", "/who", "hbw_acme", 200, uuid.Nil(), uuid.Nil(), ""},
		{"a workspace token with no role proves no one", members(acme), "hbw_norole", 401, uuid.Nil(), uuid.Nil(),
			""},
	} {
		rec := get(h, tc.path, as(tc.token))
		if rec.Code != tc.status {
			t.Errorf("%s: %d, want %d: %s", tc.name, rec.Code, tc.status, rec.Body)
			continue
		}
		if tc.status != 200 {
			continue
		}
		var body struct {
			User   string `json:"user"`
			Tenant string `json:"tenant"`
			Role   string `json:"role"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.User != str(tc.user) || body.Tenant != str(tc.tenant) || body.Role != tc.role {
			t.Errorf("%s: %+v, want user %s, tenant %s, role %q", tc.name, body, str(tc.user), str(tc.tenant), tc.role)
		}
	}
}

// members is the path of the test's operation a workspace's own token may call, in the workspace with this ID.
func members(id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(id).String() + "/members/who"
}

// Every 401 says how to authenticate, and, when the request sent a token that isn't a live session's, that it's no
// good; nothing but a 401 carries a challenge.
func TestUnauthorizedChallenges(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}},
		whoService{}, refusingService{})
	realm := `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource"`
	invalid := `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="invalid_token"`
	for _, tc := range []struct {
		path, authorization string
		status              int
		challenge           string
	}{
		{"/me/who", "", 401, realm},
		{"/me/who", "Basic YWxpY2U6c2VjcmV0", 401, realm},
		{"/me/who", "Bearer stolen", 401, invalid},
		{ws(acme), "", 401, realm},
		{ws(acme), "Bearer stolen", 401, invalid},
		{"/refuse", "", 401, realm}, // an operation's own 401
		{"/me/who", "Bearer alice-token", 200, ""},
		{"/who", "Bearer stolen", 200, ""}, // a stale session: signing in again still works
		{"/who", "Bearer hbp_revoked", 401, invalid},
		{"/me/who", "Bearer hbp_revoked", 401, invalid},
		{ws(globex), "Bearer alice-token", 404, ""},
	} {
		header := http.Header{}
		if tc.authorization != "" {
			header.Set("Authorization", tc.authorization)
		}
		rec := get(h, tc.path, header)
		if rec.Code != tc.status || rec.Header().Get("WWW-Authenticate") != tc.challenge {
			t.Errorf("GET %s with %q: %d %q, want %d %q", tc.path, tc.authorization, rec.Code,
				rec.Header().Get("WWW-Authenticate"), tc.status, tc.challenge)
		}
	}
}

// refusingService's one operation answers 401 itself, as one checking a password would.
type refusingService struct{}

func (refusingService) Name() string      { return "refusing" }
func (refusingService) Migrations() fs.FS { return nil }
func (refusingService) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-refuse", Method: http.MethodGet, Path: "/refuse",
		Summary: "Refuse", Description: "For a test."},
		func(context.Context, *struct{}) (*struct{}, error) {
			return nil, huma.Error401Unauthorized("That email or password is wrong.")
		})
}

// An operation under a workspace that doesn't declare it needs a session would be documented as open to anyone while
// the edge refuses everyone signed out: the API refuses to start instead.
func TestWorkspaceOperationsDeclareSecurity(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("a workspace operation without Security was registered")
		}
	}()
	New(discard(), testConfig, Edge{}, undeclaredService{})
}

type undeclaredService struct{}

func (undeclaredService) Name() string      { return "undeclared" }
func (undeclaredService) Migrations() fs.FS { return nil }
func (undeclaredService) Register(api huma.API) {
	type wsInput struct {
		httpapi.InWorkspace
	}
	huma.Register(api, huma.Operation{OperationID: "get-open-workspace", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/open", Summary: "Open", Description: "For a test."},
		func(context.Context, *wsInput) (*struct{}, error) { return nil, nil })
}

// Every operation under a workspace names the permission it needs, or says any member may call it; the permission is
// one a service declared, its scope is the one the operation's tokens need, and nothing outside a workspace names one.
func TestWorkspaceOperationsNameAPermission(t *testing.T) {
	t.Parallel()
	type wsInput = struct{ httpapi.InWorkspace }
	for name, op := range map[string]huma.Operation{
		"none": {Path: "/workspaces/{workspaceId}/open", Security: auth.User(scope.TeamsRead)},
		"undeclared": {Path: "/workspaces/{workspaceId}/open", Security: auth.User(scope.TeamsRead),
			Extensions: httpapi.Permission("nobody:declared")},
		"another scope": {Path: "/workspaces/{workspaceId}/open", Security: auth.User(scope.TeamsRead),
			Extensions: httpapi.Permission(testPermission)},
		"outside a workspace": {Path: "/open", Security: auth.User(scope.TeamsRead),
			Extensions: httpapi.AnyMember()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Errorf("an operation naming %s was registered", name)
				}
			}()
			op.OperationID, op.Method, op.Summary, op.Description = "get-open", http.MethodGet, "Open", "For a test."
			New(discard(), testConfig, Edge{}, oneOperation{op: op, handler: func(context.Context, *wsInput) (*struct{}, error) {
				return nil, nil
			}})
		})
	}
	// Its permission, with the operation's own scope: it starts.
	op := huma.Operation{OperationID: "get-open", Method: http.MethodGet, Path: "/workspaces/{workspaceId}/open",
		Summary: "Open", Description: "For a test.", Security: auth.User(scope.TeamsWrite),
		Extensions: httpapi.Permission(testPermission)}
	New(discard(), testConfig, Edge{}, oneOperation{op: op, handler: func(context.Context, *wsInput) (*struct{}, error) {
		return nil, nil
	}})
}

// testPermission is a permission declared for the house rules' tests, with teams' write scope.
const testPermission = "servertest.thing:edit"

func init() {
	access.Register(access.Permission{Name: testPermission, Description: "Edit things, for a test.",
		Scope: scope.TeamsWrite, Object: "servertest.thing", Action: access.Edit, Members: access.All,
		Admins: access.All})
}

// oneOperation is a service with one operation, for the house rules' tests.
type oneOperation struct {
	op      huma.Operation
	handler func(context.Context, *struct{ httpapi.InWorkspace }) (*struct{}, error)
}

func (oneOperation) Name() string            { return "undeclared" }
func (oneOperation) Migrations() fs.FS       { return nil }
func (o oneOperation) Register(api huma.API) { huma.Register(api, o.op, o.handler) }

// The document declares a scheme for each kind of credential, and which operations need a caller: those declaring
// it, and no others, with the scopes a token needs.
func TestDocumentDeclaresSecurity(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{}, whoService{})
	doc := h.OpenAPI()
	for name, format := range map[string]string{auth.SessionScheme: "hbs_…", auth.TokenScheme: "hbp_…"} {
		scheme := doc.Components.SecuritySchemes[name]
		if scheme == nil || scheme.Type != "http" || scheme.Scheme != "bearer" || scheme.BearerFormat != format ||
			scheme.Description == "" {
			t.Errorf("the %s scheme: %+v", name, scheme)
		}
	}
	for path, want := range map[string]bool{"/who": false, "/me/who": true, "/workspaces/{workspaceId}/who": true} {
		if got := auth.Required(doc.Paths[path].Get.Security).Declared(); got != want {
			t.Errorf("GET %s needs a caller: %v, want %v", path, got, want)
		}
	}
	req := auth.Required(doc.Paths["/scoped/who"].Get.Security)
	if !req.Takes(credential.Session) || !req.Takes(credential.PersonalAccessToken) ||
		len(req.Scopes[credential.PersonalAccessToken]) != 2 {
		t.Errorf("GET /scoped/who: %+v, want a session, or a token with two scopes", req)
	}
	if !req.Takes(credential.OAuthAccessToken) || len(req.Scopes[credential.OAuthAccessToken]) != 2 {
		t.Errorf("GET /scoped/who: %+v, want an OAuth access token with the same two scopes", req)
	}
	if oauth := doc.Components.SecuritySchemes[auth.OAuthScheme]; oauth == nil || oauth.Type != "oauth2" ||
		oauth.Flows == nil || oauth.Flows.AuthorizationCode == nil ||
		len(oauth.Flows.AuthorizationCode.Scopes) != len(scope.All()) {
		t.Errorf("the %s scheme: %+v, want oauth2's authorization code flow with the catalog's scopes", auth.OAuthScheme,
			oauth)
	}
	if auth.Required(doc.Paths["/me/who"].Get.Security).Takes(credential.PersonalAccessToken) {
		t.Error("GET /me/who takes a token: it's for sessions alone")
	}
}

// What an operation declares decides who may call it: a session anything, a token only what takes tokens, with the
// scopes it needs. A refusal is 403, its challenge saying why and naming the scopes missing; a credential that can't
// be checked is 503, never 401.
func TestScopes(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}},
		whoService{})
	kind := `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="insufficient_scope", error_description="This takes a signed-in ` +
		`session: a token can't do it."`
	lacks := func(scopes string) string {
		return `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="insufficient_scope", error_description="This token lacks the ` +
			`scopes this needs.", scope="` + scopes + `"`
	}
	for _, tc := range []struct {
		path, token string
		status      int
		challenge   string
	}{
		{"/me/who", "alice-token", 200, ""},
		{"/me/who", "hbp_reader", 403, kind},
		{"/scoped/who", "alice-token", 200, ""},
		{"/scoped/who", "hbp_reader", 403, lacks("user:read")},
		{"/scoped/who", "hbp_me", 403, lacks("workspaces:read")},
		{ws(acme), "hbp_reader", 200, ""},
		{ws(acme), "hbp_me", 403, lacks("workspaces:read")},
		{ws(globex), "hbp_reader", 404, ""},
		{"/who", "hbp_me", 200, ""},
		{"/who", "down", 503, ""},
		{"/me/who", "down", 503, ""},
	} {
		rec := get(h, tc.path, http.Header{"Authorization": {"Bearer " + tc.token}})
		if rec.Code != tc.status || rec.Header().Get("WWW-Authenticate") != tc.challenge {
			t.Errorf("GET %s by %s: %d %q %s, want %d %q", tc.path, tc.token, rec.Code,
				rec.Header().Get("WWW-Authenticate"), rec.Body, tc.status, tc.challenge)
		}
		if tc.status == 403 && !strings.Contains(rec.Body.String(), `"message"`) {
			t.Errorf("GET %s by %s: %s, want the error shape", tc.path, tc.token, rec.Body)
		}
	}
	var body struct {
		User string `json:"user"`
	}
	rec := get(h, "/who", http.Header{"Authorization": {"Bearer hbp_me"}})
	if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.User != alice.String() {
		t.Errorf("a token's request acts for its user: %s", rec.Body)
	}
}

// An app's OAuth access token acts as its person, but reaches only the workspaces its grant does, among those they
// belong to: alice is in acme and supply, and her token granted acme alone finds supply as missing as bob's
// globex. A grant to every workspace never adds one she isn't in. A token issued for the MCP server is refused at the
// REST API, and a kind the edge doesn't know reaches no workspace.
func TestOAuthAccessTokens(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice}, Workspaces: fakeWorkspaces{}},
		whoService{})
	invalid := `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="invalid_token"`
	for _, tc := range []struct {
		path, token string
		status      int
		tenant      uuid.UUID
		challenge   string
	}{
		{ws(acme), "alice-token", 200, acme, ""},
		{ws(supply), "alice-token", 200, supply, ""},
		{ws(acme), "hba_acme", 200, acme, ""},
		{ws(supply), "hba_acme", 404, uuid.Nil(), ""},
		{ws(globex), "hba_acme", 404, uuid.Nil(), ""},
		{ws(acme), "hba_all", 200, acme, ""},
		{ws(supply), "hba_all", 200, supply, ""},
		{ws(globex), "hba_all", 404, uuid.Nil(), ""},
		{"/who", "hba_acme", 200, uuid.Nil(), ""},
		{"/scoped/who", "hba_acme", 403, uuid.Nil(), `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="insufficient_scope", ` +
			`error_description="This token lacks the scopes this needs.", scope="user:read"`},
		{"/me/who", "hba_all", 403, uuid.Nil(), `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="insufficient_scope", ` +
			`error_description="This takes a signed-in session: a token can't do it."`},
		{ws(acme), "hba_mcp", 401, uuid.Nil(), invalid},
		{"/who", "hba_mcp", 401, uuid.Nil(), invalid},
		{"/who", "hba_revoked", 401, uuid.Nil(), invalid},
		{ws(acme), "hbi_bot", 403, uuid.Nil(), `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource", error="insufficient_scope", ` +
			`error_description="This takes a signed-in session: a token can't do it."`},
	} {
		rec := get(h, tc.path, http.Header{"Authorization": {"Bearer " + tc.token}})
		if rec.Code != tc.status || rec.Header().Get("WWW-Authenticate") != tc.challenge {
			t.Errorf("GET %s by %s: %d %q %s, want %d %q", tc.path, tc.token, rec.Code,
				rec.Header().Get("WWW-Authenticate"), rec.Body, tc.status, tc.challenge)
			continue
		}
		var body struct {
			User   string `json:"user"`
			Tenant string `json:"tenant"`
		}
		if tc.status == 200 && (json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.User != alice.String() ||
			body.Tenant != str(tc.tenant)) {
			t.Errorf("GET %s by %s: %s, want alice in %s", tc.path, tc.token, rec.Body, str(tc.tenant))
		}
	}
}

// ws is the path of the who operation in the workspace with this ID.
func ws(id uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(id).String() + "/who" }

func str(id uuid.UUID) string {
	if id == uuid.Nil() {
		return ""
	}
	return id.String()
}

func TestBearer(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]string{
		"Bearer abc": "abc", "bearer abc": "abc", "Bearer  abc ": "abc",
		"": "", "Bearer": "", "Bearer ": "", "Basic abc": "", "abc": "",
	} {
		if got, _ := bearer(header); got != want {
			t.Errorf("bearer(%q) = %q, want %q", header, got, want)
		}
	}
}

// An operation taking a workspace access token outside a workspace has no workspace for it to act in: the API refuses
// to start.
func TestWorkspaceTokensActInAWorkspace(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("an operation taking a workspace access token outside a workspace was registered")
		}
	}()
	New(discard(), testConfig, Edge{}, outsideService{})
}

type outsideService struct{}

func (outsideService) Name() string      { return "outside" }
func (outsideService) Migrations() fs.FS { return nil }
func (outsideService) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-outside", Method: http.MethodGet, Path: "/outside",
		Security: auth.Workspace(scope.MembersRead), Summary: "Outside", Description: "For a test."},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}

// fakeApps has pipeline on in acme alone, and can't tell for supply.
type fakeApps struct{}

func (fakeApps) Installed(_ context.Context, workspace uuid.UUID, app string) (bool, error) {
	if workspace == supply {
		return false, errors.New("apps is down")
	}
	return workspace == acme && app == "pipeline", nil
}

// An app's operation answers only in a workspace that has the app on: 404 elsewhere, as for one the caller can't
// reach, and 503 while that can't be told; with nothing to ask, nowhere.
func TestAppOperations(t *testing.T) {
	t.Parallel()
	edge := Edge{Credentials: fakeSessions{"alice-token": alice, "bob-token": bob}, Workspaces: fakeWorkspaces{},
		Apps: fakeApps{}}
	h := New(discard(), testConfig, edge, whoService{})
	path := func(id uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(id).String() + "/pipeline/who" }
	as := func(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }
	for _, tc := range []struct {
		name, token string
		workspace   uuid.UUID
		status      int
	}{
		{"acme has it on", "alice-token", acme, 200},
		{"globex doesn't", "bob-token", globex, 404},
		{"apps can't tell", "alice-token", supply, 503},
		{"not hers at all", "alice-token", globex, 404},
	} {
		if rec := get(h, path(tc.workspace), as(tc.token)); rec.Code != tc.status {
			t.Errorf("%s: %d, want %d: %s", tc.name, rec.Code, tc.status, rec.Body)
		}
	}
	edge.Apps = nil
	if rec := get(New(discard(), testConfig, edge, whoService{}), path(acme), as("alice-token")); rec.Code != 404 {
		t.Errorf("with nothing to ask: %d, want 404", rec.Code)
	}
}
