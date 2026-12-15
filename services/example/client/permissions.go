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
	// ShareNotes is sharing a note with a member or a team, beyond what their reach gives them.
	ShareNotes = "example.note:share"
	// AssignNotes is handing a note to someone else: a new owner or team.
	AssignNotes = "example.note:assign"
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
		note(ShareNotes, "Share notes with members and teams.", scope.RecordsWrite, access.Share),
		note(AssignNotes, "Hand notes to another member or team.", scope.RecordsWrite, access.Assign),
	}
}

// Notes have the record level (docs/engineering/permissions.md#the-record-level): a member reaches a note by its
// owner, its team, a share, or a reach of all. Every built-in role reaches all of them, so it shows only where a
// workspace's own role grants less.
func init() {
	access.Register(Permissions()...)
	access.ProtectRecords(access.Protected{Object: Note.Key, Table: "example.notes"})
}
