package applicationrecords_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords"
)

// The demo's seeding makes its jurisdiction and its records, in its own workspace alone, and seeding again changes
// nothing: records are appended once. A jurisdiction the workspace already has by its code is left as it is.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	demo, other := databasetest.NewTenant(), databasetest.NewTenant()
	ws := seed.Workspace{ID: typeid.WorkspaceID(demo), Slug: "demo-test"}
	applications := func() []seed.Application { return seed.DemoApplications(seed.DemoJobs(time.Now())) }
	sd := applicationrecords.New(a.pool).Seeder(ws, seed.DemoJurisdictions, applications)
	for range 2 {
		if err := sd.Seed(context.Background(), seed.Reset, nil); err != nil {
			t.Fatal(err)
		}
	}
	records := decode[[]applicationrecords.Record](t, a.do(demo, http.MethodGet, "/application-records?limit=100", ""))
	if len(records) != len(applications()) || len(records) == 0 {
		t.Fatalf("seeded %d records, want %d", len(records), len(applications()))
	}
	r := records[0]
	if r.JobID == nil || r.Product.RegistrationNumber == "" || r.Applicator.LicenseNumber == "" || r.Location == "" ||
		r.Weather.WindSpeed == nil || r.Place.Address == nil || r.Jurisdiction != "US-DE" {
		t.Errorf("a seeded record %+v", r)
	}
	if list := decode[[]applicationrecords.Jurisdiction](t, a.do(demo, http.MethodGet, "/jurisdictions", "")); len(list) != 1 {
		t.Errorf("jurisdictions %+v", list)
	}
	if list := decode[[]applicationrecords.Record](t, a.do(other, http.MethodGet, "/application-records", "")); len(list) != 0 {
		t.Errorf("another workspace's records %+v", list)
	}

	// The other workspace keeps its own US-DE: seeding it leaves that as it is, and checks records against it.
	mine := a.jurisdiction(other, "US-DE")
	theirs := seed.Workspace{ID: typeid.WorkspaceID(other), Slug: "other-test"}
	if err := applicationrecords.New(a.pool).Seeder(theirs, seed.DemoJurisdictions, applications).Seed(
		context.Background(), seed.Missing, nil); err != nil {
		t.Fatal(err)
	}
	list := decode[[]applicationrecords.Jurisdiction](t, a.do(other, http.MethodGet, "/jurisdictions", ""))
	if len(list) != 1 || list[0].ID != mine.ID {
		t.Errorf("the other workspace's own US-DE: %+v", list)
	}
}
