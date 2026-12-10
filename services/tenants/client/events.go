package client

import (
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces tenants' events are named in: workspace, theirs alone.
var EventNamespaces = []string{"workspace"}

// Workspace is a workspace as its events carry it.
type Workspace struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Name      string             `json:"name"`
	Slug      string             `json:"slug"`
}

// WorkspaceCreated is a workspace made: by a person, who's its first owner (workspace.member.added follows), or by
// seeding an install.
var WorkspaceCreated = events.Type[Workspace]{Name: "workspace.created", Version: 1, Subject: "workspace",
	Visibility: events.Internal,
	Description: "A workspace was made. Its first owner's membership is recorded beside it, as " +
		"workspace.member.added."}

// WorkspaceUpdated is a workspace's name or address changed: the event carries both, as they are after.
var WorkspaceUpdated = events.Type[Workspace]{Name: "workspace.updated", Version: 1, Subject: "workspace",
	Visibility: events.Public, Scope: scope.WorkspacesRead,
	Description: "A workspace's name or address (its slug) changed. The event carries both, as they are now."}

// Member is someone's membership as its events carry it.
type Member struct {
	User typeid.UserID `json:"user_id"`
	Role string        `json:"role"`
}

// The ways someone becomes a member (MemberAdded.Via).
const (
	ViaCreated    = "created"    // they made the workspace
	ViaInvitation = "invitation" // they accepted an invitation
	ViaDomain     = "domain"     // they joined by a verified address at one of its verified domains
	ViaDirectory  = "directory"  // its identity provider's directory sync provisioned them
)

// MemberAdded is someone becoming a member.
type MemberAdded struct {
	Member
	// Via is how: created, invitation, domain or directory.
	Via string `json:"via"`
}

// WorkspaceMemberAdded is someone becoming a member of a workspace.
var WorkspaceMemberAdded = events.Type[MemberAdded]{Name: "workspace.member.added", Version: 1, Subject: "member",
	Visibility: events.Public, Scope: scope.MembersRead,
	Description: "Someone became a member of the workspace: by making it, accepting an invitation, joining by a " +
		"verified address at one of its verified domains, or by its directory sync. It carries their role and how " +
		"they came."}

// MemberRoleChanged is a member's role changing.
type MemberRoleChanged struct {
	Member
	PreviousRole string `json:"previous_role"`
}

// WorkspaceMemberRoleChanged is a member's role changing, ownership granted included.
var WorkspaceMemberRoleChanged = events.Type[MemberRoleChanged]{Name: "workspace.member.role_changed", Version: 1,
	Subject: "member", Visibility: events.Public, Scope: scope.MembersRead,
	Description: "A member's role changed, ownership granted included. It carries the role before and after."}

// The reasons someone stops being a member (MemberRemoved.Reason).
const (
	ReasonRemoved       = "removed"        // a member who manages them removed them
	ReasonLeft          = "left"           // they left
	ReasonDeprovisioned = "deprovisioned"  // its identity provider's directory sync removed them
	ReasonAccountClosed = "account_closed" // they deleted their account
)

// MemberRemoved is someone no longer a member.
type MemberRemoved struct {
	Member
	// Reason is why: removed, left, deprovisioned or account_closed.
	Reason string `json:"reason"`
}

// WorkspaceMemberRemoved is someone no longer a member of a workspace.
var WorkspaceMemberRemoved = events.Type[MemberRemoved]{Name: "workspace.member.removed", Version: 1,
	Subject: "member", Visibility: events.Public, Scope: scope.MembersRead,
	Description: "Someone is no longer a member of the workspace: removed by a member who manages them, they left, " +
		"its directory sync removed them, or they deleted their account. It carries the role they had."}

// EventTypes are every type of event tenants records.
func EventTypes() []events.Declaration {
	return []events.Declaration{WorkspaceCreated.Declared(), WorkspaceUpdated.Declared(),
		WorkspaceDeleted.Declared(), WorkspaceMemberAdded.Declared(), WorkspaceMemberRoleChanged.Declared(),
		WorkspaceMemberRemoved.Declared()}
}

// Events is tenants' log, as a follower reads it, through this client: in process, or remote over TENANTS_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "tenants") }
