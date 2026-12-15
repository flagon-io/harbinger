package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// ItemObject is the catalog item's object key, which its permissions act on.
const ItemObject = "catalog.item"

// The catalog's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need.
// Owners hold every one; the built-in roles hold what they're allowed today.
const (
	ReadItems   = ItemObject + ":read"
	CreateItems = ItemObject + ":create"
	EditItems   = ItemObject + ":edit"
	DeleteItems = ItemObject + ":delete"
)

// Permissions are the catalog's permissions, registered with the catalog of permissions when the package loads.
func Permissions() []access.Permission {
	item := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: ItemObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		item(ReadItems, "See the services and products the workspace sells, and their prices.",
			scope.CatalogItemsRead, access.Read),
		item(CreateItems, "Add services and products to the catalog, with their prices.", scope.CatalogItemsWrite,
			access.Create),
		item(EditItems, "Change the catalog's services and products, their prices included.",
			scope.CatalogItemsWrite, access.Edit),
		item(DeleteItems, "Delete services and products from the catalog.", scope.CatalogItemsWrite, access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
