package tenants

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/services/tenants/client"
)

// permission is something a member may do in a workspace, as tenants declares it (client.Permissions). Operations
// ask whether a membership has one (can), never which role it is, so roles a workspace defines, and permissions an app
// registers, come without the operations changing (docs/engineering/permissions.md).
type permission = string

const (
	manageMembers      = client.ManageMembers
	manageRoles        = client.ManageRoles
	manageOwners       = client.ManageOwners
	seeInvitations     = client.SeeInvitations
	manageInvitations  = client.ManageInvitations
	renameWorkspace    = client.RenameWorkspace
	administer         = client.Administer
	seeDomains         = client.SeeDomains
	manageDomains      = client.ManageDomains
	manageTeams        = client.ManageTeams
	manageAccessTokens = client.ManageAccessTokens
	manageApps         = client.ManageApps
	manageLegalHolds   = client.ManageLegalHolds
)

// can reports whether a membership has p: what its role holds, a built-in role's or the workspace's own
// (access.Compile).
func can(m auth.Membership, p permission) bool { return access.Compile(m).Holds(p) }

// canManage reports whether a member with self's membership may give someone the role to, or change or remove someone
// who has the role from: owners need manageOwners, anyone else manageMembers.
func canManage(self auth.Membership, from, to auth.Role) bool {
	for _, r := range []auth.Role{from, to} {
		if r == auth.RoleOwner && !can(self, manageOwners) || !can(self, manageMembers) {
			return false
		}
	}
	return true
}

// validRole reports whether r is one of the built-in roles.
func validRole(r auth.Role) bool {
	return r == auth.RoleOwner || r == auth.RoleAdmin || r == auth.RoleMember
}

// errForbidden is a member asking for what their role doesn't allow: 403, since they know the workspace exists.
func errForbidden(what string) error {
	return huma.Error403Forbidden("Your role in this workspace doesn't let you " + what + ".")
}

// errLastOwner refuses leaving a workspace without an owner.
var errLastOwner = huma.Error422UnprocessableEntity("A workspace needs an owner, and this is its last: make " +
	"someone else an owner first.")
