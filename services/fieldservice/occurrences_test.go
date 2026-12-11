package fieldservice_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
)

// occurrence is what Agreements sends for one of an agreement's occurrences: the tune-up, at the customer's place, on
// a Tuesday at 9, promised between 8 and noon.
func (w world) occurrence(agreement typeid.AgreementID, local string) fieldserviceclient.OccurrenceJob {
	day := local[:11]
	return fieldserviceclient.OccurrenceJob{ID: typeid.JobID(uuid.NewV7()), AgreementID: agreement,
		OccurrenceID: typeid.OccurrenceID(uuid.NewV7()), Want: fieldserviceclient.WantOpen,
		Summary: "Quarterly service", CustomerID: w.customer.ID, PlaceID: w.place.ID, ServiceID: &w.tuneUp.ID,
		Price:           &money.Amount{Amount: 11000, Currency: "USD"},
		Start:           localtime.Time{Local: local, Zone: "America/New_York"},
		DurationSeconds: 5400,
		Window: &fieldserviceclient.Window{StartAt: localtime.Time{Local: day + "08:00:00", Zone: "America/New_York"},
			EndAt: localtime.Time{Local: day + "12:00:00", Zone: "America/New_York"}}}
}

// An occurrence's job is made once, however many calls at once ask for it, with its visit at the occurrence's time
// and window for nobody yet; it's another workspace's to nobody.
func TestOccurrenceJobs(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	ctx := tenancy.WithTenant(t.Context(), w.tenant)
	agreement := typeid.AgreementID(uuid.NewV7())
	it := w.occurrence(agreement, "2027-01-12T09:00:00")

	// Eight at once, as a roll and a write racing would: one job, and each answer names it.
	var wg sync.WaitGroup
	answers := make([][]fieldserviceclient.OccurrenceJobState, 8)
	errs := make([]error, 8)
	for i := range answers {
		wg.Go(func() { answers[i], errs[i] = a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it}) })
	}
	wg.Wait()
	for i, st := range answers {
		if errs[i] != nil || len(st) != 1 || st[0].JobID == nil || *st[0].JobID != it.ID || st[0].Status != "new" ||
			st[0].Visit == nil || st[0].Visit.Status != fieldservice.VisitScheduled || st[0].Refused != "" {
			t.Fatalf("call %d: %+v %v", i, st, errs[i])
		}
	}
	list := decode[[]fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs?agreement_id="+agreement.String(), ""))
	if len(list) != 1 {
		t.Fatalf("the agreement's jobs: %+v", list)
	}
	job := list[0]
	if job.Source != "occurrence" || job.OccurrenceID == nil || *job.OccurrenceID != it.OccurrenceID ||
		job.AgreementID == nil || *job.AgreementID != agreement || len(job.Lines) != 1 ||
		job.Lines[0].Amount.Amount != 11000 || job.Visit == nil || job.Visit.Technician != nil ||
		job.Visit.Window == nil || job.Visit.Window.Start.Local != "2027-01-12T08:00:00" ||
		job.Visit.StartAt == nil || job.Visit.StartAt.Local != "2027-01-12T09:00:00" || len(job.Visits) != 1 {
		t.Fatalf("the occurrence's job: %+v", job)
	}

	// Sent again with a new time, untouched: made over, still one job and one visit.
	it.Start.Local = "2027-01-13T10:00:00"
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it}); err != nil || st[0].Kept {
		t.Fatalf("moved: %+v %v", st, err)
	}
	job = decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs/"+job.ID.String(), ""))
	if len(job.Visits) != 1 || job.Visit.StartAt.Local != "2027-01-13T10:00:00" {
		t.Errorf("made over: %+v", job.Visit)
	}

	// Another workspace: the job is 404, its customer isn't one here, and the same occurrence there is its own.
	if rec := a.do(other.tenant, http.MethodGet, "/jobs/"+job.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's job: %d", rec.Code)
	}
	octx := tenancy.WithTenant(t.Context(), other.tenant)
	if st, err := a.client.Occurrences(octx, []fieldserviceclient.OccurrenceJob{it}); err != nil ||
		st[0].Refused == "" || st[0].JobID != nil {
		t.Errorf("this workspace's customer, sent in another: %+v %v", st, err)
	}
	theirs := other.occurrence(agreement, "2027-01-12T09:00:00")
	theirs.OccurrenceID = it.OccurrenceID
	if st, err := a.client.Occurrences(octx, []fieldserviceclient.OccurrenceJob{theirs}); err != nil ||
		st[0].JobID == nil || *st[0].JobID != theirs.ID {
		t.Errorf("the same occurrence in another workspace: %+v %v", st, err)
	}

	// Cancelled: the job's cancelled, its visit too, for the customer's asking. Open again: renewed.
	it.Want = fieldserviceclient.WantCancelled
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it}); err != nil ||
		st[0].Status != "cancelled" || st[0].Visit == nil || st[0].Visit.Status != fieldservice.VisitCancelled ||
		st[0].Visit.StatusReason == nil || *st[0].Visit.StatusReason != "customer_asked" {
		t.Fatalf("cancelled: %+v %v", st, err)
	}
	it.Want = fieldserviceclient.WantOpen
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it}); err != nil ||
		st[0].Status != "new" || st[0].Visit == nil || st[0].Visit.Status != fieldservice.VisitScheduled {
		t.Fatalf("open again: %+v %v", st, err)
	}

	// Withdrawn, untouched: gone. Another, then assigned: kept, and says so.
	it.Want = fieldserviceclient.WantWithdrawn
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it}); err != nil || st[0].JobID != nil || st[0].Kept {
		t.Fatalf("withdrawn: %+v %v", st, err)
	}
	if rec := a.do(w.tenant, http.MethodGet, "/jobs/"+job.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a withdrawn job: %d", rec.Code)
	}
	next := w.occurrence(agreement, "2027-04-13T09:00:00")
	st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{next})
	if err != nil || st[0].JobID == nil {
		t.Fatalf("the next: %+v %v", st, err)
	}
	if rec := a.do(w.tenant, http.MethodPut, "/jobs/"+st[0].JobID.String()+"/visit",
		visit(w.morgan, "2027-04-13T09:00:00")); rec.Code != http.StatusOK {
		t.Fatalf("assigned: %d %s", rec.Code, rec.Body)
	}
	next.Want = fieldserviceclient.WantWithdrawn
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{next}); err != nil || !st[0].Kept ||
		st[0].Visit == nil || st[0].Visit.ResourceID == nil || *st[0].Visit.ResourceID != w.morgan {
		t.Errorf("withdrawing an assigned job: %+v %v", st, err)
	}
	// The job's ID, another job's: refused, never a failure.
	clash := w.occurrence(agreement, "2027-07-13T09:00:00")
	clash.ID = *st[0].JobID
	if st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{clash}); err != nil || st[0].Refused == "" {
		t.Errorf("another job's ID: %+v %v", st, err)
	}
}

// A visit through the technician's day: on their list, on the way, there, done with a signature, each an event on
// the visit and, for its end, one in the log; replayed, nothing changes. A visit that couldn't be done needs a reason,
// and another visit is booked after it.
func TestVisits(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	ctx := tenancy.WithTenant(t.Context(), w.tenant)
	agreement := typeid.AgreementID(uuid.NewV7())
	it := w.occurrence(agreement, "2027-01-12T09:00:00")
	st, err := a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{it})
	if err != nil || st[0].JobID == nil {
		t.Fatalf("the occurrence's job: %+v %v", st, err)
	}
	day := "/visits?from=2027-01-12T05:00:00Z&until=2027-01-13T05:00:00Z"
	if open := decode[[]fieldservice.DayVisit](t, a.do(w.tenant, http.MethodGet, day+"&unassigned=true", "")); len(open) != 1 ||
		open[0].Job.Source != "occurrence" || open[0].Job.OccurrenceID == nil {
		t.Fatalf("the day's unassigned visits: %+v", open)
	}
	jobPath := "/jobs/" + st[0].JobID.String()
	if rec := a.do(w.tenant, http.MethodPut, jobPath+"/visit", visit(w.morgan, "2027-01-12T09:00:00")); rec.Code != http.StatusOK {
		t.Fatalf("assigned: %d %s", rec.Code, rec.Body)
	}
	mine := decode[[]fieldservice.DayVisit](t, a.do(w.tenant, http.MethodGet, day+"&technician="+w.morgan.String(), ""))
	if len(mine) != 1 || mine[0].Technician == nil || mine[0].Status != fieldservice.VisitScheduled ||
		mine[0].Window == nil {
		t.Fatalf("Morgan's day: %+v", mine)
	}
	v := mine[0]
	path := "/visits/" + v.ID.String()
	if list := decode[[]fieldservice.DayVisit](t, a.do(other.tenant, http.MethodGet, day, "")); len(list) != 0 {
		t.Errorf("another workspace's day: %+v", list)
	}
	if rec := a.do(other.tenant, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's visit: %d", rec.Code)
	}

	// Pinned for route planning, against its version.
	rec := a.do(w.tenant, http.MethodPatch, path, `{"is_locked":true,"route_position":2}`, "If-Match", `"99"`)
	if rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale change: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPatch, path, `{"is_locked":true,"route_position":2}`,
		"If-Match", httpapi.VersionTag(v.Version))
	if got := decode[fieldservice.DayVisit](t, rec); rec.Code != http.StatusOK || !got.IsLocked ||
		got.RoutePosition == nil || *got.RoutePosition != 2 {
		t.Errorf("pinned: %d %s", rec.Code, rec.Body)
	}

	event := func(tenant uuid.UUID, body string) *httptest.ResponseRecorder {
		return a.do(tenant, http.MethodPost, path+"/events", body)
	}
	if rec := event(w.tenant, `{"kind":"not_completed","recorded":{"at":"2027-01-12T14:05:00Z"}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("not completed, no reason: %d %s", rec.Code, rec.Body)
	}
	if rec := event(other.tenant, `{"kind":"arrived","recorded":{"at":"2027-01-12T14:05:00Z"}}`); rec.Code != http.StatusNotFound {
		t.Errorf("arrived, in another workspace: %d %s", rec.Code, rec.Body)
	}
	if rec := event(w.tenant, `{"kind":"arrived","recorded":{"at":"2027-01-12T14:05:00Z","point":{"longitude":-75.55,"latitude":39.74}}}`); rec.Code != http.StatusCreated {
		t.Fatalf("arrived: %d %s", rec.Code, rec.Body)
	}
	if job := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, jobPath, "")); job.Status != "in_progress" ||
		job.Visit.Status != fieldservice.VisitOnSite || job.Visit.ArrivedAt == nil ||
		!job.Visit.ArrivedAt.Equal(time.Date(2027, 1, 12, 14, 5, 0, 0, time.UTC)) {
		t.Errorf("on site: %+v", job.Visit)
	}
	done := `{"id":"` + typeid.VisitEventID(uuid.NewV7()).String() + `","kind":"completed","recorded":{"at":"2027-01-12T15:20:00Z"},` +
		`"note":"All done.","signed_by":"Avery Example","signature":"data:image/png;base64,iVBORw0KGgo="}`
	if rec := event(w.tenant, done); rec.Code != http.StatusCreated {
		t.Fatalf("completed: %d %s", rec.Code, rec.Body)
	}
	if rec := event(w.tenant, done); rec.Code != http.StatusOK {
		t.Errorf("completed, replayed: %d %s", rec.Code, rec.Body)
	}
	job := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, jobPath, ""))
	if job.Status != "done" || job.Visit.Status != fieldservice.VisitCompleted || job.Visit.CompletedAt == nil {
		t.Errorf("done: %+v %+v", job, job.Visit)
	}
	if rec := event(w.tenant, `{"kind":"arrived","recorded":{"at":"2027-01-12T16:00:00Z"}}`); rec.Code != http.StatusConflict {
		t.Errorf("arriving at a completed visit: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]fieldservice.VisitEvent](t, a.do(w.tenant, http.MethodGet, path+"/events", "")); len(list) != 2 ||
		list[1].Kind != "completed" {
		t.Errorf("the visit's events: %+v", list)
	}

	// Another occurrence, not done (nobody home): the job's new again, and a second visit is booked for it.
	second := w.occurrence(agreement, "2027-04-13T09:00:00")
	st, err = a.client.Occurrences(ctx, []fieldserviceclient.OccurrenceJob{second})
	if err != nil || st[0].JobID == nil {
		t.Fatalf("the second occurrence: %+v %v", st, err)
	}
	secondPath := "/jobs/" + st[0].JobID.String()
	if rec := a.do(w.tenant, http.MethodPut, secondPath+"/visit", visit(w.priya, "2027-04-13T09:00:00")); rec.Code != http.StatusOK {
		t.Fatalf("assigned: %d %s", rec.Code, rec.Body)
	}
	path = "/visits/" + st[0].Visit.ID.String()
	if rec := event(w.tenant, `{"kind":"not_completed","reason":"not_home","recorded":{"at":"2027-04-13T13:30:00Z"}}`); rec.Code != http.StatusCreated {
		t.Fatalf("not completed: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPut, secondPath+"/visit", visit(w.priya, "2027-04-15T09:00:00"))
	again := decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || len(again.Visits) != 2 || again.Visits[0].Status != fieldservice.VisitNotCompleted ||
		*again.Visits[0].StatusReason != "not_home" || again.Visit.Status != fieldservice.VisitScheduled {
		t.Errorf("a second visit: %d %s", rec.Code, rec.Body)
	}

	// The log: each assignment, the completion and the visit not done, with the occurrence each was for.
	log := a.svc.EventLog()
	if err := log.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Every page: the log is the whole database's, other tests' events and earlier runs' included.
	var all []events.Event
	for from := events.Position(0); ; {
		b, err := log.Read(t.Context(), from, events.Filter{}, events.ReadLimit, 0)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b.Events...)
		if b.Through >= b.Head || b.Through == from {
			break
		}
		from = b.Through
	}
	seen := map[string]int{}
	for _, e := range all {
		if e.Workspace != w.tenant {
			continue
		}
		seen[e.Type]++
		if e.Type == fieldserviceclient.JobChanged.Name {
			// An occurrence's job says which occurrence it does, so a report counts the occurrence and not it again.
			j, err := events.Decode(fieldserviceclient.JobChanged, e)
			if err != nil || j.OccurrenceID == nil || j.AgreementID == nil {
				t.Errorf("%s: %+v %v", e.Type, j, err)
			}
			continue
		}
		var p fieldserviceclient.Visit
		if err := json.Unmarshal(e.Data, &p); err != nil || p.Occurrence == nil || p.Job == (typeid.JobID{}) {
			t.Errorf("%s: %+v %v", e.Type, p, err)
		}
	}
	if seen["job.changed"] == 0 || seen["visit.assigned"] != 3 || seen["visit.completed"] != 1 || seen["visit.not_completed"] != 1 {
		t.Errorf("the log: %v", seen)
	}
}
