package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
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

// InstalledPermissionsPath is the permissions the apps a workspace has on declare of their own
// (docs/engineering/permissions.md#declaring-permissions): what its roles and teams may grant beside the catalog's.
// InstalledAppsLookup in; InstalledPermissionsList out, 200.
const InstalledPermissionsPath = "/installed-permissions"

// AppPermission is one of an installed app's own permissions: its app, by slug, and the permission as its manifest
// declares it.
type AppPermission struct {
	App         string `json:"app"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	Admins      bool   `json:"admins"`
	Members     bool   `json:"members"`
}

// Access is p as the access package declares a permission: an app's own action, on no object, held at all or not at
// all.
func (p AppPermission) Access() access.Permission {
	reach := func(held bool) access.Reach {
		if held {
			return access.All
		}
		return access.None
	}
	return access.Permission{Name: p.Name, Description: p.Description, Scope: p.Scope, Action: access.Custom,
		Members: reach(p.Members), Admins: reach(p.Admins)}
}

// InstalledPermissionsList is a workspace's installed apps' own permissions, by name.
type InstalledPermissionsList struct {
	Permissions []AppPermission `json:"permissions"`
}

// InstalledPermissions is the permissions the apps the workspace has on declare of their own, by name: none for an app
// suspended or uninstalled, so a grant of one is no grant until it's on again.
func (c *Client) InstalledPermissions(ctx context.Context, workspace uuid.UUID) ([]AppPermission, error) {
	var out InstalledPermissionsList
	status, err := c.rpc.Post(ctx, InstalledPermissionsPath,
		InstalledAppsLookup{Workspace: typeid.WorkspaceID(workspace)}, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("apps: installed permissions: %d", status)
	}
	if out.Permissions == nil {
		out.Permissions = []AppPermission{}
	}
	return out.Permissions, nil
}

// AccessPermissions is ps as the access package declares them: what Compile, Builtin and CheckGrants take beside the
// catalog.
func AccessPermissions(ps []AppPermission) []access.Permission {
	out := make([]access.Permission, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Access())
	}
	return out
}
