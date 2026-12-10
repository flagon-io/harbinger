package tenants

import (
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
)

// permission is something a member may do in a workspace. Operations ask whether a membership has one (can), never
// which role it is, so roles a workspace defines, and permissions an app registers, can come later without the
// operations changing (docs/engineering/workspaces.md#roles).
type permission string

const (
	// manageMembers is inviting people as admins or members, and changing or removing admins and members.
	manageMembers permission = "members:manage"
	// manageOwners is inviting owners, making anyone an owner, and demoting or removing an owner.
	manageOwners permission = "owners:manage"
	// renameWorkspace is changing the workspace's name.
	renameWorkspace permission = "workspace:rename"
	// administer is changing the workspace's slug, and deleting it.
	administer permission = "workspace:administer"
	// seeDomains is seeing the workspace's domains, verified or not: who invites people sees which are verified.
	seeDomains permission = "domains:see"
	// manageDomains is adding, verifying and removing the workspace's domains: who may sign in to it hangs on them.
	manageDomains permission = "domains:manage"
	// manageTeams is creating, changing and deleting any of the workspace's teams, and choosing who's in each. A
	// team's maintainers manage that team's details and members without it, but don't delete it (teams.go).
	manageTeams permission = "teams:manage"
	// manageAccessTokens is making, listing and revoking the workspace's own access tokens.
	manageAccessTokens permission = "access-tokens:manage"
	// manageApps is managing the apps that reach the workspace, members' grants and installations, and hearing of
	// them: who the roster names as its managers (apps' emails of an install, a request for more, a new secret).
	manageApps permission = "apps:manage"
	// manageLegalHolds is seeing, placing and releasing the workspace's legal holds, which keep its data past its
	// retention and the workspace itself from deletion.
	manageLegalHolds permission = "legal-holds:manage"
)

// roles are the built-in roles' permissions. Every member may see the workspace and its members, and leave it.
var roles = map[auth.Role][]permission{
	auth.RoleOwner: {manageMembers, manageOwners, renameWorkspace, administer, seeDomains, manageDomains, manageTeams,
		manageAccessTokens, manageApps, manageLegalHolds},
	auth.RoleAdmin:  {manageMembers, renameWorkspace, seeDomains, manageTeams, manageAccessTokens, manageApps},
	auth.RoleMember: {},
}

// can reports whether a member with role has p.
func can(role auth.Role, p permission) bool { return slices.Contains(roles[role], p) }

// canManage reports whether a member with role may give someone the role to, or change or remove someone who has
// the role from: owners need manageOwners, anyone else manageMembers.
func canManage(role, from, to auth.Role) bool {
	for _, r := range []auth.Role{from, to} {
		if r == auth.RoleOwner && !can(role, manageOwners) || !can(role, manageMembers) {
			return false
		}
	}
	return true
}

// validRole reports whether r is one of the built-in roles.
func validRole(r auth.Role) bool { _, ok := roles[r]; return ok }

// errForbidden is a member asking for what their role doesn't allow: 403, since they know the workspace exists.
func errForbidden(what string) error {
	return huma.Error403Forbidden("Your role in this workspace doesn't let you " + what + ".")
}

// errLastOwner refuses leaving a workspace without an owner.
var errLastOwner = huma.Error422UnprocessableEntity("A workspace needs an owner, and this is its last: make " +
	"someone else an owner first.")
