package seed

import (
	"fmt"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Harbinger's own workspace, seeded as a working, healthy software company would have it: its team, the businesses
// that are its customers, each at its office, what it sells, and its sales pipeline, with deals at every stage. It's
// what the platform looks like in use; the other seeded workspaces are each set up differently, for what's tried
// there (Northwind, Bluebird, Kestrel, the demo). Its team is made up, on example.com, and never signs in
// (Account.Sample); Avery owns it, and so do the real people SEED_WORKSPACE_OWNERS names. Every ID is fixed, in the
// same groups as the demo's (fixed) from 0x1000 up, so none is ever the demo's: customers 8001, their places 8002,
// items 8003, the pipeline 8004, deals 8005.

// harbingerID is the Nth fixed ID of a group in Harbinger's range.
func harbingerID(group, n int) uuid.UUID { return fixed(group, 0x1000+n) }

// sampleIn is a made-up person in ws, as sample is the demo's.
func sampleIn(ws Workspace, id, name, kind string, role auth.Role) Account {
	a := sample(id, name, kind, role)
	a.Memberships = []Membership{{Workspace: ws, Role: role}}
	return a
}

// Harbinger's team, beside Avery: who sells, who looks after customers, who builds.
var (
	HarbingerSalesLead = sampleIn(Harbinger, "019b0000-5eed-7000-8000-000000000311", "Rowan Ellis",
		"Sample sales lead", auth.RoleAdmin)
	HarbingerTeam = []Account{
		HarbingerSalesLead,
		sampleIn(Harbinger, "019b0000-5eed-7000-8000-000000000312", "Noor Haddad", "Sample account executive",
			auth.RoleMember),
		sampleIn(Harbinger, "019b0000-5eed-7000-8000-000000000313", "Theo Lindqvist", "Sample support lead",
			auth.RoleMember),
		sampleIn(Harbinger, "019b0000-5eed-7000-8000-000000000314", "Mika Santos", "Sample engineer",
			auth.RoleMember),
		sampleIn(Harbinger, "019b0000-5eed-7000-8000-000000000315", "Lena Fischer", "Sample customer success",
			auth.RoleMember),
	}
)

// office is where one of Harbinger's customers works from: a made-up street in a real city, at its middle.
type office struct {
	street, locality, region, postal string
	point                            Point
}

// HarbingerCustomers are the businesses Harbinger sells to, each at its office.
var HarbingerCustomers = harbingerCustomers()

func harbingerCustomers() []Customer {
	companies := []struct {
		name  string
		area  string
		where office
	}{
		{"Brightwater & Co.", "215", office{"1200 Market Street", "Philadelphia", "PA", "19107", Point{-75.1610, 39.9515}}},
		{"Copperline Group", "410", office{"400 Light Street", "Baltimore", "MD", "21202", Point{-76.6122, 39.2850}}},
		{"Northgate Partners", "512", office{"700 Congress Avenue", "Austin", "TX", "78701", Point{-97.7425, 30.2690}}},
		{"Lumen Works", "303", office{"1600 Blake Street", "Denver", "CO", "80202", Point{-104.9970, 39.7520}}},
		{"Fieldstone Holdings", "503", office{"220 Northwest Second Avenue", "Portland", "OR", "97209", Point{-122.6730, 45.5240}}},
		{"Harborview Collective", "312", office{"55 West Wacker Drive", "Chicago", "IL", "60601", Point{-87.6300, 41.8865}}},
		{"Summit Ridge Co.", "919", office{"300 Fayetteville Street", "Raleigh", "NC", "27601", Point{-78.6390, 35.7760}}},
		{"Clearpath Ventures", "614", office{"250 High Street", "Columbus", "OH", "43215", Point{-82.9990, 39.9620}}},
		{"Oakmont & Sons", "412", office{"600 Grant Street", "Pittsburgh", "PA", "15219", Point{-79.9960, 40.4410}}},
		{"Bluestem Studio", "816", office{"1800 Grand Boulevard", "Kansas City", "MO", "64108", Point{-94.5820, 39.0920}}},
		{"Ironleaf Group", "206", office{"1500 Fourth Avenue", "Seattle", "WA", "98101", Point{-122.3360, 47.6110}}},
		{"Riverbend Partners", "615", office{"150 Third Avenue South", "Nashville", "TN", "37201", Point{-86.7770, 36.1600}}},
		{"Cedar & Pine Co.", "802", office{"100 Bank Street", "Burlington", "VT", "05401", Point{-73.2130, 44.4770}}},
		{"Westfield Associates", "617", office{"75 State Street", "Boston", "MA", "02109", Point{-71.0560, 42.3590}}},
		{"Maple Street Co.", "302", office{"1000 North King Street", "Wilmington", "DE", "19801", Point{-75.5480, 39.7440}}},
	}
	out := make([]Customer, 0, len(companies))
	for i, c := range companies {
		n := i + 1
		handle := strings.NewReplacer(" & ", "-", " ", "-", ".", "").Replace(strings.ToLower(c.name))
		out = append(out, Customer{
			ID:           typeid.CustomerID(harbingerID(1, n)),
			Name:         c.name,
			Organization: true,
			Email:        "office+" + handle + "@example.com",
			Phone:        fmt.Sprintf("+1 %s-555-01%02d", c.area, n),
			Place: Place{
				ID:    typeid.PlaceID(harbingerID(2, n)),
				Lines: []string{c.where.street}, Locality: c.where.locality, Region: c.where.region,
				PostalCode: c.where.postal, Country: "US", Point: c.where.point,
			},
		})
	}
	return out
}

// HarbingerItems are what Harbinger sells beside its plans: its people's time, and usage credit, in US dollars.
var HarbingerItems = []Item{
	{typeid.ItemID(harbingerID(3, 1)), "service", "Guided setup",
		"A specialist sets the workspace up with your team: apps, people, sign-in and your data.", "150000", "each",
		14400},
	{typeid.ItemID(harbingerID(3, 2)), "service", "Data migration",
		"Your records brought over from the tools you're leaving, checked and reconciled.", "250000", "each", 28800},
	{typeid.ItemID(harbingerID(3, 3)), "service", "Training session",
		"A live session for your team on the apps you use, recorded for whoever joins later.", "20000", "hour", 3600},
	{typeid.ItemID(harbingerID(3, 4)), "service", "Custom app build",
		"An app of your own on the platform, built with you, by the day.", "120000", "day", 28800},
	{typeid.ItemID(harbingerID(3, 5)), "product", "Usage credit",
		"A month's usage credit on pay as you go, spent before anything is billed past it.", "2500", "each", 0},
	{typeid.ItemID(harbingerID(3, 6)), "product", "Priority support",
		"Answers within the hour, every day, from people who know your workspace, a month at a time.", "50000",
		"each", 0},
	{typeid.ItemID(harbingerID(3, 7)), "product", "Single sign-on setup",
		"Your identity provider connected and tested, with your directory kept in step.", "75000", "each", 0},
}

// HarbingerPipeline is Harbinger's one pipeline, its stages Sales' defaults.
var HarbingerPipeline = Pipeline{ID: typeid.PipelineID(harbingerID(4, 1)), Name: "New business"}

// HarbingerDeals are Harbinger's deals across its pipeline's stages, with its customers.
var HarbingerDeals = harbingerDeals()

func harbingerDeals() []Deal {
	deals := []struct {
		name, stage string
		value       int64
		closes      int
		customer    int
		notes       string
	}{
		{"Pay as you go, whole company", "lead", 120000, 60, 1, "Inbound from the pricing page; 40 people."},
		{"Guided setup and migration", "lead", 400000, 45, 6, ""},
		{"Priority support, first year", "lead", 600000, 75, 11, ""},
		{"Pay as you go, sales team", "qualified", 60000, 30, 2, "Moving off spreadsheets; wants Pipeline first."},
		{"Custom app build, five days", "qualified", 600000, 40, 9, "Scoping call booked."},
		{"Data migration", "qualified", 250000, 25, 13, ""},
		{"Guided setup", "proposal", 150000, 14, 3, "Proposal sent; decision after their board meets."},
		{"Single sign-on and directory sync", "proposal", 75000, 10, 14, "Security review in progress."},
		{"Training, ten sessions", "proposal", 200000, 18, 7, ""},
		{"Pay as you go and priority support", "negotiation", 900000, 7, 4, "Asking for a longer trial of support."},
		{"Guided setup and training", "negotiation", 350000, 5, 12, ""},
		{"Pay as you go, whole company", "won", 300000, 0, 5, "Live since last month; 25 people."},
		{"Data migration", "won", 250000, 0, 8, "Migrated without a hitch."},
		{"Priority support, first year", "won", 600000, 0, 10, "Renews in the spring."},
		{"Custom app build, ten days", "lost", 1200000, 0, 15, "Built it themselves for now; revisit next year."},
		{"Pay as you go, operations team", "lead", 0, 0, 1, "Second team at the same company; no figure yet."},
	}
	out := make([]Deal, 0, len(deals))
	for i, d := range deals {
		out = append(out, Deal{ID: typeid.DealID(harbingerID(5, i+1)), Name: d.name, Stage: d.stage, Value: d.value,
			ClosesIn: d.closes, Customer: HarbingerCustomers[d.customer-1], Notes: d.notes})
	}
	return out
}
