package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/offline"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/routing/internal/store"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// How a day's plan is drafted: the problem the engine is given, from Scheduling's roster and Field service's visits,
// and the plan read back from its answer. Local times (windows, shifts) become instants here, at the engine's edge.

// asked is who a plan is for: members, by their resources, and resources by name.
type asked struct {
	users     []uuid.UUID
	resources []uuid.UUID
}

// dayOf is the day planned: its date, its zone, its span [start, end), and the bounds [from, until) every shift
// keeps within.
type dayOf struct {
	date        string
	zone        *time.Location
	start, end  time.Time
	from, until time.Time
}

// draft is a plan before it's kept.
type draft struct {
	routes     []PlanRoute
	unassigned []PlanUnassigned
	off        []PlanOff
}

// priorities are a visit's priority as the engine weighs it, 0 to 100.
var priorities = map[string]int{"low": 0, "normal": 25, "high": 60, "urgent": 100}

// vehicle is a resource on the road, as the engine and the plan need it.
type vehicle struct {
	res   schedulingclient.RosterResource
	start offline.Point
}

// shift is the resource's working day within d: from its first open hour to its last, each gap between its hours a
// break of that gap's length, starting when the gap does. No open hours is a day off.
func shift(open []schedulingclient.Interval, d dayOf) (engine.Window, []engine.Break, bool) {
	var in []schedulingclient.Interval
	for _, o := range open {
		s, e := maxTime(o.Start, d.from), minTime(o.End, d.until)
		if s.Before(e) {
			in = append(in, schedulingclient.Interval{Start: s, End: e})
		}
	}
	if len(in) == 0 {
		return engine.Window{}, nil, false
	}
	var breaks []engine.Break
	for i := 1; i < len(in); i++ {
		gap := in[i].Start.Sub(in[i-1].End)
		if gap > 0 {
			breaks = append(breaks, engine.Break{Window: engine.Window{Start: in[i-1].End, End: in[i-1].End},
				Length: gap})
		}
	}
	return engine.Window{Start: in[0].Start, End: in[len(in)-1].End}, breaks, true
}

// draft plans the day: who's on the road, the visits to place, the engine's solve, and the plan read back.
func (s *Service) draft(ctx context.Context, d dayOf, territory *store.RoutingTerritory, ask asked,
	depot offline.Point) (draft, error) {
	out := draft{routes: []PlanRoute{}, unassigned: []PlanUnassigned{}, off: []PlanOff{}}
	q := schedulingclient.RosterQuery{Day: d.date, From: d.start, Until: d.end}
	for _, u := range ask.users {
		q.UserIDs = append(q.UserIDs, typeid.UserID(u))
	}
	for _, r := range ask.resources {
		q.ResourceIDs = append(q.ResourceIDs, typeid.ResourceID(r))
	}
	roster, err := s.scheduling.Roster(ctx, q)
	if err != nil {
		return out, err
	}

	// Who's on the road: each resource working that day, from its home or the depot.
	problem := engine.Problem{}
	vehicles := map[string]vehicle{}
	found := map[uuid.UUID]bool{}
	for _, r := range roster {
		found[r.ID.UUID()] = true
		if r.UserID != nil {
			found[r.UserID.UUID()] = true
		}
		window, breaks, working := shift(r.Open, d)
		if !working {
			out.off = append(out.off, PlanOff{TechnicianID: r.UserID, ResourceID: new(r.ID), Name: r.Name,
				Reason: "Their calendar has no hours that day."})
			continue
		}
		start := depot
		if r.Home != nil {
			start = offline.Point{Longitude: r.Home.Longitude, Latitude: r.Home.Latitude}
		}
		at := engine.Location{Lat: start.Latitude, Lon: start.Longitude}
		problem.Vehicles = append(problem.Vehicles, engine.Vehicle{ID: r.ID.String(), Start: at, End: &at,
			Shift: window, Skills: r.Skills, Breaks: breaks})
		vehicles[r.ID.String()] = vehicle{res: r, start: start}
	}
	for _, u := range ask.users {
		if !found[u] {
			out.off = append(out.off, PlanOff{TechnicianID: new(typeid.UserID(u)),
				Reason: "They have no active resource in Scheduling to plan."})
		}
	}
	for _, r := range ask.resources {
		if !found[r] {
			out.off = append(out.off, PlanOff{ResourceID: new(typeid.ResourceID(r)),
				Reason: "It isn't an active resource in Scheduling."})
		}
	}

	// The visits to place.
	visits, err := s.jobs.PlanningVisits(ctx, d.start, d.end)
	if errors.Is(err, fieldserviceclient.ErrTooMany) {
		return out, invalid("body.day", "has too many visits to plan at once: plan it a territory at a time")
	}
	if err != nil {
		return out, err
	}
	var area *Polygon
	if territory != nil && len(territory.Area) > 0 {
		area = new(Polygon)
		_ = json.Unmarshal(territory.Area, area) // written by us, always a polygon
	}
	byID := map[string]fieldserviceclient.PlanningVisit{}
	unplaced := func(v fieldserviceclient.PlanningVisit, reason string) {
		out.unassigned = append(out.unassigned, PlanUnassigned{JobID: v.JobID, CustomerName: v.CustomerName,
			Address: v.Address, Reason: reason})
	}
	for _, v := range visits {
		_, theirs := vehicles[resourceOf(v.ResourceID)]
		if !theirs && territory != nil && !inTerritory(*territory, area, v) {
			continue
		}
		if v.ResourceID != nil && !theirs {
			continue // booked with someone outside the plan: theirs to keep
		}
		if v.Fixed && (!theirs || v.Start == nil) {
			if v.Start == nil {
				unplaced(v, "It's locked with no time booked: left as it is.")
			}
			continue
		}
		if v.Point == nil {
			unplaced(v, "Its address has no point on the map yet.")
			continue
		}
		stop := engine.Stop{ID: v.JobID.String(), Location: engine.Location{Lat: v.Point.Latitude, Lon: v.Point.Longitude},
			Service: time.Duration(v.DurationSeconds) * time.Second, Skills: v.RequiredSkills,
			Priority: priorities[v.Priority]}
		if v.Fixed {
			// Kept where it is: its technician, and its start as booked.
			stop.Vehicle = resourceOf(v.ResourceID)
			stop.Windows = []engine.Window{{Start: *v.Start, End: *v.Start}}
		} else {
			if v.PinnedResourceID != nil {
				if _, ok := vehicles[v.PinnedResourceID.String()]; !ok {
					unplaced(v, "It's pinned to a technician who isn't on the road that day.")
					continue
				}
				stop.Vehicle = v.PinnedResourceID.String()
			}
			for _, w := range v.Windows {
				from, err1 := w.StartAt.Instant()
				until, err2 := w.EndAt.Instant()
				if err1 == nil && err2 == nil {
					stop.Windows = append(stop.Windows, engine.Window{Start: from, End: until})
				}
			}
		}
		byID[stop.ID] = v
		problem.Stops = append(problem.Stops, stop)
	}
	if len(problem.Stops) == 0 {
		return out, nil
	}

	plan, err := s.solver.Solve(ctx, problem)
	switch {
	case engine.IsUnavailable(err):
		return out, huma.Error503ServiceUnavailable("The routing engine isn't answering: nothing was planned or " +
			"changed. Try again in a minute.")
	case errors.Is(err, engine.ErrInvalid):
		return out, huma.Error422UnprocessableEntity("This day can't be planned as it is: " + err.Error())
	case err != nil:
		return out, err
	}
	for _, r := range plan.Routes {
		veh := vehicles[r.Vehicle]
		route := PlanRoute{ResourceID: veh.res.ID, TechnicianID: veh.res.UserID, Name: veh.res.Name, Start: veh.start,
			Departure: r.Departure.UTC(), Return: r.Return.UTC(), TravelSeconds: int64(r.Travel / time.Second),
			DistanceMeters: r.Distance, ServiceSeconds: int64(r.Service / time.Second),
			WaitingSeconds: int64(r.Waiting / time.Second), Breaks: make([]PlanBreak, 0, len(r.Breaks)),
			Stops: make([]PlanStop, 0, len(r.Visits))}
		for _, b := range r.Breaks {
			route.Breaks = append(route.Breaks, PlanBreak{Start: b.Start.UTC(), End: b.End.UTC()})
		}
		for i, rv := range r.Visits {
			v := byID[rv.Stop]
			route.Stops = append(route.Stops, PlanStop{Position: i + 1, JobID: v.JobID, JobVersion: v.Version,
				Summary: v.Summary, CustomerName: v.CustomerName, Address: v.Address,
				Point: offline.Point{Longitude: v.Point.Longitude, Latitude: v.Point.Latitude}, Fixed: v.Fixed,
				Arrival: rv.Arrival.UTC(), Start: rv.Start.UTC(), Departure: rv.Departure.UTC(),
				Local:         rv.Start.In(d.zone).Truncate(time.Minute).Format(localLayout),
				TravelSeconds: int64(rv.Travel / time.Second), DistanceMeters: rv.Distance,
				DurationSeconds: v.DurationSeconds})
		}
		out.routes = append(out.routes, route)
	}
	for _, u := range plan.Unassigned {
		reason := u.Reason
		// The engine names vehicles by their IDs; a person reads their names.
		for id, veh := range vehicles {
			reason = strings.ReplaceAll(reason, id, veh.res.Name)
		}
		v := byID[u.Stop]
		if v.Fixed {
			reason = "It's kept where it is, but doesn't fit its technician's day as planned: " + reason
		}
		unplaced(v, reason)
	}
	return out, nil
}

// resourceOf is a resource's ID as the engine names vehicles, or "" for none.
func resourceOf(id *typeid.ResourceID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// inTerritory says whether v is in t: its postal code is one of t's, or its point is inside t's area.
func inTerritory(t store.RoutingTerritory, area *Polygon, v fieldserviceclient.PlanningVisit) bool {
	if v.PostalCode != "" && slices.Contains(t.PostalCodes, strings.TrimSpace(v.PostalCode)) {
		return true
	}
	return area != nil && v.Point != nil && area.Contains(v.Point.Longitude, v.Point.Latitude)
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
