package seed_test

import (
	"testing"

	"github.com/flagon-io/harbinger/internal/seed"
)

// Harbinger's own workspace holds a working company's records: businesses at their offices, deals at every stage of
// its pipeline with them, and IDs that are never the demo's, so seeding one never touches the other.
func TestHarbingersRecords(t *testing.T) {
	t.Parallel()
	ids := map[string]string{}
	claim := func(what, id string) {
		if other, taken := ids[id]; taken {
			t.Errorf("%s's ID %s is %s's too", what, id, other)
		}
		ids[id] = what
	}
	for _, c := range append(append([]seed.Customer{}, seed.DemoCustomers...), seed.HarbingerCustomers...) {
		claim(c.Name, c.ID.UUID().String())
		claim(c.Name+"'s place", c.Place.ID.UUID().String())
		claim(c.Name+"'s contact", c.ContactID().UUID().String())
	}
	for _, d := range append(append([]seed.Deal{}, seed.DemoDeals...), seed.HarbingerDeals...) {
		claim(d.Name, d.ID.UUID().String())
	}
	for _, c := range seed.HarbingerCustomers {
		if !c.Organization || c.Place.Point == (seed.Point{}) || c.Place.Country != "US" {
			t.Errorf("%s: organization %v, at %v in %s", c.Name, c.Organization, c.Place.Point, c.Place.Country)
		}
		if _, _, place := c.Labels(); place != "Office" {
			t.Errorf("%s's place is %q, want Office", c.Name, place)
		}
	}
	stages := map[string]int{}
	for _, d := range seed.HarbingerDeals {
		stages[d.Stage]++
	}
	for _, stage := range []string{"lead", "qualified", "proposal", "negotiation", "won", "lost"} {
		if stages[stage] == 0 {
			t.Errorf("no deal at %s", stage)
		}
	}
	member := false
	for _, m := range seed.HarbingerSalesLead.Memberships {
		member = member || m.Workspace == seed.Harbinger
	}
	if !member {
		t.Error("Harbinger's deals' owner isn't in Harbinger's workspace")
	}
}
