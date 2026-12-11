package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice"
	"github.com/flagon-io/harbinger/services/routing"
	"github.com/flagon-io/harbinger/services/scheduling"
)

// planDay is the Tuesday the tests plan: Field service's jobs that day, for Scheduling's resources working it.
const planDay = "2027-01-12"

type routesAPI struct {
	*platformAPI
	token    string
	user     typeid.UserID
	base     string
	resource typeid.ResourceID
	customer string
}

// newRoutesAPI is the platform with an owner of w signed in, Field service installed, and the owner on the road as a
// resource working weekdays from 08:00 to 17:00 in New York; solver, when not nil, is its routing engine.
func newRoutesAPI(t *testing.T, w seed.Workspace, solver engine.Solver) *routesAPI {
	t.Helper()
	var a *platformAPI
	if solver == nil {
		a = newPlatformAPI(t)
	} else {
		a = newPlatformAPIWith(t, nil)
		a.p.routing.WithSolver(solver, true)
	}
	people := a.seedPeople(t, map[string][]seed.Membership{"Office": {{Workspace: w, Role: auth.RoleOwner}}})
	office := people["Office"]
	// Field service answers only where it's installed: Harbinger's apps are published, as harbinger migrate does.
	if err := a.p.apps.Publish(t.Context(), databasetest.Open(t, sources()...)); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	owner := []seed.Account{{ID: office.ID, Memberships: []seed.Membership{{Workspace: w, Role: auth.RoleOwner}}}}
	if err := a.p.apps.Installs([]seed.Install{{Workspace: w, Slug: fieldservice.App}}).Seed(t.Context(), seed.Missing,
		owner); err != nil {
		t.Fatalf("installing Field service: %v", err)
	}
	r := &routesAPI{platformAPI: a, token: office.Token, user: office.ID, base: "/workspaces/" + w.ID.String()}
	hours := `[{"from":"08:00","to":"17:00"}]`
	rec := a.do(r.token, http.MethodPost, r.base+"/resources", `{"name":"Morgan Hale","user_id":"`+office.ID.String()+
		`","calendar":{"zone":"America/New_York","weekly":{"mon":`+hours+`,"tue":`+hours+`,"wed":`+hours+`,"thu":`+
		hours+`,"fri":`+hours+`},"exceptions":[]}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /resources: %d %s", rec.Code, rec.Body)
	}
	r.resource = decodeAs[scheduling.Resource](t, rec).ID
	contact := a.created(r.token, r.base+"/contacts", `{"kind":"person","name":"Avery Sample"}`)
	r.customer = a.created(r.token, r.base+"/customers", `{"contact_id":"`+contact+`","currency":"USD"}`)
	return r
}

// job makes a job at a place in postal, at a point near Wilmington, to be visited between 09:00 and 12:00 on the
// plan's day.
func (a *routesAPI) job(summary, postal string, lon, lat float64) fieldservice.Job {
	a.t.Helper()
	place := a.created(a.token, a.base+"/customers/"+a.customer+"/places", fmt.Sprintf(`{"label":%q,`+
		`"address":{"country":"US","lines":["10 Sample Street"],"locality":"Wilmington","region":"DE",`+
		`"postal_code":%q},"point":{"longitude":%f,"latitude":%f}}`, summary, postal, lon, lat))
	rec := a.do(a.token, http.MethodPost, a.base+"/jobs", `{"summary":"`+summary+`","customer_id":"`+a.customer+
		`","place_id":"`+place+`","arrival_windows":[{"start_at":{"local":"`+planDay+
		`T09:00:00","zone":"America/New_York"},"end_at":{"local":"`+planDay+`T12:00:00","zone":"America/New_York"}}]}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /jobs: %d %s", rec.Code, rec.Body)
	}
	return decodeAs[fieldservice.Job](a.t, rec)
}

func (a *routesAPI) getJob(id typeid.JobID) fieldservice.Job {
	a.t.Helper()
	rec := a.do(a.token, http.MethodGet, a.base+"/jobs/"+id.String(), "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET /jobs: %d %s", rec.Code, rec.Body)
	}
	return decodeAs[fieldservice.Job](a.t, rec)
}

const planDepot = `{"longitude":-75.6,"latitude":39.74}`

// Planning a territory's day, through the API as a workspace's office would, orders its jobs' visits (and only its
// own) into the routes of the resources Scheduling has on the road, books each in Field service with its technician,
// place in the day and start, and keeps the plan; the same plan ID again answers it unchanged. Another workspace sees
// none of it.
func TestPlanATerritorysDay(t *testing.T) {
	t.Parallel()
	ours, theirs := workspace("Ours"), workspace("Theirs")
	a := newRoutesAPI(t, ours, nil)
	other := a.seedPeople(t, map[string][]seed.Membership{"Other": {{Workspace: theirs, Role: auth.RoleOwner}}})["Other"]
	first := a.job("Avery Sample", "19808", -75.70, 39.73)
	second := a.job("Blake Example", "19808", -75.69, 39.74)
	elsewhere := a.job("Cameron Demo", "19701", -75.66, 39.63) // another territory's
	rec := a.do(a.token, http.MethodPost, a.base+"/territories", `{"name":"North","postal_codes":["19808"],
		"route_days":[2],"technician_ids":["`+a.user.String()+`"],"depot":`+planDepot+`}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("territory: %d %s", rec.Code, rec.Body)
	}
	territory := decodeAs[routing.Territory](t, rec)

	id := typeid.RoutePlanID(uuid.NewV7()).String()
	body := `{"id":"` + id + `","day":"` + planDay + `","zone":"America/New_York","territory_id":"` +
		territory.ID.String() + `"}`
	rec = a.do(a.token, http.MethodPost, a.base+"/route-plans", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	plan := decodeAs[routing.RoutePlan](t, rec)
	if len(plan.Routes) != 1 || len(plan.Routes[0].Stops) != 2 || len(plan.Unassigned) != 0 || !plan.Applied ||
		plan.Travel != "straight_lines" || plan.Routes[0].ResourceID != a.resource {
		t.Fatalf("plan %+v", plan)
	}
	for i, st := range plan.Routes[0].Stops {
		if st.JobID != first.ID && st.JobID != second.ID || st.Local < planDay+"T09:00:00" || st.Local > planDay+"T12:00:00" {
			t.Errorf("stop %d: %+v", i+1, st)
		}
		j := a.getJob(st.JobID)
		if j.Technician == nil || j.Technician.ResourceID != a.resource || j.RoutePosition == nil ||
			int(*j.RoutePosition) != i+1 || j.Visit == nil || j.Visit.StartAt.Local != st.Local {
			t.Errorf("%s after planning: %+v, want stop %d at %s", st.CustomerName, j, i+1, st.Local)
		}
	}
	if j := a.getJob(elsewhere.ID); j.Technician != nil {
		t.Errorf("another territory's job was assigned: %+v", j)
	}

	rec = a.do(a.token, http.MethodPost, a.base+"/route-plans", body)
	if again := decodeAs[routing.RoutePlan](t, rec); rec.Code != http.StatusOK || again.ID != plan.ID {
		t.Errorf("the same plan again: %d %+v", rec.Code, again)
	}
	rec = a.do(a.token, http.MethodGet, a.base+"/route-plans?day="+planDay, "")
	if list := decodeAs[[]routing.RoutePlan](t, rec); len(list) != 1 {
		t.Errorf("the day's plans: %d", len(list))
	}

	for _, path := range []string{"/route-plans/" + id, "/territories/" + territory.ID.String()} {
		if rec := a.do(other.Token, http.MethodGet, a.base+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's member, %s: %d", path, rec.Code)
		}
	}
	theirBase := "/workspaces/" + theirs.ID.String()
	if list := decodeAs[[]routing.RoutePlan](t, a.do(other.Token, http.MethodGet, theirBase+"/route-plans", "")); len(list) != 0 {
		t.Errorf("another workspace's plans: %d", len(list))
	}
	rec = a.do(other.Token, http.MethodPost, theirBase+"/route-plans", `{"day":"`+planDay+
		`","zone":"America/New_York","territory_id":"`+territory.ID.String()+`"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("planning another workspace's territory: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(other.Token, http.MethodPost, theirBase+"/route-plans", `{"day":"`+planDay+
		`","zone":"America/New_York","resource_ids":["`+a.resource.String()+`"],"depot":`+planDepot+`}`)
	if plan := decodeAs[routing.RoutePlan](t, rec); rec.Code != http.StatusCreated || len(plan.Routes) != 0 ||
		len(plan.Off) != 1 {
		t.Errorf("another workspace planning our resource: %d %+v", rec.Code, plan)
	}
}

// A plan made without applying changes no job until it's applied; a job changed in between is left as it is, and
// the plan says why.
func TestPlanThenApply(t *testing.T) {
	t.Parallel()
	a := newRoutesAPI(t, workspace("Ours"), nil)
	kept := a.job("Avery Sample", "19808", -75.70, 39.73)
	changed := a.job("Blake Example", "19808", -75.69, 39.74)
	rec := a.do(a.token, http.MethodPost, a.base+"/route-plans", `{"day":"`+planDay+`","zone":"America/New_York",`+
		`"technician_ids":["`+a.user.String()+`"],"depot":`+planDepot+`,"apply":false}`)
	plan := decodeAs[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusCreated || plan.Applied || len(plan.Routes) != 1 || len(plan.Routes[0].Stops) != 2 {
		t.Fatalf("plan %d %s", rec.Code, rec.Body)
	}
	if j := a.getJob(kept.ID); j.Technician != nil {
		t.Errorf("assigned by a plan not applied: %+v", j)
	}
	if rec := a.do(a.token, http.MethodPatch, a.base+"/jobs/"+changed.ID.String(), `{"notes":"Gate code 4471."}`); rec.Code != http.StatusOK {
		t.Fatalf("changing a job: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(a.token, http.MethodPut, a.base+"/route-plans/"+plan.ID.String()+"/application", "")
	applied := decodeAs[routing.RoutePlan](t, rec)
	if rec.Code != http.StatusOK || !applied.Applied || len(applied.Skipped) != 1 || applied.Skipped[0].JobID != changed.ID {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	if j := a.getJob(kept.ID); j.Technician == nil || j.Technician.ResourceID != a.resource {
		t.Errorf("the job kept after applying: %+v", j)
	}
	if j := a.getJob(changed.ID); j.Technician != nil || j.Notes != "Gate code 4471." {
		t.Errorf("the job changed in between was overwritten: %+v", j)
	}
}

type engineDown struct{}

func (engineDown) Solve(context.Context, engine.Problem) (engine.Plan, error) {
	return engine.Plan{}, fmt.Errorf("%w: the test's", engine.ErrUnavailable)
}

// A configured engine that doesn't answer is 503, and nothing is planned or changed: never straight lines.
func TestPlanWithTheEngineDown(t *testing.T) {
	t.Parallel()
	a := newRoutesAPI(t, workspace("Ours"), engineDown{})
	j := a.job("Avery Sample", "19808", -75.70, 39.73)
	rec := a.do(a.token, http.MethodPost, a.base+"/route-plans", `{"day":"`+planDay+
		`","zone":"America/New_York","technician_ids":["`+a.user.String()+`"],"depot":`+planDepot+`}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("engine down: %d %s", rec.Code, rec.Body)
	}
	if got := a.getJob(j.ID); got.Technician != nil {
		t.Errorf("assigned while the engine was down: %+v", got)
	}
	if list := decodeAs[[]routing.RoutePlan](t, a.do(a.token, http.MethodGet, a.base+"/route-plans", "")); len(list) != 0 {
		t.Errorf("plans kept: %d", len(list))
	}
}
