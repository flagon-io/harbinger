// Package search is the core's search and saved views (docs/engineering/search.md, docs/engineering/filters.md). It
// keeps, so far, saved views: how a person comes back to an object's list, its filter, sort, columns, grouping and
// layout, a member's own, a team's or the workspace's (views.go).
//
// A view stores its query, never its results. Running one (GET .../views/{viewId}/records) asks the object's owner for
// its list, by QUERY with the view's filter and sort, through the API's own router as the person asking (Lists): the
// same answer as the object's list, fresh, and exactly what they may see, the owner's checks and the record level
// included. A view's filter and sort are checked against the object's definition when it's saved, through the objects
// service's client, so one that can't run is 422 then; the list checks them again each time it runs.
//
// Who sees a view is Postgres's to say, beside the tenant: views_owner, a restrictive policy, shows the workspace's
// views, a member's own to them alone, and a team's to its members (migrations/). Views are offline-ready
// (internal/offline): client-made IDs, versions and If-Match, soft deletes, and a changes feed.
package search

import (
	"context"
	"embed"
	"io/fs"
	"net/url"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordaccess"
	"github.com/flagon-io/harbinger/internal/tenancy"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/search/internal/store"
)

// Name is the service's name and its schema's.
const Name = "search"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is search.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	objects Objects
	lists   Lists
}

// Objects is where an object's definitions in a workspace come from: the objects service's client.
type Objects interface {
	Schema(ctx context.Context, workspace uuid.UUID, object string) (objectsclient.Schema, error)
}

// Lists runs an object's list as the person asking, through the API's router, edge included: the API's handler
// (internal/server's Handler.ListAs). Nil in a process without the API, where a view's records can't be listed.
type Lists interface {
	ListAs(ctx context.Context, object string, workspace uuid.UUID, query url.Values, body []byte) (mcp.Response, error)
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name)}
}

// WithObjects sets where objects' definitions come from: the objects service's client. Without it, no view can be
// saved, since none can be checked.
func (s *Service) WithObjects(o Objects) *Service {
	s.objects = o
	return s
}

// WithLists sets how a view's records are listed: the API's handler.
func (s *Service) WithLists(l Lists) *Service {
	s.lists = l
	return s
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// Components implements service.Components: the record level's functions, which views' policy reads a
// transaction's member and teams through.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{recordaccess.Migrations(Name)}
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Views", Description: "Saved views: how a " +
		"person comes back to an object's list, its filter, sort, columns, grouping and layout, their own, a " +
		"team's or the workspace's."})
	s.registerViews(api)
}

// inTenant runs fn in the context's tenant's transaction, with the request's access, refusing a request acting for
// none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}
