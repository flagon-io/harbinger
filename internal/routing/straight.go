package routing

import (
	"context"
	"math"
	"slices"
	"time"
)

// StraightLine is a Router with no roads: the distance as the crow flies, stretched by Detour for the roads' bends,
// driven at Speed. What the fallback plans with when there's no routing engine.
type StraightLine struct {
	// Speed is meters a second; zero is 11 (about 40 km/h, driving in town).
	Speed float64
	// Detour stretches the straight line for the roads' bends; zero is 1.3.
	Detour float64
}

// Matrix gives the straight-line travel between every pair of locations.
func (r StraightLine) Matrix(_ context.Context, locations []Location) (Matrix, error) {
	speed, detour := r.Speed, r.Detour
	if speed <= 0 {
		speed = 11
	}
	if detour <= 0 {
		detour = 1.3
	}
	m := Matrix{Durations: make([][]int, len(locations)), Distances: make([][]int, len(locations))}
	for i, a := range locations {
		m.Durations[i] = make([]int, len(locations))
		m.Distances[i] = make([]int, len(locations))
		for j, b := range locations {
			meters := haversine(a, b) * detour
			m.Distances[i][j] = int(math.Round(meters))
			m.Durations[i][j] = int(math.Round(meters / speed))
		}
	}
	return m, nil
}

// haversine is the great-circle distance between a and b, in meters.
func haversine(a, b Location) float64 {
	const earth = 6371008.8
	rad := math.Pi / 180
	dLat, dLon := (b.Lat-a.Lat)*rad, (b.Lon-a.Lon)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earth * math.Asin(math.Min(1, math.Sqrt(h)))
}

// NearestNeighbour plans greedily: again and again, among the stops of the highest priority left, the vehicle and stop
// whose job can start soonest, among those that keep every rule (its skills and pin, a window, the shift, a break
// taken before a job that would run past the break's latest start, back to the end in time, capacity and most stops)
// and leave every stop pinned to that vehicle with a window still able to start in it.
// Quick and plain, and far from optimal: the fallback, not the engine.
type NearestNeighbour struct {
	Router Router
}

// Straight is the fallback solver: nearest neighbour on straight lines.
func Straight() Solver { return NearestNeighbour{Router: StraightLine{}} }

type day struct {
	at    int // location index
	clock time.Time
	load  int
	taken []bool // by break
	route Route
}

// leg is a stop's place in a vehicle's day, as the fallback would put it: the breaks taken first, then the drive.
type leg struct {
	breaks  []int // the vehicle's breaks taken before the drive, by index
	leave   time.Time
	arrival time.Time
	start   time.Time
}

// next is when vehicle v, its day as d, could do stop s, driving travel seconds to it, and whether it can at all.
func next(v Vehicle, d *day, s Stop, travel int) (leg, bool) {
	l := leg{leave: d.clock}
	for {
		l.arrival = l.leave.Add(seconds(travel))
		start, ok := startIn(s.Windows, l.arrival)
		if !ok {
			return l, false
		}
		l.start = start
		// A break not yet taken whose latest start the job would run past is taken first, then the drive.
		due := -1
		for bi, b := range v.Breaks {
			if !d.taken[bi] && !slices.Contains(l.breaks, bi) && start.Add(s.Service).After(b.Window.End) &&
				(due < 0 || b.Window.End.Before(v.Breaks[due].Window.End)) {
				due = bi
			}
		}
		if due < 0 {
			return l, true
		}
		b := v.Breaks[due]
		from := maxTime(l.leave, b.Window.Start)
		if from.After(b.Window.End) {
			return l, false // too late for the break
		}
		l.breaks = append(l.breaks, due)
		l.leave = from.Add(b.Length)
	}
}

// Solve plans p.
func (n NearestNeighbour) Solve(ctx context.Context, p Problem) (Plan, error) {
	if err := validate(p); err != nil {
		return Plan{}, err
	}
	idx := index(p)
	m, err := n.Router.Matrix(ctx, idx.all)
	if err != nil {
		return Plan{}, err
	}
	days := make([]day, len(p.Vehicles))
	for i, v := range p.Vehicles {
		days[i] = day{at: idx.start[i], clock: v.Shift.Start, taken: make([]bool, len(v.Breaks)),
			route: Route{Vehicle: v.ID, Departure: v.Shift.Start}}
	}
	placed := make([]bool, len(p.Stops))
	for {
		bestV, bestS := -1, -1
		var best leg
		var bestGap time.Duration
		for vi, v := range p.Vehicles {
			d := &days[vi]
			if v.MaxStops > 0 && len(d.route.Visits) >= v.MaxStops {
				continue
			}
			for si, s := range p.Stops {
				if placed[si] || !eligible(v, s) || (v.Capacity > 0 && d.load+s.Load > v.Capacity) {
					continue
				}
				travel := m.Durations[d.at][idx.stop[si]]
				if travel >= Unreachable {
					continue
				}
				l, ok := next(v, d, s, travel)
				if !ok {
					continue
				}
				back := l.start.Add(s.Service)
				if e := idx.end[vi]; e >= 0 {
					if m.Durations[idx.stop[si]][e] >= Unreachable {
						continue
					}
					back = back.Add(seconds(m.Durations[idx.stop[si]][e]))
				}
				if back.After(v.Shift.End) || strands(p, idx, m, placed, v, si, l.start.Add(s.Service)) {
					continue
				}
				gap := l.start.Sub(d.clock)
				if bestV < 0 || s.Priority > p.Stops[bestS].Priority ||
					s.Priority == p.Stops[bestS].Priority && gap < bestGap {
					bestV, bestS, best, bestGap = vi, si, l, gap
				}
			}
		}
		if bestV < 0 {
			break
		}
		d, v, s := &days[bestV], p.Vehicles[bestV], p.Stops[bestS]
		for _, bi := range best.breaks {
			b := v.Breaks[bi]
			from := maxTime(d.clock, b.Window.Start)
			d.route.Breaks = append(d.route.Breaks, Window{Start: from, End: from.Add(b.Length)})
			d.route.Waiting += from.Sub(d.clock)
			d.clock = from.Add(b.Length)
			d.taken[bi] = true
		}
		from, to := d.at, idx.stop[bestS]
		d.route.Visits = append(d.route.Visits, Visit{Stop: s.ID, Arrival: best.arrival, Start: best.start,
			Departure: best.start.Add(s.Service), Travel: seconds(m.Durations[from][to]), Distance: m.Distances[from][to]})
		d.route.Travel += seconds(m.Durations[from][to])
		d.route.Distance += m.Distances[from][to]
		d.route.Service += s.Service
		d.route.Waiting += best.start.Sub(best.arrival)
		d.at, d.clock, d.load = to, best.start.Add(s.Service), d.load+s.Load
		placed[bestS] = true
	}
	var plan Plan
	for vi := range days {
		d := &days[vi]
		if len(d.route.Visits) == 0 {
			continue
		}
		d.route.Return = d.clock
		if e := idx.end[vi]; e >= 0 {
			d.route.Travel += seconds(m.Durations[d.at][e])
			d.route.Distance += m.Distances[d.at][e]
			d.route.Return = d.clock.Add(seconds(m.Durations[d.at][e]))
		}
		plan.Routes = append(plan.Routes, d.route)
	}
	for si, s := range p.Stops {
		if !placed[si] {
			plan.Unassigned = append(plan.Unassigned, Unassigned{Stop: s.ID, Reason: reason(p, s, idx.reachable(m, idx.stop[si]))})
		}
	}
	return plan, nil
}

// strands says whether vehicle v doing stop si, done at done, would leave a stop held for v in a window (one kept
// where it is) unable to start in it: the greedy never takes work that pushes a booked visit out of its time.
func strands(p Problem, idx locations, m Matrix, placed []bool, v Vehicle, si int, done time.Time) bool {
	for oi, o := range p.Stops {
		if oi == si || placed[oi] || o.Vehicle != v.ID || len(o.Windows) == 0 {
			continue
		}
		travel := m.Durations[idx.stop[si]][idx.stop[oi]]
		if travel >= Unreachable {
			continue
		}
		if _, ok := startIn(o.Windows, done.Add(seconds(travel))); !ok {
			return true
		}
	}
	return false
}

// startIn is the soonest a job arriving at arrival can start in one of windows: arrival itself with none.
func startIn(windows []Window, arrival time.Time) (time.Time, bool) {
	if len(windows) == 0 {
		return arrival, true
	}
	var best time.Time
	found := false
	for _, w := range windows {
		if arrival.After(w.End) {
			continue
		}
		start := maxTime(arrival, w.Start)
		if !found || start.Before(best) {
			best, found = start, true
		}
	}
	return best, found
}

func seconds(s int) time.Duration { return time.Duration(s) * time.Second }
