package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Records' permissions (docs/engineering/permissions.md#declaring-permissions). A custom object's records are its
// own object's (custom.project:read, once objects declares them as each is made); until then, the records of every
// custom object share one set, bounded by the records scopes. A workspace's tags are what every member sees and puts
// on the records they reach, which the records' owners decide; changing the tags themselves is ManageTags.
const (
	// The records of the workspace's custom objects: reading, creating, changing, and deleting or restoring them.
	ReadRecords   = "records.record:read"
	CreateRecords = "records.record:create"
	EditRecords   = "records.record:edit"
	DeleteRecords = "records.record:delete"
	// ManageTags is making, renaming and deleting the workspace's tags.
	ManageTags = "tags:manage"
)

// RecordObject is the object the records of custom objects share, until each custom object has its own.
const RecordObject = "records.record"

// Permissions are records' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	record := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: RecordObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		record(ReadRecords, "See the records of the workspace's custom objects, and their history.",
			scope.RecordsRead, access.Read),
		record(CreateRecords, "Create records of the workspace's custom objects.", scope.RecordsWrite, access.Create),
		record(EditRecords, "Change the records of the workspace's custom objects.", scope.RecordsWrite, access.Edit),
		record(DeleteRecords, "Delete the records of the workspace's custom objects, and restore deleted ones.",
			scope.RecordsWrite, access.Delete),
		{Name: ManageTags, Description: "Make, rename and delete the workspace's tags.", Scope: scope.TagsWrite,
			Action: access.Custom, Members: access.All, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
