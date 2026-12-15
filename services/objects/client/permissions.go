package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Objects' permissions (docs/engineering/permissions.md#declaring-permissions). Defining a workspace's objects and
// fields is its configuration, which owners and admins change; every member reads the definitions, which is how
// the product shows any record, so reading them needs none.
const (
	// ManageObjects is making, changing and archiving the workspace's custom objects and fields, and applying a
	// revision of its configuration.
	ManageObjects = "objects:manage"
)

// Permissions are objects' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: ManageObjects, Description: "Make, change and archive the workspace's custom objects and fields, " +
			"and apply changes to its configuration.", Scope: scope.ObjectsWrite, Action: access.Custom,
			Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
