package routing_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// seededPlan is what the seed test reads of a route plan.
type seededPlan struct {
	ID      string `json:"id"`
	Day     string `json:"day"`
	Applied bool   `json:"applied"`
}

// seededTerritory is what the seed test reads of a territory.
type seededTerritory struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// The demo's territories and route plans are seeded once: one applied plan a day of visits, which seeding again, in
// either mode, leaves the day's, and territories that a reset puts back as written, out of the trash, without
// changing one that's as written. Another workspace sees none of it.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	jobs := seed.DemoJobs(time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC))
	plans := seed.DemoRoutePlans(jobs)
	sd := a.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}, seed.DemoTerritories,
		func() []seed.RoutePlan { return plans })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	territories := decode[[]seededTerritory](t, a.do(ws, http.MethodGet, "/territories", ""))
	if len(territories) != len(seed.DemoTerritories) {
		t.Fatalf("%d territories, want %d", len(territories), len(seed.DemoTerritories))
	}
	for _, tr := range territories {
		if tr.Version != 1 {
			t.Errorf("%s: version %d after seeding again", tr.ID, tr.Version)
		}
	}
	got := decode[[]seededPlan](t, a.do(ws, http.MethodGet, "/route-plans?limit=100", ""))
	days := map[string]int{}
	for _, p := range got {
		days[p.Day]++
		if !p.Applied {
			t.Errorf("%s: not applied", p.ID)
		}
	}
	if len(days) != len(plans) {
		t.Errorf("plans for %d days, want %d", len(days), len(plans))
	}
	for d, n := range days {
		if n != 1 {
			t.Errorf("%s: %d plans, seeding again made more", d, n)
		}
	}

	gone := seed.DemoTerritories[0].ID.String()
	if rec := a.do(ws, http.MethodDelete, "/territories/"+gone, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(ws, http.MethodGet, "/territories/"+gone, ""); rec.Code != http.StatusOK {
		t.Errorf("a territory after a reset: %d", rec.Code)
	}
	if got := decode[[]seededTerritory](t, a.do(other, http.MethodGet, "/territories", "")); len(got) != 0 {
		t.Errorf("another workspace sees %d territories", len(got))
	}
	if got := decode[[]seededPlan](t, a.do(other, http.MethodGet, "/route-plans", "")); len(got) != 0 {
		t.Errorf("another workspace sees %d plans", len(got))
	}
}
