package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The example service's permissions (docs/engineering/permissions.md#declaring-permissions): what a member may do to
// its notes, each operation naming the one it needs (httpapi.Permission), which the edge checks before it runs. A
// service declares its own here, in its client package, beside its objects, and registers them as the package loads.
//
// An object's permissions are named for its key and a standard action, <object>:<action> (example.note:read), and
// declared only for the actions some operation needs. An app's own action, one a business would grant apart from
// changing a record (sending, approving, publishing), gets a name of its own on the object, with access.Custom.
const (
	// ReadNotes is seeing the workspace's notes.
	ReadNotes = "example.note:read"
	// CreateNotes is writing new notes.
	CreateNotes = "example.note:create"
	// EditNotes is changing notes, their custom fields' values included.
	EditNotes = "example.note:edit"
	// DeleteNotes is deleting notes.
	DeleteNotes = "example.note:delete"
)

// Permissions are the example service's permissions, registered with the catalog when the package loads.
//
// Each says, for a person choosing a role's permissions, what it lets them do; the scope a token needs for it, a
// read's the read scope and a write's the write scope, which the operations naming it must require (notes' are for a
// signed-in person alone, so they bound it as a record's scopes do); the object it acts on, and which standard action
// it is; and what the built-in roles hold. Owners hold every permission; Admins and Members say what admins and
// members hold. Every member may do everything to notes, so both are access.All.
func Permissions() []access.Permission {
	note := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: Note.Key,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		note(ReadNotes, "See the workspace's notes.", scope.RecordsRead, access.Read),
		note(CreateNotes, "Write new notes.", scope.RecordsWrite, access.Create),
		note(EditNotes, "Change notes and their fields.", scope.RecordsWrite, access.Edit),
		note(DeleteNotes, "Delete notes.", scope.RecordsWrite, access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
