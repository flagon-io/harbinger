// Package client is what the reporting service declares for the rest of Harbinger: its permissions.
package client

import (
	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Reporting's permissions (docs/engineering/permissions.md#declaring-permissions). Its reports answer for the whole
// workspace, so running one, a dashboard's cards included, is a permission; a member's dashboards are their own,
// and the workspace's default is changed by whoever holds ManageDefaultDashboard.
const (
	// ReadReports is running the workspace's reports, on their own or as a dashboard's cards.
	ReadReports = "reports:read"
	// ExportReports is downloading a report as a file.
	ExportReports = "reports:export"
	// ManageDefaultDashboard is changing the workspace's default dashboard: what every member sees first.
	ManageDefaultDashboard = "reports.dashboard:manage-default"
)

// Permissions are reporting's permissions, registered with the catalog when the package loads.
func Permissions() []access.Permission {
	return []access.Permission{
		{Name: ReadReports, Description: "Run the workspace's reports and see their numbers, on dashboards too.",
			Scope: scope.ReportsRead, Action: access.Read, Members: access.All, Admins: access.All},
		{Name: ExportReports, Description: "Download the workspace's reports as CSV.", Scope: scope.ReportsRead,
			Action: access.Export, Members: access.All, Admins: access.All},
		{Name: ManageDefaultDashboard, Description: "Change the workspace's default dashboard, the one every " +
			"member sees first.", Scope: scope.DashboardsWrite, Action: access.Custom, Admins: access.All},
	}
}

func init() { access.Register(Permissions()...) }
