package main

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"slices"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/identity"
)

// Every operation an app's token may call says whether it's a tool on the MCP server (httpapi.Tool, httpapi.NotTool
// with why, or httpapi.AppTools), so a new one can't be left out, or in, without anyone deciding.
func TestEveryOperationDecidesTool(t *testing.T) {
	t.Parallel()
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest}, server.Edge{},
		newPlatform(nil, nil, identity.PwnedPasswords{}).hosts()...)
	doc := h.OpenAPI()
	tools := 0
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		item := doc.Paths[path]
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch} {
			if op == nil || op.Hidden || !auth.Required(op.Security).Takes(credential.OAuthAccessToken) {
				continue
			}
			if !httpapi.Decided(op) {
				t.Errorf("%s %s (%s): an app's token may call it; say whether it's a tool: httpapi.Tool(), or "+
					"httpapi.NotTool(why)", op.Method, path, op.OperationID)
			}
			if httpapi.IsTool(op) {
				tools++
			}
		}
	}
	if tools < 20 {
		t.Errorf("%d tools, want the core's and the first-party apps' useful operations", tools)
	}
}

// pipelineTokens stand in for apps' proof of casey's OAuth access tokens for the MCP server, reading deals: one
// granted Bluebird alone, which hasn't installed the pipeline app, and one granted Northwind too, which has.
type pipelineTokens struct{ auth.Credentials }

func (m pipelineTokens) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	p := auth.Principal{User: casey.ID.UUID(), Kind: credential.OAuthAccessToken, CredentialID: uuid.NewV7(),
		Resource: auth.ResourceMCP, Scopes: []string{scope.WorkspacesRead, scope.DealsRead}}
	switch secret {
	case "hba_bluebird":
		p.Workspaces = []uuid.UUID{seed.Bluebird.ID.UUID()}
		return p, nil
	case "hba_both":
		p.Workspaces = []uuid.UUID{seed.Bluebird.ID.UUID(), seed.Northwind.ID.UUID()}
		return p, nil
	}
	return m.Credentials.Authenticate(ctx, secret)
}

// A first-party app's tools are listed to a token only when a workspace its grant reaches has the app installed,
// and called in a workspace without it, they're an error: the app isn't there.
func TestAppToolsWhereInstalled(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	p := newPlatform(pool, noMail{}, identity.PwnedPasswords{URL: "http://127.0.0.1:1"})
	// Harbinger's apps are published, as harbinger migrate does, rather than left to whichever test publishes first.
	if err := p.apps.Publish(t.Context(), pool); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	if err := seed.Run(t.Context(), config.EnvTest, seed.Reset, seed.Accounts, p.identity, p.tenants,
		p.apps.Installs(seed.Installs)); err != nil {
		t.Fatal(err)
	}
	edge := p.edge()
	edge.Credentials, edge.Limits = pipelineTokens{p.identity}, nil
	h := server.New(slog.New(slog.DiscardHandler),
		config.Config{Env: config.EnvTest, PublicURL: "https://api.example.test",
			MCPPublicURL: "https://mcp.example.test"}, edge, p.hosts()...)

	for token, listed := range map[string]bool{"hba_bluebird": false, "hba_both": true} {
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
		if slices.Contains(names, "list-deals") != listed || slices.Contains(names, "create-deal") {
			t.Errorf("tools/list by %s: %v, want list-deals listed %v, and never create-deal (deals:write)",
				token, names, listed)
		}
		if !slices.Contains(names, "list-workspaces") {
			t.Errorf("tools/list by %s: %v, want the core's tools whatever's installed", token, names)
		}
	}
	for ws, isError := range map[string]bool{seed.Bluebird.ID.String(): true, seed.Northwind.ID.String(): false} {
		rec := mcpCall(h, "hba_both", "tools/call", map[string]any{"name": "list-deals",
			"arguments": map[string]any{"workspace_id": ws}})
		var res struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result.IsError != isError {
			t.Errorf("list-deals in %s: %d %s, want isError %v", ws, rec.Code, rec.Body, isError)
		}
	}
}
