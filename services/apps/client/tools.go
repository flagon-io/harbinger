package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// ToolReachPath is what's on across workspaces, for the MCP server's tools/list: ToolReachLookup in; ToolReach out,
// 200.
const ToolReachPath = "/tool-reach"

// ToolReachLookup names the workspaces: those a token reaches.
type ToolReachLookup struct {
	Workspaces []typeid.WorkspaceID `json:"workspace_ids"`
}

// ToolReach is what's on in any of the workspaces: the apps, by slug, foundation apps included, and the tools
// installed apps add, each once, as the newest version accepted among them has it.
type ToolReach struct {
	Apps  []string  `json:"apps"`
	Tools []AppTool `json:"tools"`
}

// AppTool is a tool an installed app adds, from the manifest of the version a workspace accepted.
type AppTool struct {
	App         string         `json:"app"`
	AppName     string         `json:"app_name"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	Scopes      []string       `json:"scopes"`
}

// ToolReach is what's on across workspaces: the apps, and the tools installed apps add.
func (c *Client) ToolReach(ctx context.Context, workspaces []uuid.UUID) (ToolReach, error) {
	var out ToolReach
	status, err := c.rpc.Post(ctx, ToolReachPath,
		ToolReachLookup{Workspaces: typeid.IDs[typeid.WorkspaceID](workspaces)}, &out)
	switch {
	case err != nil:
		return ToolReach{}, err
	case status != http.StatusOK:
		return ToolReach{}, fmt.Errorf("apps: tool reach: %d", status)
	}
	return out, nil
}
