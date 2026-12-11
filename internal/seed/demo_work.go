package seed

import (
	"fmt"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's work: what it sells (DemoItems, the Catalog's), its technicians' schedules (DemoResources,
// Scheduling's), and a week of jobs at its customers' places (DemoJobs, Field service's, their visits Scheduling's).
// Every ID is fixed, so seeding again finds what it made: items 019b0000-5eed-7000-8003-N, resources -8004-N, jobs
// -8005-N, their visits' bookings -8006-N, and their lines -8007-N.

// DemoZone is the demo's time zone: Delaware's.
const DemoZone = "America/New_York"

func fixed(group, n int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("019b0000-5eed-7000-%04x-%012x", 0x8000+group, n))
}

// Item is something the demo sells, in its catalog: a service, with the time it usually takes, or a product.
type Item struct {
	ID          typeid.ItemID
	Kind        string
	Name        string
	Description string
	// Price is the price of one Per, in cents, as an exact decimal string.
	Price    string
	Per      string
	Duration int64
}

// DemoItems are the demo's catalog: five services and three products, in US dollars. The plan visit is what the
// monthly and every-other-week agreements (DemoAgreements) provide.
var DemoItems = []Item{
	{typeid.ItemID(fixed(3, 1)), "service", "Seasonal maintenance visit",
		"A full check and clean of the system, twice a year on the plan.", "14900", "each", 5400},
	{typeid.ItemID(fixed(3, 2)), "service", "Diagnostic visit", "Find what's wrong, with a written quote to fix it.",
		"8900", "each", 3600},
	{typeid.ItemID(fixed(3, 3)), "service", "Repair labor", "Time on site fixing it, by the hour.", "11500", "hour",
		3600},
	{typeid.ItemID(fixed(3, 4)), "service", "Installation", "Fitting a new unit, start to finish.", "45000", "each",
		14400},
	{typeid.ItemID(fixed(3, 5)), "product", "Replacement filter", "A standard filter, fitted on any visit.", "2499",
		"each", 0},
	{typeid.ItemID(fixed(3, 6)), "product", "Parts kit", "Common parts for a repair: belts, fuses, fittings.", "6500",
		"each", 0},
	{typeid.ItemID(fixed(3, 7)), "product", "Smart thermostat", "Fitted and set up on the customer's network.",
		"18900", "each", 0},
	{typeid.ItemID(fixed(3, 8)), "service", "Plan visit",
		"A regular visit on a service plan: check, clean, and a written report.", "6500", "each", 3600},
}

// Resource is one of the demo's technicians as Scheduling books them: the member, and their hours.
type Resource struct {
	ID     typeid.ResourceID
	Person Account
}

// DemoResources are the demo's four technicians, each bookable Monday to Friday, 8:00 to 17:00 in DemoZone.
var DemoResources = func() []Resource {
	out := make([]Resource, 0, len(DemoTechnicians))
	for i, t := range DemoTechnicians {
		out = append(out, Resource{ID: typeid.ResourceID(fixed(4, i+1)), Person: t})
	}
	return out
}()

// DemoCalendar is the technicians' working calendar, as Scheduling stores one.
const DemoCalendar = `{"zone":"America/New_York","weekly":{"mon":[{"from":"08:00","to":"17:00"}],` +
	`"tue":[{"from":"08:00","to":"17:00"}],"wed":[{"from":"08:00","to":"17:00"}],` +
	`"thu":[{"from":"08:00","to":"17:00"}],"fri":[{"from":"08:00","to":"17:00"}]},"exceptions":[]}`

// Job is one of the demo's jobs: for a customer at its place, what it sells, and, once scheduled, its technician and
// visit.
type Job struct {
	ID       typeid.JobID
	Customer Customer
	Summary  string
	Notes    string
	Status   string
	Lines    []JobLine
	// Technician is an index into DemoResources, or -1 for a job not scheduled yet.
	Technician int
	// Visit is its booking, Start its local start in DemoZone (2006-01-02T15:04:05), and Duration its length in
	// seconds; none for a job not scheduled.
	Visit    typeid.BookingID
	Start    string
	Duration int64
}

// JobLine is one line of a job.
type JobLine struct {
	ID       typeid.JobLineID
	Item     Item
	Quantity string
}

// kinds are the jobs the demo does, each a summary and its lines' items and quantities.
var kinds = []struct {
	summary string
	lines   []int
	qty     []string
}{
	{"Seasonal maintenance", []int{0, 4}, []string{"1", "1"}},
	{"No heat: diagnose and repair", []int{1, 2, 5}, []string{"1", "1.5", "1"}},
	{"Seasonal maintenance and filter", []int{0, 4}, []string{"1", "2"}},
	{"Thermostat upgrade", []int{6, 2}, []string{"1", "1"}},
	{"Strange noise: diagnose", []int{1}, []string{"1"}},
	{"Replace the old unit", []int{3, 5}, []string{"1", "1"}},
}

// slots are a technician's visits in a day: local start times, three a day.
var slots = []string{"08:30:00", "11:00:00", "14:00:00"}

// DemoJobs are the demo's jobs around today, in DemoZone: each technician's three visits a day over the working day
// before today and the four from today, done before today, under way or done this morning, scheduled after; and six
// new jobs no one's been booked for yet, for the dispatch board. Their dates move with today: a seeding puts them where
// today says, and leaves them there.
func DemoJobs(today time.Time) []Job {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	now := today.In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	days := []time.Time{previousWorkday(day)}
	for d := day; len(days) < 5; d = d.AddDate(0, 0, 1) {
		if workday(d) {
			days = append(days, d)
		}
	}
	var out []Job
	n := 0
	for _, d := range days {
		for t := range DemoResources {
			for _, slot := range slots {
				n++
				k := kinds[(n*7+t)%len(kinds)]
				status := "scheduled"
				start, _ := time.ParseInLocation("2006-01-02T15:04:05", d.Format("2006-01-02")+"T"+slot, loc)
				switch {
				case d.Before(day):
					status = "done"
				case now.Sub(start) > 2*time.Hour:
					status = "done"
				case start.Before(now):
					status = "in_progress"
				}
				out = append(out, job(n, k.summary, status, k.lines, k.qty, t, d.Format("2006-01-02")+"T"+slot))
			}
		}
	}
	for i := range 6 {
		n++
		k := kinds[(i*5+1)%len(kinds)]
		out = append(out, job(n, k.summary, "new", k.lines, k.qty, -1, ""))
	}
	return out
}

func job(n int, summary, status string, lines []int, qty []string, technician int, start string) Job {
	c := DemoCustomers[(n*13)%len(DemoCustomers)]
	j := Job{ID: typeid.JobID(fixed(5, n)), Customer: c, Summary: summary, Status: status, Technician: technician,
		Start: start, Duration: 5400}
	if n%5 == 0 {
		j.Notes = "Side gate is unlocked. Please call on arrival."
	}
	if technician >= 0 {
		j.Visit = typeid.BookingID(fixed(6, n))
	}
	var length int64
	for i, item := range lines {
		j.Lines = append(j.Lines, JobLine{ID: typeid.JobLineID(fixed(7, n*10+i)), Item: DemoItems[item],
			Quantity: qty[i]})
		if DemoItems[item].Duration > 0 && DemoItems[item].Per == "each" {
			length += DemoItems[item].Duration
		}
	}
	// Each visit fits before the next: at most two hours.
	if length > 0 {
		j.Duration = min(length, 7200)
	}
	return j
}

func workday(d time.Time) bool { return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday }

func previousWorkday(d time.Time) time.Time {
	d = d.AddDate(0, 0, -1)
	for !workday(d) {
		d = d.AddDate(0, 0, -1)
	}
	return d
}
