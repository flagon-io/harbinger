package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Customers' permissions (docs/engineering/permissions.md#declaring-permissions): the standard actions on its
// customer object, which cover a customer's places and the contacts' roles on it too. Every member holds each
// today, as every member could do each before permissions were named.
const (
	// ReadCustomers is seeing customers, their places and who acts for them.
	ReadCustomers = "customers.customer:read"
	// CreateCustomers is adding customers.
	CreateCustomers = "customers.customer:create"
	// EditCustomers is changing customers, and adding, changing and removing their places and roles.
	EditCustomers = "customers.customer:edit"
	// DeleteCustomers is moving customers to the trash.
	DeleteCustomers = "customers.customer:delete"
)

// Permissions are customers' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName,
			Object: CustomerObject.Key, Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		everyone(ReadCustomers, "See the workspace's customers, their places and who acts for them.",
			scope.CustomersRead, access.Read),
		everyone(CreateCustomers, "Add customers.", scope.CustomersWrite, access.Create),
		everyone(EditCustomers, "Change customers, their places and the contacts who act for them.",
			scope.CustomersWrite, access.Edit),
		everyone(DeleteCustomers, "Move customers to the trash, with their places and roles.",
			scope.CustomersWrite, access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
