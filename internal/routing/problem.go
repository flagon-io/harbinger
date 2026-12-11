package routing

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// validate checks what both solvers rely on: IDs present and unique, windows the right way round, places on the
// earth, and a stop pinned to a vehicle that's in the problem.
func validate(p Problem) error {
	vehicles := map[string]bool{}
	for _, v := range p.Vehicles {
		if v.ID == "" {
			return fmt.Errorf("%w: a vehicle has no ID", ErrInvalid)
		}
		if vehicles[v.ID] {
			return fmt.Errorf("%w: vehicle %q is given twice", ErrInvalid, v.ID)
		}
		vehicles[v.ID] = true
		if v.Shift.Start.IsZero() || v.Shift.End.Before(v.Shift.Start) {
			return fmt.Errorf("%w: vehicle %q's shift has no start, or ends before it starts", ErrInvalid, v.ID)
		}
		if !onEarth(v.Start) || (v.End != nil && !onEarth(*v.End)) {
			return fmt.Errorf("%w: vehicle %q starts or ends off the earth", ErrInvalid, v.ID)
		}
		if v.Capacity < 0 || v.MaxStops < 0 {
			return fmt.Errorf("%w: vehicle %q's capacity or most stops is negative", ErrInvalid, v.ID)
		}
		for _, b := range v.Breaks {
			if b.Length < 0 || b.Window.End.Before(b.Window.Start) {
				return fmt.Errorf("%w: vehicle %q has a break ending before it starts, or of a negative length",
					ErrInvalid, v.ID)
			}
		}
	}
	stops := map[string]bool{}
	for _, s := range p.Stops {
		if s.ID == "" {
			return fmt.Errorf("%w: a stop has no ID", ErrInvalid)
		}
		if stops[s.ID] {
			return fmt.Errorf("%w: stop %q is given twice", ErrInvalid, s.ID)
		}
		stops[s.ID] = true
		if !onEarth(s.Location) {
			return fmt.Errorf("%w: stop %q is off the earth", ErrInvalid, s.ID)
		}
		if s.Service < 0 || s.Load < 0 {
			return fmt.Errorf("%w: stop %q's service or load is negative", ErrInvalid, s.ID)
		}
		if s.Priority < 0 || s.Priority > 100 {
			return fmt.Errorf("%w: stop %q's priority isn't 0 to 100", ErrInvalid, s.ID)
		}
		for _, w := range s.Windows {
			if w.End.Before(w.Start) {
				return fmt.Errorf("%w: stop %q has a window ending before it starts", ErrInvalid, s.ID)
			}
		}
	}
	return nil
}

func onEarth(l Location) bool {
	return !math.IsNaN(l.Lat) && !math.IsNaN(l.Lon) && l.Lat >= -90 && l.Lat <= 90 && l.Lon >= -180 && l.Lon <= 180
}

// eligible says whether vehicle v may take stop s at all: its pin and its skills.
func eligible(v Vehicle, s Stop) bool {
	if s.Vehicle != "" && s.Vehicle != v.ID {
		return false
	}
	for _, skill := range s.Skills {
		if !slices.Contains(v.Skills, skill) {
			return false
		}
	}
	return true
}

// reason says, in words, why stop s couldn't be placed, from what's knowable without the solver: no vehicle may take
// it, no road reaches it, or none of its windows meets a shift that may. Otherwise the day was full.
func reason(p Problem, s Stop, reachable bool) string {
	if !reachable {
		return "no road reaches it from the vehicles' starts"
	}
	if s.Vehicle != "" && !slices.ContainsFunc(p.Vehicles, func(v Vehicle) bool { return v.ID == s.Vehicle }) {
		return fmt.Sprintf("it's pinned to vehicle %s, which isn't on the road", s.Vehicle)
	}
	var able []Vehicle
	for _, v := range p.Vehicles {
		if eligible(v, s) {
			able = append(able, v)
		}
	}
	if len(able) == 0 {
		if s.Vehicle != "" {
			return fmt.Sprintf("its vehicle, %s, lacks a skill it needs (%s)", s.Vehicle, strings.Join(s.Skills, ", "))
		}
		return fmt.Sprintf("no vehicle has every skill it needs (%s)", strings.Join(s.Skills, ", "))
	}
	if len(s.Windows) > 0 && !slices.ContainsFunc(able, func(v Vehicle) bool {
		return slices.ContainsFunc(s.Windows, func(w Window) bool { return overlaps(w, v.Shift, s.Service) })
	}) {
		return "none of its time windows falls in the shift of a vehicle that can take it"
	}
	if s.Load > 0 && !slices.ContainsFunc(able, func(v Vehicle) bool { return v.Capacity == 0 || v.Capacity >= s.Load }) {
		return "its load is more than any vehicle that can take it carries"
	}
	return "the day is full: no route that can take it has the time, the capacity or the stops left for it"
}

// overlaps says whether a job of length service can start in w and finish within shift.
func overlaps(w, shift Window, service time.Duration) bool {
	start := maxTime(w.Start, shift.Start)
	return !start.After(w.End) && !start.Add(service).After(shift.End)
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// locations lists every place in p once per use: each vehicle's start, then its end if it has one, then each stop.
// The indexes say where each is.
type locations struct {
	all   []Location
	start []int // by vehicle
	end   []int // by vehicle, -1 for none
	stop  []int // by stop
}

func index(p Problem) locations {
	var l locations
	for _, v := range p.Vehicles {
		l.start = append(l.start, len(l.all))
		l.all = append(l.all, v.Start)
		if v.End != nil {
			l.end = append(l.end, len(l.all))
			l.all = append(l.all, *v.End)
		} else {
			l.end = append(l.end, -1)
		}
	}
	for _, s := range p.Stops {
		l.stop = append(l.stop, len(l.all))
		l.all = append(l.all, s.Location)
	}
	return l
}

// reachable says whether stop i (its location index) is reachable from, and back to, some vehicle's start.
func (l locations) reachable(m Matrix, i int) bool {
	for _, s := range l.start {
		if m.Durations[s][i] < Unreachable && m.Durations[i][s] < Unreachable {
			return true
		}
	}
	return len(l.start) == 0
}
