// Package client is what other code needs of the exports service: its permissions.
package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Exports' permissions (docs/engineering/permissions.md#declaring-permissions): moving everything a workspace holds
// out or in, which only its owners do.
const (
	// SeeExports is seeing the workspace's exports and downloading their archives; ManageExports asking for one.
	SeeExports    = "exports:see"
	ManageExports = "exports:manage"
	// SeeImports is seeing the workspace's imports and what each did; ManageImports uploading, checking, applying,
	// undoing and deleting them.
	SeeImports    = "imports:see"
	ManageImports = "imports:manage"
)

// Permissions are exports' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	owners := func(name, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Action: access.Custom}
	}
	return []access.Permission{
		owners(SeeExports, "See the workspace's exports, and download everything it holds as one archive.",
			scope.ExportsRead),
		owners(ManageExports, "Export everything the workspace holds, as one archive.", scope.ExportsWrite),
		owners(SeeImports, "See the workspace's imports and what each brought in.", scope.ExportsRead),
		owners(ManageImports, "Import an export's archive into the workspace, and apply, undo or delete an "+
			"import.", scope.ExportsWrite),
	}
}

func init() { access.Register(Permissions()...) }
