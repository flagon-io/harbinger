package mcp

import (
	"context"
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// appsDocument is an API with one app's operation, a first-party app's tool, and the operation calling installed
// apps' tools.
func appsDocument() *huma.OpenAPI {
	ws := &huma.Param{Name: "workspaceId", In: "path", Required: true, Schema: &huma.Schema{Type: "string"}}
	return &huma.OpenAPI{
		Components: &huma.Components{Schemas: huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)},
		Paths: map[string]*huma.PathItem{
			"/workspaces/{workspaceId}/deals": {Get: &huma.Operation{OperationID: "list-deals",
				Method: http.MethodGet, Summary: "List deals", Security: auth.User(scope.DealsRead),
				Extensions: httpapi.App("pipeline", httpapi.Tool()), Parameters: []*huma.Param{ws}}},
			"/workspaces/{workspaceId}/tool-calls": {Post: &huma.Operation{OperationID: "create-tool-call",
				Method: http.MethodPost, Summary: "Call a tool", Security: auth.User(scope.AppToolsWrite),
				Extensions: httpapi.AppTools(), Parameters: []*huma.Param{ws},
				RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
					"application/json": {Schema: &huma.Schema{Type: "object"}}}}}},
		},
	}
}

// Tools from apps: a first-party app's listed only where it's on, an installed app's listed by its app's slug and
// name with the workspace to call it in, to a token holding its scopes; a call to one goes through the operation
// calling apps' tools, and the app's answer, or its error, is the result.
func TestAppTools(t *testing.T) {
	t.Parallel()
	doc := appsDocument()
	caller, ok := AppToolsFrom(doc)
	if !ok {
		t.Fatal("the operation calling apps' tools isn't found")
	}
	var (
		on        []string
		sent      *http.Request
		sentBody  []byte
		answer    string
		reachedBy []string
	)
	s := server()
	s.Tools, s.AppTools = ToolsFrom(doc), &caller
	s.Authenticate = func(_ context.Context, secret string) (auth.Principal, error) {
		p := auth.Principal{User: alice, Kind: credential.OAuthAccessToken, Resource: auth.ResourceMCP,
			AllWorkspaces: true, Scopes: []string{scope.DealsRead, scope.AppToolsWrite}}
		if secret == "hba_members" {
			p.Scopes = append(p.Scopes, scope.MembersRead)
		}
		return p, nil
	}
	s.Reach = func(_ context.Context, p auth.Principal) (Reached, error) {
		reachedBy = append(reachedBy, p.User.String())
		return Reached{Apps: on, Tools: []AppTool{{App: "planner", AppName: "Field Planner", Name: "plan-visit",
			Description: "Plans a visit for a deal.", Scopes: []string{scope.MembersRead},
			InputSchema: map[string]any{"type": "object", "required": []any{"deal_id"},
				"properties": map[string]any{"deal_id": map[string]any{"type": "string"}}}}}}, nil
	}
	s.Dispatch = func(_ context.Context, _ auth.Principal, _ string, r *http.Request) Response {
		sent = r
		sentBody, _ = io.ReadAll(r.Body)
		return Response{Status: http.StatusOK, Header: http.Header{}, Body: []byte(answer)}
	}

	list := func(token string) map[string]map[string]any {
		var res struct {
			Result struct {
				Tools []map[string]any `json:"tools"`
			} `json:"result"`
		}
		_ = json.Unmarshal(post(s, with(headers("tools/list"), "Authorization", "Bearer "+token),
			body("tools/list", nil)).Body.Bytes(), &res)
		out := map[string]map[string]any{}
		for _, tool := range res.Result.Tools {
			name, _ := tool["name"].(string)
			out[name] = tool
		}
		return out
	}
	if got := list("hba_members"); got["list-deals"] != nil || got["planner.plan-visit"] == nil {
		t.Errorf("without the pipeline on: %v, want the planner's tool alone", slices.Collect(maps.Keys(got)))
	}
	on = []string{"pipeline"}
	got := list("hba_members")
	if got["list-deals"] == nil || got["planner.plan-visit"] == nil {
		t.Errorf("with the pipeline on: %v, want list-deals and the planner's tool", slices.Collect(maps.Keys(got)))
	}
	if b, _ := json.Marshal(got["planner.plan-visit"]["inputSchema"], json.Deterministic(true)); !strings.Contains(
		string(b), `"required":["workspace_id","deal_id"]`) {
		t.Errorf("the planner's tool's input: %s, want the workspace and its own", b)
	}
	if got := list("hba_deals"); got["planner.plan-visit"] != nil {
		t.Error("a token without members:read is shown the planner's tool, which needs it")
	}
	if len(reachedBy) == 0 {
		t.Error("tools/list didn't ask what the token reaches")
	}

	call := func(args map[string]any) map[string]any {
		var res struct {
			Result map[string]any `json:"result"`
		}
		_ = json.Unmarshal(post(s, with(headers("tools/call"), "Authorization", "Bearer hba_members",
			"Mcp-Name", "planner.plan-visit"), body("tools/call", map[string]any{"name": "planner.plan-visit",
			"arguments": args})).Body.Bytes(), &res)
		return res.Result
	}
	answer = `{"tool":"planner.plan-visit","is_error":false,"result":{"proposed":"2026-12-14T09:00:00Z"},"message":""}`
	res := call(map[string]any{"workspace_id": "workspace_x", "deal_id": "deal_1"})
	var dispatched struct {
		Tool      string         `json:"tool"`
		Arguments map[string]any `json:"arguments"`
	}
	_ = json.Unmarshal(sentBody, &dispatched)
	if sent == nil || sent.Method != http.MethodPost || sent.URL.Path != "/workspaces/workspace_x/tool-calls" ||
		dispatched.Tool != "planner.plan-visit" || len(dispatched.Arguments) != 1 ||
		dispatched.Arguments["deal_id"] != "deal_1" {
		t.Errorf("dispatched: %v %s", sent, sentBody)
	}
	if failed(res) || !strings.Contains(fmtJSON(res["structuredContent"]), "2026-12-14") {
		t.Errorf("the app's answer: %v", res)
	}
	answer = `{"tool":"planner.plan-visit","is_error":true,"result":null,"message":"There's no such deal."}`
	if res := call(map[string]any{"workspace_id": "workspace_x", "deal_id": "deal_2"}); !failed(res) ||
		!strings.Contains(fmtJSON(res["content"]), "There's no such deal.") {
		t.Errorf("the app's error: %v", res)
	}
	sent = nil
	if res := call(map[string]any{"deal_id": "deal_1"}); !failed(res) || sent != nil ||
		!strings.Contains(fmtJSON(res["content"]), "needs workspace_id") {
		t.Errorf("without the workspace: %v, sent %v", res, sent)
	}
}

// failed reports whether a tools/call result is an error.
func failed(res map[string]any) bool {
	is, _ := res["isError"].(bool)
	return is
}

func fmtJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
