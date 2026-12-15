package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Scheduling's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need, on
// its two objects, what's booked (scheduling.resource) and the time booked on it (scheduling.booking). Every member
// holds each today.
const (
	// ReadResources is seeing what the workspace books and when each is open.
	ReadResources = "scheduling.resource:read"
	// CreateResources is adding what the workspace books.
	CreateResources = "scheduling.resource:create"
	// EditResources is changing what the workspace books: its skills and working hours.
	EditResources = "scheduling.resource:edit"
	// DeleteResources is removing what the workspace books.
	DeleteResources = "scheduling.resource:delete"
	// ReadBookings is seeing the time booked, and the open slots left.
	ReadBookings = "scheduling.booking:read"
	// CreateBookings is booking time.
	CreateBookings = "scheduling.booking:create"
	// EditBookings is moving booked time.
	EditBookings = "scheduling.booking:edit"
	// DeleteBookings is cancelling booked time.
	DeleteBookings = "scheduling.booking:delete"
)

// Permissions are scheduling's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	const resource, booking = "scheduling.resource", "scheduling.booking"
	return []access.Permission{
		everyone(ReadResources, resource, access.Read, "See what the workspace books, its technicians among "+
			"them, and their working hours.", scope.ResourcesRead),
		everyone(CreateResources, resource, access.Create, "Add what the workspace books.", scope.ResourcesWrite),
		everyone(EditResources, resource, access.Edit, "Change what the workspace books: its skills and "+
			"working hours.", scope.ResourcesWrite),
		everyone(DeleteResources, resource, access.Delete, "Remove what the workspace books.",
			scope.ResourcesWrite),
		everyone(ReadBookings, booking, access.Read, "See the time booked in the workspace's schedule, and "+
			"find open slots.", scope.BookingsRead),
		everyone(CreateBookings, booking, access.Create, "Book time in the workspace's schedule.",
			scope.BookingsWrite),
		everyone(EditBookings, booking, access.Edit, "Move time booked in the workspace's schedule.",
			scope.BookingsWrite),
		everyone(DeleteBookings, booking, access.Delete, "Cancel time booked in the workspace's schedule.",
			scope.BookingsWrite),
	}
}

func init() { access.Register(Permissions()...) }
