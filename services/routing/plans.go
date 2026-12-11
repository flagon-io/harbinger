package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/routing/internal/store"
)

const plansPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/route-plans"

const (
	dateLayout  = "2006-01-02"
	localLayout = "2006-01-02T15:04:05"
)

// RoutePlan is a day's visits ordered into each technician's route, and those it couldn't place, with why.
type RoutePlan struct {
	ID            typeid.RoutePlanID  `json:"id" doc:"The plan's ID." example:"routeplan_01kc54x3swfmn9p7jcbnq7z2mv"`
	Day           string              `json:"day" format:"date" doc:"The day planned, where it is." example:"2027-01-12"`
	Zone          string              `json:"zone" doc:"The day's time zone, IANA's name." example:"America/New_York"`
	TerritoryID   *typeid.TerritoryID `json:"territory_id" doc:"The territory planned, or null for every visit of the day." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
	TechnicianIDs []typeid.UserID     `json:"technician_ids" nullable:"false" doc:"The members planned for." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	Depot         offline.Point       `json:"depot" doc:"Where each route starts and ends."`
	ShiftStart    string              `json:"shift_start" doc:"When the technicians may leave the depot, local." example:"08:00"`
	ShiftEnd      string              `json:"shift_end" doc:"When they're back by, local." example:"17:00"`
	Applied       bool                `json:"applied" doc:"Whether its visits were assigned as it says: their technician, place in the day and start." example:"true"`
	Travel        string              `json:"travel" enum:"roads,straight_lines" doc:"How travel was measured: on real roads, or straight lines where no routing engine is configured." example:"roads"`
	Routes        []PlanRoute         `json:"routes" nullable:"false" doc:"Each technician's route with stops, in order."`
	Unassigned    []PlanUnassigned    `json:"unassigned" nullable:"false" doc:"The visits it couldn't place, with why."`
	CreatedAt     time.Time           `json:"created_at" doc:"When it was made, in UTC." example:"2027-01-11T17:30:00Z"`
}

// PlanRoute is one technician's day.
type PlanRoute struct {
	TechnicianID   typeid.UserID `json:"technician_id" doc:"Whose route it is." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Departure      time.Time     `json:"departure" doc:"When they leave the depot, in UTC." example:"2027-01-12T13:10:00Z"`
	Return         time.Time     `json:"return" doc:"When they're back at the depot, in UTC." example:"2027-01-12T21:40:00Z"`
	TravelSeconds  int64         `json:"travel_seconds" doc:"Driving, in all, back to the depot included." example:"7260"`
	DistanceMeters int           `json:"distance_meters" doc:"Distance driven, in all, in metres." example:"84200"`
	ServiceSeconds int64         `json:"service_seconds" doc:"Time at stops, in all." example:"21600"`
	WaitingSeconds int64         `json:"waiting_seconds" doc:"Time waiting for a stop's window, in all." example:"0"`
	Stops          []PlanStop    `json:"stops" nullable:"false" doc:"Its stops, in order."`
}

// PlanStop is a visit on a route.
type PlanStop struct {
	Position       int                `json:"position" doc:"Its place in the day, from 1." example:"1"`
	VisitID        typeid.VisitID     `json:"visit_id" doc:"The visit." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	AgreementID    typeid.AgreementID `json:"agreement_id" doc:"The visit's agreement." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	CustomerName   string             `json:"customer_name" doc:"Who it's for." example:"Dana Whitfield"`
	ServiceName    string             `json:"service_name" doc:"What's done." example:"Quarterly exterior service"`
	Address        string             `json:"address" doc:"Where, on one line." example:"1418 Larkspur Lane, Newark, DE 19711"`
	Point          offline.Point      `json:"point" doc:"Where, on the map."`
	Arrival        time.Time          `json:"arrival" doc:"When the technician arrives, in UTC." example:"2027-01-12T13:25:00Z"`
	Start          time.Time          `json:"start" doc:"When the work starts, in UTC." example:"2027-01-12T13:25:00Z"`
	Departure      time.Time          `json:"departure" doc:"When the technician leaves, in UTC." example:"2027-01-12T14:10:00Z"`
	Local          string             `json:"local" doc:"The start, as a local time in the plan's zone: the visit's start once applied." example:"2027-01-12T08:25:00"`
	TravelSeconds  int64              `json:"travel_seconds" doc:"Driving from the previous stop, or the depot." example:"900"`
	DistanceMeters int                `json:"distance_meters" doc:"Distance from the previous stop, or the depot, in metres." example:"11300"`
}

// PlanUnassigned is a visit the plan couldn't place.
type PlanUnassigned struct {
	VisitID      typeid.VisitID `json:"visit_id" doc:"The visit." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	CustomerName string         `json:"customer_name" doc:"Who it's for." example:"Dana Whitfield"`
	Address      string         `json:"address" doc:"Where, on one line." example:"1418 Larkspur Lane, Newark, DE 19711"`
	Reason       string         `json:"reason" doc:"Why, in words a person reads." example:"No technician has time for it within their shift."`
}

func (s *Service) registerPlans(api huma.API) {
	tags := []string{"Route plans"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-route-plan", Method: http.MethodPost, Path: plansPath, Tags: tags, Security: write,
		Extensions:    httpapi.Tool(),
		DefaultStatus: http.StatusCreated, Summary: "Plan a day's routes",
		Description: "Plans one day: takes the day's visits not yet started (in `territory_id`, or all of them), " +
			"orders them into a route for each technician (the territory's, or `technician_ids`) from the depot " +
			"and back within their shift, on real roads where a routing engine is configured, and keeps the plan. " +
			"Unless `apply` is false, it then assigns each placed visit its technician, its place in their day and " +
			"its start; a visit it couldn't place, and one assigned to a technician outside the plan, is left as " +
			"it was. To plan a week, plan each of its days. Send `id`, a plan ID the client made, to plan safely " +
			"from a queue: that ID again answers the plan it made (200), never a second. 503 when the configured " +
			"routing engine can't be reached: nothing is planned or changed.",
	}), s.createPlan)
	huma.Register(api, huma.Operation{
		OperationID: "list-route-plans", Method: http.MethodGet, Path: plansPath, Tags: tags, Security: read,
		Extensions: httpapi.Tool(),
		Summary:    "List route plans",
		Description: "The workspace's route plans, newest first, narrowed to a day and a territory: the first is " +
			"the day's current plan. Changes nothing.",
	}, s.listPlans)
	huma.Register(api, huma.Operation{
		OperationID: "route-plan-changes", Method: http.MethodGet, Path: plansPath + "/changes", Tags: tags,
		Extensions: httpapi.NotTool(httpapi.ChangesFeed),
		Security:   read, Summary: "Route plans made since a cursor",
		Description: "Every route plan made after the cursor, in the order they were made. Changes nothing. The " +
			"Link header always names the next page; an empty page means caught up.",
	}, s.planChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-route-plan", Method: http.MethodGet, Path: plansPath + "/{routePlanId}", Tags: tags,
		Extensions: httpapi.Tool(),
		Security:   read, Summary: "Get a route plan",
		Description: "One of the workspace's route plans, with each technician's stops in order. Changes nothing.",
	}, s.getPlan)
}

type createPlanInput struct {
	httpapi.InWorkspace
	Body struct {
		ID            *typeid.RoutePlanID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to plan safely from a queue." example:"routeplan_01kc54x3swfmn9p7jcbnq7z2mv"`
		Day           string              `json:"day" format:"date" doc:"The day to plan, where it is." example:"2027-01-12"`
		Zone          string              `json:"zone" maxLength:"100" doc:"The day's time zone, IANA's name." example:"America/New_York"`
		TerritoryID   *typeid.TerritoryID `json:"territory_id,omitempty" required:"false" doc:"Plan only its visits, for its technicians from its depot." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
		TechnicianIDs []typeid.UserID     `json:"technician_ids,omitempty" required:"false" maxItems:"200" doc:"The members to plan for: the territory's unless it says, and needed without one." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
		Depot         *offline.Point      `json:"depot,omitempty" required:"false" doc:"Where routes start and end: the territory's unless it says, and needed without one."`
		ShiftStart    string              `json:"shift_start,omitempty" required:"false" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"When technicians may leave, local: 08:00 unless it says." example:"08:00"`
		ShiftEnd      string              `json:"shift_end,omitempty" required:"false" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"When they're back by, local: 17:00 unless it says." example:"17:00"`
		Apply         *bool               `json:"apply,omitempty" required:"false" doc:"Whether to assign the visits as planned: true unless it says. False plans without changing anything." example:"true"`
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
	t, _ := time.Parse("15:04", s) // the pattern checked it
	return t.Hour()*60 + t.Minute()
}

func clock(m int32) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func (s *Service) createPlan(ctx context.Context, in *createPlanInput) (*planOutput, error) {
	b := in.Body
	tenant, _ := tenancy.FromContext(ctx)
	loc, err := time.LoadLocation(b.Zone)
	if err != nil || b.Zone == "" || b.Zone == "Local" {
		return nil, invalid("body.zone", "is an IANA time zone, such as America/New_York")
	}
	day, err := time.ParseInLocation(dateLayout, b.Day, loc)
	if err != nil {
		return nil, invalid("body.day", "is a date, such as 2027-01-12")
	}
	start, end := minutes(b.ShiftStart, "08:00"), minutes(b.ShiftEnd, "17:00")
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
	err = s.run(ctx, func(q *store.Queries) (err error) {
		prior, err = q.GetPlan(ctx, id)
		return err
	})
	if err == nil {
		if prior.Day.Format(dateLayout) != b.Day || prior.Zone != b.Zone {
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
	technicians := make([]uuid.UUID, 0, len(b.TechnicianIDs))
	for _, t := range b.TechnicianIDs {
		if !slices.Contains(technicians, t.UUID()) {
			technicians = append(technicians, t.UUID())
		}
	}
	if len(technicians) == 0 && territory != nil {
		technicians = territory.TechnicianIds
	}
	if len(technicians) == 0 {
		return nil, invalid("body.technician_ids", "names the members to plan for, unless the territory has them")
	}
	depot := b.Depot
	if depot == nil && territory != nil && territory.DepotLongitude != nil {
		depot = &offline.Point{Longitude: *territory.DepotLongitude, Latitude: *territory.DepotLatitude}
	}
	if depot == nil {
		return nil, invalid("body.depot", "is where routes start and end, unless the territory has one")
	}
	if s.agreements == nil {
		return nil, errors.New("routing: no agreements client to plan visits with (WithAgreements)")
	}

	from := day
	until := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
	visits, err := s.agreements.Plannable(ctx, typeid.WorkspaceID(tenant), from, until)
	if errors.Is(err, agreementsclient.ErrTooMany) {
		return nil, invalid("body.day", "has too many visits to plan at once: plan it a territory at a time")
	}
	if err != nil {
		return nil, err
	}
	var area *Polygon
	if territory != nil && len(territory.Area) > 0 {
		area = new(Polygon)
		_ = json.Unmarshal(territory.Area, area) // written by us, always a polygon
	}
	problem := engine.Problem{}
	shift := engine.Window{Start: day.Add(time.Duration(start) * time.Minute),
		End: day.Add(time.Duration(end) * time.Minute)}
	home := engine.Location{Lat: depot.Latitude, Lon: depot.Longitude}
	for _, t := range technicians {
		problem.Vehicles = append(problem.Vehicles, engine.Vehicle{ID: typeid.UserID(t).String(), Start: home,
			End: &home, Shift: shift})
	}
	byID := map[string]agreementsclient.PlannableVisit{}
	unassigned := []PlanUnassigned{}
	for _, v := range visits {
		if territory != nil && !inTerritory(*territory, area, v) {
			continue
		}
		if v.TechnicianID != nil && !slices.Contains(technicians, v.TechnicianID.UUID()) {
			continue // someone else's day: theirs to keep
		}
		if v.Longitude == nil || v.Latitude == nil {
			unassigned = append(unassigned, PlanUnassigned{VisitID: v.ID, CustomerName: v.CustomerName,
				Address: v.AddressLine, Reason: "Its address has no point on the map yet."})
			continue
		}
		byID[v.ID.String()] = v
		problem.Stops = append(problem.Stops, engine.Stop{ID: v.ID.String(),
			Location: engine.Location{Lat: *v.Latitude, Lon: *v.Longitude},
			Service:  time.Duration(v.DurationSeconds) * time.Second})
	}

	routes := []PlanRoute{}
	if len(problem.Stops) > 0 {
		plan, err := s.solver.Solve(ctx, problem)
		switch {
		case engine.IsUnavailable(err):
			return nil, huma.Error503ServiceUnavailable("The routing engine isn't answering: nothing was planned or " +
				"changed. Try again in a minute.")
		case errors.Is(err, engine.ErrInvalid):
			return nil, huma.Error422UnprocessableEntity("This day can't be planned as it is: " + err.Error())
		case err != nil:
			return nil, err
		}
		for _, r := range plan.Routes {
			tech, _ := typeid.Parse[typeid.UserID](r.Vehicle)
			route := PlanRoute{TechnicianID: tech, Departure: r.Departure.UTC(), Return: r.Return.UTC(),
				TravelSeconds: int64(r.Travel / time.Second), DistanceMeters: r.Distance,
				ServiceSeconds: int64(r.Service / time.Second), WaitingSeconds: int64(r.Waiting / time.Second),
				Stops: make([]PlanStop, 0, len(r.Visits))}
			for i, rv := range r.Visits {
				v := byID[rv.Stop]
				route.Stops = append(route.Stops, PlanStop{Position: i + 1, VisitID: v.ID, AgreementID: v.AgreementID,
					CustomerName: v.CustomerName, ServiceName: v.ServiceName, Address: v.AddressLine,
					Point:   offline.Point{Longitude: *v.Longitude, Latitude: *v.Latitude},
					Arrival: rv.Arrival.UTC(), Start: rv.Start.UTC(), Departure: rv.Departure.UTC(),
					Local:         rv.Start.In(loc).Truncate(time.Minute).Format(localLayout),
					TravelSeconds: int64(rv.Travel / time.Second), DistanceMeters: rv.Distance})
			}
			routes = append(routes, route)
		}
		for _, u := range plan.Unassigned {
			v := byID[u.Stop]
			unassigned = append(unassigned, PlanUnassigned{VisitID: v.ID, CustomerName: v.CustomerName,
				Address: v.AddressLine, Reason: u.Reason})
		}
	}

	apply := b.Apply == nil || *b.Apply
	if apply {
		var as []agreementsclient.Assignment
		for _, r := range routes {
			for _, st := range r.Stops {
				as = append(as, agreementsclient.Assignment{Visit: st.VisitID, Technician: new(r.TechnicianID),
					RoutePosition: new(int32(st.Position)), Local: st.Local}) //nolint:gosec // a day has a few dozen stops
			}
		}
		if len(as) > 0 {
			done, err := s.agreements.Assign(ctx, typeid.WorkspaceID(tenant), as)
			if err != nil {
				return nil, err
			}
			for _, skipped := range done.Skipped {
				for ri := range routes {
					routes[ri].Stops = slices.DeleteFunc(routes[ri].Stops, func(st PlanStop) bool {
						if st.VisitID != skipped {
							return false
						}
						unassigned = append(unassigned, PlanUnassigned{VisitID: st.VisitID, CustomerName: st.CustomerName,
							Address: st.Address, Reason: "It was started or changed while planning: left as it was."})
						return true
					})
				}
			}
		}
	}

	travel := "straight_lines"
	if s.roads {
		travel = "roads"
	}
	routesJSON, _ := json.Marshal(routes)
	unassignedJSON, _ := json.Marshal(unassigned)
	params := store.InsertPlanParams{ID: id, Day: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC),
		Zone: b.Zone, TechnicianIds: technicians, DepotLongitude: depot.Longitude, DepotLatitude: depot.Latitude,
		ShiftStart: int32(start), ShiftEnd: int32(end), Applied: apply, Travel: travel, Routes: routesJSON, //nolint:gosec // minutes in a day
		Unassigned: unassignedJSON, CreatedBy: actor(ctx)}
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

// inTerritory says whether v is in t: its postal code is one of t's, or its point is inside t's area.
func inTerritory(t store.RoutingTerritory, area *Polygon, v agreementsclient.PlannableVisit) bool {
	if v.PostalCode != "" && slices.Contains(t.PostalCodes, strings.TrimSpace(v.PostalCode)) {
		return true
	}
	return area != nil && v.Longitude != nil && v.Latitude != nil && area.Contains(*v.Longitude, *v.Latitude)
}

func toPlan(p store.RoutingPlan) (RoutePlan, error) {
	out := RoutePlan{ID: typeid.RoutePlanID(p.ID), Day: p.Day.Format(dateLayout), Zone: p.Zone,
		TechnicianIDs: make([]typeid.UserID, 0, len(p.TechnicianIds)),
		Depot:         offline.Point{Longitude: p.DepotLongitude, Latitude: p.DepotLatitude},
		ShiftStart:    clock(p.ShiftStart), ShiftEnd: clock(p.ShiftEnd), Applied: p.Applied, Travel: p.Travel,
		CreatedAt: p.CreatedAt.UTC()}
	if p.TerritoryID != nil {
		out.TerritoryID = new(typeid.TerritoryID(*p.TerritoryID))
	}
	for _, t := range p.TechnicianIds {
		out.TechnicianIDs = append(out.TechnicianIDs, typeid.UserID(t))
	}
	if err := json.Unmarshal(p.Routes, &out.Routes); err != nil {
		return out, err
	}
	if err := json.Unmarshal(p.Unassigned, &out.Unassigned); err != nil {
		return out, err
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
