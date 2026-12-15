package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Billing's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Only the
// workspace's owners hold them today; they're apart so a role to come (a billing manager) can hold them alone.
const (
	// SeeBilling is seeing the workspace's payment method and its month so far.
	SeeBilling = "billing:see"
	// ManageBilling is adding and removing the workspace's payment method, which moves it between plans.
	ManageBilling = "billing:manage"
)

// Permissions are billing's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: SeeBilling, Description: "See the workspace's payment method, and its usage this month and what it " +
			"comes to.", Scope: scope.WorkspacesRead, Action: access.Read},
		{Name: ManageBilling, Description: "Add and remove the workspace's payment method, which moves it between " +
			"Free and Pay as you go.", Scope: scope.WorkspacesWrite, Action: access.Custom},
	}
}

func init() { access.Register(Permissions()...) }
