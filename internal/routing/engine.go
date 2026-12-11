package routing

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Engine is the routing engine: travel on real roads from its Router, then a solve by VROOM, the vehicle-routing
// solver, with every rule of the problem: time windows, priorities, shifts, breaks, skills, pins, capacities and most
// stops a day.
type Engine struct {
	Router Router
	vroom  client
}

// NewEngine returns the engine: router for the travel, and VROOM (its HTTP front, cmd/routing-solver) at solver, such as
// http://harbinger-staging-routing-solver.flycast. A nil h is a client with a 30-second limit.
func NewEngine(router Router, solver string, h *http.Client) *Engine {
	return &Engine{Router: router, vroom: newClient("vroom", solver, h)}
}

type vroomMatrix struct {
	Durations [][]int `json:"durations"`
	Distances [][]int `json:"distances"`
}

type vroomVehicle struct {
	ID         int          `json:"id"`
	StartIndex int          `json:"start_index"`
	EndIndex   *int         `json:"end_index,omitzero"`
	TimeWindow [2]int       `json:"time_window"`
	Skills     []int        `json:"skills,omitzero"`
	Capacity   []int        `json:"capacity,omitzero"`
	MaxTasks   int          `json:"max_tasks,omitzero"`
	Breaks     []vroomBreak `json:"breaks,omitzero"`
}

// vroomBreak is a vehicle's break: it starts in one of its windows and lasts service seconds.
type vroomBreak struct {
	ID          int      `json:"id"`
	TimeWindows [][2]int `json:"time_windows"`
	Service     int      `json:"service,omitzero"`
}

type vroomJob struct {
	ID            int      `json:"id"`
	LocationIndex int      `json:"location_index"`
	Service       int      `json:"service,omitzero"`
	TimeWindows   [][2]int `json:"time_windows,omitzero"`
	Skills        []int    `json:"skills,omitzero"`
	Delivery      []int    `json:"delivery,omitzero"`
	Priority      int      `json:"priority,omitzero"`
}

type vroomProblem struct {
	Vehicles []vroomVehicle         `json:"vehicles"`
	Jobs     []vroomJob             `json:"jobs"`
	Matrices map[string]vroomMatrix `json:"matrices"`
}

type vroomStep struct {
	Type        string `json:"type"`
	ID          int    `json:"id"`
	Arrival     int    `json:"arrival"`
	Duration    int    `json:"duration"` // travel so far
	Distance    int    `json:"distance"` // meters so far
	Service     int    `json:"service"`
	WaitingTime int    `json:"waiting_time"`
}

type vroomRoute struct {
	Vehicle int         `json:"vehicle"`
	Steps   []vroomStep `json:"steps"`
}

type vroomSolution struct {
	Code   int          `json:"code"`
	Error  string       `json:"error"`
	Routes []vroomRoute `json:"routes"`
}

// noLimit is a vehicle's capacity when it has none, in a problem where others do.
const noLimit = 1_000_000_000

// Solve plans p: the matrix from the router, then VROOM's solve.
func (e *Engine) Solve(ctx context.Context, p Problem) (Plan, error) {
	if err := validate(p); err != nil {
		return Plan{}, err
	}
	if len(p.Stops) == 0 || len(p.Vehicles) == 0 {
		plan := Plan{}
		for _, s := range p.Stops {
			plan.Unassigned = append(plan.Unassigned, Unassigned{Stop: s.ID, Reason: "no vehicle is on the road"})
		}
		return plan, nil
	}
	idx := index(p)
	m, err := e.Router.Matrix(ctx, idx.all)
	if err != nil {
		return Plan{}, err
	}
	// VROOM's clock is whole seconds from a zero of the problem's choosing: the earliest time in it.
	zero := p.Vehicles[0].Shift.Start
	for _, v := range p.Vehicles {
		if v.Shift.Start.Before(zero) {
			zero = v.Shift.Start
		}
	}
	for _, s := range p.Stops {
		for _, w := range s.Windows {
			if w.Start.Before(zero) {
				zero = w.Start
			}
		}
	}
	for _, v := range p.Vehicles {
		for _, b := range v.Breaks {
			if b.Window.Start.Before(zero) {
				zero = b.Window.Start
			}
		}
	}
	at := func(t time.Time) int { return int(t.Sub(zero) / time.Second) }

	// Skills are numbered; a pin is a skill only its vehicle has.
	skills := map[string]int{}
	skill := func(name string) int {
		if n, ok := skills[name]; ok {
			return n
		}
		skills[name] = len(skills) + 1
		return skills[name]
	}
	capacities := slices.ContainsFunc(p.Vehicles, func(v Vehicle) bool { return v.Capacity > 0 }) &&
		slices.ContainsFunc(p.Stops, func(s Stop) bool { return s.Load > 0 })

	breaks := 0 // numbered across the problem, so each is one break whichever vehicle answers it
	q := vroomProblem{Matrices: map[string]vroomMatrix{"car": {Durations: m.Durations, Distances: m.Distances}}}
	for i, v := range p.Vehicles {
		vv := vroomVehicle{ID: i + 1, StartIndex: idx.start[i], TimeWindow: [2]int{at(v.Shift.Start), at(v.Shift.End)},
			MaxTasks: v.MaxStops}
		if idx.end[i] >= 0 {
			end := idx.end[i]
			vv.EndIndex = &end
		}
		for _, s := range v.Skills {
			vv.Skills = append(vv.Skills, skill("skill:"+s))
		}
		vv.Skills = append(vv.Skills, skill("vehicle:"+v.ID))
		for _, b := range v.Breaks {
			breaks++
			vv.Breaks = append(vv.Breaks, vroomBreak{ID: breaks, TimeWindows: [][2]int{{at(b.Window.Start),
				at(b.Window.End)}}, Service: int(b.Length / time.Second)})
		}
		if capacities {
			vv.Capacity = []int{v.Capacity}
			if v.Capacity == 0 {
				vv.Capacity = []int{noLimit}
			}
		}
		q.Vehicles = append(q.Vehicles, vv)
	}
	for i, s := range p.Stops {
		j := vroomJob{ID: i + 1, LocationIndex: idx.stop[i], Service: int(s.Service / time.Second),
			Priority: s.Priority}
		for _, w := range s.Windows {
			j.TimeWindows = append(j.TimeWindows, [2]int{at(w.Start), at(w.End)})
		}
		for _, name := range s.Skills {
			j.Skills = append(j.Skills, skill("skill:"+name))
		}
		if s.Vehicle != "" {
			j.Skills = append(j.Skills, skill("vehicle:"+s.Vehicle))
		}
		if capacities {
			j.Delivery = []int{s.Load}
		}
		q.Jobs = append(q.Jobs, j)
	}

	var sol vroomSolution
	if err := e.vroom.post(ctx, "/", q, &sol); err != nil {
		return Plan{}, err
	}
	if sol.Code != 0 {
		return Plan{}, fmt.Errorf("%w: vroom answered code %d: %s", ErrUnavailable, sol.Code, sol.Error)
	}
	return e.plan(p, idx, m, sol, zero)
}

// plan reads VROOM's solution back into ours.
func (e *Engine) plan(p Problem, idx locations, m Matrix, sol vroomSolution, zero time.Time) (Plan, error) {
	clock := func(s int) time.Time { return zero.Add(seconds(s)) }
	placed := make([]bool, len(p.Stops))
	var plan Plan
	for _, r := range sol.Routes {
		if r.Vehicle < 1 || r.Vehicle > len(p.Vehicles) {
			return Plan{}, fmt.Errorf("%w: vroom answered vehicle %d, which isn't in the problem", ErrUnavailable, r.Vehicle)
		}
		route := Route{Vehicle: p.Vehicles[r.Vehicle-1].ID}
		var prev vroomStep
		for k, st := range r.Steps {
			switch st.Type {
			case "start":
				route.Departure = clock(st.Arrival)
			case "job":
				if st.ID < 1 || st.ID > len(p.Stops) || placed[st.ID-1] {
					return Plan{}, fmt.Errorf("%w: vroom answered job %d, which isn't in the problem or is twice",
						ErrUnavailable, st.ID)
				}
				placed[st.ID-1] = true
				start := clock(st.Arrival + st.WaitingTime)
				route.Visits = append(route.Visits, Visit{Stop: p.Stops[st.ID-1].ID, Arrival: clock(st.Arrival),
					Start: start, Departure: start.Add(seconds(st.Service)), Travel: seconds(st.Duration - prev.Duration),
					Distance: st.Distance - prev.Distance})
				route.Service += seconds(st.Service)
				route.Waiting += seconds(st.WaitingTime)
			case "break":
				start := clock(st.Arrival + st.WaitingTime)
				route.Breaks = append(route.Breaks, Window{Start: start, End: start.Add(seconds(st.Service))})
				route.Waiting += seconds(st.WaitingTime)
			case "end":
				route.Return = clock(st.Arrival)
			}
			if k == len(r.Steps)-1 {
				route.Travel, route.Distance = seconds(st.Duration), st.Distance
			}
			prev = st
		}
		if route.Return.IsZero() && len(route.Visits) > 0 {
			route.Return = route.Visits[len(route.Visits)-1].Departure
		}
		if len(route.Visits) > 0 {
			plan.Routes = append(plan.Routes, route)
		}
	}
	// Ordered as the problem's vehicles are, whatever order VROOM answered in.
	order := map[string]int{}
	for i, v := range p.Vehicles {
		order[v.ID] = i
	}
	slices.SortFunc(plan.Routes, func(a, b Route) int { return order[a.Vehicle] - order[b.Vehicle] })
	for i, s := range p.Stops {
		if !placed[i] {
			plan.Unassigned = append(plan.Unassigned, Unassigned{Stop: s.ID, Reason: reason(p, s, idx.reachable(m, idx.stop[i]))})
		}
	}
	return plan, nil
}
