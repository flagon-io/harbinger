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

// TeamGrant is a permission a team grants, at its reach.
type TeamGrant struct {
	Permission string `json:"permission"`
	Reach      string `json:"reach"`
}

// TeamGrantsChanged is what a team grants changing: the event carries it whole, as it is now.
type TeamGrantsChanged struct {
	Team   typeid.TeamID `json:"team_id"`
	Grants []TeamGrant   `json:"grants"`
}

// WorkspaceTeamGrantsChanged is what a team grants changing, which its members, and those of the teams below it, hold.
var WorkspaceTeamGrantsChanged = events.Type[TeamGrantsChanged]{Name: "workspace.team.grants_changed", Version: 1,
	Subject: "team", Visibility: events.Public, Scope: scope.TeamsRead,
	Description: "What a team grants changed: its members, and those of every team below it, hold it from their " +
		"next request. It carries the team's grants whole, as they are now."}

// TeamParentChanged is a team put in another, or taken out to the top: the parent before and after, null for none.
type TeamParentChanged struct {
	Team           typeid.TeamID  `json:"team_id"`
	Parent         *typeid.TeamID `json:"parent_id"`
	PreviousParent *typeid.TeamID `json:"previous_parent_id"`
}

// WorkspaceTeamParentChanged is a team moved in the workspace's tree of teams.
var WorkspaceTeamParentChanged = events.Type[TeamParentChanged]{Name: "workspace.team.parent_changed", Version: 1,
	Subject: "team", Visibility: events.Public, Scope: scope.TeamsRead,
	Description: "A team was put in another team, moved, or taken out to the top: what its new parent and the teams " +
		"above that grant reach its members, and its records reach theirs. It carries the parent before and after, " +
		"null for none. A team deleted moves its own teams to its parent, each with this event."}

// EventTypes are every type of event tenants records.
func EventTypes() []events.Declaration {
	return []events.Declaration{WorkspaceCreated.Declared(), WorkspaceUpdated.Declared(),
		WorkspaceDeleted.Declared(), WorkspaceMemberAdded.Declared(), WorkspaceMemberRoleChanged.Declared(),
		WorkspaceMemberRemoved.Declared(), WorkspaceTeamGrantsChanged.Declared(), WorkspaceTeamParentChanged.Declared()}
}

// Events is tenants' log, as a follower reads it, through this client: in process, or remote over TENANTS_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "tenants") }
