package client

import "github.com/flagon-io/harbinger/internal/fields"

// App is the field service's key: its objects' namespace, and the owner of their definitions.
const App = "fieldservice"

// JobObject is a job as an object: what files, and a record's life, attach to (fieldservice.job), named by its
// summary. Its built-in fields are the service's own columns, each filterable, so its list filters and sorts by them
// (docs/engineering/filters.md); a workspace adds fields of its own, kept beside them.
var JobObject = fields.Object{
	Key: "fieldservice.job", Label: "Job", PluralLabel: "Jobs",
	Description: "Work done for a customer at one of its places.",
	Owner:       App, Prefix: "job", DisplayField: "summary", CustomFields: true,
	Fields: []fields.Field{
		{Key: "summary", Label: "Summary", Type: fields.Text, Required: true, Filterable: true, Position: 1,
			Settings: fields.Settings{MaxLength: 200}},
		{Key: "status", Label: "Status", Type: fields.Status, Required: true, Filterable: true, Position: 2,
			Settings: fields.Settings{Initial: "new", Stages: []fields.Stage{
				{Key: "new", Label: "New", Category: "not_started"},
				{Key: "scheduled", Label: "Scheduled", Category: "not_started"},
				{Key: "in_progress", Label: "In progress", Category: "in_progress"},
				{Key: "done", Label: "Done", Category: "done"},
				{Key: "cancelled", Label: "Cancelled", Category: "abandoned"},
			}}},
		{Key: "customer", Label: "Customer", Type: fields.Reference, Required: true, Filterable: true, Position: 3,
			Settings: fields.Settings{Targets: []string{"customers.customer"}}},
		{Key: "priority", Label: "Priority", Type: fields.Select, Required: true, Filterable: true, Position: 4,
			Settings: fields.Settings{Options: []fields.Option{
				{Key: "low", Label: "Low"}, {Key: "normal", Label: "Normal"},
				{Key: "high", Label: "High"}, {Key: "urgent", Label: "Urgent"},
			}}},
	},
}

// Objects are every object the field service declares.
func Objects() []fields.Object { return []fields.Object{JobObject} }
