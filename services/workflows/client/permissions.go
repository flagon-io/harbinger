// Package client is what the workflows service declares for the rest of Harbinger: its permissions.
package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// WorkflowObject is the key of a workflow as an object, which workflows' permissions act on.
const WorkflowObject = "workflows.workflow"

// Workflows' permissions (docs/engineering/permissions.md#declaring-permissions). Every member sees the workspace's
// workflows and their runs; a workflow acts for the workspace, so its owners and admins make, change and delete
// them, and take a failed run up again.
const (
	// ReadWorkflows is seeing workflows and their runs.
	ReadWorkflows = "workflows.workflow:read"
	// CreateWorkflows is making workflows.
	CreateWorkflows = "workflows.workflow:create"
	// EditWorkflows is changing workflows, pausing and resuming them included.
	EditWorkflows = "workflows.workflow:edit"
	// DeleteWorkflows is deleting workflows.
	DeleteWorkflows = "workflows.workflow:delete"
	// RetryWorkflowRuns is taking a failed run up again from the action that failed.
	RetryWorkflowRuns = "workflows.workflow:retry"
)

// Permissions are workflows' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	perm := func(name, description, scopeName string, action access.Action, members access.Reach) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: WorkflowObject,
			Action: action, Members: members, Admins: access.All}
	}
	return []access.Permission{
		perm(ReadWorkflows, "See the workspace's workflows and what each run did.", scope.WorkflowsRead,
			access.Read, access.All),
		perm(CreateWorkflows, "Make workflows that act on the workspace's events.", scope.WorkflowsWrite,
			access.Create, access.None),
		perm(EditWorkflows, "Change workflows: what starts them, what they do, and whether they run.",
			scope.WorkflowsWrite, access.Edit, access.None),
		perm(DeleteWorkflows, "Delete workflows.", scope.WorkflowsWrite, access.Delete, access.None),
		perm(RetryWorkflowRuns, "Take a failed workflow run up again from the action that failed.",
			scope.WorkflowsWrite, access.Custom, access.None),
	}
}

func init() { access.Register(Permissions()...) }
