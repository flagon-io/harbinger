package fieldservice_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/fieldservice"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
)

// locate puts the workspace's place on the map.
func (c *customers) locate(ws uuid.UUID, place typeid.PlaceID, lon, lat float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.places[ws][place.UUID()]
	p.Point = &customersclient.Point{Longitude: lon, Latitude: lat}
	c.places[ws][place.UUID()] = p
}

// window is an arrival window on 5 January 2027 in New York, from and to hours.
func window(from, to string) string {
	return `{"start_at":{"local":"2027-01-05T` + from + `:00","zone":"America/New_York"},` +
		`"end_at":{"local":"2027-01-05T` + to + `:00","zone":"America/New_York"}}`
}

// What route planning reads and changes of a job: its point, copied from the place; its arrival windows, local in
// the place's zone; the skills it needs, its priority, its lock and pin. A day's visits to plan, through the client,
// are the open jobs booked that day and those not booked with a window that day, in the workspace alone; and a
// plan's assignments book each as placed, skipping one that changed since its version, one locked or gone, and
// taking the same assignment again as done.
func TestPlanningVisits(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	a.people.locate(w.tenant, w.place.ID, -75.60, 39.75)
	a.people.locate(other.tenant, other.place.ID, -75.60, 39.75)
	place := `"customer_id":"` + w.customer.ID.String() + `","place_id":"` + w.place.ID.String() + `"`

	unbooked := a.job(w.tenant, `{"summary":"Morning visit",`+place+`,"arrival_windows":[`+window("08:00", "12:00")+
		`],"required_skills":["ladder"," ladder"],"priority":"high","pinned_resource_id":"`+w.priya.String()+`"}`)
	if unbooked.Point == nil || unbooked.Point.Latitude != 39.75 || len(unbooked.ArrivalWindows) != 1 ||
		!slices.Equal(unbooked.RequiredSkills, []string{"ladder"}) || unbooked.Priority != "high" ||
		unbooked.PinnedResourceID == nil || *unbooked.PinnedResourceID != w.priya || unbooked.Locked {
		t.Fatalf("a job for planning: %+v", unbooked)
	}
	booked := a.job(w.tenant, `{"summary":"Afternoon visit",`+w.jobBodyForLines+`}`)
	if rec := a.do(w.tenant, http.MethodPut, "/jobs/"+booked.ID.String()+"/visit", visit(w.morgan, "2027-01-05T13:00:00")); rec.Code != http.StatusOK {
		t.Fatalf("booking: %d %s", rec.Code, rec.Body)
	}
	locked := a.job(w.tenant, `{"summary":"Fixed visit",`+place+`,"locked":true}`)
	if rec := a.do(w.tenant, http.MethodPut, "/jobs/"+locked.ID.String()+"/visit", visit(w.priya, "2027-01-05T15:00:00")); rec.Code != http.StatusOK {
		t.Fatalf("booking the locked one: %d %s", rec.Code, rec.Body)
	}
	a.job(w.tenant, `{"summary":"Another day",`+place+`,"arrival_windows":[`+
		strings.ReplaceAll(window("08:00", "12:00"), "01-05", "01-07")+`]}`)
	a.job(w.tenant, `{"summary":"No day",`+place+`}`)
	a.job(other.tenant, `{"summary":"Theirs","customer_id":"`+other.customer.ID.String()+`","place_id":"`+
		other.place.ID.String()+`","arrival_windows":[`+window("08:00", "12:00")+`]}`)

	for name, body := range map[string]string{
		"a window ending first":      `{"arrival_windows":[` + window("12:00", "08:00") + `]}`,
		"windows in two zones":       `{"arrival_windows":[` + window("08:00", "09:00") + `,` + strings.Replace(window("10:00", "11:00"), "New_York", "Chicago", 2) + `]}`,
		"a time that isn't":          `{"arrival_windows":[` + strings.Replace(window("08:00", "09:00"), "T08", "T25", 1) + `]}`,
		"a skill with a capital":     `{"required_skills":["Ladder"]}`,
		"a pin that isn't resource_": `{"pinned_resource_id":"user_01kc54x3swfmn9p7jcbnq7z2mv"}`,
	} {
		if rec := a.do(w.tenant, http.MethodPatch, "/jobs/"+unbooked.ID.String(), body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	ctx := tenancy.WithTenant(t.Context(), w.tenant)
	ny, _ := time.LoadLocation("America/New_York")
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, ny)
	visits, err := a.client.PlanningVisits(ctx, day, day.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]fieldserviceclient.PlanningVisit{}
	for _, v := range visits {
		by[v.Summary] = v
	}
	if len(visits) != 3 {
		t.Errorf("the day's visits: %+v, want the morning, afternoon and fixed ones", visits)
	}
	if v := by["Morning visit"]; v.Start != nil || v.Fixed || len(v.Windows) != 1 || v.Windows[0].StartAt.Local != "2027-01-05T08:00:00" ||
		v.Priority != "high" || v.PinnedResourceID == nil || v.Point == nil || v.DurationSeconds != 3600 || v.Version != 1 ||
		v.PostalCode != "19801" || !strings.Contains(v.Address, "1 Example Way") {
		t.Errorf("the unbooked one: %+v", v)
	}
	if v := by["Afternoon visit"]; v.Start == nil || !v.Start.Equal(time.Date(2027, 1, 5, 18, 0, 0, 0, time.UTC)) ||
		v.ResourceID == nil || *v.ResourceID != w.morgan || v.Fixed || v.DurationSeconds != 5400 {
		t.Errorf("the booked one: %+v", v)
	}
	if v := by["Fixed visit"]; !v.Fixed {
		t.Errorf("the locked one: %+v", v)
	}

	// Changed since planning read it: skipped, never overwritten.
	if rec := a.do(w.tenant, http.MethodPatch, "/jobs/"+booked.ID.String(), `{"priority":"urgent"}`); rec.Code != http.StatusOK {
		t.Fatalf("a change while planning: %d %s", rec.Code, rec.Body)
	}
	nine := localtime.Time{Local: "2027-01-05T09:00:00", Zone: "America/New_York"}
	as := []fieldserviceclient.VisitAssignment{
		{JobID: unbooked.ID, Version: by["Morning visit"].Version, ResourceID: w.priya, StartAt: nine,
			DurationSeconds: 3600, RoutePosition: 1},
		{JobID: booked.ID, Version: by["Afternoon visit"].Version, ResourceID: w.morgan,
			StartAt: localtime.Time{Local: "2027-01-05T14:00:00", Zone: "America/New_York"}, DurationSeconds: 5400,
			RoutePosition: 1},
		{JobID: locked.ID, Version: by["Fixed visit"].Version, ResourceID: w.priya,
			StartAt: localtime.Time{Local: "2027-01-05T11:00:00", Zone: "America/New_York"}, DurationSeconds: 3600,
			RoutePosition: 2},
		{JobID: typeid.JobID(uuid.NewV7()), Version: 1, ResourceID: w.priya, StartAt: nine, DurationSeconds: 3600,
			RoutePosition: 3},
	}
	done, err := a.client.AssignVisits(ctx, as)
	if err != nil {
		t.Fatal(err)
	}
	skipped := map[typeid.JobID]string{}
	for _, s := range done.Skipped {
		skipped[s.JobID] = s.Reason
	}
	if !slices.Equal(done.Assigned, []typeid.JobID{unbooked.ID}) || len(skipped) != 3 ||
		!strings.Contains(skipped[booked.ID], "changed after the plan was made") ||
		!strings.Contains(skipped[locked.ID], "locked") || !strings.Contains(skipped[as[3].JobID], "deleted") {
		t.Errorf("assigned %v, skipped %v", done.Assigned, skipped)
	}
	got := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs/"+unbooked.ID.String(), ""))
	if got.Status != "scheduled" || got.Technician == nil || got.Technician.ResourceID != w.priya || got.Visit == nil ||
		got.Visit.StartAt == nil || *got.Visit.StartAt != nine || got.RoutePosition == nil || *got.RoutePosition != 1 {
		t.Errorf("the assigned job: %+v", got)
	}
	if b := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs/"+booked.ID.String(), "")); b.Visit == nil ||
		b.Visit.StartAt.Local != "2027-01-05T13:00:00" || b.Priority != "urgent" {
		t.Errorf("the changed job was overwritten: %+v", b)
	}
	// The same assignment again, as a retry would send it: done already, nothing more changes.
	again, err := a.client.AssignVisits(ctx, as[:1])
	if err != nil || !slices.Equal(again.Assigned, []typeid.JobID{unbooked.ID}) || len(again.Skipped) != 0 {
		t.Errorf("again: %+v %v", again, err)
	}
	if v := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs/"+unbooked.ID.String(), "")).Version; v != got.Version {
		t.Errorf("again changed the job: version %d, was %d", v, got.Version)
	}
	// Scheduled by hand, it's in no route.
	rec := a.do(w.tenant, http.MethodPut, "/jobs/"+unbooked.ID.String()+"/visit", visit(w.priya, "2027-01-05T10:00:00"))
	if j := decode[fieldservice.Job](t, rec); rec.Code != http.StatusOK || j.RoutePosition != nil {
		t.Errorf("by hand: %d %+v", rec.Code, j.RoutePosition)
	}

	// The other workspace's day has its own visit alone, and our jobs are gone to it.
	theirs, err := a.client.PlanningVisits(tenancy.WithTenant(t.Context(), other.tenant), day, day.AddDate(0, 0, 1))
	if err != nil || len(theirs) != 1 || theirs[0].Summary != "Theirs" {
		t.Errorf("another workspace's day: %+v %v", theirs, err)
	}
	cross, err := a.client.AssignVisits(tenancy.WithTenant(t.Context(), other.tenant), as[1:2])
	if err != nil || len(cross.Skipped) != 1 || !strings.Contains(cross.Skipped[0].Reason, "deleted") {
		t.Errorf("assigning our job from another workspace: %+v %v", cross, err)
	}
}
