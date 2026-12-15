package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Connectors' permissions (docs/engineering/permissions.md#declaring-permissions). A member's own connections and
// calendar are theirs, so those operations are any member's, the handlers keeping who may act on which; the
// workspace's connections are its owners' and admins'.
const (
	// ManageConnections is acting on the workspace's own connections: importing what they hold.
	ManageConnections = "connectors:manage"
)

// Permissions are connectors' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: ManageConnections, Description: "Import the workspace's contacts from its connected accounts.",
			Scope: scope.ConnectionsWrite, Action: access.Custom, Members: access.None, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
