package scheduling_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/scheduling"
)

// The demo's schedule seeds, again and again: its technicians, and a booking for each scheduled job's visit.
func TestSeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	jobs := func() []seed.Job { return seed.DemoJobs(time.Date(2027, 1, 6, 15, 0, 0, 0, time.UTC)) }
	sd := a.svc.Seeder(seed.Demo, seed.DemoResources, jobs)
	for _, mode := range []seed.Mode{seed.Missing, seed.Missing, seed.Reset} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	ws := seed.Demo.ID.UUID()
	if list := decode[[]scheduling.Resource](t, a.do(ws, http.MethodGet, "/resources", "")); len(list) != 4 {
		t.Errorf("the technicians: %+v", list)
	}
	// Wednesday, January 6th: each technician's three visits.
	day := decode[[]scheduling.Booking](t, a.do(ws, http.MethodGet,
		"/bookings?from=2027-01-06T05:00:00Z&to=2027-01-07T05:00:00Z&limit=100", ""))
	if len(day) != 12 || day[0].StartAt.Local != "2027-01-06T08:30:00" || day[0].Subject == nil ||
		day[0].Subject.Object != "fieldservice.job" {
		t.Errorf("Wednesday's visits: %d %+v", len(day), day)
	}
}
