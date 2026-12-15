package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The field service's permissions (docs/engineering/permissions.md#declaring-permissions): what its operations need.
// A job's lines, visits and status are the job's, so changing them is editing it. Every member holds each today.
const (
	// ReadJobs is seeing the workspace's jobs, their lines, visits and what was recorded at them.
	ReadJobs = "fieldservice.job:read"
	// CreateJobs is creating jobs.
	CreateJobs = "fieldservice.job:create"
	// EditJobs is changing jobs: their details, lines, status, and their visits' booking and place in a day.
	EditJobs = "fieldservice.job:edit"
	// DeleteJobs is deleting jobs.
	DeleteJobs = "fieldservice.job:delete"
	// RecordVisits is recording what happens at a visit, from a technician's device: on the way, arrived, done.
	RecordVisits = "fieldservice.job:record-visits"
)

// Permissions are the field service's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	job := func(name string, action access.Action, description, scopeName string) access.Permission {
		return access.Permission{Name: name, Description: description, Scope: scopeName, Object: JobObject.Key,
			Action: action, Members: access.All, Admins: access.All}
	}
	return []access.Permission{
		job(ReadJobs, access.Read, "See the workspace's jobs, their lines and visits, and what was recorded at "+
			"each visit.", scope.JobsRead),
		job(CreateJobs, access.Create, "Create jobs for the workspace's customers.", scope.JobsWrite),
		job(EditJobs, access.Edit, "Change jobs: their lines and status, and when, by whom and in what order "+
			"their visits happen.", scope.JobsWrite),
		job(DeleteJobs, access.Delete, "Delete jobs.", scope.JobsWrite),
		job(RecordVisits, access.Custom, "Record what happens at a visit: on the way, arrived, done or not, "+
			"with notes and the customer's signature.", scope.JobsWrite),
	}
}

func init() { access.Register(Permissions()...) }
