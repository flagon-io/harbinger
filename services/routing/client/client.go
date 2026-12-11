// Package client is Routing's client, for other services: its log of events, over HTTP (internal/rpc), in process or
// remote. It holds the events' wire format, which the service records in.
package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Client calls Routing.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// ROUTING_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is Routing's log, as a follower reads it, through this client: in process, or remote over ROUTING_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "routing") }

// EventNamespaces are the namespaces Routing's events are named in: route, theirs alone.
var EventNamespaces = []string{"route"}

// Plan is a route plan as its event carries it: the day, and each technician's route in it, without the stops'
// addresses or customers, which are Agreements' to tell.
type Plan struct {
	ID      typeid.RoutePlanID `json:"id"`
	Day     string             `json:"day"`
	Zone    string             `json:"zone"`
	Applied bool               `json:"applied"`
	Travel  string             `json:"travel"`
	Routes  []Route            `json:"routes"`
	// Unassigned is how many visits it couldn't place.
	Unassigned int       `json:"unassigned"`
	CreatedAt  time.Time `json:"created_at"`
}

// Route is one technician's day in a plan.
type Route struct {
	TechnicianID   typeid.UserID    `json:"technician_id"`
	VisitIDs       []typeid.VisitID `json:"visit_ids"`
	TravelSeconds  int64            `json:"travel_seconds"`
	DistanceMeters int              `json:"distance_meters"`
	ServiceSeconds int64            `json:"service_seconds"`
}

// RoutePlanMade is a day planned: a plan is appended, never changed, and the newest applied one for a day is the
// day's.
var RoutePlanMade = events.Type[Plan]{Name: "route.plan.made", Version: 1, Subject: "plan",
	Visibility: events.Public, Scope: scope.RoutesRead,
	Description: "A day was planned into technicians' routes, applied to its visits or not. It carries each " +
		"route's visits, driving and time at stops; a plan is never changed, and planning the day again makes another."}

// EventTypes are every type of event Routing records.
func EventTypes() []events.Declaration { return []events.Declaration{RoutePlanMade.Declared()} }
