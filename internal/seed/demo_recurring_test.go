package seed_test

import (
	"encoding/json/jsontext"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/seed"
)

// The demo's agreements are fifty, one a customer, none for a quote's customer, mostly active with a few paused and
// cancelled, each starting on a past working day; the same today makes the same ones.
func TestDemoAgreements(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	as := seed.DemoAgreements(today)
	if len(as) != 50 {
		t.Fatalf("%d agreements, want 50", len(as))
	}
	quoted := map[string]bool{}
	for _, q := range seed.DemoQuotes(today) {
		quoted[q.Customer.ID.String()] = true
	}
	ids, customers, statuses := map[string]bool{}, map[string]bool{}, map[string]int{}
	for _, a := range as {
		if ids[a.ID.String()] || customers[a.Customer.ID.String()] || quoted[a.Customer.ID.String()] {
			t.Errorf("%s: an ID or a customer another has, or a quote's customer", a.ID)
		}
		ids[a.ID.String()], customers[a.Customer.ID.String()] = true, true
		statuses[a.Status]++
		start, err := time.Parse("2006-01-02T15:04:05", a.Starts)
		if err != nil || !start.Before(today) || start.Weekday() == time.Saturday || start.Weekday() == time.Sunday {
			t.Errorf("%s: starts %q, not a past working day", a.ID, a.Starts)
		}
		if a.Status != "active" && a.Reason == "" {
			t.Errorf("%s: %s with no reason", a.ID, a.Status)
		}
	}
	if statuses["active"] != 44 || statuses["paused"] != 4 || statuses["cancelled"] != 2 {
		t.Errorf("statuses %v", statuses)
	}
	if again := seed.DemoAgreements(today); again[9].ID != as[9].ID || again[9].Starts != as[9].Starts {
		t.Errorf("not the same twice: %+v, %+v", again[9], as[9])
	}
}

// Each technician works in one territory, and the route plans cover each day of the jobs' visits, every visit once,
// on its technician's route.
func TestDemoRoutePlans(t *testing.T) {
	t.Parallel()
	techs := map[int]bool{}
	for _, tr := range seed.DemoTerritories {
		for _, i := range tr.Technicians {
			if techs[i] {
				t.Errorf("technician %d in two territories", i)
			}
			techs[i] = true
		}
	}
	if len(techs) != len(seed.DemoResources) {
		t.Errorf("%d technicians in a territory, of %d", len(techs), len(seed.DemoResources))
	}
	jobs := seed.DemoJobs(time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC))
	booked := 0
	for _, j := range jobs {
		if j.Technician >= 0 {
			booked++
		}
	}
	stops := 0
	for _, p := range seed.DemoRoutePlans(jobs) {
		for i, r := range p.Routes {
			for _, s := range r.Stops {
				stops++
				if s.Technician != i || s.Start[:10] != p.Day {
					t.Errorf("%s: on %s's route %d", s.ID, p.Day, i)
				}
			}
		}
	}
	if stops != booked {
		t.Errorf("%d stops, %d booked visits", stops, booked)
	}
}

// The demo's invoices are numbered from the oldest, include a partly paid one and two overdue, pay in full otherwise,
// and bill the last working day's done jobs.
func TestDemoInvoices(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	jobs := seed.DemoJobs(today)
	ins := seed.DemoInvoices(today, jobs)
	ids, overdue, partial, fromJobs := map[string]bool{}, 0, 0, 0
	for i, in := range ins {
		if ids[in.ID.String()] {
			t.Errorf("%s: twice", in.ID)
		}
		ids[in.ID.String()] = true
		if i > 0 && in.IssuedOn.Before(ins[i-1].IssuedOn) {
			t.Errorf("%s: issued before the one ahead of it", in.ID)
		}
		if in.Job != nil {
			fromJobs++
			if in.Job.Status != "done" {
				t.Errorf("%s: bills a job that's %s", in.ID, in.Job.Status)
			}
		} else if len(in.Lines) == 0 {
			t.Errorf("%s: no lines", in.ID)
		}
		if in.Paid == nil && in.IssuedOn.AddDate(0, 0, 30).Before(today) {
			overdue++
		}
		if in.Paid != nil && in.Paid.Amount > 0 {
			partial++
		}
		if in.Paid != nil && (in.Paid.ReceivedOn.Before(in.IssuedOn) || in.Paid.ReceivedOn.After(today)) {
			t.Errorf("%s: paid on %s", in.ID, in.Paid.ReceivedOn)
		}
	}
	if overdue != 2 || partial != 1 || fromJobs == 0 || len(ins) < 20 {
		t.Errorf("%d invoices: %d overdue, %d partly paid, %d of jobs", len(ins), overdue, partial, fromJobs)
	}
	if seed.DemoTaxRate.Percent != "0" || seed.DemoTaxRate.Region != "DE" {
		t.Errorf("tax rate %+v", seed.DemoTaxRate)
	}
}

// The demo's tasks and messages hang off its jobs and customers, and its workflows are five, each a definition the
// office manager owns.
func TestDemoOffice(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	jobs := seed.DemoJobs(today)
	ids := map[string]bool{}
	done := 0
	for _, tk := range seed.DemoTasks(today, jobs) {
		if ids[tk.ID.String()] || tk.Title == "" || tk.DueOn == "" || (tk.Object == "") != (tk.Record == uuid.UUID{}) {
			t.Errorf("%s: twice, no title or due day, or half a record", tk.ID)
		}
		ids[tk.ID.String()] = true
		if tk.Done {
			done++
		}
	}
	if len(ids) < 8 || done == 0 || done == len(ids) {
		t.Errorf("%d tasks, %d done", len(ids), done)
	}
	failed := 0
	for _, m := range seed.DemoMessages(today, jobs) {
		if ids[m.ID.String()] || m.SentAt.After(today) {
			t.Errorf("%s: twice, or sent after today", m.ID)
		}
		ids[m.ID.String()] = true
		if m.State == "failed" {
			failed++
		}
	}
	if failed == 0 {
		t.Error("no failed message, for the workflows to act on")
	}
	if len(seed.DemoWorkflows) != 5 {
		t.Errorf("%d workflows, want 5", len(seed.DemoWorkflows))
	}
	for _, w := range seed.DemoWorkflows {
		if ids[w.ID.String()] || w.Owner.ID != seed.DemoOfficeManager.ID || !jsontext.Value(w.Definition).IsValid() {
			t.Errorf("%s: twice, someone else's, or not JSON", w.Name)
		}
		ids[w.ID.String()] = true
	}
}
