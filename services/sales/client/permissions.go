package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// PipelineObject is a pipeline's object key: the stages a deal (DealObject) moves through.
const PipelineObject = "sales.pipeline"

// Sales' permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need. Owners hold
// every one; the built-in roles hold what they're allowed today.
const (
	ReadDeals   = DealObject + ":read"
	CreateDeals = DealObject + ":create"
	EditDeals   = DealObject + ":edit"
	DeleteDeals = DealObject + ":delete"

	ReadPipelines   = PipelineObject + ":read"
	CreatePipelines = PipelineObject + ":create"
	EditPipelines   = PipelineObject + ":edit"
	DeletePipelines = PipelineObject + ":delete"
)

// Permissions are sales' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	on := func(object, name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: object,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		on(DealObject, ReadDeals, "See the deals in the workspace's sales pipelines.", scope.DealsRead, access.Read),
		on(DealObject, CreateDeals, "Add deals to the workspace's sales pipelines.", scope.DealsWrite, access.Create),
		on(DealObject, EditDeals, "Change deals and move them through their pipelines.", scope.DealsWrite,
			access.Edit),
		on(DealObject, DeleteDeals, "Delete deals.", scope.DealsWrite, access.Delete),
		on(PipelineObject, ReadPipelines, "See the workspace's sales pipelines and their stages.", scope.DealsRead,
			access.Read),
		on(PipelineObject, CreatePipelines, "Add sales pipelines.", scope.DealsWrite, access.Create),
		on(PipelineObject, EditPipelines, "Rename sales pipelines and change their stages.", scope.DealsWrite,
			access.Edit),
		on(PipelineObject, DeletePipelines, "Delete sales pipelines with no deals in them.", scope.DealsWrite,
			access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
