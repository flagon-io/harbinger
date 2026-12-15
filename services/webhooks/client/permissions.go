// Package client is what the webhooks service declares for the rest of Harbinger: its permissions.
package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Webhooks' permissions (docs/engineering/permissions.md#declaring-permissions). A webhook says where the
// workspace's data is sent, so its webhooks are its owners' and admins'.
const (
	// SeeWebhooks is seeing the workspace's webhooks and their deliveries.
	SeeWebhooks = "webhooks:see"
	// ManageWebhooks is adding, changing and removing webhooks, their secrets, pings and redeliveries.
	ManageWebhooks = "webhooks:manage"
)

// Permissions are webhooks' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	admins := func(name, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Action: access.Custom,
			Members: access.None, Admins: access.All}
	}
	return []access.Permission{
		admins(SeeWebhooks, "See the workspace's webhooks and what was sent to each.", scope.WebhooksRead),
		admins(ManageWebhooks, "Add, change and remove the workspace's webhooks, make their signing secrets, "+
			"and ping them or send a delivery again.", scope.WebhooksWrite),
	}
}

func init() { access.Register(Permissions()...) }
