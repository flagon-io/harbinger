// Package client is what the search service declares for the rest of Harbinger: its permissions.
package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Search's permissions (docs/engineering/permissions.md#declaring-permissions). A member's own views are theirs to
// make and change; a view shared with the workspace or a team is made, and changed by anyone but its maker, by whoever
// holds ShareViews (docs/engineering/filters.md#saved-views).
const (
	// ShareViews is making views for the workspace or a team, and changing any of those.
	ShareViews = "views:share"
)

// Permissions are search's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: ShareViews, Description: "Make saved views for the whole workspace or a team, and change or delete " +
			"any of them.", Scope: scope.ViewsWrite, Action: access.Custom, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
