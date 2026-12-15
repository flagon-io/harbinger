package routing_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/routing"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// jobs stands in for Field service: each workspace's visits to plan, and the assignments made of them, with a job's
// version checked as Field service checks it.
type jobs struct {
	mu       sync.Mutex
	visits   map[uuid.UUID][]fieldserviceclient.PlanningVisit
	assigned map[uuid.UUID][]fieldserviceclient.VisitAssignment
}

func (j *jobs) PlanningVisits(ctx context.Context, _, _ time.Time) ([]fieldserviceclient.PlanningVisit, error) {
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, errors.New("no workspace")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.visits[ws]), nil
}

func (j *jobs) AssignVisits(ctx context.Context, as []fieldserviceclient.VisitAssignment) (fieldserviceclient.AssignedVisits,
	error) {
	ws, _ := tenancy.FromContext(ctx)
	j.mu.Lock()
	defer j.mu.Unlock()
	out := fieldserviceclient.AssignedVisits{Assigned: []typeid.JobID{}, Skipped: []fieldserviceclient.SkippedVisit{}}
	for _, a := range as {
		i := slices.IndexFunc(j.visits[ws], func(v fieldserviceclient.PlanningVisit) bool { return v.JobID == a.JobID })
		if i < 0 {
			out.Skipped = append(out.Skipped, fieldserviceclient.SkippedVisit{JobID: a.JobID, Reason: "It was deleted."})
			continue
		}
		v := &j.visits[ws][i]
		if v.Version != a.Version {
			out.Skipped = append(out.Skipped, fieldserviceclient.SkippedVisit{JobID: a.JobID,
				Reason: "It changed after the plan was made."})
			continue
		}
		v.Version++
		v.ResourceID = new(a.ResourceID)
		j.assigned[ws] = append(j.assigned[ws], a)
		out.Assigned = append(out.Assigned, a.JobID)
	}
	return out, nil
}

// touch changes a job, as someone editing it while the plan is looked over would.
func (j *jobs) touch(ws uuid.UUID, id typeid.JobID) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for i := range j.visits[ws] {
		if j.visits[ws][i].JobID == id {
			j.visits[ws][i].Version++
		}
	}
}

func (j *jobs) assignments(ws uuid.UUID) []fieldserviceclient.VisitAssignment {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.assigned[ws])
}

// roster stands in for Scheduling: each workspace's resources, with their day as Scheduling works it out.
type roster struct {
	resources map[uuid.UUID][]schedulingclient.RosterResource
}

func (r *roster) Roster(ctx context.Context, q schedulingclient.RosterQuery) ([]schedulingclient.RosterResource, error) {
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, errors.New("no workspace")
	}
	var out []schedulingclient.RosterResource
	for _, res := range r.resources[ws] {
		if slices.Contains(q.ResourceIDs, res.ID) || res.UserID != nil && slices.Contains(q.UserIDs, *res.UserID) {
			out = append(out, res)
		}
	}
	return out, nil
}

// world is two workspaces' days: ours, with three resources and the visits that try every rule, and theirs, with
// one visit.
type world struct {
	ours, theirs                       uuid.UUID
	jobs                               *jobs
	day                                time.Time
	morgan, sam, riley, theirTech      typeid.ResourceID
	morganUser, samUser, nobody        typeid.UserID
	urgent, ladder, pinned, fixed, far typeid.JobID
	noPoint, elsewhere, theirJob       typeid.JobID
}

const zone = "America/New_York"

func at(day time.Time, clock string) time.Time {
	t, _ := time.Parse("15:04", clock)
	return day.Add(time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute)
}

func newWorld(t *testing.T, a *api) *world {
	t.Helper()
	loc, _ := time.LoadLocation(zone)
	w := &world{ours: databasetest.NewTenant(), theirs: databasetest.NewTenant(),
		day:    time.Date(2027, 1, 12, 0, 0, 0, 0, loc),
		morgan: typeid.ResourceID(uuid.NewV7()), sam: typeid.ResourceID(uuid.NewV7()),
		riley: typeid.ResourceID(uuid.NewV7()), theirTech: typeid.ResourceID(uuid.NewV7()),
		morganUser: typeid.UserID(uuid.NewV7()), samUser: typeid.UserID(uuid.NewV7()),
		nobody: typeid.UserID(uuid.NewV7())}
	for _, id := range []*typeid.JobID{&w.urgent, &w.ladder, &w.pinned, &w.fixed, &w.far, &w.noPoint, &w.elsewhere,
		&w.theirJob} {
		*id = typeid.JobID(uuid.NewV7())
	}
	open := func(spans ...string) []schedulingclient.Interval {
		var out []schedulingclient.Interval
		for i := 0; i+1 < len(spans); i += 2 {
			out = append(out, schedulingclient.Interval{Start: at(w.day, spans[i]), End: at(w.day, spans[i+1])})
		}
		return out
	}
	rs := &roster{resources: map[uuid.UUID][]schedulingclient.RosterResource{
		w.ours: {
			// Morgan works the morning and the afternoon, with lunch between, and carries a ladder.
			{ID: w.morgan, Name: "Morgan Hale", UserID: &w.morganUser, Skills: []string{"ladder"},
				Open: open("08:00", "12:00", "12:30", "17:00")},
			// Sam starts from home.
			{ID: w.sam, Name: "Sam Rivera", UserID: &w.samUser, Skills: []string{},
				Home: &schedulingclient.Point{Longitude: -75.55, Latitude: 39.75}, Open: open("08:00", "17:00")},
			// Riley's calendar is closed that day.
			{ID: w.riley, Name: "Riley Crew", Skills: []string{}},
		},
		w.theirs: {{ID: w.theirTech, Name: "Their Tech", Skills: []string{}, Open: open("08:00", "17:00")}},
	}}
	visit := func(id typeid.JobID, name string, lon, lat float64) fieldserviceclient.PlanningVisit {
		return fieldserviceclient.PlanningVisit{JobID: id, Version: 1, Summary: "Service", Status: "new",
			CustomerName: name, Address: "1 Sample Street", PostalCode: "19808",
			Point:           &fieldserviceclient.Point{Longitude: lon, Latitude: lat},
			DurationSeconds: 1800, Windows: []fieldserviceclient.Window{}, RequiredSkills: []string{},
			Priority: "normal"}
	}
	urgent := visit(w.urgent, "Avery Urgent", -75.70, 39.73)
	urgent.Priority = "urgent"
	urgent.Windows = []fieldserviceclient.Window{{StartAt: localtime.Time{Local: "2027-01-12T13:00:00", Zone: zone},
		EndAt: localtime.Time{Local: "2027-01-12T14:00:00", Zone: zone}}}
	ladder := visit(w.ladder, "Blake Ladder", -75.69, 39.74)
	ladder.RequiredSkills = []string{"ladder"}
	pinned := visit(w.pinned, "Cameron Pinned", -75.66, 39.72)
	pinned.PinnedResourceID = &w.sam
	fixed := visit(w.fixed, "Dana Fixed", -75.68, 39.71)
	fixed.Fixed, fixed.Status, fixed.ResourceID = true, "on_site", &w.morgan
	fixed.Start, fixed.End = new(at(w.day, "10:00")), new(at(w.day, "10:30"))
	far := visit(w.far, "Ellis Far", -75.62, 39.70)
	far.PostalCode = "19701"
	noPoint := visit(w.noPoint, "Finley Nowhere", 0, 0)
	noPoint.Point = nil
	elsewhere := visit(w.elsewhere, "Gray Elsewhere", -75.65, 39.73)
	elsewhere.ResourceID = new(typeid.ResourceID(uuid.NewV7()))
	elsewhere.Start = new(at(w.day, "09:00"))
	w.jobs = &jobs{visits: map[uuid.UUID][]fieldserviceclient.PlanningVisit{
		w.ours:   {urgent, ladder, pinned, fixed, far, noPoint, elsewhere},
		w.theirs: {visit(w.theirJob, "Their Customer", -75.70, 39.73)},
	}, assigned: map[uuid.UUID][]fieldserviceclient.VisitAssignment{}}
	a.svc.Using(w.jobs, rs)
	return w
}

func (w *world) planBody(apply bool, extra string) string {
	b := `{"day":"2027-01-12","depot":{"longitude":-75.6,"latitude":39.74},` +
		`"technician_ids":["` + w.morganUser.String() + `","` + w.samUser.String() + `","` + w.nobody.String() + `"],` +
		`"resource_ids":["` + w.riley.String() + `"]` + extra
	if !apply {
		b += `,"apply":false`
	}
	return b + "}"
}

// A plan's day is its depot's, in the depot's zone: never the zone of whoever plans it.
func TestPlanInTheDepotsZone(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := newWorld(t, a)
	rec := a.do(w.theirs, http.MethodPost, "/route-plans", `{"day":"2027-01-12",`+
		`"depot":{"longitude":-104.99,"latitude":39.74},"resource_ids":["`+w.theirTech.String()+`"],"apply":false}`)
	if plan := decode[routing.RoutePlan](t, rec); rec.Code != http.StatusCreated || plan.Zone != "America/Denver" {
		t.Errorf("a plan from a depot in Denver: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.theirs, http.MethodPost, "/route-plans", `{"day":"2027-01-12","zone":"Asia/Tokyo",`+
		`"depot":{"longitude":-104.99,"latitude":39.74},"resource_ids":["`+w.theirTech.String()+`"]}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a plan naming its own zone: %d %s", rec.Code, rec.Body)
	}
}

func stopsOf(p routing.RoutePlan, res typeid.ResourceID) []routing.PlanStop {
	for _, r := range p.Routes {
		if r.ResourceID == res {
			return r.Stops
		}
	}
	return nil
}

func reasonFor(list []routing.PlanUnassigned, id typeid.JobID) string {
	for _, u := range list {
		if u.JobID == id {
			return u.Reason
		}
	}
	return ""
}

// Planning a day plans each resource from their calendar (the gap in their hours a break, a closed day off), their
// skills and their home; places each visit in its window, with someone with its skills, its pinned technician, and
// keeps one under way where it is; says why for each it can't place and each person off; and, made without applying,
// changes nothing until it's applied, when a job changed since is skipped, never overwritten.
func TestPlanADay(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := newWorld(t, a)

	rec := a.do(w.ours, http.MethodPost, "/route-plans", w.planBody(false, ""))
	plan := decode[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusCreated || plan.Applied || plan.AppliedAt != nil || len(plan.Routes) != 2 {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	if n := len(w.jobs.assignments(w.ours)); n != 0 {
		t.Errorf("a plan not applied assigned %d visits", n)
	}
	if plan.Zone != zone {
		t.Errorf("planned in %q, not the depot's zone", plan.Zone)
	}

	morgan, sam := stopsOf(plan, w.morgan), stopsOf(plan, w.sam)
	has := func(stops []routing.PlanStop, id typeid.JobID) *routing.PlanStop {
		for i := range stops {
			if stops[i].JobID == id {
				return &stops[i]
			}
		}
		return nil
	}
	if has(morgan, w.ladder) == nil {
		t.Errorf("the visit needing a ladder isn't Morgan's: %+v", plan.Routes)
	}
	if has(sam, w.pinned) == nil {
		t.Errorf("the visit pinned to Sam isn't Sam's: %+v", plan.Routes)
	}
	if st := has(morgan, w.fixed); st == nil || !st.Fixed || st.Local != "2027-01-12T10:00:00" {
		t.Errorf("the visit under way moved: %+v", st)
	}
	urgent := has(morgan, w.urgent)
	if urgent == nil {
		urgent = has(sam, w.urgent)
	}
	if urgent == nil || urgent.Local < "2027-01-12T13:00:00" || urgent.Local > "2027-01-12T14:00:00" {
		t.Errorf("the urgent visit outside its window: %+v", urgent)
	}
	for _, r := range plan.Routes {
		switch r.ResourceID {
		case w.morgan:
			if len(r.Breaks) > 1 || r.TechnicianID == nil || *r.TechnicianID != w.morganUser || r.Name != "Morgan Hale" ||
				r.Start != plan.Depot {
				t.Errorf("Morgan's route: %+v", r)
			}
		case w.sam:
			if len(r.Breaks) != 0 || r.Start.Longitude != -75.55 {
				t.Errorf("Sam's route doesn't start from home: %+v", r)
			}
		}
	}
	if reason := reasonFor(plan.Unassigned, w.noPoint); !strings.Contains(reason, "no point") {
		t.Errorf("the visit with no point: %q", reason)
	}
	for _, r := range plan.Routes {
		if has(r.Stops, w.elsewhere) != nil || reasonFor(plan.Unassigned, w.elsewhere) != "" {
			t.Errorf("a visit booked with someone outside the plan was planned")
		}
	}
	off := map[string]string{}
	for _, o := range plan.Off {
		switch {
		case o.ResourceID != nil && *o.ResourceID == w.riley:
			off["riley"] = o.Reason
		case o.TechnicianID != nil && *o.TechnicianID == w.nobody:
			off["nobody"] = o.Reason
		}
	}
	if !strings.Contains(off["riley"], "no hours") || !strings.Contains(off["nobody"], "no active resource") {
		t.Errorf("off: %+v", plan.Off)
	}

	// Applying it later books what it placed, but the one under way and one changed since: that's skipped, with why.
	w.jobs.touch(w.ours, w.ladder)
	rec = a.do(w.ours, http.MethodPut, "/route-plans/"+plan.ID.String()+"/application", "")
	applied := decode[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusOK || !applied.Applied || applied.AppliedAt == nil {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	if len(applied.Skipped) != 1 || applied.Skipped[0].JobID != w.ladder || applied.Skipped[0].CustomerName != "Blake Ladder" {
		t.Errorf("skipped: %+v", applied.Skipped)
	}
	made := w.jobs.assignments(w.ours)
	for _, as := range made {
		if as.JobID == w.fixed || as.JobID == w.ladder {
			t.Errorf("assigned %s, which it should have left", as.JobID)
		}
		if as.StartAt.Zone != zone || as.RoutePosition < 1 {
			t.Errorf("assignment %+v", as)
		}
	}
	if len(made) != 3 { // the urgent, the pinned and the one elsewhere: no territory, so every visit of the day
		t.Errorf("assignments: %+v", made)
	}
	// Again: idempotent, nothing more booked.
	rec = a.do(w.ours, http.MethodPut, "/route-plans/"+plan.ID.String()+"/application", "")
	if again := decode[routing.RoutePlan](t, rec); rec.Code != http.StatusOK || !again.Applied ||
		len(w.jobs.assignments(w.ours)) != 3 {
		t.Errorf("applying again: %d %+v", rec.Code, again)
	}
	feed := decode[[]routing.RoutePlan](t, a.await(1, func() *httptest.ResponseRecorder {
		return a.do(w.ours, http.MethodGet, "/route-plans/changes", "")
	}))
	if len(feed) != 1 || !feed[0].Applied {
		t.Errorf("the feed after applying: %+v", feed)
	}

	// Only the day's newest plan may be applied.
	older := decode[routing.RoutePlan](t, a.do(w.ours, http.MethodPost, "/route-plans", w.planBody(false, "")))
	newer := decode[routing.RoutePlan](t, a.do(w.ours, http.MethodPost, "/route-plans", w.planBody(false, "")))
	if rec := a.do(w.ours, http.MethodPut, "/route-plans/"+older.ID.String()+"/application", ""); rec.Code != http.StatusConflict {
		t.Errorf("applying an older plan: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.ours, http.MethodPut, "/route-plans/"+newer.ID.String()+"/application", ""); rec.Code != http.StatusOK {
		t.Errorf("applying the newest: %d %s", rec.Code, rec.Body)
	}

	// Another workspace sees none of it, and plans only its own.
	if rec := a.do(w.theirs, http.MethodGet, "/route-plans/"+plan.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's plan: %d", rec.Code)
	}
	if rec := a.do(w.theirs, http.MethodPut, "/route-plans/"+plan.ID.String()+"/application", ""); rec.Code != http.StatusNotFound {
		t.Errorf("applying another workspace's plan: %d", rec.Code)
	}
	rec = a.do(w.theirs, http.MethodPost, "/route-plans", `{"day":"2027-01-12",`+
		`"depot":{"longitude":-75.6,"latitude":39.74},"resource_ids":["`+w.theirTech.String()+`","`+w.morgan.String()+`"]}`)
	theirs := decode[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusCreated || len(theirs.Routes) != 1 || len(theirs.Routes[0].Stops) != 1 ||
		theirs.Routes[0].Stops[0].JobID != w.theirJob || len(theirs.Off) != 1 {
		t.Errorf("their plan: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]routing.RoutePlan](t, a.do(w.theirs, http.MethodGet, "/route-plans", "")); len(list) != 1 {
		t.Errorf("their plans: %d", len(list))
	}
}

// Planning and applying at once books each visit it placed, and a job changed meanwhile is unassigned, with why; a
// territory plans only its visits; the same plan ID answers the plan it made.
func TestPlanAndApply(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := newWorld(t, a)
	rec := a.do(w.ours, http.MethodPost, "/territories", `{"name":"North","postal_codes":["19808"],"route_days":[2],`+
		`"technician_ids":["`+w.morganUser.String()+`","`+w.samUser.String()+`"],"depot":{"longitude":-75.6,"latitude":39.74}}`)
	territory := decode[routing.Territory](t, rec)
	if rec.Code != http.StatusCreated {
		t.Fatalf("territory: %d %s", rec.Code, rec.Body)
	}
	id := typeid.RoutePlanID(uuid.NewV7()).String()
	body := `{"id":"` + id + `","day":"2027-01-12","territory_id":"` + territory.ID.String() + `"}`
	rec = a.do(w.ours, http.MethodPost, "/route-plans", body)
	plan := decode[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusCreated || !plan.Applied || plan.AppliedAt == nil {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	for _, r := range plan.Routes {
		for _, st := range r.Stops {
			if st.JobID == w.far {
				t.Errorf("another territory's visit was planned")
			}
		}
	}
	if n := len(w.jobs.assignments(w.ours)); n != 3 { // the urgent, the ladder and the pinned
		t.Errorf("assigned %d: %+v", n, w.jobs.assignments(w.ours))
	}
	rec = a.do(w.ours, http.MethodPost, "/route-plans", body)
	if again := decode[routing.RoutePlan](t, rec); rec.Code != http.StatusOK || again.ID != plan.ID {
		t.Errorf("the same plan again: %d %+v", rec.Code, again)
	}
	if n := len(w.jobs.assignments(w.ours)); n != 3 {
		t.Errorf("the same plan again assigned more: %d", n)
	}
	// A plan applied after its job changed skips it, and says why.
	rec = a.do(w.theirs, http.MethodPost, "/route-plans", `{"day":"2027-01-12",`+
		`"depot":{"longitude":-75.6,"latitude":39.74},"resource_ids":["`+w.theirTech.String()+`"],"apply":false}`)
	stale := decode[routing.RoutePlan](t, rec)
	w.jobs.touch(w.theirs, w.theirJob)
	rec = a.do(w.theirs, http.MethodPut, "/route-plans/"+stale.ID.String()+"/application", "")
	if got := decode[routing.RoutePlan](t, rec); rec.Code != http.StatusOK || len(got.Skipped) != 1 ||
		!strings.Contains(got.Skipped[0].Reason, "changed") {
		t.Errorf("a stale plan applied: %d %s", rec.Code, rec.Body)
	}
}
