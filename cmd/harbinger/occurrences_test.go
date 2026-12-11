package main

import (
	"context"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements"
	"github.com/flagon-io/harbinger/services/fieldservice"
)

// An agreement's occurrences become Field service's jobs, through its client, and how their visits went comes back
// to Agreements through Field service's events: the seam both ways, in one process as Harbinger runs. Another
// workspace sees neither side.
func TestOccurrencesBecomeJobs(t *testing.T) {
	t.Parallel()
	ours, theirs := workspace("Ours"), workspace("Theirs")
	a := newRoutesAPI(t, ours, nil)
	other := a.seedPeople(t, map[string][]seed.Membership{"Other": {{Workspace: theirs, Role: auth.RoleOwner}}})["Other"]

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{}, 2)
	go func() { _ = a.p.fieldservice.EventLog().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.agreements.EventFollower().Run(ctx); done <- struct{}{} }()
	defer func() {
		cancel()
		<-done
		<-done
	}()

	place := a.created(a.token, a.base+"/customers/"+a.customer+"/places", `{"label":"Home","address":{"country":"US",`+
		`"lines":["10 Sample Street"],"locality":"Wilmington","region":"DE","postal_code":"19808"},`+
		`"point":{"longitude":-75.70,"latitude":39.73}}`)
	service := a.created(a.token, a.base+"/catalog-items", `{"kind":"service","name":"Exterior service",`+
		`"unit_price":{"amount":"5900","currency":"USD","per":"each"},"duration":2700}`)
	ny, _ := time.LoadLocation("America/New_York")
	first := time.Now().In(ny).AddDate(0, 0, 2).Format(time.DateOnly) + "T09:00:00"
	rec := a.do(a.token, http.MethodPost, a.base+"/agreements", `{"customer":{"id":"`+a.customer+`"},"place_id":"`+
		place+`","service":{"id":"`+service+`"},"recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=3","starts":"`+first+
		`","zone":"America/New_York"},"price":{"amount":5900,"currency":"USD","per":"visit"},"arrival_window_seconds":14400}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /agreements: %d %s", rec.Code, rec.Body)
	}
	ag := decodeAs[agreements.Agreement](t, rec)
	occurrences := func() []agreements.Occurrence {
		t.Helper()
		return decodeAs[[]agreements.Occurrence](t, a.do(a.token, http.MethodGet,
			a.base+"/agreements/"+ag.ID.String()+"/occurrences", ""))
	}
	os := occurrences()
	if len(os) < 2 || os[0].Status != "open" || os[0].JobID == nil || os[0].VisitID == nil || os[1].JobID != nil {
		t.Fatalf("occurrences: %+v", os)
	}

	// Field service has the job, made from the occurrence, linked back to it.
	job := a.getJob(*os[0].JobID)
	if job.Source != "occurrence" || job.AgreementID == nil || *job.AgreementID != ag.ID || job.OccurrenceID == nil ||
		*job.OccurrenceID != os[0].ID || job.Visit == nil || job.Visit.ID != *os[0].VisitID ||
		len(job.ArrivalWindows) != 1 || job.ArrivalWindows[0].StartAt.Local != first || len(job.Lines) != 1 {
		t.Fatalf("the occurrence's job: %+v", job)
	}
	theirBase := "/workspaces/" + theirs.ID.String()
	for _, path := range []string{"/jobs/" + job.ID.String(), "/occurrences/" + os[0].ID.String(),
		"/visits/" + job.Visit.ID.String()} {
		if rec := a.do(other.Token, http.MethodGet, theirBase+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's member, %s: %d", path, rec.Code)
		}
	}

	// The technician is booked, goes, and finishes; the occurrence hears of it from Field service's events.
	rec = a.do(a.token, http.MethodPut, a.base+"/jobs/"+job.ID.String()+"/visit", `{"resource_id":"`+
		a.resource.String()+`","start_at":{"local":"`+first+`","zone":"America/New_York"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("booking the visit: %d %s", rec.Code, rec.Body)
	}
	visit := a.base + "/visits/" + job.Visit.ID.String() + "/events"
	at := time.Now().UTC().Format(time.RFC3339)
	for _, body := range []string{`{"kind":"arrived","recorded":{"at":"` + at + `"}}`,
		`{"id":"` + typeid.VisitEventID(uuid.NewV7()).String() + `","kind":"completed","recorded":{"at":"` + at +
			`"},"note":"All done."}`} {
		if rec := a.do(a.token, http.MethodPost, visit, body); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	// A subscription waits up to its claim interval for another test's follower to let go of it.
	deadline := time.Now().Add(30 * time.Second)
	for os = occurrences(); os[0].Status != "completed"; os = occurrences() {
		if time.Now().After(deadline) {
			t.Fatalf("the visit's completion never reached its occurrence: %+v", os[0])
		}
		time.Sleep(100 * time.Millisecond)
	}
	if os[0].CompletedAt == nil {
		t.Errorf("completed with no time: %+v", os[0])
	}
	if j := a.getJob(job.ID); j.Status != "done" || j.Visit.Status != fieldservice.VisitCompleted {
		t.Errorf("the job: %+v", j)
	}

	// Cancelling the agreement cancels the jobs to come; the one done stays done.
	rec = a.do(a.token, http.MethodPost, a.base+"/agreements/"+ag.ID.String()+"/status-changes",
		`{"status":"cancelled","reason":"Moved away"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancelling: %d %s", rec.Code, rec.Body)
	}
	if os = occurrences(); os[0].Status != "completed" || os[1].Status != "cancelled" {
		t.Errorf("after cancelling: %+v", os[:2])
	}
}
