// Package reporting is the core's Dashboards and Reports: the numbers a business runs on, over every app's work.
//
// It never reads another service's tables. It keeps read models of its own (migrations/), built from the public
// events each producer records (internal/events), followed through each producer's client: Agreements' agreements
// and visits, Field service's jobs, Routing's plans and Application records' records. Each row keeps the version of
// the event that wrote it, so an event applied twice, or older than what's kept, changes nothing, and a log replayed
// from its start builds the same rows (follow.go). Where an event isn't enough (a technician's name), it asks the
// owner through its client as it answers (names.go).
//
// Each report is a named, versioned definition (reports.go): its measures, each with a definition saying what it
// counts and on which clock, the groupings and filters it allows, and its version, stamped on every answer and CSV,
// so every dashboard and export of a number computes it one way.
//
// Dashboards (dashboards.go) are a workspace's sets of report cards: a default every workspace has, made the first
// time it's asked for, which its owners and admins change, and each member's own. They're offline-ready
// (internal/offline): client-made IDs, versions and If-Match, soft deletes, and a changes feed.
package reporting

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	_ "github.com/flagon-io/harbinger/services/reporting/client" // its permissions, registered as it loads
	"github.com/flagon-io/harbinger/services/reporting/internal/store"
)

// Name is the service's name and its schema's.
const Name = "reporting"

//go:embed migrations/*.sql
var migrations embed.FS

var (
	read  = auth.User(scope.ReportsRead)
	write = auth.User(scope.DashboardsWrite)
)

// Service is reporting.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	sources Sources
	names   Names
	// now is the clock: time.Now, unless a test sets another.
	now      func() time.Time
	follower *events.Follower
}

// Sources are the producers' logs reporting follows, each through its client's Events: none is followed until it's
// set, and a report whose source isn't set says so.
type Sources struct {
	Agreements         events.Source
	FieldService       events.Source
	Routing            events.Source
	ApplicationRecords events.Source
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), now: time.Now}
}

// WithSources sets the logs it follows. Set before the process starts its follower.
func (s *Service) WithSources(src Sources) *Service {
	s.sources = src
	return s
}

// WithNames sets where a technician's name comes from, for a report grouped by technician.
func (s *Service) WithNames(n Names) *Service {
	s.names = n
	return s
}

// WithClock sets the service's clock, for tests that need a fixed today.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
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

// Components implements service.Components: its subscriptions' cursors.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{events.FollowerMigrations(Name)}
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Reports", Description: "The numbers a business runs on, over every app's work: each " +
			"report a versioned definition, with its groupings, filters and CSV."},
		&huma.Tag{Name: "Dashboards", Description: "Sets of report cards: the workspace's default, and each " +
			"member's own."})
	s.registerReports(api)
	s.registerDashboards(api)
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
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

// member is the person acting, or none (a workspace's token, which has no dashboards of its own).
func member(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// manages is whether the caller is the workspace's owner or admin: who may change its default dashboard.
func manages(ctx context.Context) bool {
	m, ok := auth.MembershipFrom(ctx)
	return ok && (m.Role == auth.RoleOwner || m.Role == auth.RoleAdmin)
}

// page cuts a list the service holds whole (the reports, a member's dashboards, a dashboard's cards) to p, each item
// keyed by key from its place and itself: the page after the cursor's item, and the Link to the next when there's more.
func page[T any](ctx context.Context, p httpapi.Page, items []T, key func(int, T) string) ([]T, string, error) {
	var after string
	ok, err := p.After(ctx, &after)
	if err != nil {
		return nil, "", err
	}
	type keyed struct {
		key  string
		item T
	}
	rest := make([]keyed, 0, len(items))
	for i, it := range items {
		rest = append(rest, keyed{key(i, it), it})
	}
	if ok {
		at := slices.IndexFunc(rest, func(k keyed) bool { return k.key == after })
		rest = rest[at+1:] // an item gone since is a cursor past the end: the list's end, as a deleted row would be
		if at < 0 {
			rest = nil
		}
	}
	rest, link, err := httpapi.Paginate(ctx, p, rest, func(k keyed) any { return k.key })
	if err != nil {
		return nil, "", err
	}
	out := make([]T, 0, len(rest))
	for _, k := range rest {
		out = append(out, k.item)
	}
	return out, link, nil
}
