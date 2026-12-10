package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/routing"
)

// runRouting is `harbinger routing check`: plans a small made-up day with the routing this process is configured with
// (ROUTING_TRAVEL_URL, ROUTING_SOLVER_URL), and says what it got. Run from an API Machine, it proves the routing engine
// answers over the private network: a matrix from Valhalla, then a solve by VROOM (docs/engineering/routing.md). An
// engine that's configured and doesn't answer is an error, never a straight line.
func runRouting(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) != 1 || args[0] != "check" {
		return errors.New("usage: harbinger routing check")
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	c, err := routing.LoadConfig(getenv, env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if c.Engine() {
		// The travel alone first, so a failure says which sidecar it was.
		m, err := routing.NewValhalla(c.URL, nil).Matrix(ctx, []routing.Location{checkDepot, checkStops[0].Location})
		if err != nil {
			return fmt.Errorf("the matrix: %w", err)
		}
		_, _ = fmt.Fprintf(out, "matrix: depot to %s, %ds and %dm by road\n", checkStops[0].ID, m.Durations[0][1],
			m.Distances[0][1])
	} else {
		_, _ = fmt.Fprintln(out, "no routing engine is configured (ROUTING_TRAVEL_URL is none): planning on straight lines")
	}
	plan, err := c.Solver(nil).Solve(ctx, checkProblem())
	if err != nil {
		return fmt.Errorf("the solve: %w", err)
	}
	for _, r := range plan.Routes {
		_, _ = fmt.Fprintf(out, "route %s: %d stops, %s to %s, %s driving, %.1f km\n", r.Vehicle, len(r.Visits),
			r.Departure.Format("15:04"), r.Return.Format("15:04"), r.Travel, float64(r.Distance)/1000)
		for _, v := range r.Visits {
			_, _ = fmt.Fprintf(out, "  %s: arrive %s, start %s, leave %s (%s, %dm from the last)\n", v.Stop,
				v.Arrival.Format("15:04"), v.Start.Format("15:04"), v.Departure.Format("15:04"), v.Travel, v.Distance)
		}
	}
	for _, u := range plan.Unassigned {
		_, _ = fmt.Fprintf(out, "unassigned %s: %s\n", u.Stop, u.Reason)
	}
	if len(plan.Routes) == 0 {
		return errors.New("the solve placed no stops")
	}
	return nil
}

// The check's made-up day, in the demo region (New Castle County, Delaware: docs/engineering/routing.md#the-region):
// two vehicles out of one depot, and stops on real roads, one pinned, one in an afternoon window, one needing a skill.
var (
	checkDepot = routing.Location{Lat: 39.7393, Lon: -75.5980}
	checkStops = []routing.Stop{
		{ID: "wilmington", Location: routing.Location{Lat: 39.7459, Lon: -75.5466}},
		{ID: "newark", Location: routing.Location{Lat: 39.6837, Lon: -75.7497}},
		{ID: "pike-creek", Location: routing.Location{Lat: 39.7329, Lon: -75.6944}, Vehicle: "vehicle-2"},
		{ID: "hockessin", Location: routing.Location{Lat: 39.7876, Lon: -75.6966}, Skills: []string{"lift"}},
		{ID: "brandywine", Location: routing.Location{Lat: 39.8002, Lon: -75.5468}},
		{ID: "bear", Location: routing.Location{Lat: 39.6293, Lon: -75.6582}},
	}
)

func checkProblem() routing.Problem {
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(13 * time.Hour) // 08:00 on the US east coast
	shift := routing.Window{Start: day, End: day.Add(9 * time.Hour)}
	stops := make([]routing.Stop, len(checkStops))
	copy(stops, checkStops)
	for i := range stops {
		stops[i].Service = 45 * time.Minute
	}
	stops[1].Windows = []routing.Window{{Start: day.Add(5 * time.Hour), End: day.Add(7 * time.Hour)}}
	return routing.Problem{
		Vehicles: []routing.Vehicle{
			{ID: "vehicle-1", Start: checkDepot, End: &checkDepot, Shift: shift, Skills: []string{"lift"}, MaxStops: 4},
			{ID: "vehicle-2", Start: checkDepot, End: &checkDepot, Shift: shift, MaxStops: 4},
		},
		Stops: stops,
	}
}
