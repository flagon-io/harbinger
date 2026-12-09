// Package service is what every service under services/ is to the API: a module of the modular monolith, hosted in
// the API's process, that owns its routes, its schema and its migrations.
//
// A service never reads or writes another's tables and never imports another's package; it reaches another only
// through that one's API or events. So any one can later run on its own, or move to its own database, without
// changing the others.
package service

import (
	"io/fs"

	"github.com/danielgtaylor/huma/v2"
)

// Service is one module.
type Service interface {
	// Name names the service: its directory under services/, its schema, and its log and telemetry name.
	Name() string
	// Migrations are its goose SQL migrations, or nil while it has no tables.
	Migrations() fs.FS
	// Register adds its operations to api (huma.Register), each with a summary, a description and examples, which the
	// API's OpenAPI document is written from. Each service owns its top-level collections (/notes): no two share a
	// path.
	Register(api huma.API)
}
