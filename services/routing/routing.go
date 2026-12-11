// Package routing is the Routing app: territories, the areas a workspace's technicians work on given weekdays, and
// route plans, a day's visits ordered into each technician's route. Plans come from the routing engine
// (internal/routing): travel on real roads where one is configured (ROUTING_TRAVEL_URL), straight lines where it's
// none. An engine that's configured but doesn't answer is 503, never a plan on straight lines.
//
// The visits are Field service's, through its client (services/fieldservice/client), and the technicians
// Scheduling's resources, through its (services/scheduling/client): never either's tables. Routing asks for a day's
// visits, places each in a territory (by its postal code, or its point inside the territory's area), and plans them
// for the resources on the road that day: each one's shift and breaks from its calendar, its skills (a license's
// while valid), and its home, or the depot, as where its day starts and ends; each visit's arrival windows, skills,
// priority and pin, and the visits locked or under way kept where they are. Applied, each visit is booked with its
// technician, its place in their day and its start, if it hasn't changed since the plan read it. A plan is appended:
// planning the day again makes a new one, and the newest is the day's; the one change a plan takes is being applied,
// once.
package routing

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/idempotency"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/tenancy"
<<<<<<< HEAD
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
=======
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
>>>>>>> origin/main
	"github.com/flagon-io/harbinger/services/routing/internal/store"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// Name is the service's name and its schema's.
const Name = "routing"

//go:embed migrations/*.sql
var migrations embed.FS

// The services it plans through, by their clients.
type (
	// Jobs is Field service's client: a day's visits, and the assignments a plan makes.
	Jobs interface {
		PlanningVisits(ctx context.Context, from, until time.Time) ([]fieldserviceclient.PlanningVisit, error)
		AssignVisits(ctx context.Context, as []fieldserviceclient.VisitAssignment) (fieldserviceclient.AssignedVisits,
			error)
	}
	// Scheduling is Scheduling's client: who's on the road, with their calendars, skills and homes.
	Scheduling interface {
		Roster(ctx context.Context, q schedulingclient.RosterQuery) ([]schedulingclient.RosterResource, error)
	}
)

// Service is the Routing app.
type Service struct {
	pool       *pgxpool.Pool
	keys       *idempotency.Keys
	solver     engine.Solver
	roads      bool
<<<<<<< HEAD
	agreements *agreementsclient.Client
	events     *events.Log
=======
	jobs       Jobs
	scheduling Scheduling
>>>>>>> origin/main
}

// New returns the service, querying through pool as the app role, planning on straight lines until WithSolver.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), solver: engine.Straight(),
		events: events.NewLog(pool, Name, routingclient.EventTypes()...)}
}

// WithSolver sets the routing engine plans are made with, and whether it travels by road (an engine) rather than
// straight lines (engine.Config.Engine).
func (s *Service) WithSolver(solver engine.Solver, roads bool) *Service {
	s.solver, s.roads = solver, roads
	return s
}

// Using sets the clients of Field service, whose visits are planned, and Scheduling, whose resources they're planned
// for.
func (s *Service) Using(jobs Jobs, scheduling Scheduling) *Service {
	s.jobs, s.scheduling = jobs, scheduling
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

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Territories", Description: "The areas technicians work, on which weekdays, by whom."},
		&huma.Tag{Name: "Route plans", Description: "A day's visits, ordered into each technician's route."})
	s.registerTerritories(api)
	s.registerPlans(api)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// actor is the person acting, or none (an app acting as the workspace).
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func invalid(location, message string) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.",
		&huma.ErrorDetail{Location: location, Message: message})
}
