// Package routing orders and assigns stops for vehicles on the road: which vehicle visits which stop, in what order,
// and when, within each stop's time windows and priority, each vehicle's shift, breaks, skills, capacity and most
// stops in a day (docs/engineering/routing.md).
//
// The model is ours, in Go, so no engine's model leaks into the product. Two solvers stand behind one interface,
// Solver:
//
//   - Engine, the routing engine: travel times on real roads from a Router (Valhalla, on OpenStreetMap's data), then
//     a solve by VROOM, the vehicle-routing solver, each a sidecar reached over HTTP on the private network.
//   - Straight, the fallback when no engine is configured (ROUTING_TRAVEL_URL=none, or unset locally): nearest-neighbour
//     ordering on straight-line distances. Never used where an engine is configured: an engine that can't be reached is
//     an error (ErrUnavailable), never a silent straight line.
//
// A solve is a pure function of its problem: the same problem gives the same plan, so it's safe to retry and needs no
// idempotency key of its own. IDs are opaque strings, handed back as given.
package routing

import (
	"context"
	"errors"
	"time"
)

// Location is a point on the earth, in WGS 84 degrees.
type Location struct {
	Lat float64
	Lon float64
}

// Window is a span of time: a stop's window, or a vehicle's shift. Start is before or at End.
type Window struct {
	Start time.Time
	End   time.Time
}

// Stop is a place a vehicle must visit, for a job of some length.
type Stop struct {
	// ID is the caller's, opaque, handed back as given in the plan.
	ID       string
	Location Location
	// Service is how long the job at the stop takes, once started.
	Service time.Duration
	// Windows are when the job may start, any one of them; none is any time in the vehicle's shift.
	Windows []Window
	// Skills are what a vehicle needs to take the stop: every one of them.
	Skills []string
	// Vehicle pins the stop to one vehicle, by its ID: only that vehicle may take it. Empty is any.
	Vehicle string
	// Load is how much of a vehicle's Capacity the stop takes. Zero takes none.
	Load int
	// Priority is how much placing the stop matters, 0 to 100: when not every stop fits, those of a higher priority
	// are placed first. Zero is the least.
	Priority int
}

// Break is time off the road in a vehicle's shift, such as lunch: it starts within Window and lasts Length.
type Break struct {
	Window Window
	Length time.Duration
}

// Vehicle is someone on the road for the day, and what they can do.
type Vehicle struct {
	// ID is the caller's, opaque, handed back as given in the plan.
	ID string
	// Start is where the day begins; End where it ends. Nil End ends the day at the last stop.
	Start Location
	End   *Location
	// Shift is when the vehicle may be on the road, leaving Start and back at End.
	Shift Window
	// Skills are what the vehicle can take.
	Skills []string
	// Capacity is the most Load the vehicle takes in the day. Zero is no limit.
	Capacity int
	// MaxStops is the most stops in the day. Zero is no limit.
	MaxStops int
	// Breaks are the vehicle's breaks in the shift, each taken once, between stops.
	Breaks []Break
}

// Problem is a day to plan: the vehicles on the road and the stops to visit. A single vehicle is ordering stops from
// where it is.
type Problem struct {
	Vehicles []Vehicle
	Stops    []Stop
}

// Plan is a solved Problem: a route for each vehicle that has stops, and every stop the plan couldn't place, with why.
// Every stop of the problem is in exactly one of them: nothing is dropped silently.
type Plan struct {
	Routes     []Route
	Unassigned []Unassigned
}

// Route is one vehicle's day, in order.
type Route struct {
	Vehicle string
	Visits  []Visit
	// Departure is when the vehicle leaves Start; Return when it reaches End, or its last stop without one.
	Departure time.Time
	Return    time.Time
	// Travel and Distance are the route's driving, in all, End included; Service its jobs, Waiting its time early.
	Travel   time.Duration
	Distance int // meters
	Service  time.Duration
	Waiting  time.Duration
	// Breaks are the breaks taken, in order: when each starts and ends.
	Breaks []Window
}

// Visit is a stop on a route: when the vehicle arrives, when the job starts (after waiting for its window) and when
// the vehicle leaves, and the driving from the previous stop, or from Start.
type Visit struct {
	Stop      string
	Arrival   time.Time
	Start     time.Time
	Departure time.Time
	Travel    time.Duration
	Distance  int // meters
}

// Unassigned is a stop the plan couldn't place, and why, in words a person reads.
type Unassigned struct {
	Stop   string
	Reason string
}

// Solver plans a day. Engine and Straight are the two there are.
type Solver interface {
	Solve(ctx context.Context, p Problem) (Plan, error)
}

// Matrix is the travel between every pair of locations, from row to column: seconds and meters. A pair with no road
// between them is Unreachable.
type Matrix struct {
	Durations [][]int
	Distances [][]int
}

// Unreachable is a pair of locations no road joins, in a Matrix: longer than any shift, so no plan uses it.
const Unreachable = 10 * 24 * 60 * 60

// Router gives the travel between locations. Valhalla and StraightLine are the two there are.
type Router interface {
	Matrix(ctx context.Context, locations []Location) (Matrix, error)
}

var (
	// ErrUnavailable is a configured routing service that couldn't be reached or failed: the caller reports it, and
	// never falls back to straight lines.
	ErrUnavailable = errors.New("routing: the routing service is unavailable")
	// ErrInvalid is a problem that can't be planned as given, such as a stop with no ID.
	ErrInvalid = errors.New("routing: invalid problem")
)
