package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Tasks' permissions (docs/engineering/permissions.md#declaring-permissions): its object's standard actions. A
// task on a record is also reached through the record, which its owner decides.
const (
	ReadTasks   = TaskObject + ":read"
	CreateTasks = TaskObject + ":create"
	EditTasks   = TaskObject + ":edit"
	DeleteTasks = TaskObject + ":delete"
)

// Permissions are tasks' permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	task := func(name, description, scopeName string, action access.Action) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: TaskObject,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		task(ReadTasks, "See the workspace's tasks: who they're for, when they're due and what they're on.",
			scope.TasksRead, access.Read),
		task(CreateTasks, "Make tasks, for anyone in the workspace.", scope.TasksWrite, access.Create),
		task(EditTasks, "Change, assign and complete the workspace's tasks.", scope.TasksWrite, access.Edit),
		task(DeleteTasks, "Delete the workspace's tasks.", scope.TasksWrite, access.Delete),
	}
}

func init() { access.Register(Permissions()...) }
