package seed

import (
	"fmt"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's recurring work: its service agreements (DemoAgreements, Agreements'), which make occurrences and, inside
// each one's job horizon, jobs in Field service as the running system does; its territories (DemoTerritories,
// Routing's); and the route plans of its technicians' days (DemoRoutePlans, Routing's). Every ID is fixed, so seeding
// again finds what it made: agreements 019b0000-5eed-7000-8040-N and territories -8041-N.

// Agreement is one of the demo's service agreements: a customer's place served with a catalog service on a
// recurrence, at a price per visit or per period, active, paused or cancelled.
type Agreement struct {
	ID       typeid.AgreementID
	Customer Customer
	Service  Item
	// Rule is its recurrence, an RRULE, and Starts its first occurrence, a local time in DemoZone.
	Rule   string
	Starts string
	// Price is in cents, Per "visit" or a period (P1M, P3M, P6M, P1Y).
	Price int64
	Per   string
	// ArrivalWindow is the window each visit is promised within, in seconds.
	ArrivalWindow int32
	Notes         string
	// Status is active, paused or cancelled; Reason why it isn't active, and PausedUntil a pause's last day
	// (YYYY-MM-DD), or none.
	Status      string
	Reason      string
	PausedUntil string
}

// plan is a kind of agreement the demo sells: what it provides, how often, and how it's billed.
type plan struct {
	service      int // an index into DemoItems
	rule         string
	price        int64
	per          string
	windowSecond int32
}

// plans are the demo's agreements' kinds, in the order its customers take them: mostly quarterly maintenance, some
// monthly and every-other-week visits, twice-yearly tune-ups, and a few billed by the period whatever the visits
// (the playbook's calendar-driven billing beside service-driven).
var plans = []plan{
	{0, "FREQ=WEEKLY;INTERVAL=13", 12900, "visit", 14400},
	{7, "FREQ=WEEKLY;INTERVAL=4", 6500, "visit", 7200},
	{0, "FREQ=WEEKLY;INTERVAL=13", 12900, "visit", 7200},
	{0, "FREQ=WEEKLY;INTERVAL=26", 14900, "visit", 14400},
	{0, "FREQ=WEEKLY;INTERVAL=13", 4300, "P1M", 14400},
	{7, "FREQ=WEEKLY;INTERVAL=4", 6500, "visit", 14400},
	{0, "FREQ=WEEKLY;INTERVAL=13", 12900, "visit", 14400},
	{7, "FREQ=WEEKLY;INTERVAL=2", 5900, "visit", 7200},
	{0, "FREQ=WEEKLY;INTERVAL=26", 26900, "P1Y", 14400},
	{0, "FREQ=WEEKLY;INTERVAL=13", 12900, "visit", 7200},
}

// notes are what a visit's technician should know, for some of the agreements.
var notes = []string{"Dog in the back yard: knock first.", "Unit is in the attic; the ladder is in the garage.",
	"Gate code 2580.", "Park on the street, not the driveway.", "Call 30 minutes ahead."}

// The agreements that aren't active: paused, some until a day, and cancelled, each with why.
var (
	pausedAgreements = map[int]struct {
		reason string
		days   int // how long the pause runs from today; 0 for until resumed
	}{
		7:  {"Away for the winter", 75},
		19: {"Renovating the house: call when it's done", 0},
		33: {"Asked to skip a season", 45},
		41: {"Waiting on the insurer after a storm", 0},
	}
	cancelledAgreements = map[int]string{12: "Moved out of the area", 45: "Prefers to book visits as needed"}
)

// DemoAgreements are the demo's fifty service agreements, one for each of fifty customers (all but the three the
// demo's quotes are for), dated around today in DemoZone: each started between a few weeks and a year and a half
// ago, on a weekday, at one of the technicians' slots, so its occurrences fall on working days from today on.
// Customers (and Catalog) must be seeded first, as Agreements checks both. Their dates move with today: a seeding
// makes each where today says, and leaves it there.
func DemoAgreements(today time.Time) []Agreement {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	now := today.In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	out := make([]Agreement, 0, 50)
	for k := range 50 {
		// Customers 1 to 59, but 11 and 24, which the quotes are for (0 is the accepted quote's own agreement).
		c := 1 + k
		if c >= 11 {
			c++
		}
		if c >= 24 {
			c++
		}
		p := plans[k%len(plans)]
		start := day.AddDate(0, 0, -(20 + k*11%520))
		for !workday(start) {
			start = start.AddDate(0, 0, -1)
		}
		a := Agreement{ID: typeid.AgreementID(fixed(0x40, k+1)), Customer: DemoCustomers[c],
			Service: DemoItems[p.service], Rule: p.rule,
			Starts: start.Format("2006-01-02") + "T" + slots[k%len(slots)], Price: p.price, Per: p.per,
			ArrivalWindow: p.windowSecond, Status: "active"}
		if k%4 == 1 {
			a.Notes = notes[k%len(notes)]
		}
		if pause, ok := pausedAgreements[k]; ok {
			a.Status, a.Reason = "paused", pause.reason
			if pause.days > 0 {
				a.PausedUntil = day.AddDate(0, 0, pause.days).Format("2006-01-02")
			}
		}
		if why, ok := cancelledAgreements[k]; ok {
			a.Status, a.Reason = "cancelled", why
		}
		out = append(out, a)
	}
	return out
}

// Territory is one of the areas the demo's technicians work: its postal codes, its route days (ISO weekdays, 1 for
// Monday), and its technicians (indexes into DemoTechnicians), from DemoDepot.
type Territory struct {
	ID          typeid.TerritoryID
	Name        string
	Color       string
	PostalCodes []string
	RouteDays   []int
	Technicians []int
}

// DemoTerritories are the demo's three territories, covering every neighbourhood its customers live in.
var DemoTerritories = []Territory{
	{typeid.TerritoryID(fixed(0x41, 1)), "North Wilmington and Hockessin", "#2563eb", []string{"19803", "19707"},
		[]int{1, 2, 3, 4, 5}, []int{0, 1}},
	{typeid.TerritoryID(fixed(0x41, 2)), "West Wilmington", "#16a34a", []string{"19808", "19804"},
		[]int{1, 2, 3, 4, 5}, []int{2}},
	{typeid.TerritoryID(fixed(0x41, 3)), "Newark and Bear", "#d97706", []string{"19711", "19701"},
		[]int{1, 2, 3, 4, 5}, []int{3}},
}

// RoutePlan is a day's plan of the demo's technicians' routes, as the visits DemoJobs books that day: each
// technician's, in the order of their day.
type RoutePlan struct {
	// Day is the day planned, YYYY-MM-DD in DemoZone.
	Day    string
	Routes []Route
}

// Route is one technician's day: Technician an index into DemoResources, and their visits, in order.
type Route struct {
	Technician int
	Stops      []Job
}

// DemoRoutePlans are the route plans of the days jobs (DemoJobs) has visits on: the working day before today, today
// and the three after, each technician's visits in the order of their day, from DemoDepot.
func DemoRoutePlans(jobs []Job) []RoutePlan {
	var out []RoutePlan
	at := map[string]int{}
	for _, j := range jobs {
		if j.Technician < 0 || len(j.Start) < 10 {
			continue
		}
		d := j.Start[:10]
		i, ok := at[d]
		if !ok {
			i = len(out)
			at[d] = i
			out = append(out, RoutePlan{Day: d})
			for t := range DemoResources {
				out[i].Routes = append(out[i].Routes, Route{Technician: t})
			}
		}
		out[i].Routes[j.Technician].Stops = append(out[i].Routes[j.Technician].Stops, j)
	}
	return out
}

// Address is a place's address on one line, as a route's stop shows it.
func (p Place) Address() string {
	return fmt.Sprintf("%s, %s, %s %s", strings.Join(p.Lines, ", "), p.Locality, p.Region, p.PostalCode)
}
