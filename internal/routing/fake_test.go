package routing

import (
	"encoding/json/v2"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// fakeValhalla speaks Valhalla's sources_to_targets: each pair's time is a minute per 0.01 degree between them, its
// distance a kilometer per 0.01 degree, and a pair touching a location at latitude 0 has no route (nulls).
type fakeValhalla struct {
	mu       sync.Mutex
	requests []valhallaMatrixRequest
}

func (f *fakeValhalla) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/sources_to_targets" {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		var req valhallaMatrixRequest
		if err := json.UnmarshalRead(r.Body, &req); err != nil || req.Costing != "auto" || req.Units != "kilometers" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error_code":100,"error":"Failed to parse json request"}`))
			return
		}
		f.mu.Lock()
		f.requests = append(f.requests, req)
		f.mu.Unlock()
		rows := make([][]map[string]any, len(req.Sources))
		for i, s := range req.Sources {
			for j, d := range req.Targets {
				cell := map[string]any{"from_index": i, "to_index": j, "time": nil, "distance": nil}
				if s.Lat != 0 && d.Lat != 0 {
					deg := math.Abs(s.Lat-d.Lat) + math.Abs(s.Lon-d.Lon)
					cell["time"] = math.Round(deg / 0.01 * 60)
					cell["distance"] = deg / 0.01
				}
				rows[i] = append(rows[i], cell)
			}
		}
		_ = json.MarshalWrite(w, map[string]any{"sources_to_targets": rows, "units": "kilometers"})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fakeVROOM speaks VROOM's problem and solution, and solves like a very plain VROOM: jobs by priority, highest first,
// then in order, each to the first vehicle that has its skills, room under max_tasks and capacity, and a window it
// reaches in its shift, driving by the problem's own matrix; then each break of a vehicle with jobs, at its window's
// start.
type fakeVROOM struct {
	mu       sync.Mutex
	problems []vroomProblem
	raw      [][]byte // each problem as it came
	status   int      // answer this instead, when set
}

func (f *fakeVROOM) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.status != 0 {
			w.WriteHeader(f.status)
			_, _ = w.Write([]byte(`{"code":2,"error":"Invalid profile: bus."}`))
			return
		}
		var q vroomProblem
		var raw struct {
			Vehicles []map[string]any `json:"vehicles"`
		}
		body, _ := io.ReadAll(r.Body)
		if json.Unmarshal(body, &q) != nil || json.Unmarshal(body, &raw) != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":2,"error":"Invalid JSON object."}`))
			return
		}
		// As VROOM reads it, a max_tasks given as 0 takes no job at all: only one left out has no limit.
		for i, v := range raw.Vehicles {
			if n, ok := v["max_tasks"]; ok && n == float64(0) {
				q.Vehicles[i].MaxTasks = -1
			}
		}
		f.mu.Lock()
		f.problems = append(f.problems, q)
		f.raw = append(f.raw, body)
		f.mu.Unlock()
		_ = json.MarshalWrite(w, solveLikeVROOM(q))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func solveLikeVROOM(q vroomProblem) map[string]any {
	m := q.Matrices["car"]
	type state struct {
		at, clock, travel, dist, load int
		steps                         []map[string]any
	}
	states := make([]*state, len(q.Vehicles))
	for i, v := range q.Vehicles {
		states[i] = &state{at: v.StartIndex, clock: v.TimeWindow[0],
			steps: []map[string]any{{"type": "start", "arrival": v.TimeWindow[0], "duration": 0, "distance": 0}}}
	}
	var unassigned []map[string]any
	jobs := slices.Clone(q.Jobs)
	slices.SortStableFunc(jobs, func(a, b vroomJob) int { return b.Priority - a.Priority })
	for _, j := range jobs {
		done := false
		for i, v := range q.Vehicles {
			s := states[i]
			if !subset(j.Skills, v.Skills) || (v.MaxTasks != 0 && len(s.steps) > v.MaxTasks) ||
				(len(j.Delivery) > 0 && s.load+j.Delivery[0] > v.Capacity[0]) {
				continue
			}
			arrival := s.clock + m.Durations[s.at][j.LocationIndex]
			start, ok := arrival, len(j.TimeWindows) == 0
			for _, w := range j.TimeWindows {
				if arrival <= w[1] {
					start, ok = max(arrival, w[0]), true
					break
				}
			}
			if !ok || start+j.Service > v.TimeWindow[1] {
				continue
			}
			s.travel += m.Durations[s.at][j.LocationIndex]
			s.dist += m.Distances[s.at][j.LocationIndex]
			s.steps = append(s.steps, map[string]any{"type": "job", "id": j.ID, "arrival": arrival, "duration": s.travel,
				"distance": s.dist, "service": j.Service, "waiting_time": start - arrival})
			s.at, s.clock = j.LocationIndex, start+j.Service
			if len(j.Delivery) > 0 {
				s.load += j.Delivery[0]
			}
			done = true
			break
		}
		if !done {
			unassigned = append(unassigned, map[string]any{"id": j.ID, "type": "job"})
		}
	}
	var routes []map[string]any
	for i, v := range q.Vehicles {
		s := states[i]
		if len(s.steps) == 1 {
			continue
		}
		for _, b := range v.Breaks {
			s.steps = append(s.steps, map[string]any{"type": "break", "id": b.ID, "arrival": b.TimeWindows[0][0],
				"duration": s.travel, "distance": s.dist, "service": b.Service, "waiting_time": 0})
		}
		if v.EndIndex != nil {
			s.travel += m.Durations[s.at][*v.EndIndex]
			s.dist += m.Distances[s.at][*v.EndIndex]
			s.steps = append(s.steps, map[string]any{"type": "end", "arrival": s.clock + m.Durations[s.at][*v.EndIndex],
				"duration": s.travel, "distance": s.dist})
		}
		routes = append(routes, map[string]any{"vehicle": v.ID, "steps": s.steps})
	}
	return map[string]any{"code": 0, "routes": routes, "unassigned": unassigned}
}

func subset(need, have []int) bool {
	for _, n := range need {
		if !slices.Contains(have, n) {
			return false
		}
	}
	return true
}
