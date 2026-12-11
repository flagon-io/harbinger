package client

import "github.com/flagon-io/harbinger/internal/fields"

// App is the customers service's key: its objects' namespace, and the owner of their definitions.
const App = "customers"

// CustomerObject is a customer as an object: what files, and a record's life, attach to (customers.customer),
// named by its name. Its fields are the service's own columns; a workspace adds none yet.
var CustomerObject = fields.Object{
	Key: "customers.customer", Label: "Customer", PluralLabel: "Customers",
	Description: "The accounts a business bills, each held by a person or an organization.",
	Owner:       App, Prefix: "customer", DisplayField: "name",
	Fields: []fields.Field{{Key: "name", Label: "Name", Type: fields.Text, Required: true, Position: 1,
		Settings: fields.Settings{MaxLength: 200}}},
}

// Objects are every object the customers service declares.
func Objects() []fields.Object { return []fields.Object{CustomerObject} }
