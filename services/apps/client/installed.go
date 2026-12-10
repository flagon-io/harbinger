package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// InstalledAppsPath is the apps a workspace has on, by slug: foundation apps, which every workspace has, and the
// installed apps that are active: InstalledAppsLookup in; InstalledAppsList out, 200. What an app's pages and
// operations ask before they answer (auth.Apps), and what a workspace's entitlements list.
const InstalledAppsPath = "/installed-apps"

// InstalledAppsLookup names the workspace.
type InstalledAppsLookup struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// InstalledAppsList is a workspace's apps that are on, by slug, sorted.
type InstalledAppsList struct {
	Apps []string `json:"apps"`
}

// InstalledApps is the apps the workspace has on, by slug, sorted: foundation apps and its active installations.
func (c *Client) InstalledApps(ctx context.Context, workspace uuid.UUID) ([]string, error) {
	var out InstalledAppsList
	status, err := c.rpc.Post(ctx, InstalledAppsPath, InstalledAppsLookup{Workspace: typeid.WorkspaceID(workspace)},
		&out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("apps: installed apps: %d", status)
	}
	if out.Apps == nil {
		out.Apps = []string{}
	}
	return out.Apps, nil
}

// Installed implements auth.Apps: whether the workspace has the app with this slug on.
func (c *Client) Installed(ctx context.Context, workspace uuid.UUID, app string) (bool, error) {
	apps, err := c.InstalledApps(ctx, workspace)
	if err != nil {
		return false, err
	}
	return slices.Contains(apps, app), nil
}
