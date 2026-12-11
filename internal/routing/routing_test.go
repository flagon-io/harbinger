package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

var today = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func at(h, m int) time.Time {
	return today.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

// problem is two vehicles out of one depot, and stops along a line north of it, 0.01 degree (a minute, in the fakes)
// apart: one pinned to the second vehicle, one needing a skill nobody has, one with a window in the afternoon.
func problem() Problem {
	depot := Location{Lat: 39.74, Lon: -75.60}
	shift := Window{Start: at(8, 0), End: at(17, 0)}
	return Problem{
		Vehicles: []Vehicle{
			{ID: "vehicle_a", Start: depot, End: &depot, Shift: shift, Skills: []string{"ladder"}},
			{ID: "vehicle_b", Start: depot, End: &depot, Shift: shift},
		},
		Stops: []Stop{
			{ID: "stop_1", Location: Location{Lat: 39.75, Lon: -75.60}, Service: 30 * time.Minute},
			{ID: "stop_2", Location: Location{Lat: 39.76, Lon: -75.60}, Service: 30 * time.Minute, Vehicle: "vehicle_b"},
			{ID: "stop_3", Location: Location{Lat: 39.77, Lon: -75.60}, Service: 30 * time.Minute, Skills: []string{"crane"}},
			{ID: "stop_4", Location: Location{Lat: 39.78, Lon: -75.60}, Service: time.Hour, Skills: []string{"ladder"},
				Windows: []Window{{Start: at(13, 0), End: at(15, 0)}}},
		},
	}
}

func TestEngineSolvesWithValhallaAndVROOM(t *testing.T) {
	t.Parallel()
	valhalla, vroom := &fakeValhalla{}, &fakeVROOM{}
	e := NewEngine(NewValhalla(valhalla.server(t).URL, nil), vroom.server(t).URL, nil)
	plan, err := e.Solve(t.Context(), problem())
	if err != nil {
		t.Fatal(err)
	}
	// What VROOM was asked: the matrix, the shift in seconds from the problem's earliest time, the pin as a skill only
	// its vehicle has, and the window.
	q := vroom.problems[0]
	if len(q.Matrices["car"].Durations) != 8 || q.Matrices["car"].Durations[4][5] != 60 {
		t.Errorf("matrix %v, want 8 locations, the stops a minute apart", q.Matrices["car"].Durations)
	}
	if q.Vehicles[0].TimeWindow != [2]int{0, 9 * 3600} || q.Vehicles[0].EndIndex == nil || *q.Vehicles[0].EndIndex != 1 {
		t.Errorf("vehicle %+v, want its shift from 0 and its end at the depot", q.Vehicles[0])
	}
	pin := q.Jobs[1].Skills
	if len(pin) != 1 || slices.Contains(q.Vehicles[0].Skills, pin[0]) || !slices.Contains(q.Vehicles[1].Skills, pin[0]) {
		t.Errorf("pinned job's skills %v, vehicles' %v and %v: want a skill only vehicle_b has", pin,
			q.Vehicles[0].Skills, q.Vehicles[1].Skills)
	}
	if q.Jobs[3].TimeWindows[0] != [2]int{5 * 3600, 7 * 3600} || q.Jobs[3].Service != 3600 {
		t.Errorf("windowed job %+v, want 13:00 to 15:00 as 5h to 7h, an hour's service", q.Jobs[3])
	}

	if len(plan.Routes) != 2 || plan.Routes[0].Vehicle != "vehicle_a" || plan.Routes[1].Vehicle != "vehicle_b" {
		t.Fatalf("routes %+v, want vehicle_a's then vehicle_b's", plan.Routes)
	}
	a := plan.Routes[0]
	if got := stops(a); !slices.Equal(got, []string{"stop_1", "stop_4"}) {
		t.Errorf("vehicle_a visits %v, want stop_1 then stop_4", got)
	}
	// stop_1: a minute's drive from 08:00, 30 minutes' work. stop_4: 3 minutes on, waits for 13:00, an hour's work.
	v1, v4 := a.Visits[0], a.Visits[1]
	if !v1.Arrival.Equal(at(8, 1)) || !v1.Start.Equal(at(8, 1)) || !v1.Departure.Equal(at(8, 31)) ||
		v1.Travel != time.Minute || v1.Distance != 1000 {
		t.Errorf("stop_1's visit %+v", v1)
	}
	if !v4.Arrival.Equal(at(8, 34)) || !v4.Start.Equal(at(13, 0)) || !v4.Departure.Equal(at(14, 0)) ||
		v4.Travel != 3*time.Minute || v4.Distance != 3000 {
		t.Errorf("stop_4's visit %+v", v4)
	}
	if !a.Departure.Equal(at(8, 0)) || !a.Return.Equal(at(14, 4)) || a.Travel != 8*time.Minute || a.Distance != 8000 ||
		a.Service != 90*time.Minute || a.Waiting != 4*time.Hour+26*time.Minute {
		t.Errorf("vehicle_a's totals %+v", a)
	}
	if got := stops(plan.Routes[1]); !slices.Equal(got, []string{"stop_2"}) {
		t.Errorf("vehicle_b visits %v, want its pinned stop_2", got)
	}
	if len(plan.Unassigned) != 1 || plan.Unassigned[0].Stop != "stop_3" ||
		!strings.Contains(plan.Unassigned[0].Reason, "no vehicle has every skill it needs (crane)") {
		t.Errorf("unassigned %+v, want stop_3 for its skill", plan.Unassigned)
	}
}

func stops(r Route) []string {
	var ids []string
	for _, v := range r.Visits {
		ids = append(ids, v.Stop)
	}
	return ids
}

func TestValhallaAsksAFewRowsAtATimeAndMarksNoRoute(t *testing.T) {
	t.Parallel()
	valhalla := &fakeValhalla{}
	v := NewValhalla(valhalla.server(t).URL, nil)
	v.MaxPairs = 8 // 3 locations: 2 rows a request
	m, err := v.Matrix(t.Context(), []Location{{Lat: 39.70, Lon: -75.6}, {Lat: 39.72, Lon: -75.6}, {Lat: 0, Lon: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if len(valhalla.requests) != 2 || len(valhalla.requests[0].Sources) != 2 || len(valhalla.requests[1].Sources) != 1 {
		t.Errorf("%d requests, want 2: two rows, then one", len(valhalla.requests))
	}
	if m.Durations[0][1] != 120 || m.Distances[1][0] != 2000 || m.Durations[0][0] != 0 {
		t.Errorf("matrix %v %v", m.Durations, m.Distances)
	}
	if m.Durations[0][2] != Unreachable || m.Durations[2][1] != Unreachable {
		t.Errorf("a pair with no route is %d, want Unreachable", m.Durations[0][2])
	}
}

func TestEngineUnreachableStopComesBackWithWhy(t *testing.T) {
	t.Parallel()
	valhalla, vroom := &fakeValhalla{}, &fakeVROOM{}
	e := NewEngine(NewValhalla(valhalla.server(t).URL, nil), vroom.server(t).URL, nil)
	p := problem()
	p.Stops = append(p.Stops, Stop{ID: "island", Location: Location{Lat: 0, Lon: 1}})
	plan, err := e.Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(plan.Unassigned, func(u Unassigned) bool { return u.Stop == "island" }); i < 0 ||
		!strings.Contains(plan.Unassigned[i].Reason, "no road reaches it") {
		t.Errorf("unassigned %+v, want the island with no road", plan.Unassigned)
	}
}

// A configured engine that can't be reached, or fails, is ErrUnavailable: never a straight line instead.
func TestEngineFailsClosed(t *testing.T) {
	t.Parallel()
	valhalla := &fakeValhalla{}
	down := valhalla.server(t)
	down.Close()
	vroom := &fakeVROOM{}
	e := NewEngine(NewValhalla(down.URL, nil), vroom.server(t).URL, nil)
	if _, err := e.Solve(t.Context(), problem()); !IsUnavailable(err) {
		t.Errorf("valhalla down: %v, want ErrUnavailable", err)
	}

	up := valhalla.server(t).URL
	failing := &fakeVROOM{status: http.StatusInternalServerError}
	e = NewEngine(NewValhalla(up, nil), failing.server(t).URL, nil)
	if _, err := e.Solve(t.Context(), problem()); !IsUnavailable(err) || !strings.Contains(err.Error(), "Invalid profile") {
		t.Errorf("vroom failing: %v, want ErrUnavailable with its message", err)
	}
	refusing := &fakeVROOM{status: http.StatusBadRequest}
	e = NewEngine(NewValhalla(up, nil), refusing.server(t).URL, nil)
	if _, err := e.Solve(t.Context(), problem()); err == nil || IsUnavailable(err) {
		t.Errorf("vroom refusing: %v, want an error that isn't ErrUnavailable", err)
	}
}

func TestSolversRefuseAnInvalidProblem(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Problem){
		"stop with no ID":       func(p *Problem) { p.Stops[0].ID = "" },
		"stop twice":            func(p *Problem) { p.Stops[1].ID = p.Stops[0].ID },
		"vehicle twice":         func(p *Problem) { p.Vehicles[1].ID = p.Vehicles[0].ID },
		"shift backwards":       func(p *Problem) { p.Vehicles[0].Shift.End = at(7, 0) },
		"window backwards":      func(p *Problem) { p.Stops[3].Windows[0].End = at(12, 0) },
		"off the earth":         func(p *Problem) { p.Stops[0].Location.Lat = 91 },
		"negative service time": func(p *Problem) { p.Stops[0].Service = -time.Minute },
		"priority over 100":     func(p *Problem) { p.Stops[0].Priority = 101 },
		"break backwards": func(p *Problem) {
			p.Vehicles[0].Breaks = []Break{{Window: Window{Start: at(13, 0), End: at(12, 0)}, Length: time.Hour}}
		},
	} {
		p := problem()
		change(&p)
		for _, s := range []Solver{Straight(), NewEngine(StraightLine{}, "http://127.0.0.1:1", nil)} {
			if _, err := s.Solve(t.Context(), p); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %v, want ErrInvalid", name, err)
			}
		}
	}
}

func TestStraightOrdersNearestFirstAndKeepsTheRules(t *testing.T) {
	t.Parallel()
	plan, err := Straight().Solve(context.Background(), problem())
	if err != nil {
		t.Fatal(err)
	}
	byVehicle := map[string][]string{}
	for _, r := range plan.Routes {
		byVehicle[r.Vehicle] = stops(r)
		for i, v := range r.Visits {
			if v.Start.Before(v.Arrival) || v.Departure.Before(v.Start) || (i > 0 && v.Arrival.Before(r.Visits[i-1].Departure)) {
				t.Errorf("%s's visit %+v is out of order", r.Vehicle, v)
			}
		}
		if r.Return.After(at(17, 0)) {
			t.Errorf("%s returns at %v, after its shift", r.Vehicle, r.Return)
		}
	}
	if !slices.Equal(byVehicle["vehicle_b"], []string{"stop_2"}) || !slices.Contains(byVehicle["vehicle_a"], "stop_4") {
		t.Errorf("routes %v: want stop_2 on vehicle_b alone (pinned), stop_4 on vehicle_a (ladder)", byVehicle)
	}
	for _, r := range plan.Routes {
		for _, v := range r.Visits {
			if v.Stop == "stop_4" && !v.Start.Equal(at(13, 0)) {
				t.Errorf("stop_4 starts %v, want its window's 13:00", v.Start)
			}
		}
	}
	if len(plan.Unassigned) != 1 || plan.Unassigned[0].Stop != "stop_3" {
		t.Errorf("unassigned %+v, want stop_3", plan.Unassigned)
	}
}

// Every rule of the problem reaches VROOM as VROOM spells it: each window of a stop, its service, skills, pin, load and
// priority; each vehicle's shift, start and end, skills, capacity, most stops and breaks. And the breaks VROOM takes
// come back on the route.
func TestEngineTranslatesEveryRule(t *testing.T) {
	t.Parallel()
	valhalla, vroom := &fakeValhalla{}, &fakeVROOM{}
	e := NewEngine(NewValhalla(valhalla.server(t).URL, nil), vroom.server(t).URL, nil)
	depot, home := Location{Lat: 39.74, Lon: -75.60}, Location{Lat: 39.70, Lon: -75.60}
	p := Problem{
		Vehicles: []Vehicle{
			{ID: "vehicle_a", Start: home, Shift: Window{Start: at(7, 30), End: at(16, 30)}, Skills: []string{"ladder"},
				Capacity: 40, MaxStops: 6,
				Breaks: []Break{{Window: Window{Start: at(11, 0), End: at(13, 30)}, Length: 30 * time.Minute}}},
			{ID: "vehicle_b", Start: depot, End: &depot, Shift: Window{Start: at(8, 0), End: at(17, 0)}},
		},
		Stops: []Stop{
			{ID: "stop_1", Location: Location{Lat: 39.75, Lon: -75.60}, Service: 45 * time.Minute, Load: 10,
				Windows: []Window{{Start: at(8, 0), End: at(10, 0)}, {Start: at(14, 0), End: at(16, 0)}},
				Skills:  []string{"ladder"}, Priority: 100},
			{ID: "stop_2", Location: Location{Lat: 39.76, Lon: -75.60}, Service: 20 * time.Minute, Vehicle: "vehicle_b"},
		},
	}
	plan, err := e.Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Vehicles []map[string]any `json:"vehicles"`
		Jobs     []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal(vroom.raw[0], &sent); err != nil {
		t.Fatal(err)
	}
	// The clock starts at the problem's earliest time, 07:30: 08:00 is 1800.
	a, b := sent.Vehicles[0], sent.Vehicles[1]
	want := func(what string, got any, want string) {
		t.Helper()
		g, _ := json.Marshal(got, json.Deterministic(true))
		if string(g) != want {
			t.Errorf("%s: %s, want %s", what, g, want)
		}
	}
	want("vehicle_a's shift", a["time_window"], "[0,32400]")
	want("vehicle_a's start", a["start_index"], "0")
	want("vehicle_a's end, none", a["end_index"], "null")
	want("vehicle_a's capacity", a["capacity"], "[40]")
	want("vehicle_a's most stops", a["max_tasks"], "6")
	want("vehicle_a's break", a["breaks"], `[{"id":1,"service":1800,"time_windows":[[12600,21600]]}]`)
	want("vehicle_b's end", b["end_index"], "2")
	want("vehicle_b's capacity, none", b["capacity"], "[1000000000]")
	want("vehicle_b's breaks, none", b["breaks"], "null")
	j1, j2 := sent.Jobs[0], sent.Jobs[1]
	want("stop_1's windows", j1["time_windows"], "[[1800,9000],[23400,30600]]")
	want("stop_1's service", j1["service"], "2700")
	want("stop_1's load", j1["delivery"], "[10]")
	want("stop_1's priority", j1["priority"], "100")
	want("stop_2's priority, none", j2["priority"], "null")
	want("stop_2's windows, none", j2["time_windows"], "null")
	// Skills are numbered: stop_1's ladder is a skill vehicle_a has; stop_2's pin one only vehicle_b has.
	q := vroom.problems[0]
	if len(q.Jobs[0].Skills) != 1 || !slices.Contains(q.Vehicles[0].Skills, q.Jobs[0].Skills[0]) ||
		slices.Contains(q.Vehicles[1].Skills, q.Jobs[0].Skills[0]) {
		t.Errorf("stop_1's skills %v, vehicles' %v and %v", q.Jobs[0].Skills, q.Vehicles[0].Skills, q.Vehicles[1].Skills)
	}
	if len(q.Jobs[1].Skills) != 1 || slices.Contains(q.Vehicles[0].Skills, q.Jobs[1].Skills[0]) ||
		!slices.Contains(q.Vehicles[1].Skills, q.Jobs[1].Skills[0]) {
		t.Errorf("stop_2's pin %v, vehicles' %v and %v", q.Jobs[1].Skills, q.Vehicles[0].Skills, q.Vehicles[1].Skills)
	}

	if len(plan.Routes) != 2 || len(plan.Routes[0].Breaks) != 1 || !plan.Routes[0].Breaks[0].Start.Equal(at(11, 0)) ||
		!plan.Routes[0].Breaks[0].End.Equal(at(11, 30)) || len(plan.Routes[1].Breaks) != 0 {
		t.Errorf("routes %+v, want vehicle_a's break 11:00 to 11:30", plan.Routes)
	}
}

// When not every stop fits, the fallback places the higher priority first, however far.
func TestStraightPlacesUrgentWorkFirst(t *testing.T) {
	t.Parallel()
	p := problem()
	p.Vehicles = p.Vehicles[1:]
	p.Vehicles[0].MaxStops = 1
	p.Stops = []Stop{
		{ID: "near", Location: Location{Lat: 39.75, Lon: -75.60}, Service: 30 * time.Minute},
		{ID: "far_and_urgent", Location: Location{Lat: 39.79, Lon: -75.60}, Service: 30 * time.Minute, Priority: 100},
	}
	plan, err := Straight().Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Routes) != 1 || !slices.Equal(stops(plan.Routes[0]), []string{"far_and_urgent"}) ||
		len(plan.Unassigned) != 1 || plan.Unassigned[0].Stop != "near" {
		t.Errorf("plan %+v, want the urgent stop placed and the near one not", plan)
	}
}

// The fallback takes a break before a job that would run past the break's latest start, and no job overlaps it.
func TestStraightTakesBreaks(t *testing.T) {
	t.Parallel()
	p := problem()
	p.Vehicles = p.Vehicles[1:]
	p.Vehicles[0].Breaks = []Break{{Window: Window{Start: at(10, 0), End: at(10, 30)}, Length: 30 * time.Minute}}
	p.Stops = []Stop{
		{ID: "one", Location: Location{Lat: 39.75, Lon: -75.60}, Service: 90 * time.Minute},
		{ID: "two", Location: Location{Lat: 39.76, Lon: -75.60}, Service: 90 * time.Minute},
	}
	plan, err := Straight().Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Routes) != 1 || len(plan.Routes[0].Visits) != 2 || len(plan.Routes[0].Breaks) != 1 {
		t.Fatalf("plan %+v, want both stops and a break", plan)
	}
	br := plan.Routes[0].Breaks[0]
	if br.Start.Before(at(10, 0)) || br.Start.After(at(10, 30)) || br.End.Sub(br.Start) != 30*time.Minute {
		t.Errorf("break %+v, want 30 minutes starting 10:00 to 10:30", br)
	}
	for _, v := range plan.Routes[0].Visits {
		if v.Start.Before(br.End) && br.Start.Before(v.Departure) {
			t.Errorf("visit %+v overlaps the break %+v", v, br)
		}
	}
}

// The fallback never takes work that would push a visit kept at its time out of it, however urgent the work.
func TestStraightKeepsBookedTimes(t *testing.T) {
	t.Parallel()
	p := problem()
	p.Vehicles = p.Vehicles[1:]
	p.Stops = []Stop{
		{ID: "urgent_later", Location: Location{Lat: 39.75, Lon: -75.60}, Service: 30 * time.Minute, Priority: 100,
			Windows: []Window{{Start: at(13, 0), End: at(14, 0)}}},
		{ID: "booked", Location: Location{Lat: 39.76, Lon: -75.60}, Service: 30 * time.Minute,
			Vehicle: p.Vehicles[0].ID, Windows: []Window{{Start: at(10, 0), End: at(10, 0)}}},
	}
	plan, err := Straight().Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Routes) != 1 || !slices.Equal(stops(plan.Routes[0]), []string{"booked", "urgent_later"}) ||
		!plan.Routes[0].Visits[0].Start.Equal(at(10, 0)) {
		t.Errorf("plan %+v, want the booked visit at 10:00, then the urgent one", plan)
	}
}

func TestStraightKeepsMostStopsAndSaysTheDayIsFull(t *testing.T) {
	t.Parallel()
	p := problem()
	p.Vehicles = p.Vehicles[:1]
	p.Vehicles[0].MaxStops = 1
	p.Stops = []Stop{p.Stops[0], {ID: "stop_5", Location: Location{Lat: 39.79, Lon: -75.60}}}
	plan, err := Straight().Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Routes) != 1 || !slices.Equal(stops(plan.Routes[0]), []string{"stop_1"}) {
		t.Errorf("routes %+v, want the nearest stop alone", plan.Routes)
	}
	if len(plan.Unassigned) != 1 || !strings.Contains(plan.Unassigned[0].Reason, "the day is full") {
		t.Errorf("unassigned %+v, want stop_5, the day full", plan.Unassigned)
	}
}

func TestStraightLineIsAboutTheDistance(t *testing.T) {
	t.Parallel()
	m, _ := StraightLine{Detour: 1}.Matrix(t.Context(), []Location{{Lat: 39.0, Lon: -75.6}, {Lat: 40.0, Lon: -75.6}})
	if d := m.Distances[0][1]; d < 111_000 || d > 111_400 {
		t.Errorf("a degree of latitude is %d m, want about 111.2 km", d)
	}
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	ok := map[string]map[string]string{
		"none":   {"ROUTING_TRAVEL_URL": "none"},
		"engine": {"ROUTING_TRAVEL_URL": "http://harbinger-staging-routing.flycast", "ROUTING_SOLVER_URL": "http://harbinger-staging-routing-solver.flycast"},
	}
	for name, vars := range ok {
		c, err := LoadConfig(env(vars), config.EnvProduction)
		if err != nil || c.Engine() != (name == "engine") {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
	if c, err := LoadConfig(env(nil), config.EnvLocal); err != nil || c.Engine() {
		t.Errorf("local, unset: %+v, %v, want none", c, err)
	}
	bad := map[string]map[string]string{
		"unset outside local": {},
		"no solver":           {"ROUTING_TRAVEL_URL": "http://valhalla:8002"},
		"solver without one":  {"ROUTING_TRAVEL_URL": "none", "ROUTING_SOLVER_URL": "http://vroom:3000"},
		"not an origin":       {"ROUTING_TRAVEL_URL": "valhalla:8002", "ROUTING_SOLVER_URL": "http://vroom:3000"},
		"with a path":         {"ROUTING_TRAVEL_URL": "http://valhalla:8002/route", "ROUTING_SOLVER_URL": "http://vroom:3000"},
		"with credentials":    {"ROUTING_TRAVEL_URL": "http://valhalla:8002", "ROUTING_SOLVER_URL": "http://user:s3cret@vroom:3000"},
	}
	for name, vars := range bad {
		_, err := LoadConfig(env(vars), config.EnvStaging)
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: %v prints the value", name, err)
		}
	}
	if _, err := LoadConfig(env(nil), config.EnvTest); err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("test, unset: %v, want it said what it takes", err)
	}
}
