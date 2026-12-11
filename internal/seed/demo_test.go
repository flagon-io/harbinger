package seed_test

import (
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
)

// The demo is unmistakably sample data: its workspace is marked so (the app says it beside your role), its people are made up on example.com with no
// password, a seeded account owns it, and every place is inside the routing engine's map, each customer its own.
func TestDemo(t *testing.T) {
	t.Parallel()
	if !seed.Demo.SampleData || !strings.HasPrefix(seed.Demo.Name, "Demo: ") {
		t.Errorf("%+v: not labelled sample data", seed.Demo)
	}
	for _, a := range seed.Accounts {
		for _, m := range a.Memberships {
			if m.Workspace.ID != seed.Demo.ID && m.Workspace.SampleData {
				t.Errorf("%s: sample data outside the demo", m.Workspace.Slug)
			}
		}
	}
	owned := false
	for _, m := range seed.Avery.Memberships {
		owned = owned || m.Workspace.ID == seed.Demo.ID && m.Role == auth.RoleOwner
	}
	if !owned {
		t.Error("no seeded account owns the demo, to invite its real owners")
	}
	ids := map[string]bool{}
	for _, a := range seed.Everyone() {
		if ids[a.ID.String()] {
			t.Errorf("%s: an ID another seeded person has", a.Name)
		}
		ids[a.ID.String()] = true
	}
	for _, p := range seed.DemoPeople {
		if !p.Sample || p.Password != "" || !strings.HasSuffix(p.Email, "@example.com") ||
			len(p.Memberships) != 1 || p.Memberships[0].Workspace.ID != seed.Demo.ID {
			t.Errorf("%+v: not a made-up person of the demo's alone", p)
		}
	}
	if len(seed.DemoCustomers) != 60 {
		t.Errorf("%d customers, want 60", len(seed.DemoCustomers))
	}
	seen := map[string]bool{}
	for _, c := range seed.DemoCustomers {
		pt := c.Place.Point
		if pt.Latitude < 39.62 || pt.Latitude > 39.82 || pt.Longitude < -75.80 || pt.Longitude > -75.50 {
			t.Errorf("%s: %v is outside the map", c.Name, pt)
		}
		if seen[c.ID.String()] || seen[c.Place.ID.String()] || seen[c.Email] || !strings.HasSuffix(c.Email, "@example.com") {
			t.Errorf("%s: an ID or an address another has, or not on example.com", c.Name)
		}
		seen[c.ID.String()], seen[c.Place.ID.String()], seen[c.Email] = true, true, true
	}
}
