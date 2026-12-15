package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Application records' permissions (docs/engineering/permissions.md#declaring-permissions): what its operations
// need, on its records of what was applied (applicationrecords.application_record) and the jurisdictions they're
// reported to (applicationrecords.jurisdiction). Every member holds each today.
const (
	// ReadRecords is seeing the workspace's application records.
	ReadRecords = "applicationrecords.application_record:read"
	// CreateRecords is recording an application.
	CreateRecords = "applicationrecords.application_record:create"
	// ExportRecords is downloading a jurisdiction's report of them.
	ExportRecords = "applicationrecords.application_record:export"
	// ReadJurisdictions is seeing the workspace's jurisdictions.
	ReadJurisdictions = "applicationrecords.jurisdiction:read"
	// CreateJurisdictions is adding jurisdictions.
	CreateJurisdictions = "applicationrecords.jurisdiction:create"
	// EditJurisdictions is changing jurisdictions.
	EditJurisdictions = "applicationrecords.jurisdiction:edit"
	// DeleteJurisdictions is deleting jurisdictions.
	DeleteJurisdictions = "applicationrecords.jurisdiction:delete"
)

// Permissions are application records' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	const record, jurisdiction = "applicationrecords.application_record", "applicationrecords.jurisdiction"
	return []access.Permission{
		everyone(ReadRecords, record, access.Read, "See the workspace's records of what was applied, where and "+
			"by whom.", scope.ApplicationRecordsRead),
		everyone(CreateRecords, record, access.Create, "Record what was applied at a visit.",
			scope.ApplicationRecordsWrite),
		everyone(ExportRecords, record, access.Export, "Download a jurisdiction's report of the workspace's "+
			"application records.", scope.ApplicationRecordsRead),
		everyone(ReadJurisdictions, jurisdiction, access.Read, "See the jurisdictions the workspace reports "+
			"to, and what each asks.", scope.ApplicationRecordsRead),
		everyone(CreateJurisdictions, jurisdiction, access.Create, "Add the jurisdictions the workspace reports "+
			"to.", scope.ApplicationRecordsWrite),
		everyone(EditJurisdictions, jurisdiction, access.Edit, "Change what a jurisdiction asks.",
			scope.ApplicationRecordsWrite),
		everyone(DeleteJurisdictions, jurisdiction, access.Delete, "Delete jurisdictions.",
			scope.ApplicationRecordsWrite),
	}
}

func init() { access.Register(Permissions()...) }
