// Package service is what every service under services/ is to the API: a module of the modular monolith, hosted in
// the API's process, that owns its routes, its schema and its migrations.
//
// A service never reads or writes another's tables and never imports another's package; it reaches another only
// through that one's API or events. So any one can later run on its own, or move to its own database, without
// changing the others.
package service

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// Service is one module.
type Service interface {
	// Name names the service: its directory under services/, its schema, and its log and telemetry name.
	Name() string
	// Migrations are its goose SQL migrations, or nil while it has no tables.
	Migrations() fs.FS
	// Register adds its operations to api (huma.Register), each with a summary, a description and examples, which the
	// API's OpenAPI document is written from. Each service owns its top-level collections (/notes), each name given to
	// it once in httpapi.Resources: no two share a path, and the API won't start with an operation under another's.
	Register(api huma.API)
}

// Components is a service that keeps platform components' tables in its own schema (internal/jobs' queue), so they go
// wherever its data goes: their migrations, applied before its own.
type Components interface {
	Components() []migrate.Source
}

// Publisher is a service with data of its own that the binary carries, rather than its migrations: Harbinger's own
// apps' manifests, into the apps registry. `harbinger migrate` publishes it into the service's database, as its owner,
// once its migrations are, so each release brings its own. Publishing again changes nothing.
type Publisher interface {
	Publish(ctx context.Context, db Beginner) error
}

// Beginner begins a transaction: a pool, or a connection.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Objects is a service that keeps records of objects of its own (docs/engineering/objects-and-fields.md): it
// declares them in its client package, and they're the objects service's catalog, owned by owner, its app's key. They
// pass the same conformance (fields.Conform) every app's objects do.
type Objects interface {
	Objects() (owner string, objs []fields.Object)
}

// Background is a service with work of its own beside its requests: its job runner, over its own queue. Background
// runs it until ctx ends, then drains it, and returns. The API runs it on every machine.
type Background interface {
	Background(ctx context.Context) error
}

// Producer is a service that records events (internal/events): the namespaces its types are named in, theirs alone,
// and its log, made with every type it records. The process registers each hosted producer's types as it starts
// (events.Registry), and won't start with one declared twice, outside its namespaces, or public without a scope.
type Producer interface {
	EventNamespaces() []string
	EventLog() *events.Log
}

// Consumer is a service that follows events (internal/events): its follower, with every subscription it keeps. The
// process runs it beside the service's other background work, each subscription's partitions on whichever machine
// holds their leases.
type Consumer interface {
	EventFollower() *events.Follower
}

// Router is a service that also serves plain handlers, outside Huma and the house rules, for endpoints whose wire
// format a specification fixes: OAuth's form-encoded requests and {"error": …} answers, and its metadata documents.
// They're served behind the same request ID, headers, access log and challenges as every operation, but aren't in the
// OpenAPI document and never pass the edge: each authenticates its caller as its specification says.
//
// Routes registers them on mux: the API's router, or, for a service in another process, one forwarding each route
// there, which is why it takes this rather than a *http.ServeMux.
type Router interface {
	Routes(mux Mux)
}

// Mux is where a service's plain routes are registered, as on an http.ServeMux, which is one.
type Mux interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}
