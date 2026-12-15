package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Messaging's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Every
// member sees and sends the workspace's messages and records consent; only owners and admins change what it sends
// from and how (its senders, templates and settings).
const (
	// The workspace's messages: seeing them and what happened to each, sending one (or again), and cancelling one
	// not yet sent.
	ReadMessages   = "messaging.message:read"
	CreateMessages = "messaging.message:create"
	EditMessages   = "messaging.message:edit"
	// The workspace's templates.
	ReadTemplates   = "messaging.template:read"
	CreateTemplates = "messaging.template:create"
	EditTemplates   = "messaging.template:edit"
	DeleteTemplates = "messaging.template:delete"
	// The workspace's senders: the addresses and numbers it sends from.
	ReadSenders   = "messaging.sender:read"
	CreateSenders = "messaging.sender:create"
	EditSenders   = "messaging.sender:edit"
	DeleteSenders = "messaging.sender:delete"
	// The consent ledger: what each address has agreed to receive.
	ReadConsents   = "messaging.consent:read"
	CreateConsents = "messaging.consent:create"
	// The workspace's sending settings.
	SeeSettings    = "messaging-settings:see"
	ManageSettings = "messaging-settings:manage"
)

// Permissions are messaging's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	admins := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Admins: access.All}
	}
	const message, template, sender, consent = "messaging.message", "messaging.template", "messaging.sender",
		"messaging.consent"
	return []access.Permission{
		everyone(ReadMessages, message, access.Read, "See the messages the workspace sends and what happened to "+
			"each.", scope.MessagesRead),
		everyone(CreateMessages, message, access.Create, "Send messages by email and text, and send one again.",
			scope.MessagesWrite),
		everyone(EditMessages, message, access.Edit, "Cancel a message that hasn't gone out yet.",
			scope.MessagesWrite),
		everyone(ReadTemplates, template, access.Read, "See the workspace's message templates and their versions.",
			scope.MessagesRead),
		admins(CreateTemplates, template, access.Create, "Add message templates.", scope.MessagesWrite),
		admins(EditTemplates, template, access.Edit, "Change what a message template says.", scope.MessagesWrite),
		admins(DeleteTemplates, template, access.Delete, "Remove message templates.", scope.MessagesWrite),
		everyone(ReadSenders, sender, access.Read, "See the addresses and numbers the workspace sends from.",
			scope.MessagesRead),
		admins(CreateSenders, sender, access.Create, "Add an address or number the workspace sends from.",
			scope.MessagesWrite),
		admins(EditSenders, sender, access.Edit, "Change an address or number the workspace sends from.",
			scope.MessagesWrite),
		admins(DeleteSenders, sender, access.Delete, "Remove an address or number the workspace sends from.",
			scope.MessagesWrite),
		everyone(ReadConsents, consent, access.Read, "See what each address has agreed to receive.",
			scope.ConsentsRead),
		everyone(CreateConsents, consent, access.Create, "Record that an address agreed to, or refused, a kind of "+
			"message.", scope.ConsentsWrite),
		everyone(SeeSettings, "", access.Read, "See the workspace's sending hours, rate and postal address.",
			scope.MessagesRead),
		admins(ManageSettings, "", access.Custom, "Change the workspace's sending hours, rate and postal address.",
			scope.MessagesWrite),
	}
}

func init() { access.Register(Permissions()...) }
