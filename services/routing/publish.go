package routing

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
)

// Routing tells others of each plan it makes through its events (docs/engineering/events.md), recorded in the
// transaction that keeps the plan.

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return routingclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Components implements service.Components: its event log.
func (s *Service) Components() []migrate.Source { return []migrate.Source{events.Migrations(Name)} }

// Background implements service.Background: its event log's relay.
func (s *Service) Background(ctx context.Context) error { return s.events.Run(ctx) }

// Internal is the service's internal endpoints, for other services through its client (services/routing/client):
// never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// recordPlan records p's event in tx, the transaction that keeps it.
func (s *Service) recordPlan(ctx context.Context, tx pgx.Tx, p RoutePlan) error {
	data := routingclient.Plan{ID: p.ID, Day: p.Day, Zone: p.Zone, Applied: p.Applied, Travel: p.Travel,
		Routes: make([]routingclient.Route, 0, len(p.Routes)), Unassigned: len(p.Unassigned), CreatedAt: p.CreatedAt}
	for _, r := range p.Routes {
		route := routingclient.Route{ResourceID: r.ResourceID, TechnicianID: r.TechnicianID,
			JobIDs: make([]typeid.JobID, 0, len(r.Stops)), TravelSeconds: r.TravelSeconds,
			DistanceMeters: r.DistanceMeters, ServiceSeconds: r.ServiceSeconds}
		for _, st := range r.Stops {
			route.JobIDs = append(route.JobIDs, st.JobID)
		}
		data.Routes = append(data.Routes, route)
	}
	_, err := routingclient.RoutePlanMade.Record(ctx, tx, s.events, p.ID, data)
	return err
}
