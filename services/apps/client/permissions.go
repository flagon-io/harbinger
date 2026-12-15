package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The apps service's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need
// beyond tenants' apps:manage, which its session-only operations on the apps reaching the workspace name. Every
// member sees what's installed and asks for an app; only owners and admins install, suspend and uninstall apps,
// answer the requests, and manage the apps the workspace owns.
const (
	// The apps installed on the workspace: seeing them, installing one, suspending or resuming it, uninstalling it.
	ReadInstallations   = "apps.installation:read"
	CreateInstallations = "apps.installation:create"
	EditInstallations   = "apps.installation:edit"
	DeleteInstallations = "apps.installation:delete"
	// Requests for an app to be installed or upgraded: seeing them, asking for one, and answering them.
	ReadInstallationRequests   = "apps.installation_request:read"
	CreateInstallationRequests = "apps.installation_request:create"
	DecideInstallationRequests = "apps.installation_request:decide"
	// The apps the workspace owns: seeing them and their listing's revisions, registering one, and submitting its
	// listing for review.
	ReadApps          = "apps.app:read"
	CreateApps        = "apps.app:create"
	SubmitAppListings = "apps.app:submit-listing"
)

// Permissions are the apps service's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	everyone := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	admins := func(name, object string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Admins: access.All}
	}
	const installation, request, app = "apps.installation", "apps.installation_request", "apps.app"
	return []access.Permission{
		everyone(ReadInstallations, installation, access.Read, "See the apps installed on the workspace and what "+
			"each may do.", scope.InstallationsRead),
		admins(CreateInstallations, installation, access.Create, "Install apps on the workspace.",
			scope.InstallationsWrite),
		admins(EditInstallations, installation, access.Edit, "Suspend and resume the apps installed on the "+
			"workspace.", scope.InstallationsWrite),
		admins(DeleteInstallations, installation, access.Delete, "Uninstall apps from the workspace.",
			scope.InstallationsWrite),
		everyone(ReadInstallationRequests, request, access.Read, "See the requests waiting for an app to be "+
			"installed or upgraded.", scope.InstallationsRead),
		everyone(CreateInstallationRequests, request, access.Create, "Ask the workspace's owners and admins to "+
			"install an app.", scope.InstallationsWrite),
		admins(DecideInstallationRequests, request, access.Custom, "Approve or decline a request for an app, "+
			"installing or upgrading it when approved.", scope.InstallationsWrite),
		admins(ReadApps, app, access.Read, "See the apps the workspace owns and their listings' revisions.",
			scope.AppsRead),
		admins(CreateApps, app, access.Create, "Register apps the workspace owns.", scope.AppsWrite),
		admins(SubmitAppListings, app, access.Custom, "Submit a workspace's app's listing to the marketplace for "+
			"review.", scope.AppsWrite),
	}
}

func init() { access.Register(Permissions()...) }
