package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The workspace's own permissions (docs/engineering/permissions.md#declaring-permissions): what tenants' operations
// need, and what its handlers ask (access.Can). Owners hold every one; the built-in roles' reaches are as the table
// in docs/engineering/workspaces.md#roles has them.
const (
	// ManageMembers is changing or removing admins and members.
	ManageMembers = "members:manage"
	// ManageRoles is making, changing, publishing and deleting the workspace's own roles, and seeing what any member
	// holds and from where. Nobody grants what they don't hold themselves.
	ManageRoles = "roles:manage"
	// ManageOwners is inviting owners, making anyone an owner, and demoting or removing an owner.
	ManageOwners = "owners:manage"
	// SeeInvitations is seeing the workspace's invitations; ManageInvitations inviting people as admins or members,
	// sending an invitation again, and taking one back.
	SeeInvitations    = "invitations:see"
	ManageInvitations = "invitations:manage"
	// RenameWorkspace is changing the workspace's name.
	RenameWorkspace = "workspace:rename"
	// Administer is changing the workspace's slug and its maximum token lifetime, and deleting it.
	Administer = "workspace:administer"
	// SeeDomains is seeing the workspace's domains, single sign-on and directory sync: who invites people sees
	// which domains are verified. ManageDomains is changing them: who may sign in hangs on them.
	SeeDomains    = "domains:see"
	ManageDomains = "domains:manage"
	// ManageTeams is creating and deleting any of the workspace's teams, and changing any of them. A team's
	// maintainers change that team without it.
	ManageTeams = "teams:manage"
	// ManageAccessTokens is making, listing and revoking the workspace's own access tokens.
	ManageAccessTokens = "access-tokens:manage"
	// ManageApps is managing the apps that reach the workspace, and hearing of them.
	ManageApps = "apps:manage"
	// SeeLegalHolds is seeing the workspace's legal holds; ManageLegalHolds placing and releasing them.
	SeeLegalHolds    = "legal-holds:see"
	ManageLegalHolds = "legal-holds:manage"
	// ReadSecurityLog is reading the workspace's security log (internal/securitylog), which the API hosts.
	ReadSecurityLog = "security-log:read"
)

// Permissions are tenants' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	admins := func(name, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Action: access.Custom,
			Admins: access.All}
	}
	owners := func(name, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Action: access.Custom}
	}
	return []access.Permission{
		admins(ManageMembers, "Change or remove the workspace's admins and members.", scope.MembersWrite),
		admins(ManageRoles, "Make, change, publish and delete the workspace's own roles, and see what any member "+
			"may do and why.", scope.MembersWrite),
		owners(ManageOwners, "Invite owners, make anyone an owner, and demote or remove an owner.",
			scope.MembersWrite),
		admins(SeeInvitations, "See who's been invited to the workspace.", scope.InvitationsRead),
		admins(ManageInvitations, "Invite people as admins or members, send an invitation again, and take one "+
			"back.", scope.InvitationsWrite),
		admins(RenameWorkspace, "Change the workspace's name.", scope.WorkspacesWrite),
		owners(Administer, "Change the workspace's address and its maximum token lifetime, and delete it.",
			scope.WorkspacesWrite),
		admins(SeeDomains, "See the workspace's domains, its single sign-on and its directory sync.",
			scope.WorkspacesRead),
		owners(ManageDomains, "Add, verify and remove the workspace's domains, and set up its single sign-on "+
			"and directory sync.", scope.WorkspacesWrite),
		admins(ManageTeams, "Create, change and delete any of the workspace's teams, and choose who's in each.",
			scope.TeamsWrite),
		admins(ManageAccessTokens, "Make, list and revoke the workspace's own access tokens.",
			scope.WorkspacesWrite),
		admins(ManageApps, "Manage the apps that reach the workspace: members' grants and installations.",
			scope.WorkspacesWrite),
		owners(SeeLegalHolds, "See the workspace's legal holds, in force and released.", scope.LegalHoldsRead),
		owners(ManageLegalHolds, "Place and release the workspace's legal holds.", scope.WorkspacesWrite),
		owners(ReadSecurityLog, "Read the workspace's security log: who did what to its access, and when.",
			scope.SecurityEventsRead),
	}
}

func init() { access.Register(Permissions()...) }
