package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/identity"
)

// casey is the seeded person in both seeded workspaces: Bluebird's owner and Northwind's admin.
var casey = seed.Accounts[slices.IndexFunc(seed.Accounts, func(a seed.Account) bool { return len(a.Memberships) == 2 })]

// mcpTokens stand in for apps' proof of an OAuth access token for the MCP server, casey's, granted Bluebird alone:
// one with the scopes basic use needs, and one listing workspaces alone. Anything else is identity's to prove.
type mcpTokens struct{ auth.Credentials }

func (m mcpTokens) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	p := auth.Principal{User: casey.ID.UUID(), Kind: credential.OAuthAccessToken, CredentialID: uuid.NewV7(),
		Resource: auth.ResourceMCP, Workspaces: []uuid.UUID{seed.Bluebird.ID.UUID()}}
	switch secret {
	case "hba_basic":
		p.Scopes = []string{scope.UserRead, scope.WorkspacesRead}
		return p, nil
	case "hba_workspaces":
		p.Scopes = []string{scope.WorkspacesRead}
		return p, nil
	}
	return m.Credentials.Authenticate(ctx, secret)
}

// The first tools, the person and their workspaces, against the real services: listed by the token's scopes, and
// reaching only the workspaces its grant does, of the two its person is in.
func TestFirstTools(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	p := newPlatform(pool, noMail{}, identity.PwnedPasswords{URL: "http://127.0.0.1:1"})
	if err := seed.Run(t.Context(), config.EnvTest, seed.Reset, seed.Accounts, p.identity, p.tenants); err != nil {
		t.Fatal(err)
	}
	edge := p.edge()
	edge.Credentials, edge.Limits = mcpTokens{p.identity}, nil
	h := server.New(slog.New(slog.DiscardHandler),
		config.Config{Env: config.EnvTest, PublicURL: "https://api.example.test",
			MCPPublicURL: "https://mcp.example.test"}, edge, p.hosts()...)

	for token, want := range map[string][]string{
		"hba_basic":      {"get-current-user", "get-workspace", "get-workspace-entitlements", "list-workspaces"},
		"hba_workspaces": {"get-workspace", "get-workspace-entitlements", "list-workspaces"},
	} {
		var list struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		_ = json.Unmarshal(mcpCall(h, token, "tools/list", nil).Body.Bytes(), &list)
		var names []string
		for _, tool := range list.Result.Tools {
			names = append(names, tool.Name)
		}
		if !slices.Equal(names, want) {
			t.Errorf("tools/list by %s: %v, want %v", token, names, want)
		}
	}
	for _, tc := range []struct {
		tool    string
		args    map[string]any
		isError bool
		want    string
	}{
		{"get-current-user", map[string]any{}, false, casey.Email},
		{"list-workspaces", map[string]any{}, false, `"slug":"` + seed.Bluebird.Slug + `"`},
		{"get-workspace", map[string]any{"workspace_id": seed.Bluebird.ID.String()}, false, `"role":"owner"`},
		{"get-workspace", map[string]any{"workspace_id": seed.Northwind.ID.String()}, true, "There's no such workspace."},
	} {
		rec := mcpCall(h, "hba_basic", "tools/call", map[string]any{"name": tc.tool, "arguments": tc.args})
		var res struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result.IsError != tc.isError ||
			len(res.Result.Content) == 0 || !strings.Contains(res.Result.Content[0].Text, tc.want) {
			t.Errorf("%s %v: %d %s, want %s", tc.tool, tc.args, rec.Code, rec.Body, tc.want)
		}
		if tc.tool == "list-workspaces" && strings.Contains(rec.Body.String(), seed.Northwind.Slug) {
			t.Errorf("list-workspaces: %s, want Northwind, beyond the grant, left out", rec.Body)
		}
	}
}

func mcpCall(h http.Handler, token, method string, params map[string]any) *httptest.ResponseRecorder {
	if params == nil {
		params = map[string]any{}
	}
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
