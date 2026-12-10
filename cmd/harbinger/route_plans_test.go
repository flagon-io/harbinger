package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	engine "github.com/flagon-io/harbinger/internal/routing"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/routing"
)

// planDay is the Tuesday two weeks or so ahead, in Delaware: the day the tests' weekly agreements visit.
func planDay(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	d := time.Now().In(loc).AddDate(0, 0, 14)
	for d.Weekday() != time.Tuesday {
		d = d.AddDate(0, 0, 1)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
}

type routesAPI struct {
	*platformAPI
	token string
	base  string
	day   time.Time
}

// newRoutesAPI is the platform with an owner of w signed in; solver, when not nil, is its routing engine, with every
// service in this process so the engine reaches Routing however the run splits them.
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
	return &routesAPI{platformAPI: a, token: people["Office"].Token, base: "/workspaces/" + w.ID.String(),
		day: planDay(t)}
}

// agreement makes a weekly agreement visiting on Tuesdays at 09:00 at a house in postal, at a point near Wilmington.
func (a *routesAPI) agreement(name, postal string, lon, lat float64) {
	a.t.Helper()
	body := fmt.Sprintf(`{"customer":{"name":%q},
		"address":{"country":"US","lines":["10 Sample Street"],"locality":"Wilmington","region":"DE","postal_code":%q},
		"point":{"longitude":%f,"latitude":%f},
		"service":{"name":"Interior treatment","duration_seconds":1800},
		"recurrence":{"rule":"FREQ=WEEKLY;BYDAY=TU","starts":"%sT09:00:00","zone":"America/New_York"},
		"price":{"amount":5900,"currency":"USD","per":"visit"},"horizon_days":60}`, name, postal, lon, lat,
		a.day.Format("2006-01-02"))
	if rec := a.do(a.token, http.MethodPost, a.base+"/agreements", body); rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /agreements: %d %s", rec.Code, rec.Body)
	}
}

type plannedVisit struct {
	ID            typeid.VisitID `json:"id"`
	CustomerName  string         `json:"customer_name"`
	TechnicianID  *typeid.UserID `json:"technician_id"`
	RoutePosition *int32         `json:"route_position"`
	Scheduled     struct {
		Local string `json:"local"`
	} `json:"scheduled"`
}

// visits is the plan day's visits, by customer.
func (a *routesAPI) visits() map[string]plannedVisit {
	a.t.Helper()
	from, until := a.day.UTC().Format(time.RFC3339), a.day.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
	rec := a.do(a.token, http.MethodGet, a.base+"/visits?from="+from+"&until="+until, "")
	var list []plannedVisit
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil {
		a.t.Fatalf("the day's visits: %d %s", rec.Code, rec.Body)
	}
	out := map[string]plannedVisit{}
	for _, v := range list {
		out[v.CustomerName] = v
	}
	return out
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

const planDepot = `{"longitude":-75.6,"latitude":39.74}`

// Planning a territory's day, through the API as a workspace's office would, orders its visits (and only its visits)
// into its technicians' routes from its depot, assigns each in Agreements its technician, place and start, and keeps
// the plan; the same plan ID again answers it unchanged. Another workspace sees none of it.
func TestPlanATerritorysDay(t *testing.T) {
	t.Parallel()
	ours, theirs := workspace("Ours"), workspace("Theirs")
	a := newRoutesAPI(t, ours, nil)
	other := a.seedPeople(t, map[string][]seed.Membership{"Other": {{Workspace: theirs, Role: auth.RoleOwner}}})["Other"]
	a.agreement("Avery Sample", "19808", -75.70, 39.73)
	a.agreement("Blake Example", "19808", -75.69, 39.74)
	a.agreement("Cameron Demo", "19701", -75.66, 39.63) // another territory's
	tech := typeid.UserID(uuid.NewV7())
	rec := a.do(a.token, http.MethodPost, a.base+"/territories", `{"name":"North","postal_codes":["19808"],
		"route_days":[2],"technician_ids":["`+tech.String()+`"],"depot":`+planDepot+`}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("territory: %d %s", rec.Code, rec.Body)
	}
	territory := decodeAs[routing.Territory](t, rec)

	id := typeid.RoutePlanID(uuid.NewV7()).String()
	body := `{"id":"` + id + `","day":"` + a.day.Format("2006-01-02") + `","zone":"America/New_York",
		"territory_id":"` + territory.ID.String() + `"}`
	rec = a.do(a.token, http.MethodPost, a.base+"/route-plans", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	plan := decodeAs[routing.RoutePlan](t, rec)
	if len(plan.Routes) != 1 || len(plan.Routes[0].Stops) != 2 || len(plan.Unassigned) != 0 || !plan.Applied ||
		plan.Travel != "straight_lines" {
		t.Fatalf("plan %+v", plan)
	}
	if st := plan.Routes[0].Stops; st[1].Start.Before(st[0].Departure) || st[0].Start.Before(plan.Routes[0].Departure) {
		t.Errorf("stops out of order: %+v", st)
	}
	day := a.visits()
	for i, st := range plan.Routes[0].Stops {
		v := day[st.CustomerName]
		if v.TechnicianID == nil || *v.TechnicianID != tech || v.RoutePosition == nil || int(*v.RoutePosition) != i+1 ||
			v.Scheduled.Local != st.Local {
			t.Errorf("%s after planning: %+v, want %s's stop %d at %s", st.CustomerName, v, tech, i+1, st.Local)
		}
	}
	if v := day["Cameron Demo"]; v.TechnicianID != nil {
		t.Errorf("another territory's visit was assigned: %+v", v)
	}

	rec = a.do(a.token, http.MethodPost, a.base+"/route-plans", body)
	if again := decodeAs[routing.RoutePlan](t, rec); rec.Code != http.StatusOK || again.ID != plan.ID {
		t.Errorf("the same plan again: %d %+v", rec.Code, again)
	}
	rec = a.do(a.token, http.MethodGet, a.base+"/route-plans?day="+a.day.Format("2006-01-02"), "")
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
	rec = a.do(other.Token, http.MethodPost, theirBase+"/route-plans", `{"day":"`+a.day.Format("2006-01-02")+
		`","zone":"America/New_York","territory_id":"`+territory.ID.String()+`"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("planning another workspace's territory: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(other.Token, http.MethodPost, theirBase+"/route-plans", `{"day":"`+a.day.Format("2006-01-02")+
		`","zone":"America/New_York","technician_ids":["`+tech.String()+`"],"depot":`+planDepot+`}`)
	if plan := decodeAs[routing.RoutePlan](t, rec); rec.Code != http.StatusCreated || len(plan.Routes) != 0 {
		t.Errorf("another workspace's day has our visits: %d %+v", rec.Code, plan)
	}
}

// Planning without applying changes no visit; without a territory it plans every visit of the day for the members it
// names; with neither, it's 422.
func TestPlanWithoutApplying(t *testing.T) {
	t.Parallel()
	a := newRoutesAPI(t, workspace("Ours"), nil)
	a.agreement("Avery Sample", "19808", -75.70, 39.73)
	a.agreement("Cameron Demo", "19701", -75.66, 39.63)
	one, two := typeid.UserID(uuid.NewV7()), typeid.UserID(uuid.NewV7())
	rec := a.do(a.token, http.MethodPost, a.base+"/route-plans", `{"day":"`+a.day.Format("2006-01-02")+
		`","zone":"America/New_York","technician_ids":["`+one.String()+`","`+two.String()+`"],"depot":`+planDepot+
		`,"apply":false}`)
	plan := decodeAs[routing.RoutePlan](t, rec)
	stops := 0
	for _, r := range plan.Routes {
		stops += len(r.Stops)
	}
	if rec.Code != http.StatusCreated || stops != 2 || plan.Applied {
		t.Fatalf("plan %d %+v", rec.Code, plan)
	}
	for name, v := range a.visits() {
		if v.TechnicianID != nil {
			t.Errorf("%s assigned by a plan not applied", name)
		}
	}
	rec = a.do(a.token, http.MethodPost, a.base+"/route-plans", `{"day":"`+a.day.Format("2006-01-02")+
		`","zone":"America/New_York"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("no technicians and no territory: %d", rec.Code)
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
	a.agreement("Avery Sample", "19808", -75.70, 39.73)
	tech := typeid.UserID(uuid.NewV7())
	rec := a.do(a.token, http.MethodPost, a.base+"/route-plans", `{"day":"`+a.day.Format("2006-01-02")+
		`","zone":"America/New_York","technician_ids":["`+tech.String()+`"],"depot":`+planDepot+`}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("engine down: %d %s", rec.Code, rec.Body)
	}
	if v := a.visits()["Avery Sample"]; v.TechnicianID != nil {
		t.Errorf("assigned while the engine was down: %+v", v)
	}
	if list := decodeAs[[]routing.RoutePlan](t, a.do(a.token, http.MethodGet, a.base+"/route-plans", "")); len(list) != 0 {
		t.Errorf("plans kept: %d", len(list))
	}
}
