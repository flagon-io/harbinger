package reporting_test

import (
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	applicationrecordsclient "github.com/flagon-io/harbinger/services/applicationrecords/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/reporting"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
)

// now is the tests' today: a Thursday in December.
var now = time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)

// log is a producer's log as a follower reads it: the events a test appends, in order. Each test's logs have names of
// their own, so its subscriptions, and their cursors in the shared database, are its own too.
type log struct {
	name   string
	events []events.Event
}

func (l *log) Name() string { return l.name }

func (l *log) Read(_ context.Context, from events.Position, f events.Filter, limit int, _ time.Duration) (events.Batch,
	error) {
	head := from
	if n := len(l.events); n > 0 {
		head = max(head, l.events[n-1].Position)
	}
	b := events.Batch{Head: head, Through: head}
	for _, e := range l.events {
		if e.Position <= from || len(f.Types) > 0 && !slices.Contains(f.Types, e.Type) {
			continue
		}
		if len(b.Events) == limit {
			b.Through = b.Events[len(b.Events)-1].Position
			break
		}
		b.Events = append(b.Events, e)
	}
	return b, nil
}

// add appends an event of type t about subject, at its version, in workspace.
func add[T any](t *testing.T, l *log, workspace uuid.UUID, typ events.Type[T], subject uuid.UUID, version int64,
	data T) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	l.events = append(l.events, events.Event{ID: uuid.NewV7(), Type: typ.Name, Version: typ.Version, Source: l.name,
		Position: events.Position(len(l.events) + 1), Workspace: workspace, SubjectID: subject,
		SubjectVersion: version, OccurredAt: now, Data: raw})
}

type world struct {
	t                                   *testing.T
	svc                                 *reporting.Service
	mux                                 *http.ServeMux
	agreements, jobs, routes, appliedAt *log
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := databasetest.Open(t, events.FollowerMigrations(reporting.Name),
		migrate.Source{Schema: reporting.Name, FS: reporting.New(nil).Migrations()})
	run := "t" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	w := &world{t: t, agreements: &log{name: "agreements." + run}, jobs: &log{name: "fieldservice." + run},
		routes: &log{name: "routing." + run}, appliedAt: &log{name: "applicationrecords." + run}}
	w.svc = reporting.New(pool).WithClock(func() time.Time { return now }).WithSources(reporting.Sources{
		Agreements: w.agreements, FieldService: w.jobs, Routing: w.routes, ApplicationRecords: w.appliedAt})
	w.mux = http.NewServeMux()
	w.svc.Register(httpapi.New(w.mux, "", config.Sites{}))
	return w
}

// caller is who a request is made as: a member of a workspace, with a role.
type caller struct {
	workspace, user uuid.UUID
	role            auth.Role
}

func (w *world) do(c caller, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	w.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(c.workspace).String() + path
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	maps.Copy(req.Header, h)
	ctx := tenancy.WithTenant(req.Context(), c.workspace)
	ctx = auth.WithUser(ctx, c.user)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: c.workspace, Role: c.role})
	// What the edge would compile from the membership, here without the edge.
	ctx = access.WithAccess(ctx, access.Builtin(c.role))
	rec := httptest.NewRecorder()
	w.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (w *world) catchUp() {
	w.t.Helper()
	if err := w.svc.CatchUp(w.t.Context()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) report(c caller, query string) reporting.Report {
	w.t.Helper()
	rec := w.do(c, http.MethodGet, "/reports/"+query, "")
	if rec.Code != http.StatusOK {
		w.t.Fatalf("GET /reports/%s: %d %s", query, rec.Code, rec.Body)
	}
	return decode[reporting.Report](w.t, rec)
}

func values(r reporting.Report) map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	for _, row := range r.Rows {
		out[row.Key] = row.Values
	}
	return out
}

func visit(agreement uuid.UUID, local, status string, technician *uuid.UUID, price int64) agreementsclient.Occurrence {
	at, _ := time.ParseInLocation("2006-01-02T15:04:05", local, time.UTC)
	v := agreementsclient.Occurrence{ID: typeid.OccurrenceID(uuid.NewV7()), AgreementID: typeid.AgreementID(agreement),
		Kind: "recurring", ServiceName: "Quarterly pest treatment", CustomerName: "Dana", Status: status,
		ScheduledLocal: local, Zone: "America/New_York", ScheduledAt: at.Add(5 * time.Hour), DurationSeconds: 1800,
		PriceAmount: &price, Currency: "USD"}
	if technician != nil {
		v.ResourceID = new(typeid.ResourceID(*technician))
	}
	return v
}

// TestReportsCountEachWorkspacesEventsOnce builds two workspaces' read models from the same logs, an event applied
// twice and an older version after a newer, and asks each for production and completion: each sees its own alone,
// counted once, as the newest version has it.
func TestReportsCountEachWorkspacesEventsOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme, globex := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}, caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}
	tech := uuid.NewV7()
	ag := uuid.NewV7()
	done := visit(ag, "2026-12-08T09:00:00", "completed", &tech, 5900)
	skipped := visit(ag, "2026-12-08T11:00:00", "skipped", &tech, 5900)
	skipped.StatusReason = new("Gate locked")
	open := visit(ag, "2026-12-09T09:00:00", "booked", &tech, 5900)    // its day has passed: not completed
	later := visit(ag, "2026-12-14T09:00:00", "upcoming", &tech, 5900) // not due yet
	gone := visit(ag, "2026-12-08T13:00:00", "cancelled", &tech, 5900)
	for _, v := range []agreementsclient.Occurrence{done, skipped, open, later, gone} {
		add(t, w.agreements, acme.workspace, agreementsclient.AgreementOccurrenceChanged, v.ID.UUID(), 2, v)
	}
	// The completed one again, and an older version of it: neither changes what's kept.
	add(t, w.agreements, acme.workspace, agreementsclient.AgreementOccurrenceChanged, done.ID.UUID(), 2, done)
	stale := done
	stale.Status = "booked"
	add(t, w.agreements, acme.workspace, agreementsclient.AgreementOccurrenceChanged, done.ID.UUID(), 1, stale)
	// Globex's one visit, done.
	theirs := visit(uuid.NewV7(), "2026-12-08T09:00:00", "completed", nil, 9900)
	add(t, w.agreements, globex.workspace, agreementsclient.AgreementOccurrenceChanged, theirs.ID.UUID(), 1, theirs)
	// A job done for Acme, worth its lines.
	resource := typeid.ResourceID(uuid.NewV7())
	job := fieldserviceclient.JobState{ID: typeid.JobID(uuid.NewV7()), Summary: "Wasp nest", ServiceName: "Wasp removal",
		Status: "done", CustomerID: typeid.CustomerID(uuid.NewV7()), CustomerName: "Lee", TechnicianID: &resource,
		CompletedAt: new(time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)), Amount: 15000, Currency: "USD",
		CreatedAt: now.AddDate(0, 0, -3), UpdatedAt: now}
	add(t, w.jobs, acme.workspace, fieldserviceclient.JobChanged, job.ID.UUID(), 3, job)
	w.catchUp()
	w.catchUp() // nothing new: nothing changes

	p := w.report(acme, "production?from=2026-12-01&to=2026-12-10&group_by=day")
	if p.Totals["completed_visits"] != 2 || p.Totals["revenue"] != 20900 || p.Currency != "USD" ||
		p.Version != "production/1" {
		t.Fatalf("production: %+v", p)
	}
	byDay := values(p)
	if byDay["2026-12-08"]["completed_visits"] != 1 || byDay["2026-12-09"]["revenue"] != 15000 {
		t.Fatalf("production by day: %v", byDay)
	}
	// Every day of the window is there, in order, an empty one with zeros.
	if len(p.Rows) != 10 || p.Rows[0].Key != "2026-12-01" || p.Rows[9].Key != "2026-12-10" ||
		p.Rows[0].Values["revenue"] != 0 {
		t.Fatalf("production's days: %+v", p.Rows)
	}
	if g := w.report(globex, "production?from=2026-12-01&to=2026-12-10"); g.Totals["completed_visits"] != 1 ||
		g.Totals["revenue"] != 9900 {
		t.Fatalf("globex's production: %+v", g)
	}
	byTech := w.report(acme, "production?from=2026-12-01&to=2026-12-10&group_by=technician")
	keys := []string{}
	for _, r := range byTech.Rows {
		keys = append(keys, r.Key)
	}
	slices.Sort(keys)
	want := []string{resource.String(), typeid.ResourceID(tech).String()}
	slices.Sort(want)
	if !slices.Equal(keys, want) {
		t.Fatalf("production by technician: %v, want %v", keys, want)
	}
	if f := w.report(acme, "production?from=2026-12-01&to=2026-12-10&technician_id="+
		typeid.ResourceID(tech).String()); f.Totals["completed_visits"] != 1 {
		t.Fatalf("one technician's production: %+v", f.Totals)
	}

	c := w.report(acme, "completion?from=2026-12-01&to=2026-12-31")
	if c.Totals["completed"] != 2 || c.Totals["not_completed"] != 2 || c.Totals["cancelled"] != 1 ||
		c.Totals["completion_rate"] != 0.5 {
		t.Fatalf("completion: %+v", c.Totals)
	}
	reasons := values(w.report(acme, "completion?from=2026-12-01&to=2026-12-31&group_by=reason"))
	if reasons["Gate locked"]["not_completed"] != 1 || reasons["cancelled"]["cancelled"] != 1 {
		t.Fatalf("completion by reason: %v", reasons)
	}
}

// TestAJobMadeFromAnAgreementsVisitCountsOnce: a visit that became a job is the visit, never both.
func TestAJobMadeFromAnAgreementsVisitCountsOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleMember}
	job := typeid.JobID(uuid.NewV7())
	v := visit(uuid.NewV7(), "2026-12-08T09:00:00", "completed", nil, 5900)
	v.JobID = &job
	add(t, w.agreements, acme.workspace, agreementsclient.AgreementOccurrenceChanged, v.ID.UUID(), 1, v)
	add(t, w.jobs, acme.workspace, fieldserviceclient.JobChanged, job.UUID(), 1, fieldserviceclient.JobState{ID: job,
		ServiceName: "Quarterly pest treatment", Status: "done", CustomerID: typeid.CustomerID(uuid.NewV7()),
		CustomerName: "Dana", CompletedAt: new(time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)), Amount: 5900,
		Currency: "USD", CreatedAt: now.AddDate(0, 0, -5), UpdatedAt: now})
	w.catchUp()
	if p := w.report(acme, "production?from=2026-12-01&to=2026-12-10"); p.Totals["completed_visits"] != 1 {
		t.Fatalf("production: %+v", p.Totals)
	}
}

func agreement(created time.Time, starts, customer string, monthly int64) agreementsclient.Agreement {
	return agreementsclient.Agreement{ID: typeid.AgreementID(uuid.NewV7()), CustomerName: customer,
		ServiceName: "Quarterly pest treatment", Status: "active", PriceAmount: monthly, Currency: "USD",
		PricePer: "P1M", AnnualAmount: monthly * 12, StartsOn: starts, Zone: "America/New_York", CreatedAt: created,
		UpdatedAt: created}
}

// TestTheBookIsCountedAsItStoodEachMonth: agreements active, new, cancelled and their recurring revenue by month, and
// customers churned, from each agreement's versions.
func TestTheBookIsCountedAsItStoodEachMonth(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme, globex := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}, caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}
	oct := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	a := agreement(oct, "2026-10-05", "Dana", 4000)
	b := agreement(oct, "2026-10-05", "Lee", 6000)
	c := agreement(time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC), "2026-11-03", "Kim", 5000)
	for _, ag := range []agreementsclient.Agreement{a, b, c} {
		add(t, w.agreements, acme.workspace, agreementsclient.AgreementChanged, ag.ID.UUID(), 1, ag)
	}
	// Lee cancels in November.
	cancelled := b
	cancelled.Status, cancelled.StatusReason = "cancelled", new("Moved away")
	cancelled.UpdatedAt = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	add(t, w.agreements, acme.workspace, agreementsclient.AgreementChanged, b.ID.UUID(), 2, cancelled)
	add(t, w.agreements, globex.workspace, agreementsclient.AgreementChanged, uuid.NewV7(), 1,
		agreement(oct, "2026-10-05", "Theirs", 9000))
	w.catchUp()

	months := values(w.report(acme, "agreements?from=2026-10-01&to=2026-12-31&group_by=month"))
	if m := months["2026-10"]; m["active"] != 2 || m["new"] != 2 || m["recurring_revenue"] != 10000 {
		t.Fatalf("October: %v", m)
	}
	if m := months["2026-11"]; m["active"] != 2 || m["new"] != 1 || m["cancelled"] != 1 ||
		m["recurring_revenue"] != 9000 {
		t.Fatalf("November: %v", m)
	}
	customers := values(w.report(acme, "customers?from=2026-10-01&to=2026-12-31&group_by=month"))
	if m := customers["2026-11"]; m["active_customers"] != 2 || m["new_customers"] != 1 ||
		m["churned_customers"] != 1 || m["churn_rate"] != 0.3333 {
		t.Fatalf("November's customers: %v", m)
	}
	if g := w.report(globex, "agreements?from=2026-10-01&to=2026-12-31"); g.Totals["active"] != 1 {
		t.Fatalf("globex's agreements: %+v", g.Totals)
	}
}

// TestRouteEfficiencyAndProductsApplied: a day's applied plan against what was done, and products applied with a
// correction replacing what it corrects.
func TestRouteEfficiencyAndProductsApplied(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme, globex := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}, caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}
	resource := typeid.ResourceID(uuid.NewV7())
	stops := []typeid.JobID{typeid.JobID(uuid.NewV7()), typeid.JobID(uuid.NewV7()), typeid.JobID(uuid.NewV7()),
		typeid.JobID(uuid.NewV7())}
	add(t, w.routes, acme.workspace, routingclient.RoutePlanMade, uuid.NewV7(), 1, routingclient.Plan{
		ID: typeid.RoutePlanID(uuid.NewV7()), Day: "2026-12-08", Zone: "America/New_York", Applied: true,
		Routes: []routingclient.Route{{ResourceID: resource, JobIDs: stops, TravelSeconds: 3600,
			ServiceSeconds: 7200}}, CreatedAt: now.AddDate(0, 0, -3)})
	// Three of its four jobs done that day.
	for i, at := range []int{14, 15, 16} {
		job := fieldserviceclient.JobState{ID: stops[i], ServiceName: "Quarterly pest treatment", Status: "done",
			CustomerID: typeid.CustomerID(uuid.NewV7()), CustomerName: "Dana", TechnicianID: &resource,
			CompletedAt: new(time.Date(2026, 12, 8, at, 0, 0, 0, time.UTC)), Amount: 5900, Currency: "USD",
			CreatedAt: now.AddDate(0, 0, -5), UpdatedAt: now}
		add(t, w.jobs, acme.workspace, fieldserviceclient.JobChanged, job.ID.UUID(), 2, job)
	}
	first := typeid.ApplicationRecordID(uuid.NewV7())
	applied := func(id typeid.ApplicationRecordID, corrects *typeid.ApplicationRecordID, amount string) applicationrecordsclient.Application {
		return applicationrecordsclient.Application{ID: id, CorrectsID: corrects, Jurisdiction: "US-DE",
			ProductName: "Termidor SC", AmountValue: amount, AmountUnit: "fl_oz", AppliedAt: now.AddDate(0, 0, -2),
			Zone: "America/New_York"}
	}
	add(t, w.appliedAt, acme.workspace, applicationrecordsclient.ApplicationRecorded, first.UUID(), 1,
		applied(first, nil, "1.5"))
	second := typeid.ApplicationRecordID(uuid.NewV7())
	add(t, w.appliedAt, acme.workspace, applicationrecordsclient.ApplicationRecorded, second.UUID(), 1,
		applied(second, &first, "2.25"))
	other := typeid.ApplicationRecordID(uuid.NewV7())
	add(t, w.appliedAt, acme.workspace, applicationrecordsclient.ApplicationRecorded, other.UUID(), 1,
		applied(other, nil, "1"))
	w.catchUp()

	r := w.report(acme, "route-efficiency?from=2026-12-01&to=2026-12-10")
	if r.Totals["planned_stops"] != 4 || r.Totals["completed_stops"] != 3 || r.Totals["stop_completion"] != 0.75 ||
		r.Totals["planned_drive_seconds"] != 3600 || len(r.Rows) != 1 || r.Rows[0].Key != resource.String() {
		t.Fatalf("route efficiency: %+v", r)
	}
	p := w.report(acme, "products-applied?from=2026-12-01&to=2026-12-10")
	if len(p.Rows) != 1 || p.Rows[0].Key != "Termidor SC (fl_oz)" || p.Rows[0].Values["applications"] != 2 ||
		p.Rows[0].Values["amount"] != 3.25 {
		t.Fatalf("products applied: %+v", p.Rows)
	}
	if g := w.report(globex, "products-applied?from=2026-12-01&to=2026-12-10"); len(g.Rows) != 0 {
		t.Fatalf("globex's products: %+v", g.Rows)
	}
}

// TestReportsSayWhatTheyCantAnswer: a report not built is 409, a grouping or filter it doesn't allow 422, and the
// CSV carries its version on every row.
func TestReportsSayWhatTheyCantAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}
	list := decode[[]reporting.Definition](t, w.do(acme, http.MethodGet, "/reports", ""))
	available := map[string]bool{}
	for _, d := range list {
		available[d.Key] = d.Available
	}
	if !available["production"] || available["receivables"] || available["payments"] {
		t.Fatalf("reports: %v", available)
	}
	for path, want := range map[string]int{
		"/reports/receivables":                              http.StatusConflict,
		"/reports/nope":                                     http.StatusNotFound,
		"/reports/production?group_by=reason":               http.StatusUnprocessableEntity,
		"/reports/agreements?technician_id=user_bogus":      http.StatusUnprocessableEntity,
		"/reports/production?from=2026-12-10&to=2026-12-01": http.StatusUnprocessableEntity,
	} {
		if rec := w.do(acme, http.MethodGet, path, ""); rec.Code != want {
			t.Errorf("GET %s: %d %s, want %d", path, rec.Code, rec.Body, want)
		}
	}
	v := visit(uuid.NewV7(), "2026-12-08T09:00:00", "completed", nil, 5900)
	v.ServiceName = "=HYPERLINK()"
	add(t, w.agreements, acme.workspace, agreementsclient.AgreementOccurrenceChanged, v.ID.UUID(), 1, v)
	w.catchUp()
	rec := w.do(acme, http.MethodGet, "/reports/production/report.csv?from=2026-12-01&to=2026-12-10&group_by=service", "")
	want := "Service,Completed visits,Revenue (USD),Average ticket (USD),version\r\n" +
		"'=HYPERLINK(),1,59.00,59.00,production/1\r\nTotal,1,59.00,59.00,production/1\r\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv: %d %q", rec.Code, rec.Body)
	}
}

// TestDashboards: every workspace has a default its owners change; members make their own, offline-ready, which no
// one else sees; and a dashboard's cards are answered.
func TestDashboards(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ws := uuid.NewV7()
	owner, member := caller{ws, uuid.NewV7(), auth.RoleOwner}, caller{ws, uuid.NewV7(), auth.RoleMember}
	other := caller{uuid.NewV7(), uuid.NewV7(), auth.RoleOwner}

	list := decode[[]reporting.Dashboard](t, w.do(member, http.MethodGet, "/dashboards", ""))
	if len(list) != 1 || !list[0].IsDefault || len(list[0].Cards) == 0 {
		t.Fatalf("dashboards: %+v", list)
	}
	def := list[0]
	if again := decode[[]reporting.Dashboard](t, w.do(owner, http.MethodGet, "/dashboards", "")); len(again) != 1 ||
		again[0].ID != def.ID {
		t.Fatalf("the default, again: %+v", again)
	}
	if theirs := decode[[]reporting.Dashboard](t, w.do(other, http.MethodGet, "/dashboards", "")); theirs[0].ID == def.ID {
		t.Fatal("another workspace sees this one's default")
	}

	id := typeid.DashboardID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","name":"Mine","cards":[{"report":"production","measure":"revenue","group_by":"day","range":"last_7_days"}]}`
	if rec := w.do(member, http.MethodPost, "/dashboards", body); rec.Code != http.StatusCreated ||
		rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(member, http.MethodPost, "/dashboards", body); rec.Code != http.StatusOK {
		t.Fatalf("the same create again: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(member, http.MethodPost, "/dashboards", strings.Replace(body, "Mine", "Other", 1)); rec.Code !=
		http.StatusConflict {
		t.Fatalf("another create under the ID: %d %s", rec.Code, rec.Body)
	}
	bad := `{"name":"Bad","cards":[{"report":"production","measure":"nope","range":"today"}]}`
	if rec := w.do(member, http.MethodPost, "/dashboards", bad); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "cards.0.measure") {
		t.Fatalf("a card that isn't one: %d %s", rec.Code, rec.Body)
	}
	path := "/dashboards/" + id.String()
	for _, c := range []caller{owner, other} {
		if rec := w.do(c, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("someone else's dashboard: %d", rec.Code)
		}
	}
	patch := func(c caller, p, body string, headers ...string) *httptest.ResponseRecorder {
		return w.do(c, http.MethodPatch, p, body, append([]string{"Content-Type", "application/merge-patch+json"},
			headers...)...)
	}
	if rec := patch(member, path, `{"name":"Renamed"}`, "If-Match", `"1"`); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec := patch(member, path, `{"name":"Stale"}`, "If-Match", `"1"`); rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("a stale rename: %d %s", rec.Code, rec.Body)
	}
	defPath := "/dashboards/" + def.ID.String()
	if rec := patch(member, defPath, `{"name":"Ours"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("a member changing the default: %d %s", rec.Code, rec.Body)
	}
	if rec := patch(owner, defPath, `{"name":"Ours"}`); rec.Code != http.StatusOK {
		t.Fatalf("an owner changing the default: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(owner, http.MethodDelete, defPath, ""); rec.Code != http.StatusConflict {
		t.Fatalf("deleting the default: %d %s", rec.Code, rec.Body)
	}

	v := visit(uuid.NewV7(), "2026-12-08T09:00:00", "completed", nil, 5900)
	add(t, w.agreements, ws, agreementsclient.AgreementOccurrenceChanged, v.ID.UUID(), 1, v)
	w.catchUp()
	cards := decode[[]reporting.CardValue](t, w.do(member, http.MethodGet, path+"/card-values", ""))
	if len(cards) != 1 || cards[0].Value != 5900 || cards[0].Unit != "money" || !cards[0].Available ||
		len(cards[0].Series) != 7 || cards[0].Series[4].Value != 5900 || cards[0].From != "2026-12-04" {
		t.Fatalf("card values: %+v", cards)
	}

	if rec := w.do(member, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(member, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("a deleted dashboard: %d", rec.Code)
	}
	// A changes feed holds back what's newer than the oldest transaction still running, and the tests beside this
	// one keep some open: ask until both are there, for up to thirty seconds.
	var changes []reporting.Dashboard
	for deadline := time.Now().Add(30 * time.Second); len(changes) < 2 && time.Now().Before(deadline); {
		changes = decode[[]reporting.Dashboard](t, w.do(member, http.MethodGet, "/dashboards/changes", ""))
		if len(changes) < 2 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	var tombstone bool
	for _, d := range changes {
		if d.ID == id && d.DeletedAt != nil {
			tombstone = true
		}
	}
	if !tombstone || len(changes) != 2 {
		t.Fatalf("changes: %+v", changes)
	}
}
