package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/offline"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/routing/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's territories (seed.DemoTerritories), at the seed's
// fixed IDs, and the route plans of its technicians' days (seed.DemoRoutePlans, from the jobs as today makes them):
// each day's visits as they're booked, in the order of each technician's day, from seed.DemoDepot, applied, with
// travel measured on straight lines. It writes in the workspace's tenant, its own tables only, and records each plan's
// event as planning does.
func (s *Service) Seeder(ws seed.Workspace, territories []seed.Territory, plans func() []seed.RoutePlan) seed.Seeder {
	return seeder{s: s, ws: ws, territories: territories, plans: plans}
}

type seeder struct {
	s           *Service
	ws          seed.Workspace
	territories []seed.Territory
	plans       func() []seed.RoutePlan
}

// Shift bounds of the seeded plans, in minutes after midnight: the technicians' calendar's hours.
const seedShiftStart, seedShiftEnd = 8 * 60, 17 * 60

// Seed implements seed.Seeder. seed.Missing makes each territory that doesn't exist yet and leaves one that does as it
// is; seed.Reset puts each back as written, out of the trash. A plan is a record that's never changed: a day whose
// newest plan already says what the seed would is left as it is, in either mode, and a day whose visits moved since
// gets a new plan, which is then the day's.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, t := range sd.territories {
			if err := sd.territory(ctx, q, mode, t); err != nil {
				return fmt.Errorf("%s: %w", t.ID, err)
			}
		}
		for _, p := range sd.plans() {
			if err := sd.plan(ctx, tx, q, p); err != nil {
				return fmt.Errorf("the plan of %s: %w", p.Day, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's routes: %w", sd.ws.Slug, err)
	}
	return nil
}

func (sd seeder) territory(ctx context.Context, q *store.Queries, mode seed.Mode, t seed.Territory) error {
	days := make([]int16, 0, len(t.RouteDays))
	for _, d := range t.RouteDays {
		days = append(days, int16(d)) //nolint:gosec // an ISO weekday
	}
	techs := make([]uuid.UUID, 0, len(t.Technicians))
	for _, i := range t.Technicians {
		techs = append(techs, seed.DemoTechnicians[i].ID.UUID())
	}
	depot := seed.DemoDepot
	n, err := q.InsertTerritory(ctx, store.InsertTerritoryParams{ID: t.ID.UUID(), Name: t.Name, Color: t.Color,
		PostalCodes: t.PostalCodes, RouteDays: days, TechnicianIds: techs, DepotLongitude: &depot.Longitude,
		DepotLatitude: &depot.Latitude})
	if err != nil || n == 1 || mode != seed.Reset {
		return err
	}
	restored, err := q.RestoreSeededTerritory(ctx, t.ID.UUID())
	if err != nil {
		return err
	}
	have, err := q.GetTerritory(ctx, t.ID.UUID())
	if err != nil {
		return err
	}
	if restored == 0 && have.Name == t.Name && have.Color == t.Color && slices.Equal(have.PostalCodes, t.PostalCodes) &&
		len(have.Area) == 0 && slices.Equal(have.RouteDays, days) && slices.Equal(have.TechnicianIds, techs) &&
		have.DepotLongitude != nil && *have.DepotLongitude == depot.Longitude && have.DepotLatitude != nil &&
		*have.DepotLatitude == depot.Latitude {
		return nil // as written
	}
	_, err = q.UpdateTerritory(ctx, store.UpdateTerritoryParams{ID: t.ID.UUID(), Name: t.Name, Color: t.Color,
		PostalCodes: t.PostalCodes, RouteDays: days, TechnicianIds: techs, DepotLongitude: &depot.Longitude,
		DepotLatitude: &depot.Latitude})
	return err
}

// plan keeps p's day as a plan, unless the day's newest plan already says the same.
func (sd seeder) plan(ctx context.Context, tx pgx.Tx, q *store.Queries, p seed.RoutePlan) error {
	loc, err := localtime.Location(seed.DemoZone)
	if err != nil {
		return err
	}
	day, err := time.ParseInLocation(dateLayout, p.Day, loc)
	if err != nil {
		return err
	}
	routes, err := seededRoutes(ctx, p, loc)
	if err != nil {
		return err
	}
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	newest, err := q.NewestPlan(ctx, store.NewestPlanParams{Day: date})
	switch {
	case err == nil:
		have, err := q.GetPlan(ctx, newest)
		if err != nil {
			return err
		}
		var kept []PlanRoute
		if err := json.Unmarshal(have.Routes, &kept); err != nil {
			return err
		}
		if sameStops(kept, routes) {
			return nil
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	techs := make([]uuid.UUID, 0, len(seed.DemoTechnicians))
	for _, t := range seed.DemoTechnicians {
		techs = append(techs, t.ID.UUID())
	}
	routesJSON, err := json.Marshal(routes)
	if err != nil {
		return err
	}
	id, now := uuid.NewV7(), time.Now().UTC()
	depot := seed.DemoDepot
	if _, err := q.InsertPlan(ctx, store.InsertPlanParams{ID: id, Day: date, Zone: seed.DemoZone, TechnicianIds: techs,
		ResourceIds: []uuid.UUID{}, DepotLongitude: depot.Longitude, DepotLatitude: depot.Latitude,
		ShiftStart: seedShiftStart, ShiftEnd: seedShiftEnd, Applied: true, AppliedAt: &now, Travel: "straight_lines",
		Routes: routesJSON, Unassigned: []byte("[]"), Off: []byte("[]")}); err != nil {
		return err
	}
	saved, err := q.GetPlan(ctx, id)
	if err != nil {
		return err
	}
	plan, err := toPlan(saved)
	if err != nil {
		return err
	}
	return sd.s.recordPlan(ctx, tx, plan)
}

// seededRoutes are p's routes as a plan keeps them: each technician's stops at the times they're booked, with the
// travel between them on straight lines, the way the engine measures it without roads.
func seededRoutes(ctx context.Context, p seed.RoutePlan, loc *time.Location) ([]PlanRoute, error) {
	routes := make([]PlanRoute, 0, len(p.Routes))
	depot := seed.DemoDepot
	home := engine.Location{Lat: depot.Latitude, Lon: depot.Longitude}
	for _, r := range p.Routes {
		if len(r.Stops) == 0 {
			continue
		}
		res := seed.DemoResources[r.Technician]
		at := []engine.Location{home}
		for _, j := range r.Stops {
			pt := j.Customer.Place.Point
			at = append(at, engine.Location{Lat: pt.Latitude, Lon: pt.Longitude})
		}
		m, err := engine.StraightLine{}.Matrix(ctx, at)
		if err != nil {
			return nil, err
		}
		route := PlanRoute{ResourceID: res.ID, TechnicianID: new(res.Person.ID), Name: res.Person.Name,
			Start: offline.Point{Longitude: depot.Longitude, Latitude: depot.Latitude}, Breaks: []PlanBreak{},
			Stops: make([]PlanStop, 0, len(r.Stops))}
		var free time.Time // when the technician is free to drive to the next stop
		for i, j := range r.Stops {
			start, err := time.ParseInLocation(localLayout, j.Start, loc)
			if err != nil {
				return nil, err
			}
			travel := time.Duration(m.Durations[i][i+1]) * time.Second
			arrival := start
			if i == 0 {
				route.Departure = start.Add(-travel).UTC()
			} else if a := free.Add(travel); a.Before(start) {
				arrival = a
				route.WaitingSeconds += int64(start.Sub(a) / time.Second)
			}
			end := start.Add(time.Duration(j.Duration) * time.Second)
			free = end
			pt := j.Customer.Place.Point
			route.Stops = append(route.Stops, PlanStop{Position: i + 1, JobID: j.ID, JobVersion: 1,
				Summary: j.Summary, CustomerName: j.Customer.Name, Address: j.Customer.Place.Address(),
				Point: offline.Point{Longitude: pt.Longitude, Latitude: pt.Latitude}, Arrival: arrival.UTC(),
				Start: start.UTC(), Departure: end.UTC(), Local: j.Start, TravelSeconds: int64(travel / time.Second),
				DistanceMeters: m.Distances[i][i+1], DurationSeconds: j.Duration})
			route.TravelSeconds += int64(travel / time.Second)
			route.DistanceMeters += m.Distances[i][i+1]
			route.ServiceSeconds += j.Duration
		}
		last := len(r.Stops)
		back := time.Duration(m.Durations[last][0]) * time.Second
		route.Return = free.Add(back).UTC()
		route.TravelSeconds += int64(back / time.Second)
		route.DistanceMeters += m.Distances[last][0]
		routes = append(routes, route)
	}
	return routes, nil
}

// sameStops says whether two plans' routes visit the same jobs, with the same technicians, at the same times.
func sameStops(a, b []PlanRoute) bool {
	key := func(rs []PlanRoute) []string {
		var out []string
		for _, r := range rs {
			for _, st := range r.Stops {
				out = append(out, r.ResourceID.String()+" "+st.JobID.String()+" "+st.Local)
			}
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(key(a), key(b))
}
