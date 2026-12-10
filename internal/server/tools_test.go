package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// rpc sends one MCP request of the current revision, by token, and returns the response.
func rpc(h http.Handler, token, method string, params map[string]any) *httptest.ResponseRecorder {
	params["_meta"] = map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": map[string]any{}}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "https://mcp.example.test/", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("MCP-Protocol-Version", "2026-07-28")
	req.Header.Set("Mcp-Method", method)
	if name, ok := params["name"].(string); ok {
		req.Header.Set("Mcp-Name", name)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func callTool(h http.Handler, token, tool string, args map[string]any) *httptest.ResponseRecorder {
	return rpc(h, token, "tools/call", map[string]any{"name": tool, "arguments": args})
}

type toolResult struct {
	Result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent struct {
			User   string `json:"user"`
			Tenant string `json:"tenant"`
		} `json:"structuredContent"`
		IsError bool `json:"isError"`
	} `json:"result"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) toolResult {
	t.Helper()
	var r toolResult
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	return r
}

// tools/list shows the tools the token's scopes allow, each derived from its operation; tools/call serves one through
// the edge as the token's person: in a workspace its grant reaches, the operation's answer, and in another, the 404
// as a tool error. A tool the token lacks scopes for is 403 with the challenge the spec's step-up reads.
func TestTools(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Credentials: fakeSessions{}, Workspaces: fakeWorkspaces{}}, whoService{})

	rec := rpc(h, "hba_mcp", "tools/list", map[string]any{})
	var list struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Result.Tools) != 1 {
		t.Fatalf("tools/list: %s, want get-workspace-who alone: get-scoped-who needs user:read too", rec.Body)
	}
	tool := list.Result.Tools[0]
	input, _ := tool["inputSchema"].(map[string]any)
	props, _ := input["properties"].(map[string]any)
	annotations, _ := tool["annotations"].(map[string]any)
	readOnly, _ := annotations["readOnlyHint"].(bool)
	destructive, isBool := annotations["destructiveHint"].(bool)
	if tool["name"] != "get-workspace-who" || tool["title"] != "Who, in a workspace" || props["workspace_id"] == nil ||
		!readOnly || !isBool || destructive || tool["outputSchema"] == nil {
		t.Errorf("the tool: %v", tool)
	}

	r := decode(t, callTool(h, "hba_mcp_acme", "get-workspace-who", map[string]any{"workspace_id": typeid.WorkspaceID(acme).String()}))
	if r.Result.IsError || r.Result.StructuredContent.User != alice.String() ||
		r.Result.StructuredContent.Tenant != acme.String() || len(r.Result.Content) != 1 {
		t.Errorf("in acme: %+v, want alice in acme", r)
	}
	for _, ws := range []uuid.UUID{supply, globex, uuid.NewV7()} {
		r := decode(t, callTool(h, "hba_mcp_acme", "get-workspace-who", map[string]any{"workspace_id": typeid.WorkspaceID(ws).String()}))
		if !r.Result.IsError || len(r.Result.Content) != 1 ||
			r.Result.Content[0].Text != `{"message":"There's no such workspace."}` {
			t.Errorf("in %s, beyond the grant or her: %+v, want the 404 as a tool error", ws, r)
		}
	}
	r = decode(t, callTool(h, "hba_mcp", "get-workspace-who", map[string]any{"workspace_id": typeid.WorkspaceID(acme).String(), "x": 1}))
	if !r.Result.IsError {
		t.Errorf("an argument it doesn't take: %+v, want a tool error", r)
	}

	rec = callTool(h, "hba_mcp", "get-scoped-who", map[string]any{})
	want := `Bearer realm="harbinger", resource_metadata="https://mcp.example.test/.well-known/` +
		`oauth-protected-resource", error="insufficient_scope", error_description="This token lacks the ` +
		`scopes this needs.", scope="user:read"`
	if rec.Code != http.StatusForbidden || rec.Header().Get("WWW-Authenticate") != want ||
		!strings.Contains(decode(t, rec).Error.Message, "user:read") {
		t.Errorf("without its scopes: %d %q %s, want 403 with %q", rec.Code, rec.Header().Get("WWW-Authenticate"),
			rec.Body, want)
	}
	if r := decode(t, callTool(h, "hba_mcp", "get-me-who", map[string]any{})); r.Error.Message == "" {
		t.Errorf("an operation that isn't a tool: %+v, want no such tool", r)
	}
}

// Each MCP request counts once against the person's rate limit, a tool call included: the call isn't counted again
// as it's dispatched. The dispatched request's access log line names the tool, under the MCP request's request_id.
func TestToolCallsAreCountedAndLogged(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, ratelimit.Source())
	var logs bytes.Buffer
	log := slog.New(LogHandler(slog.NewJSONHandler(&logs, nil)))
	user := uuid.NewV7()
	creds := oauthFor{user: user}
	h := New(log, testConfig, Edge{Credentials: creds, Workspaces: creds,
		Limits: ratelimit.New(pool, ratelimit.Policy{Name: "test", Quota: 2, Window: time.Minute})}, whoService{})

	rec := callTool(h, "hba_tool", "get-workspace-who", map[string]any{"workspace_id": typeid.WorkspaceID(acme).String()})
	if rec.Code != 200 || rec.Header().Get("RateLimit") != `"test";r=1;t=30` {
		t.Fatalf("a tool call: %d %v %s, want 200, counted once", rec.Code, rec.Header(), rec.Body)
	}
	var line struct {
		Route     string `json:"route"`
		Tool      string `json:"tool"`
		RequestID string `json:"request_id"`
	}
	for l := range strings.SplitSeq(strings.TrimSpace(logs.String()), "\n") {
		if strings.Contains(l, `"tool"`) {
			_ = json.Unmarshal([]byte(l), &line)
		}
	}
	if line.Tool != "get-workspace-who" || line.Route != "GET /workspaces/{workspaceId}/who" ||
		line.RequestID != rec.Header().Get(RequestIDHeader) {
		t.Errorf("the tool call's log line: %+v, want its tool and route under %s:\n%s", line,
			rec.Header().Get(RequestIDHeader), logs.String())
	}
	if rec := rpc(h, "hba_tool", "tools/list", map[string]any{}); rec.Code != 200 {
		t.Errorf("a second request: %d, want 200", rec.Code)
	}
	if rec := callTool(h, "hba_tool", "get-workspace-who", map[string]any{"workspace_id": typeid.WorkspaceID(acme).String()}); rec.Code != 429 ||
		rec.Header().Get("Retry-After") == "" {
		t.Errorf("a third: %d %v, want 429 with Retry-After", rec.Code, rec.Header())
	}
}

// oauthFor proves "hba_tool" as an MCP token of its user's, a member of acme alone.
type oauthFor struct{ user uuid.UUID }

func (o oauthFor) Authenticate(_ context.Context, secret string) (auth.Principal, error) {
	if secret != "hba_tool" {
		return auth.Principal{}, auth.ErrNoCredential
	}
	p := fakeTokens["hba_mcp"]
	p.User = o.user
	return p, nil
}

func (o oauthFor) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	if user != o.user || workspace != acme {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return auth.Membership{Workspace: acme, Role: auth.RoleMember}, nil
}

// No operation for sessions alone, or asking for a recent sign-in, can be a tool: the API refuses to start.
func TestToolsTakeOAuthAccessTokens(t *testing.T) {
	t.Parallel()
	for name, op := range map[string]func(huma.API) huma.Operation{
		"sessions alone": func(huma.API) huma.Operation {
			return huma.Operation{Security: auth.SessionOnly(), Extensions: httpapi.Tool()}
		},
		"a recent sign-in": func(api huma.API) huma.Operation {
			return httpapi.RecentSignIn(api, huma.Operation{Security: auth.SessionOnly(), Extensions: httpapi.Tool()})
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: a tool was registered", name)
				}
			}()
			New(discard(), testConfig, Edge{}, opService{op})
		}()
	}
}

type opService struct{ op func(huma.API) huma.Operation }

func (opService) Name() string      { return "op" }
func (opService) Migrations() fs.FS { return nil }
func (s opService) Register(api huma.API) {
	op := s.op(api)
	op.OperationID, op.Method, op.Path, op.Summary, op.Description = "get-op", http.MethodGet, "/op", "Op", "For a test."
	huma.Register(api, op, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}
