package routing

import (
	"os"
	"testing"
	"time"
)

// TestEngineAgainstTheRealSidecars plans a day in the demo region with the real Valhalla and VROOM: opt in by naming
// them, as `docker compose --profile routing up -d` runs them,
//
//	HARBINGER_TEST_ROUTING_TRAVEL_URL=http://127.0.0.1:8002 HARBINGER_TEST_ROUTING_SOLVER_URL=http://127.0.0.1:3100 \
//	  go test ./internal/routing -run RealSidecars
//
// Skipped otherwise: CI runs the fakes, which speak the same formats.
func TestEngineAgainstTheRealSidecars(t *testing.T) {
	t.Parallel()
	travel, solver := os.Getenv("HARBINGER_TEST_ROUTING_TRAVEL_URL"), os.Getenv("HARBINGER_TEST_ROUTING_SOLVER_URL")
	if travel == "" || solver == "" {
		t.Skip("set HARBINGER_TEST_ROUTING_TRAVEL_URL and HARBINGER_TEST_ROUTING_SOLVER_URL to run against the sidecars")
	}
	// Wilmington and Newark, Delaware, on real roads, out of a depot near Elsmere.
	depot := Location{Lat: 39.7393, Lon: -75.5980}
	shift := Window{Start: at(8, 0), End: at(17, 0)}
	p := Problem{
		Vehicles: []Vehicle{
			{ID: "vehicle_a", Start: depot, End: &depot, Shift: shift, Skills: []string{"lift"}},
			{ID: "vehicle_b", Start: depot, End: &depot, Shift: shift, MaxStops: 2},
		},
		Stops: []Stop{
			{ID: "wilmington", Location: Location{Lat: 39.7459, Lon: -75.5466}, Service: 30 * time.Minute},
			{ID: "newark", Location: Location{Lat: 39.6837, Lon: -75.7497}, Service: 30 * time.Minute,
				Windows: []Window{{Start: at(13, 0), End: at(15, 0)}}},
			{ID: "pike-creek", Location: Location{Lat: 39.7329, Lon: -75.6944}, Service: 30 * time.Minute, Vehicle: "vehicle_b"},
			{ID: "hockessin", Location: Location{Lat: 39.7876, Lon: -75.6966}, Service: 30 * time.Minute, Skills: []string{"lift"}},
			{ID: "nowhere", Location: Location{Lat: 39.70, Lon: -75.70}, Service: 30 * time.Minute, Skills: []string{"crane"}},
		},
	}
	plan, err := NewEngine(NewValhalla(travel, nil), solver, nil).Solve(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	placed := map[string]Visit{}
	for _, r := range plan.Routes {
		for _, v := range r.Visits {
			placed[v.Stop] = v
			if v.Travel <= 0 || v.Distance <= 0 {
				t.Errorf("%s: %s and %d m from the stop before, want real roads", v.Stop, v.Travel, v.Distance)
			}
			if v.Stop == "pike-creek" && r.Vehicle != "vehicle_b" {
				t.Errorf("pike-creek is on %s, want its pinned vehicle_b", r.Vehicle)
			}
			if v.Stop == "hockessin" && r.Vehicle != "vehicle_a" {
				t.Errorf("hockessin is on %s, want vehicle_a, which has the lift", r.Vehicle)
			}
		}
		t.Logf("%s: %v, %s driving, %d m", r.Vehicle, stops(r), r.Travel, r.Distance)
	}
	if len(placed) != 4 {
		t.Errorf("placed %d stops, want 4", len(placed))
	}
	if newark, ok := placed["newark"]; !ok || newark.Start.Before(at(13, 0)) || newark.Start.After(at(15, 0)) {
		t.Errorf("newark starts %v, want in its window", newark.Start)
	}
	if len(plan.Unassigned) != 1 || plan.Unassigned[0].Stop != "nowhere" {
		t.Errorf("unassigned %+v, want the stop needing a crane", plan.Unassigned)
	}
}
