package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// ContactObject is the key of a contact as an object, which contacts' permissions act on.
const ContactObject = "contacts.contact"

// Contacts' permissions (docs/engineering/permissions.md#declaring-permissions): the standard actions on a contact.
// Every member holds each today, as every member could do each before permissions were named.
const (
	// ReadContacts is seeing contacts.
	ReadContacts = "contacts.contact:read"
	// CreateContacts is adding contacts.
	CreateContacts = "contacts.contact:create"
	// EditContacts is changing contacts.
	EditContacts = "contacts.contact:edit"
	// DeleteContacts is moving contacts to the trash.
	DeleteContacts = "contacts.contact:delete"
)

// Permissions are contacts' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: ContactObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		everyone(ReadContacts, "See the workspace's contacts, people and organizations.", scope.ContactsRead,
			access.Read),
		everyone(CreateContacts, "Add people and organizations to the workspace's contacts.", scope.ContactsWrite,
			access.Create),
		everyone(EditContacts, "Change contacts' names, titles, emails and phones.", scope.ContactsWrite,
			access.Edit),
		everyone(DeleteContacts, "Move contacts to the trash.", scope.ContactsWrite, access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
