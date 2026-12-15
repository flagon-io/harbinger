package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/fieldservice"
)

// The jobs' list through internal/filter (docs/engineering/filters.md#lists-sorting-and-paging), through the API's
// edge, with two workspaces: the query string's shorthand, QUERY and the POST override agree; a stored query runs
// again by GET; a sort by a workspace's field puts empty values last either way and pages walk to the end by Link,
// counted; a job's status, dates, customer, technician and the workspace's own fields filter it; the list's own
// parameters ride every door; other services reach jobs through the client's IDs; and another workspace's jobs are
// never seen.

// jobsWorld is a workspace with Field service installed, its owner signed in, a technician and two customers, each
// with a place.
type jobsWorld struct {
	a                *platformAPI
	w                seed.Workspace
	owner            person
	base, technician string
	customers        [2]string
	places           [2]string
}

func newJobsWorld(t *testing.T, a *platformAPI, w seed.Workspace) *jobsWorld {
	t.Helper()
	owner := a.seedPeople(t, map[string][]seed.Membership{"Owner": {{Workspace: w, Role: auth.RoleOwner}}})["Owner"]
	if err := a.p.apps.Installs([]seed.Install{{Workspace: w, Slug: fieldservice.App}}).Seed(t.Context(), seed.Missing,
		[]seed.Account{{ID: owner.ID, Memberships: []seed.Membership{{Workspace: w, Role: auth.RoleOwner}}}}); err != nil {
		t.Fatalf("installing Field service: %v", err)
	}
	j := &jobsWorld{a: a, w: w, owner: owner, base: "/workspaces/" + w.ID.String()}
	hours := `[{"from":"08:00","to":"17:00"}]`
	j.technician = a.created(owner.Token, j.base+"/resources", `{"name":"Morgan Hale","calendar":{"zone":`+
		`"America/New_York","weekly":{"mon":`+hours+`,"tue":`+hours+`,"wed":`+hours+`,"thu":`+hours+`,"fri":`+hours+
		`},"exceptions":[]}}`)
	for i, c := range [][2]string{{"person", "Avery Sample"}, {"organization", "Blake Example"}} {
		contact := a.created(owner.Token, j.base+"/contacts", `{"kind":"`+c[0]+`","name":"`+c[1]+`"}`)
		j.customers[i] = a.created(owner.Token, j.base+"/customers", `{"contact_id":"`+contact+`","currency":"USD"}`)
		j.places[i] = a.created(owner.Token, j.base+"/customers/"+j.customers[i]+"/places", `{"label":"Home",`+
			`"address":{"country":"US","lines":["10 Sample Street"],"locality":"Wilmington","region":"DE",`+
			`"postal_code":"19808"}}`)
	}
	// The workspace's own field on jobs: a crew, filterable.
	rec := a.do(owner.Token, http.MethodPost, j.base+"/objects/fieldservice.job/fields", `{"key":"crew","label":"Crew",
		"type":"select","filterable":true,"settings":{"options":[{"key":"north","label":"North"},
		{"key":"south","label":"South"}]}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a crew field on jobs: %d %s", rec.Code, rec.Body)
	}
	return j
}

// job makes a job for the customer numbered which, with the body's other members: the job.
func (j *jobsWorld) job(summary string, which int, more string) fieldservice.Job {
	j.a.t.Helper()
	rec := j.a.do(j.owner.Token, http.MethodPost, j.base+"/jobs", `{"summary":"`+summary+`","customer_id":"`+
		j.customers[which]+`","place_id":"`+j.places[which]+`"`+more+`}`)
	if rec.Code != http.StatusCreated {
		j.a.t.Fatalf("POST /jobs %s: %d %s", summary, rec.Code, rec.Body)
	}
	return decodeAs[fieldservice.Job](j.a.t, rec)
}

// send sends a request as the owner, in the workspace unless path names one, with header's name and value pairs.
func (j *jobsWorld) send(method, path, body string, header ...string) *httptest.ResponseRecorder {
	j.a.t.Helper()
	path = strings.TrimPrefix(path, testAPIURL) // a Link's or a Location's, at the test's public URL
	if !strings.HasPrefix(path, "/workspaces/") {
		path = j.base + path
	}
	h := http.Header{}
	for i := 0; i+1 < len(header); i += 2 {
		h.Set(header[i], header[i+1])
	}
	return j.a.doWith(j.owner.Token, method, path, body, h)
}

// summaries reads a page of jobs: each one's summary.
func summaries(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("a page of jobs: %d %s", rec.Code, rec.Body)
	}
	out := []string{}
	for _, job := range decodeAs[[]fieldservice.Job](t, rec) {
		out = append(out, job.Summary)
	}
	return out
}

// walk follows a list from its first answer by Link to the end: every job's summary, in order.
func (j *jobsWorld) walk(first *httptest.ResponseRecorder) []string {
	j.a.t.Helper()
	var out []string
	rec := first
	for page := 0; ; page++ {
		if page > 20 {
			j.a.t.Fatal("more than 20 pages")
		}
		out = append(out, summaries(j.a.t, rec)...)
		link := rec.Header().Get("Link")
		if link == "" {
			return out
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(link, "<"), ">")
		rec = j.send(http.MethodGet, next, "")
	}
}

func TestJobsListThroughTheFilter(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	// Field service answers only where it's installed: Harbinger's apps are published, as harbinger migrate does.
	if err := a.p.apps.Publish(t.Context(), databasetest.Open(t, sources()...)); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	acme := newJobsWorld(t, a, workspace("Acme"))
	globex := newJobsWorld(t, a, workspace("Globex"))

	alpha := acme.job("Alpha", 0, `,"priority":"high","custom_fields":{"crew":"north"}`)
	bravo := acme.job("Bravo", 0, `,"priority":"low"`)
	charlie := acme.job("Charlie", 1, `,"priority":"urgent","custom_fields":{"crew":"south"}`)
	delta := acme.job("Delta", 0, "")
	echo := acme.job("Echo", 0, "")
	theirs := globex.job("Theirs", 0, `,"priority":"high","custom_fields":{"crew":"north"}`)
	if alpha.CustomFields["crew"] == nil || len(bravo.CustomFields) != 0 {
		t.Fatalf("the jobs' crews: %s, %v", alpha.CustomFields["crew"], bravo.CustomFields)
	}
	if rec := acme.send(http.MethodPost, "/jobs/"+delta.ID.String()+"/status-changes", `{"status":"cancelled"}`); rec.Code != http.StatusOK {
		t.Fatalf("cancelling Delta: %d %s", rec.Code, rec.Body)
	}
	if rec := acme.send(http.MethodPut, "/jobs/"+echo.ID.String()+"/visit", `{"resource_id":"`+acme.technician+
		`","start_at":{"local":"2027-01-05T09:00:00","zone":"America/New_York"}}`); rec.Code != http.StatusOK {
		t.Fatalf("booking Echo: %d %s", rec.Code, rec.Body)
	}
	override := []string{httpapi.MethodOverrideHeader, httpapi.QueryMethod}

	// Every door gives the same jobs: the shorthand, QUERY and the override.
	get := acme.send(http.MethodGet, "/jobs?priority=high,urgent&sort=summary", "")
	body := `{"filter": {"field": "priority", "op": "in", "value": ["high", "urgent"]}, "sort": "summary"}`
	query := acme.send(httpapi.QueryMethod, "/jobs", body)
	post := acme.send(http.MethodPost, "/jobs", body, override...)
	for name, rec := range map[string]*httptest.ResponseRecorder{"GET": get, "QUERY": query, "override": post} {
		if got := summaries(t, rec); !slices.Equal(got, []string{"Alpha", "Charlie"}) {
			t.Errorf("%s: %v, want Alpha, Charlie", name, got)
		}
		if rec.Header().Get("Accept-Query") != "application/json" {
			t.Errorf("%s: Accept-Query %q", name, rec.Header().Get("Accept-Query"))
		}
	}
	// A QUERY's stored query runs again by GET.
	loc := query.Header().Get("Location")
	if !strings.Contains(loc, "/jobs?query_id=query_") || query.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("a QUERY's Location %q, Cache-Control %q", loc, query.Header().Get("Cache-Control"))
	}
	if got := summaries(t, acme.send(http.MethodGet, loc, "")); !slices.Equal(got, []string{"Alpha", "Charlie"}) {
		t.Errorf("the stored query: %v", got)
	}

	// A sort by the workspace's own field puts the jobs without one last either way, the ID breaking ties, and pages
	// walk to the end by Link, each counted; with no sort, newest first, as it was.
	for _, tc := range []struct {
		sort string
		want []string
	}{
		{"crew", []string{"Alpha", "Charlie", "Bravo", "Delta", "Echo"}},
		{"-crew", []string{"Charlie", "Alpha", "Echo", "Delta", "Bravo"}},
		{"-priority,summary", []string{"Charlie", "Alpha", "Delta", "Echo", "Bravo"}},
		{"", []string{"Echo", "Delta", "Charlie", "Bravo", "Alpha"}},
	} {
		first := acme.send(http.MethodPost, "/jobs?limit=2&count=true", `{"sort": "`+tc.sort+`"}`, override...)
		if first.Header().Get("Total-Count") != "5" {
			t.Errorf("sort %q: Total-Count %q", tc.sort, first.Header().Get("Total-Count"))
		}
		if got := acme.walk(first); !slices.Equal(got, tc.want) {
			t.Errorf("sort %q, walked: %v, want %v", tc.sort, got, tc.want)
		}
	}
	plain := acme.send(http.MethodGet, "/jobs?limit=2", "")
	if got := acme.walk(plain); !slices.Equal(got, []string{"Echo", "Delta", "Charlie", "Bravo", "Alpha"}) {
		t.Errorf("GET, walked: %v", got)
	}
	next, _, _ := strings.Cut(strings.TrimPrefix(plain.Header().Get("Link"), "<"), ">")
	if rec := acme.send(http.MethodGet, next+"&sort=summary", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a cursor with another sort: %d %s", rec.Code, rec.Body)
	}

	// Its status, its dates, its customer, the workspace's own field, and what the list keeps beside its fields.
	for _, c := range []struct {
		what, method, path, body string
		want                     []string
	}{
		{"cancelled", http.MethodGet, "/jobs?status=cancelled", "", []string{"Delta"}},
		{"not started", httpapi.QueryMethod, "/jobs", `{"filter": {"field": "status", "op": "category_in",
			"value": ["not_started"]}, "sort": "summary"}`, []string{"Alpha", "Bravo", "Charlie", "Echo"}},
		{"scheduled", http.MethodGet, "/jobs?status=scheduled", "", []string{"Echo"}},
		{"made after Bravo", http.MethodGet, "/jobs?sort=summary&created_after=" +
			bravo.CreatedAt.Format(time.RFC3339Nano), "", []string{"Charlie", "Delta", "Echo"}},
		{"made in the last day", httpapi.QueryMethod, "/jobs", `{"filter": {"field": "created_at", "op": "in_last",
			"value": {"count": 1, "unit": "day"}}, "sort": "summary"}`,
			[]string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"}},
		{"changed since Charlie was made", http.MethodGet, "/jobs?sort=summary&updated_gte=" +
			charlie.CreatedAt.Format(time.RFC3339Nano), "", []string{"Charlie", "Delta", "Echo"}},
		{"Blake's", http.MethodGet, "/jobs?customer=" + acme.customers[1], "", []string{"Charlie"}},
		{"the north crew's", http.MethodGet, "/jobs?crew=north", "", []string{"Alpha"}},
		{"no crew", httpapi.QueryMethod, "/jobs", `{"filter": {"field": "crew", "op": "is_empty"}, "sort": "summary"}`,
			[]string{"Bravo", "Delta", "Echo"}},
		{"Morgan's", http.MethodGet, "/jobs?technician=" + acme.technician, "", []string{"Echo"}},
		{"Morgan's, by QUERY", httpapi.QueryMethod, "/jobs?technician=" + acme.technician, `{"sort": "summary"}`,
			[]string{"Echo"}},
		{"two by ID", http.MethodGet, "/jobs?sort=summary&id=" + alpha.ID.String() + "," + charlie.ID.String(), "",
			[]string{"Alpha", "Charlie"}},
		{"words", http.MethodGet, "/jobs?q=LPH", "", []string{"Alpha"}},
		{"a customer's name", http.MethodGet, "/jobs?q=blake", "", []string{"Charlie"}},
		{"an organization's, through its customer", httpapi.QueryMethod, "/jobs", `{"filter": {"field":
			"customer.kind", "op": "eq", "value": "organization"}}`, []string{"Charlie"}},
		{"a person's, through its customer", httpapi.QueryMethod, "/jobs", `{"filter": {"and": [{"field":
			"customer.kind", "op": "eq", "value": "person"}, {"field": "status", "op": "neq", "value": "cancelled"}]},
			"sort": "summary"}`, []string{"Alpha", "Bravo", "Echo"}},
		{"through its customer's name, and words", httpapi.QueryMethod, "/jobs?q=a", `{"filter": {"field":
			"customer.name", "op": "contains", "value": "avery"}, "sort": "summary"}`,
			[]string{"Alpha", "Bravo", "Delta", "Echo"}},
	} {
		if got := summaries(t, acme.send(c.method, c.path, c.body)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
	// The count is of what the list's own parameters keep, by either door.
	for _, rec := range []*httptest.ResponseRecorder{acme.send(http.MethodGet, "/jobs?q=LPH&count=true", ""),
		acme.send(httpapi.QueryMethod, "/jobs?q=blake&count=true", `{}`)} {
		if got, want := rec.Header().Get("Total-Count"), "1"; got != want || len(summaries(t, rec)) != 1 {
			t.Errorf("Total-Count %q with q, want %q", got, want)
		}
	}
	// A technician's stored query keeps its technician.
	q := acme.send(httpapi.QueryMethod, "/jobs?technician="+acme.technician, `{}`)
	if got := summaries(t, acme.send(http.MethodGet, q.Header().Get("Location"), "")); !slices.Equal(got,
		[]string{"Echo"}) {
		t.Errorf("a technician's stored query: %v", got)
	}
	for what, path := range map[string]string{
		"another kind of ID":              "/jobs?technician=" + alpha.ID.String(),
		"a field there isn't":             "/jobs?nothing=1",
		"a stored query and a technician": loc + "&technician=" + acme.technician,
	} {
		if rec := acme.send(http.MethodGet, path, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", what, rec.Code, rec.Body)
		}
	}

	// Other services reach jobs through the client's IDs, as the caller, in their workspace alone.
	ask := func(w *jobsWorld, q filter.IDsQuery) ([]uuid.UUID, error) {
		user := w.owner.ID.UUID()
		ctx := auth.WithPrincipal(t.Context(), auth.Principal{User: user, Kind: credential.Session, CredentialID: user})
		ctx = auth.WithMembership(ctx, auth.Membership{Workspace: w.w.ID.UUID(), Role: auth.RoleOwner})
		return a.p.fieldserviceClient.IDs(tenancy.WithTenant(ctx, w.w.ID.UUID()), q)
	}
	north := filter.IDsQuery{Object: "fieldservice.job", Filter: []byte(`{"field": "crew", "op": "eq", "value": "north"}`)}
	if ids, err := ask(acme, north); err != nil || len(ids) != 1 || ids[0] != alpha.ID.UUID() {
		t.Errorf("acme's north crew's jobs, by the client: %v %v", ids, err)
	}
	if ids, err := ask(globex, north); err != nil || len(ids) != 1 || ids[0] != theirs.ID.UUID() {
		t.Errorf("globex's north crew's jobs, by the client: %v %v", ids, err)
	}

	// Another workspace's jobs are never seen: not in its own list, not by filter, not by ID, not by its path.
	if got := summaries(t, globex.send(http.MethodGet, "/jobs", "")); !slices.Equal(got, []string{"Theirs"}) {
		t.Errorf("globex's jobs: %v", got)
	}
	if got := summaries(t, acme.send(http.MethodGet, "/jobs?crew=north&priority=high", "")); !slices.Equal(got,
		[]string{"Alpha"}) {
		t.Errorf("acme's north crew's high jobs: %v", got)
	}
	if got := summaries(t, acme.send(http.MethodGet, "/jobs?id="+theirs.ID.String(), "")); len(got) != 0 {
		t.Errorf("globex's job by ID, in acme: %v", got)
	}
	if got := summaries(t, globex.send(httpapi.QueryMethod, "/jobs", `{"filter": {"field": "customer.kind",
		"op": "eq", "value": "person"}}`)); !slices.Equal(got, []string{"Theirs"}) {
		t.Errorf("globex's jobs through its customers: %v", got)
	}
	if rec := acme.send(http.MethodGet, globex.base+"/jobs", ""); rec.Code != http.StatusNotFound {
		t.Errorf("globex's jobs, by acme's owner: %d", rec.Code)
	}
	if rec := acme.send(http.MethodGet, globex.base+"/jobs?query_id="+strings.SplitN(loc, "query_id=", 2)[1], ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("acme's stored query in globex: %d", rec.Code)
	}
	if rec := globex.send(http.MethodGet, "/jobs?query_id="+strings.SplitN(loc, "query_id=", 2)[1], ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("acme's stored query, by globex's owner: %d %s", rec.Code, rec.Body)
	}
}
