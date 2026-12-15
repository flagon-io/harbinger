package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The assistant's permissions (docs/engineering/permissions.md#declaring-permissions). A member's conversations are
// their own, and what the assistant proposes is done with the member's own permissions, so those operations are any
// member's; what the workspace's AI does and costs is decided and seen by its owners (and its admins, for the cost).
const (
	// ManageAIPolicy is turning the assistant on or off for the workspace, and choosing the model its AI runs on.
	ManageAIPolicy = "ai-policy:manage"
	// ReadAIUsage is seeing what the workspace's AI used and cost this month.
	ReadAIUsage = "ai-usage:read"
)

// Permissions are the assistant's permissions, registered with the catalog when the package loads. Their operations
// are for a signed-in person alone, so a workspace's scope bounds them, the closest there is.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: ManageAIPolicy, Description: "Turn the assistant on or off for the workspace, and choose the model " +
			"its AI runs on.", Scope: scope.WorkspacesWrite, Action: access.Custom, Members: access.None,
			Admins: access.None},
		{Name: ReadAIUsage, Description: "See what the workspace's AI used and cost this month.",
			Scope: scope.WorkspacesRead, Action: access.Read, Members: access.None, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
