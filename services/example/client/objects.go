// Package client is what the example service shares with the rest of the platform without being imported: its client,
// over its internal endpoints (Client), and the objects it declares, which the objects service takes into its catalog
// (cmd/harbinger), as every app's are.
package client

import "github.com/flagon-io/harbinger/internal/fields"

// App is the example service's key: its objects' namespace, and the owner of their definitions.
const App = "example"

// Note is a note: its body, the one built-in field, kept in its own column, and whatever fields a workspace adds.
var Note = fields.Object{
	Key: "example.note", Label: "Note", PluralLabel: "Notes", Description: "A workspace's short texts.",
	Owner: App, Prefix: "note", DisplayField: "body", CustomFields: true,
	Fields: []fields.Field{{Key: "body", Label: "Body", Type: fields.LongText, Required: true, Position: 1,
		Settings: fields.Settings{MaxLength: 10000}}},
}

// Objects are every object the example service declares.
func Objects() []fields.Object { return []fields.Object{Note} }
