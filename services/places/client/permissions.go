package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The places service's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations
// need, on the workspace's addresses (places.address). Suggesting addresses while one is typed is reading. Every
// member holds each today.
const (
	// ReadAddresses is seeing the workspace's addresses, finding them on the map, and suggesting them.
	ReadAddresses = "places.address:read"
	// CreateAddresses is adding an address.
	CreateAddresses = "places.address:create"
	// EditAddresses is pinning or confirming where an address is.
	EditAddresses = "places.address:edit"
)

// Permissions are the places service's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	address := func(name string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: "places.address",
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		address(ReadAddresses, access.Read, "See the workspace's addresses and where each is, find those in an "+
			"area, and get suggestions while typing one.", scope.AddressesRead),
		address(CreateAddresses, access.Create, "Add addresses to the workspace.", scope.AddressesWrite),
		address(EditAddresses, access.Edit, "Pin or confirm where an address is, or what it is.",
			scope.AddressesWrite),
	}
}

func init() { access.Register(Permissions()...) }
