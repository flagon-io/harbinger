package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Routing's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need, on its
// territories (routing.territory) and route plans (routing.route_plan). Applying a plan books its visits, so it's
// its own. Every member holds each today.
const (
	// ReadTerritories is seeing the workspace's territories.
	ReadTerritories = "routing.territory:read"
	// CreateTerritories is making territories.
	CreateTerritories = "routing.territory:create"
	// EditTerritories is changing territories: their areas and technicians.
	EditTerritories = "routing.territory:edit"
	// DeleteTerritories is deleting territories.
	DeleteTerritories = "routing.territory:delete"
	// ReadRoutePlans is seeing the workspace's route plans.
	ReadRoutePlans = "routing.route_plan:read"
	// CreateRoutePlans is planning a day's routes, applied at once unless it says otherwise.
	CreateRoutePlans = "routing.route_plan:create"
	// ApplyRoutePlans is applying a route plan made without applying it: booking each visit it placed.
	ApplyRoutePlans = "routing.route_plan:apply"
)

// Permissions are routing's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	const territory, plan = "routing.territory", "routing.route_plan"
	return []access.Permission{
		everyone(ReadTerritories, territory, access.Read, "See the workspace's territories.", scope.RoutesRead),
		everyone(CreateTerritories, territory, access.Create, "Make territories.", scope.RoutesWrite),
		everyone(EditTerritories, territory, access.Edit, "Change territories: their areas and technicians.",
			scope.RoutesWrite),
		everyone(DeleteTerritories, territory, access.Delete, "Delete territories.", scope.RoutesWrite),
		everyone(ReadRoutePlans, plan, access.Read, "See the workspace's route plans.", scope.RoutesRead),
		everyone(CreateRoutePlans, plan, access.Create, "Plan a day's routes, booking the visits each places "+
			"unless the plan is left to look over first.", scope.RoutesWrite),
		everyone(ApplyRoutePlans, plan, access.Custom, "Apply a route plan that was looked over first, booking "+
			"each visit it places with its technician and time.", scope.RoutesWrite),
	}
}

func init() { access.Register(Permissions()...) }
