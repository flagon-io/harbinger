package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Agreements' permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need, on its
// agreements (agreements.agreement) and the occurrences they promise (agreements.occurrence), which it makes itself.
// Pausing, resuming and cancelling an agreement is changing it. Every member holds each today.
const (
	// ReadAgreements is seeing the workspace's service agreements and their history.
	ReadAgreements = "agreements.agreement:read"
	// CreateAgreements is making service agreements.
	CreateAgreements = "agreements.agreement:create"
	// EditAgreements is changing service agreements, and pausing, resuming and cancelling them.
	EditAgreements = "agreements.agreement:edit"
	// DeleteAgreements is deleting service agreements.
	DeleteAgreements = "agreements.agreement:delete"
	// ReadOccurrences is seeing the occurrences the agreements promise.
	ReadOccurrences = "agreements.occurrence:read"
)

// Permissions are agreements' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	const agreement, occurrence = "agreements.agreement", "agreements.occurrence"
	return []access.Permission{
		everyone(ReadAgreements, agreement, access.Read, "See the workspace's service agreements and their "+
			"history.", scope.AgreementsRead),
		everyone(CreateAgreements, agreement, access.Create, "Make service agreements with the workspace's "+
			"customers.", scope.AgreementsWrite),
		everyone(EditAgreements, agreement, access.Edit, "Change service agreements, and pause, resume and "+
			"cancel them.", scope.AgreementsWrite),
		everyone(DeleteAgreements, agreement, access.Delete, "Delete service agreements.", scope.AgreementsWrite),
		everyone(ReadOccurrences, occurrence, access.Read, "See the visits the workspace's service agreements "+
			"promise, and where each stands.", scope.AgreementsRead),
	}
}

func init() { access.Register(Permissions()...) }
