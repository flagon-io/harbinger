package client

import "github.com/flagon-io/harbinger/internal/fields"

// App is the field service's key: its objects' namespace, and the owner of their definitions.
const App = "fieldservice"

// JobObject is a job as an object: what files, and a record's life, attach to (fieldservice.job), named by its
// summary. Its fields are the service's own columns; a workspace adds none yet.
var JobObject = fields.Object{
	Key: "fieldservice.job", Label: "Job", PluralLabel: "Jobs",
	Description: "Work done for a customer at one of its places.",
	Owner:       App, Prefix: "job", DisplayField: "summary",
	Fields: []fields.Field{{Key: "summary", Label: "Summary", Type: fields.Text, Required: true, Position: 1,
		Settings: fields.Settings{MaxLength: 200}}},
}

// Objects are every object the field service declares.
func Objects() []fields.Object { return []fields.Object{JobObject} }
