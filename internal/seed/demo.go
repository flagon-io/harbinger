package seed

import (
	"fmt"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// demo: a sample recurring home-services company, for walkthroughs. Its own workspace, labelled sample data
// (Workspace.SampleData), filled with made-up records by each service's Seeder: its technicians here, its customers
// and their places (DemoCustomers), and what the apps it uses hold for them. Everyone in it is made up, on
// example.com, and never signs in (Account.Sample); Avery, Harbinger's own seeded owner, owns it, and so do the real
// people SEED_WORKSPACE_OWNERS names (DemoOwners). Its places are in and around Wilmington, Delaware, the region the
// routing engine's map covers on staging.

// Demo is the sample company's workspace.
var Demo = Workspace{ID: typeid.WorkspaceID(uuid.MustParse("019b0000-5eed-7000-8000-000000000105")),
	Name: "Demo: recurring home services (sample data)", Slug: "demo-home-services", SampleData: true}

// sample is one of the demo's people: made up, on example.com, with no password (Account.Sample).
func sample(id, name, kind string, role auth.Role) Account {
	return Account{ID: typeid.UserID(uuid.MustParse(id)), Name: name, Kind: kind, Sample: true,
		Email:       strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com",
		Memberships: []Membership{{Workspace: Demo, Role: role}}}
}

// The demo's people: four technicians, who work the routes, and an office manager, who plans them.
var (
	DemoTechnicians = []Account{
		sample("019b0000-5eed-7000-8000-000000000301", "Morgan Hale", "Sample technician", auth.RoleMember),
		sample("019b0000-5eed-7000-8000-000000000302", "Priya Nair", "Sample technician", auth.RoleMember),
		sample("019b0000-5eed-7000-8000-000000000303", "Diego Alvarez", "Sample technician", auth.RoleMember),
		sample("019b0000-5eed-7000-8000-000000000304", "Tess Okafor", "Sample technician", auth.RoleMember),
	}
	DemoOfficeManager = sample("019b0000-5eed-7000-8000-000000000305", "Jamie Example", "Sample office manager",
		auth.RoleAdmin)
)

// DemoPeople are everyone made up in the demo: seeded like the accounts, never offered on the sign-in menu.
var DemoPeople = append(append([]Account{}, DemoTechnicians...), DemoOfficeManager)

// Everyone is every seeded person: the accounts, the demo's people and Harbinger's team, as the seeders take them.
func Everyone() []Account {
	return append(append(append([]Account{}, Accounts...), DemoPeople...), HarbingerTeam...)
}

// DemoOwners are the demo's real owners: SEED_WORKSPACE_OWNERS's people, as Harbinger's workspace's, invited by
// Avery.
func DemoOwners(emails []string) Owners {
	return Owners{Workspace: Demo, InvitedBy: Avery, Emails: emails}
}

// DemoDepot is where the demo's technicians start and end each day: its shop, as longitude and latitude.
var DemoDepot = Point{Longitude: -75.6000, Latitude: 39.7400}

// Point is a place on the map, in WGS 84 degrees.
type Point struct{ Longitude, Latitude float64 }

// Customer is a seeded customer, with the one place it's served at. Customers seeds them; the apps that serve them
// refer to both by these IDs.
type Customer struct {
	ID   typeid.CustomerID
	Name string
	// Organization is a business, held by a contact that's an organization, reached at work, its place an office;
	// otherwise a person, reached at home and on their mobile, its place their home.
	Organization bool
	// Email is on example.com, where mail reaches nobody.
	Email string
	// Phone is in the 555-0100 to 555-0199 range, which is never a real number.
	Phone string
	Place Place
}

// Place is a customer's place, its address in the country's own shape (docs/engineering/time-place-money.md).
type Place struct {
	ID         typeid.PlaceID
	Lines      []string
	Locality   string
	Region     string
	PostalCode string
	Country    string
	Point      Point
}

// area is a neighbourhood the demo's customers live in: its streets (made up) and its middle.
type area struct {
	locality, postal string
	center           Point
	streets          []string
}

var areas = []area{
	{"Wilmington", "19808", Point{-75.6950, 39.7350}, []string{"Oak Lane", "Birch Court", "Meadow Drive"}},
	{"Hockessin", "19707", Point{-75.6970, 39.7870}, []string{"Fox Run", "Orchard Way", "Quarry Road"}},
	{"Newark", "19711", Point{-75.7350, 39.6900}, []string{"Elm Street", "Kirkwood Lane", "Cedar Path"}},
	{"Wilmington", "19803", Point{-75.5450, 39.8050}, []string{"Hillside Avenue", "Ridge Road", "Willow Bend"}},
	{"Bear", "19701", Point{-75.6600, 39.6320}, []string{"Harbor Drive", "Lantern Way", "Pine Hollow"}},
	{"Wilmington", "19804", Point{-75.6150, 39.7250}, []string{"Maple Avenue", "Station Road", "Park Place"}},
}

var (
	firstNames = []string{"Avery", "Blake", "Cameron", "Dana", "Ellis", "Frankie", "Gray", "Harper", "Indy", "Jules"}
	lastNames  = []string{"Smith", "Example", "Sample", "Placeholder", "Testwell", "Demo", "Fakely", "Mockford",
		"Dummy", "Pretend"}
)

// DemoCustomers are the demo's sixty customers: ten in each of six neighbourhoods, each at a house on a made-up
// street a few hundred metres from its middle. Their IDs are fixed: customer N's is 019b0000-5eed-7000-8001-N and
// its place's 019b0000-5eed-7000-8002-N, N in twelve hex digits.
var DemoCustomers = demoCustomers()

func demoCustomers() []Customer {
	out := make([]Customer, 0, 60)
	for n := 1; n <= 60; n++ {
		a := areas[(n-1)/10]
		i := (n - 1) % 10
		first, last := firstNames[i], lastNames[(i+(n-1)/10)%len(lastNames)]
		// A 3x4 grid around the area's middle, about 450 m between houses.
		p := Point{Longitude: a.center.Longitude + float64(i%4-1)*0.0055,
			Latitude: a.center.Latitude + float64(i/4-1)*0.0040}
		out = append(out, Customer{
			ID:    typeid.CustomerID(uuid.MustParse(fmt.Sprintf("019b0000-5eed-7000-8001-%012x", n))),
			Name:  first + " " + last,
			Email: strings.ToLower(first+"."+last) + fmt.Sprintf("+%d@example.com", n),
			Phone: fmt.Sprintf("+1 302-555-01%02d", n),
			Place: Place{
				ID:    typeid.PlaceID(uuid.MustParse(fmt.Sprintf("019b0000-5eed-7000-8002-%012x", n))),
				Lines: []string{fmt.Sprintf("%d %s", 10+n*7%180, a.streets[i%len(a.streets)])}, Locality: a.locality,
				Region: "DE", PostalCode: a.postal, Country: "US", Point: p,
			},
		})
	}
	return out
}
