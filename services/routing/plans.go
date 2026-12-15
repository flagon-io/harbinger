package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
	"github.com/flagon-io/harbinger/services/routing/internal/store"
)

const plansPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/route-plans"

const (
	dateLayout  = "2006-01-02"
	localLayout = "2006-01-02T15:04:05"
)

// RoutePlan is a day's visits ordered into each technician's route, those it couldn't place, with why, and who
// wasn't on the road.
type RoutePlan struct {
	ID            typeid.RoutePlanID  `json:"id" doc:"The plan's ID." example:"routeplan_01kc54x3swfmn9p7jcbnq7z2mv"`
	Day           string              `json:"day" format:"date" doc:"The day planned, where it is." example:"2027-01-12"`
	Zone          string              `json:"zone" doc:"The day's time zone, IANA's name: the depot's, as the place's zone belongs to the place." example:"America/New_York"`
	TerritoryID   *typeid.TerritoryID `json:"territory_id" doc:"The territory planned, or null for every visit of the day." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
	TechnicianIDs []typeid.UserID     `json:"technician_ids" nullable:"false" doc:"The members planned for, by their resources in Scheduling." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	ResourceIDs   []typeid.ResourceID `json:"resource_ids" nullable:"false" doc:"The resources planned for by name, beside the members'." example:"[\"resource_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	Depot         offline.Point       `json:"depot" doc:"Where a route starts and ends for a technician with no home of their own."`
	ShiftStart    string              `json:"shift_start" doc:"The earliest anyone may start, local: each technician's calendar decides within it." example:"07:00"`
	ShiftEnd      string              `json:"shift_end" doc:"The latest anyone may finish, local." example:"18:00"`
	Applied       bool                `json:"applied" doc:"Whether its visits were booked as it says: their technician, place in the day and start." example:"true"`
	AppliedAt     *time.Time          `json:"applied_at" doc:"When it was applied, in UTC, or null." example:"2027-01-11T17:30:00Z"`
	Travel        string              `json:"travel" enum:"roads,straight_lines" doc:"How travel was measured: on real roads, or straight lines: where no routing engine is configured, and in a seeded plan." example:"roads"`
	Routes        []PlanRoute         `json:"routes" nullable:"false" doc:"Each technician's route with stops, in order."`
	Unassigned    []PlanUnassigned    `json:"unassigned" nullable:"false" doc:"The visits it couldn't place, with why."`
	Off           []PlanOff           `json:"off" nullable:"false" doc:"Who was asked for but isn't on the road that day, with why."`
	Skipped       []PlanUnassigned    `json:"skipped" nullable:"false" doc:"The visits its application, made after it, left as they were, with why: changed since it was made, locked or started meanwhile, or gone."`
	CreatedAt     time.Time           `json:"created_at" doc:"When it was made, in UTC." example:"2027-01-11T17:30:00Z"`
}

// PlanRoute is one technician's day.
type PlanRoute struct {
	ResourceID     typeid.ResourceID `json:"resource_id" doc:"Whose route it is: their resource in Scheduling." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	TechnicianID   *typeid.UserID    `json:"technician_id" doc:"The member it is, or null for a resource that isn't one." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name           string            `json:"name" doc:"Its name, as Scheduling has it." example:"Morgan Hale"`
	Start          offline.Point     `json:"start" doc:"Where the day starts and ends: their home, or the depot."`
	Departure      time.Time         `json:"departure" doc:"When they leave, in UTC." example:"2027-01-12T13:10:00Z"`
	Return         time.Time         `json:"return" doc:"When they're back, in UTC." example:"2027-01-12T21:40:00Z"`
	TravelSeconds  int64             `json:"travel_seconds" doc:"Driving, in all, the way back included." example:"7260"`
	DistanceMeters int               `json:"distance_meters" doc:"Distance driven, in all, in metres." example:"84200"`
	ServiceSeconds int64             `json:"service_seconds" doc:"Time at stops, in all." example:"21600"`
	WaitingSeconds int64             `json:"waiting_seconds" doc:"Time waiting for a stop's window or a break, in all." example:"0"`
	Breaks         []PlanBreak       `json:"breaks" nullable:"false" doc:"The breaks in their day, from the gaps in their calendar's hours."`
	Stops          []PlanStop        `json:"stops" nullable:"false" doc:"Its stops, in order."`
}

// PlanBreak is a break on a route.
type PlanBreak struct {
	Start time.Time `json:"start" doc:"When it starts, in UTC." example:"2027-01-12T17:00:00Z"`
	End   time.Time `json:"end" doc:"When it ends, in UTC." example:"2027-01-12T17:30:00Z"`
}

// PlanStop is a visit on a route.
type PlanStop struct {
	Position       int           `json:"position" doc:"Its place in the day, from 1." example:"1"`
	JobID          typeid.JobID  `json:"job_id" doc:"The visit's job, in Field service." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	JobVersion     int32         `json:"job_version" doc:"The job's version when planned: applying skips a job changed since." example:"3"`
	Summary        string        `json:"summary" doc:"What's done." example:"Quarterly exterior service"`
	CustomerName   string        `json:"customer_name" doc:"Who it's for." example:"Dana Whitfield"`
	Address        string        `json:"address" doc:"Where, on one line." example:"1418 Larkspur Lane, Newark, DE 19711"`
	Point          offline.Point `json:"point" doc:"Where, on the map."`
	Fixed          bool          `json:"fixed" doc:"Whether it was kept where it was, locked or under way: applying leaves it as it is." example:"false"`
	Arrival        time.Time     `json:"arrival" doc:"When the technician arrives, in UTC." example:"2027-01-12T13:25:00Z"`
	Start          time.Time     `json:"start" doc:"When the work starts, in UTC." example:"2027-01-12T13:25:00Z"`
	Departure      time.Time     `json:"departure" doc:"When the technician leaves, in UTC." example:"2027-01-12T14:10:00Z"`
	Local          string        `json:"local" doc:"The start, as a local time in the plan's zone: the visit's start once applied." example:"2027-01-12T08:25:00"`
	TravelSeconds  int64         `json:"travel_seconds" doc:"Driving from the previous stop, or the start." example:"900"`
	DistanceMeters int           `json:"distance_meters" doc:"Distance from the previous stop, or the start, in metres." example:"11300"`
	// durationSeconds is how long the visit is booked for, kept to apply it later.
	DurationSeconds int64 `json:"duration_seconds" doc:"How long the visit is booked for, in seconds." example:"2700"`
}

// PlanUnassigned is a visit the plan couldn't place, or its application left as it was.
type PlanUnassigned struct {
	JobID        typeid.JobID `json:"job_id" doc:"The visit's job, in Field service." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	CustomerName string       `json:"customer_name" doc:"Who it's for." example:"Dana Whitfield"`
	Address      string       `json:"address" doc:"Where, on one line." example:"1418 Larkspur Lane, Newark, DE 19711"`
	Reason       string       `json:"reason" doc:"Why, in words a person reads." example:"No technician has time for it within their shift."`
}

// PlanOff is someone asked for who isn't on the road that day.
type PlanOff struct {
	TechnicianID *typeid.UserID     `json:"technician_id" doc:"The member, when asked for as one." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	ResourceID   *typeid.ResourceID `json:"resource_id" doc:"Their resource in Scheduling, when they have one." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name         string             `json:"name" doc:"Their name, when Scheduling has one." example:"Morgan Hale"`
	Reason       string             `json:"reason" doc:"Why, in words a person reads." example:"Their calendar has no hours that day."`
}

func (s *Service) registerPlans(api huma.API) {
	tags := []string{"Route plans"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-route-plan", Method: http.MethodPost, Path: plansPath, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("routing.route_plan:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated, Summary: "Plan a day's routes",
		Description: "Plans one day of Field service's visits: those booked that day, and those not yet booked with " +
			"an arrival window that day (in `territory_id`, or all of them). It plans them for the resources on the " +
			"road that day (the territory's technicians, or `technician_ids` and `resource_ids`): each one's hours " +
			"from their calendar in Scheduling, within `shift_start` and `shift_end`, the gaps in them their breaks, " +
			"a closed date a day off; their skills, a license's only while it's valid; and their home, or the depot, " +
			"as where the day starts and ends. Each visit starts in one of its arrival windows, goes only to someone " +
			"with every skill it needs and to its pinned technician if it has one, and the more urgent are placed " +
			"first when the day can't hold everything; one locked or under way keeps its technician and time, and " +
			"the plan works around it. It measures travel on real roads where a routing engine is configured, and " +
			"keeps the plan. Unless `apply` is false, it then books each visit it placed with its technician, its " +
			"place in their day and its start, if the job hasn't changed since the plan read it: one that has, or " +
			"was locked or started meanwhile, is left as it is and listed in `unassigned` with why. A visit assigned " +
			"to someone outside the plan is left as it is. To plan a week, plan each of its days. Send `id`, a plan " +
			"ID the client made, to plan safely from a queue: that ID again answers the plan it made (200), never a " +
			"second. 503 when the configured routing engine can't be reached: nothing is planned or changed.",
	}), s.createPlan)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "apply-route-plan", Method: http.MethodPut, Path: plansPath + "/{routePlanId}/application",
		Tags: tags, Security: write, Extensions: httpapi.Permission("routing.route_plan:apply", httpapi.Tool()),
		Summary: "Apply a route plan",
		Description: "Applies a plan made with `apply` false, once its routes have been looked over: books each " +
			"visit it placed with its technician, its place in their day and its start. A visit whose job changed " +
			"after the plan was made, was locked or started meanwhile, or is gone, is left as it is, never " +
			"overwritten, and listed in the plan's `skipped` with why. Only the day's newest plan (of its " +
			"territory, or of none) may be applied: an older one is 409, so plan again. Idempotent: a plan already " +
			"applied answers as it is, changing nothing. Answers with the plan.",
	}), s.applyPlan)
	huma.Register(api, huma.Operation{
		OperationID: "list-route-plans", Method: http.MethodGet, Path: plansPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("routing.route_plan:read", httpapi.Tool()),
		Summary:    "List route plans",
		Description: "The workspace's route plans, newest first, narrowed to a day and a territory: the first is " +
			"the day's current plan. Changes nothing.",
	}, s.listPlans)
	huma.Register(api, huma.Operation{
		OperationID: "route-plan-changes", Method: http.MethodGet, Path: plansPath + "/changes", Tags: tags,
		Extensions: httpapi.Permission("routing.route_plan:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Security:   read, Summary: "Route plans made or applied since a cursor",
		Description: "Every route plan made, or applied, after the cursor, in that order. Changes nothing. The " +
			"Link header always names the next page; an empty page means caught up.",
	}, s.planChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-route-plan", Method: http.MethodGet, Path: plansPath + "/{routePlanId}", Tags: tags,
		Extensions: httpapi.Permission("routing.route_plan:read", httpapi.Tool()),
		Security:   read, Summary: "Get a route plan",
		Description: "One of the workspace's route plans, with each technician's stops in order. Changes nothing.",
	}, s.getPlan)
}

type createPlanInput struct {
	httpapi.InWorkspace
	Body struct {
		ID            *typeid.RoutePlanID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to plan safely from a queue." example:"routeplan_01kc54x3swfmn9p7jcbnq7z2mv"`
		Day           string              `json:"day" format:"date" doc:"The day to plan, where it is." example:"2027-01-12"`
		TerritoryID   *typeid.TerritoryID `json:"territory_id,omitempty" required:"false" doc:"Plan only its visits, for its technicians, from its depot." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
		TechnicianIDs []typeid.UserID     `json:"technician_ids,omitempty" required:"false" maxItems:"200" doc:"The members to plan for, by their resources in Scheduling: the territory's unless it says." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
		ResourceIDs   []typeid.ResourceID `json:"resource_ids,omitempty" required:"false" maxItems:"200" doc:"Resources in Scheduling to plan for too, such as a crew or a contractor." example:"[\"resource_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
		Depot         *offline.Point      `json:"depot,omitempty" required:"false" doc:"Where a route starts and ends for a technician with no home: the territory's unless it says, and needed without one."`
		ShiftStart    string              `json:"shift_start,omitempty" required:"false" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The earliest anyone may start, local: 00:00 unless it says. Each technician's calendar decides within it." example:"07:00"`
		ShiftEnd      string              `json:"shift_end,omitempty" required:"false" pattern:"^(([01][0-9]|2[0-3]):[0-5][0-9]|24:00)$" doc:"The latest anyone may finish, local: 24:00 unless it says." example:"18:00"`
		Apply         *bool               `json:"apply,omitempty" required:"false" doc:"Whether to book the visits as planned: true unless it says. False plans without changing anything, to apply later." example:"true"`
	}
}

type planOutput struct {
	Status int
	Body   RoutePlan
}

func minutes(s, fallback string) int {
	if s == "" {
		s = fallback
	}
	if s == "24:00" {
		return 24 * 60
	}
	t, _ := time.Parse("15:04", s) // the pattern checked it
	return t.Hour()*60 + t.Minute()
}

func clock(m int32) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func (s *Service) createPlan(ctx context.Context, in *createPlanInput) (*planOutput, error) {
	b := in.Body
	if _, err := time.Parse(dateLayout, b.Day); err != nil {
		return nil, invalid("body.day", "is a date, such as 2027-01-12")
	}
	// Planning is routing.route_plan:create, the edge's; booking what it plans at once is applying it too.
	if b.Apply == nil || *b.Apply {
		if err := access.Require(ctx, routingclient.ApplyRoutePlans); err != nil {
			return nil, err
		}
	}
	start, end := minutes(b.ShiftStart, "00:00"), minutes(b.ShiftEnd, "24:00")
	if start >= end {
		return nil, invalid("body.shift_end", "is after shift_start")
	}
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	// The client's ID again: the plan it made, as it was.
	var prior store.RoutingPlan
	err := s.run(ctx, func(q *store.Queries) (err error) {
		prior, err = q.GetPlan(ctx, id)
		return err
	})
	if err == nil {
		if prior.Day.Format(dateLayout) != b.Day {
			return nil, httpapi.IDTaken()
		}
		p, err := toPlan(prior)
		return &planOutput{Status: http.StatusOK, Body: p}, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	var territory *store.RoutingTerritory
	if b.TerritoryID != nil {
		err := s.run(ctx, func(q *store.Queries) error {
			t, err := q.GetTerritory(ctx, b.TerritoryID.UUID())
			if errors.Is(err, pgx.ErrNoRows) || err == nil && t.DeletedAt != nil {
				return invalid("body.territory_id", "is one of the workspace's territories")
			}
			territory = &t
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	ask := asked{}
	for _, t := range b.TechnicianIDs {
		if !slices.Contains(ask.users, t.UUID()) {
			ask.users = append(ask.users, t.UUID())
		}
	}
	for _, r := range b.ResourceIDs {
		if !slices.Contains(ask.resources, r.UUID()) {
			ask.resources = append(ask.resources, r.UUID())
		}
	}
	if len(ask.users) == 0 && len(ask.resources) == 0 && territory != nil {
		ask.users = territory.TechnicianIds
	}
	if len(ask.users) == 0 && len(ask.resources) == 0 {
		return nil, invalid("body.technician_ids", "names the members or resources to plan for, unless the territory "+
			"has them")
	}
	depot := b.Depot
	if depot == nil && territory != nil && territory.DepotLongitude != nil {
		depot = &offline.Point{Longitude: *territory.DepotLongitude, Latitude: *territory.DepotLatitude}
	}
	if depot == nil {
		return nil, invalid("body.depot", "is where routes start and end, unless the territory has one")
	}
	// The day is the depot's, in its zone: the zone belongs to the place, never to the browser planning it.
	zone, err := geo.Zone(geo.Point{Longitude: depot.Longitude, Latitude: depot.Latitude})
	if err != nil {
		return nil, invalid("body.depot", "is a place with a time zone")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, err
	}
	day, err := time.ParseInLocation(dateLayout, b.Day, loc)
	if err != nil {
		return nil, invalid("body.day", "is a date, such as 2027-01-12")
	}
	if s.jobs == nil || s.scheduling == nil {
		return nil, errors.New("routing: no Field service or Scheduling client to plan with (Using)")
	}

	d := dayOf{date: b.Day, zone: loc, start: day, end: time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc),
		from: day.Add(time.Duration(start) * time.Minute), until: day.Add(time.Duration(end) * time.Minute)}
	draft, err := s.draft(ctx, d, territory, ask, *depot)
	if err != nil {
		return nil, err
	}

	apply := b.Apply == nil || *b.Apply
	var appliedAt *time.Time
	if apply {
		skipped, err := s.apply(ctx, zone, draft.routes)
		if err != nil {
			return nil, err
		}
		// A visit the application left as it was is off its route, and unassigned, with why.
		for _, sk := range skipped {
			for ri := range draft.routes {
				draft.routes[ri].Stops = slices.DeleteFunc(draft.routes[ri].Stops, func(st PlanStop) bool {
					return st.JobID == sk.JobID
				})
			}
			draft.unassigned = append(draft.unassigned, sk)
		}
		appliedAt = new(time.Now().UTC())
	}

	travel := "straight_lines"
	if s.roads {
		travel = "roads"
	}
	routesJSON, _ := json.Marshal(draft.routes)
	unassignedJSON, _ := json.Marshal(draft.unassigned)
	offJSON, _ := json.Marshal(draft.off)
	params := store.InsertPlanParams{ID: id, Day: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC),
		Zone: zone, TechnicianIds: ask.users, ResourceIds: ask.resources, DepotLongitude: depot.Longitude,
		DepotLatitude: depot.Latitude, ShiftStart: int32(start), ShiftEnd: int32(end), Applied: apply, //nolint:gosec // minutes in a day
		AppliedAt: appliedAt, Travel: travel, Routes: routesJSON, Unassigned: unassignedJSON, Off: offJSON,
		CreatedBy: actor(ctx)}
	if params.TechnicianIds == nil {
		params.TechnicianIds = []uuid.UUID{}
	}
	if params.ResourceIds == nil {
		params.ResourceIds = []uuid.UUID{}
	}
	if territory != nil {
		params.TerritoryID = &territory.ID
	}
	var saved store.RoutingPlan
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if _, err := q.InsertPlan(ctx, params); err != nil {
			if isUnique(err) {
				return httpapi.IDTaken()
			}
			return err
		}
		saved, err = q.GetPlan(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		p, err := toPlan(saved)
		if err != nil {
			return err
		}
		return s.recordPlan(ctx, tx, p)
	})
	if err != nil {
		return nil, err
	}
	p, err := toPlan(saved)
	return &planOutput{Status: http.StatusCreated, Body: p}, err
}

// apply books each visit placed on routes, but those kept where they were, through Field service, with the job's
// version the plan read: it answers the visits left as they were, with why.
func (s *Service) apply(ctx context.Context, zone string, routes []PlanRoute) ([]PlanUnassigned, error) {
	var as []fieldserviceclient.VisitAssignment
	stops := map[typeid.JobID]PlanStop{}
	for _, r := range routes {
		for _, st := range r.Stops {
			if st.Fixed {
				continue
			}
			stops[st.JobID] = st
			as = append(as, fieldserviceclient.VisitAssignment{JobID: st.JobID, Version: st.JobVersion,
				ResourceID: r.ResourceID, StartAt: localtime.Time{Local: st.Local, Zone: zone},
				DurationSeconds: st.DurationSeconds, RoutePosition: int32(st.Position)}) //nolint:gosec // a day has a few dozen stops
		}
	}
	if len(as) == 0 {
		return nil, nil
	}
	done, err := s.jobs.AssignVisits(ctx, as)
	if err != nil {
		return nil, err
	}
	out := make([]PlanUnassigned, 0, len(done.Skipped))
	for _, sk := range done.Skipped {
		st := stops[sk.JobID]
		out = append(out, PlanUnassigned{JobID: sk.JobID, CustomerName: st.CustomerName, Address: st.Address,
			Reason: sk.Reason})
	}
	return out, nil
}

type applyPlanInput struct {
	httpapi.InWorkspace
	RoutePlanID typeid.RoutePlanID `path:"routePlanId" doc:"The plan's ID."`
}

func (s *Service) applyPlan(ctx context.Context, in *applyPlanInput) (*struct{ Body RoutePlan }, error) {
	id := in.RoutePlanID.UUID()
	var p store.RoutingPlan
	err := s.run(ctx, func(q *store.Queries) (err error) {
		p, err = q.GetPlan(ctx, id)
		if err != nil || p.Applied {
			return err
		}
		newest, err := q.NewestPlan(ctx, store.NewestPlanParams{Day: p.Day, TerritoryID: p.TerritoryID})
		if err == nil && newest != p.ID {
			return huma.Error409Conflict("A newer plan of the day has been made since: apply that one, or plan " +
				"the day again.")
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("There's no such plan.")
	}
	if err != nil {
		return nil, err
	}
	if !p.Applied {
		var routes []PlanRoute
		if err := json.Unmarshal(p.Routes, &routes); err != nil {
			return nil, err
		}
		skipped, err := s.apply(ctx, p.Zone, routes)
		if err != nil {
			return nil, err
		}
		if skipped == nil {
			skipped = []PlanUnassigned{}
		}
		skippedJSON, _ := json.Marshal(skipped)
		err = s.inTenant(ctx, func(tx pgx.Tx) error {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
			q := store.New(tx)
			if _, err := q.ApplyPlan(ctx, store.ApplyPlanParams{AppliedBy: actor(ctx), Skipped: skippedJSON,
				ID: id}); err != nil {
				return err
			}
			p, err = q.GetPlan(ctx, id)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	plan, err := toPlan(p)
	return &struct{ Body RoutePlan }{Body: plan}, err
}

func toPlan(p store.RoutingPlan) (RoutePlan, error) {
	out := RoutePlan{ID: typeid.RoutePlanID(p.ID), Day: p.Day.Format(dateLayout), Zone: p.Zone,
		TechnicianIDs: make([]typeid.UserID, 0, len(p.TechnicianIds)),
		ResourceIDs:   make([]typeid.ResourceID, 0, len(p.ResourceIds)),
		Depot:         offline.Point{Longitude: p.DepotLongitude, Latitude: p.DepotLatitude},
		ShiftStart:    clock(p.ShiftStart), ShiftEnd: clock(p.ShiftEnd), Applied: p.Applied, Travel: p.Travel,
		Routes: []PlanRoute{}, Unassigned: []PlanUnassigned{}, Off: []PlanOff{}, Skipped: []PlanUnassigned{},
		CreatedAt: p.CreatedAt.UTC()}
	if p.TerritoryID != nil {
		out.TerritoryID = new(typeid.TerritoryID(*p.TerritoryID))
	}
	if p.AppliedAt != nil {
		out.AppliedAt = new(p.AppliedAt.UTC())
	}
	for _, t := range p.TechnicianIds {
		out.TechnicianIDs = append(out.TechnicianIDs, typeid.UserID(t))
	}
	for _, r := range p.ResourceIds {
		out.ResourceIDs = append(out.ResourceIDs, typeid.ResourceID(r))
	}
	for _, part := range []struct {
		raw []byte
		to  any
	}{{p.Routes, &out.Routes}, {p.Unassigned, &out.Unassigned}, {p.Off, &out.Off}, {p.Skipped, &out.Skipped}} {
		if err := json.Unmarshal(part.raw, part.to); err != nil {
			return out, err
		}
	}
	return out, nil
}

type listPlansInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Day         string `query:"day" format:"date" doc:"Only this day's plans." example:"2027-01-12"`
	TerritoryID string `query:"territory_id" doc:"Only this territory's plans." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type plansOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []RoutePlan `nullable:"false"`
}

func (s *Service) listPlans(ctx context.Context, in *listPlansInput) (*plansOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListPlansParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterID = &after
	}
	if in.Day != "" {
		d, err := time.Parse(dateLayout, in.Day)
		if err != nil {
			return nil, invalid("query.day", "is a date, such as 2027-01-12")
		}
		params.Day = &d
	}
	if in.TerritoryID != "" {
		t, err := typeid.Parse[typeid.TerritoryID](in.TerritoryID)
		if err != nil {
			return nil, invalid("query.territory_id", "is a territory's ID")
		}
		params.TerritoryID = new(t.UUID())
	}
	var rows []store.RoutingPlan
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListPlans(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(p store.RoutingPlan) any { return p.ID })
	if err != nil {
		return nil, err
	}
	out := make([]RoutePlan, 0, len(rows))
	for _, r := range rows {
		p, err := toPlan(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return &plansOutput{Link: link, Body: out}, nil
}

type planChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []RoutePlan `nullable:"false"`
}

func (s *Service) planChanges(ctx context.Context, in *ChangesInput) (*planChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.RoutingPlan
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.PlanChanges(ctx, store.PlanChangesParams{Xact: xactOf(from), ID: from.ID, RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	var bad error
	out, link, err := offline.Feed(ctx, in.Page, from, rows,
		func(p store.RoutingPlan) offline.Cursor { return cursorOf(p.ChangedXact, p.ID) },
		func(p store.RoutingPlan) RoutePlan {
			plan, err := toPlan(p)
			bad = errors.Join(bad, err)
			return plan
		})
	if err := errors.Join(err, bad); err != nil {
		return nil, err
	}
	return &planChangesOutput{Link: link, Body: out}, nil
}

type planInput struct {
	httpapi.InWorkspace
	RoutePlanID typeid.RoutePlanID `path:"routePlanId" doc:"The plan's ID."`
}

func (s *Service) getPlan(ctx context.Context, in *planInput) (*struct{ Body RoutePlan }, error) {
	var p store.RoutingPlan
	err := s.run(ctx, func(q *store.Queries) (err error) {
		p, err = q.GetPlan(ctx, in.RoutePlanID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("There's no such plan.")
	}
	if err != nil {
		return nil, err
	}
	plan, err := toPlan(p)
	return &struct{ Body RoutePlan }{Body: plan}, err
}
