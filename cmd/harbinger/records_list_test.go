package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/records"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/search"
)

// A custom object's list through internal/filter (docs/engineering/filters.md#lists-sorting-and-paging), through
// the API's edge, with two workspaces: the query string's shorthand, QUERY and the POST override agree; a sort puts
// empty values last either way and pages walk to the end by Link; a stored query runs again by GET; a count when
// asked; a restricted field is neither shown to nor filterable or sortable by a member who can't read it; a filter
// reaches another custom object through a reference; a saved view of a custom object runs through it; other services
// reach its records through the client's IDs; and another workspace's records are never seen.

// customList is the objects, records and search services behind the edge, as one process hosts them.
type customList struct {
	t       *testing.T
	h       *server.Handler
	people  viewPeople
	records *recordsclient.Client
}

// customPeople are viewPeople whose sessions carry a credential's ID, as a service token asserting them needs.
type customPeople struct{ viewPeople }

func (p customPeople) Authenticate(ctx context.Context, token string) (auth.Principal, error) {
	pr, err := p.viewPeople.Authenticate(ctx, token)
	pr.CredentialID = pr.User
	return pr, err
}

func newCustomList(t *testing.T, people viewPeople) *customList {
	t.Helper()
	o, r, v := objects.New(nil), records.New(nil), search.New(nil)
	sources := []migrate.Source{{Schema: o.Name(), FS: o.Migrations()}}
	sources = append(append(sources, r.Components()...), v.Components()...)
	sources = append(sources, migrate.Source{Schema: r.Name(), FS: r.Migrations()},
		migrate.Source{Schema: v.Name(), FS: v.Migrations()})
	pool := databasetest.Open(t, sources...)
	o, r = objects.New(pool), records.New(pool)
	keys := servicetoken.Ephemeral()
	objectsClient := objectsclient.New(rpc.InProcess("objects", o.Internal(), keys))
	r.WithObjects(objectsClient)
	v = search.New(pool).WithObjects(objectsClient)
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: customPeople{people}, Workspaces: people}, o, r, v)
	v.WithLists(h)
	return &customList{t: t, h: h, people: people,
		records: recordsclient.New(rpc.InProcess("records", r.Internal(), keys))}
}

// send sends a request as user, in their workspace unless path names one.
func (c *customList) send(user uuid.UUID, method, path, body string, header ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	path = strings.TrimPrefix(path, "http://example.com") // a Link's or a Location's, at a test's public URL
	if !strings.HasPrefix(path, "/workspaces/") {
		path = "/workspaces/" + typeid.WorkspaceID(c.people[user].Workspace).String() + path
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+user.String())
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

// created stops the test unless rec made what it says.
func (c *customList) created(rec *httptest.ResponseRecorder, what string) {
	c.t.Helper()
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("%s: %d %s, want 201", what, rec.Code, rec.Body)
	}
}

// create makes a record of object, as user, with values: its ID.
func (c *customList) create(user uuid.UUID, object, values string) string {
	c.t.Helper()
	rec := c.send(user, http.MethodPost, "/objects/"+object+"/records", `{"fields": {`+values+`}}`)
	c.created(rec, "a record of "+object)
	return decodeAs[records.Record](c.t, rec).ID.String()
}

// define makes a workspace's clients, each with a tier, and projects, each with a name, a size, a client and a
// restricted cost, as user, one of its admins.
func (c *customList) define(user uuid.UUID) {
	c.t.Helper()
	c.created(c.send(user, http.MethodPost, "/objects", `{"key": "custom.client", "label": "Client",
		"plural_label": "Clients", "display_field": "name", "fields": [
			{"key": "name", "label": "Name", "type": "text", "required": true, "filterable": true},
			{"key": "tier", "label": "Tier", "type": "select", "filterable": true, "settings": {"options": [
				{"key": "gold", "label": "Gold"}, {"key": "silver", "label": "Silver"}]}}
		]}`), "clients")
	c.created(c.send(user, http.MethodPost, "/objects", `{"key": "custom.project", "label": "Project",
		"plural_label": "Projects", "display_field": "name", "fields": [
			{"key": "name", "label": "Name", "type": "text", "required": true, "filterable": true},
			{"key": "size", "label": "Size", "type": "number", "filterable": true},
			{"key": "client", "label": "Client", "type": "reference", "filterable": true,
				"settings": {"targets": ["custom.client"]}},
			{"key": "cost", "label": "Cost", "type": "number", "filterable": true, "restricted": true}
		]}`), "projects")
}

// recordNames reads a page of records: each one's name.
func recordNames(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var page []records.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	out := []string{}
	for _, r := range page {
		var name string
		if err := json.Unmarshal(r.Fields["name"], &name); err != nil {
			t.Fatalf("a record's name %s: %v", r.Fields["name"], err)
		}
		out = append(out, name)
	}
	return out
}

// walk follows a list from its first answer by Link to the end, as user: every record's name, in order.
func (c *customList) walk(user uuid.UUID, first *httptest.ResponseRecorder) []string {
	c.t.Helper()
	var out []string
	rec := first
	for page := 0; ; page++ {
		if rec.Code != http.StatusOK || page > 20 {
			c.t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body)
		}
		out = append(out, recordNames(c.t, rec)...)
		link := rec.Header().Get("Link")
		if link == "" {
			return out
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(link, "<"), ">")
		rec = c.send(user, http.MethodGet, next, "")
	}
}

func TestCustomObjectsListThroughTheFilter(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice, bob, carol := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	c := newCustomList(t, viewPeople{
		alice: {Workspace: acme, Role: auth.RoleAdmin},
		bob:   {Workspace: acme, Role: auth.RoleMember},
		carol: {Workspace: globex, Role: auth.RoleOwner},
	})
	c.define(alice)
	c.define(carol)
	gold := c.create(alice, "custom.client", `"name": "Gold Co", "tier": "gold"`)
	silver := c.create(alice, "custom.client", `"name": "Silver Co", "tier": "silver"`)
	ref := func(id string) string { return `{"object": "custom.client", "id": "` + id + `"}` }
	for _, p := range []string{
		`"name": "p1", "size": 3, "cost": 300, "client": ` + ref(gold),
		`"name": "p2", "size": 1, "cost": 100, "client": ` + ref(silver),
		`"name": "p3"`,
		`"name": "p4", "size": 2, "client": ` + ref(gold),
		`"name": "p5"`,
	} {
		c.create(alice, "custom.project", p)
	}
	c.create(carol, "custom.project", `"name": "theirs", "size": 2`)
	const projects = "/objects/custom.project/records"
	override := []string{httpapi.MethodOverrideHeader, httpapi.QueryMethod}

	// Every door gives the same records: the shorthand, QUERY and the override.
	get := c.send(alice, http.MethodGet, projects+"?size_gte=2&sort=size", "")
	body := `{"filter": {"field": "size", "op": "gte", "value": 2}, "sort": "size"}`
	query := c.send(alice, httpapi.QueryMethod, projects, body)
	post := c.send(alice, http.MethodPost, projects, body, override...)
	for name, rec := range map[string]*httptest.ResponseRecorder{"GET": get, "QUERY": query, "override": post} {
		if got := recordNames(t, rec); rec.Code != http.StatusOK || !slices.Equal(got, []string{"p4", "p1"}) {
			t.Errorf("%s: %d %v, want p4, p1", name, rec.Code, got)
		}
		if rec.Header().Get("Accept-Query") != "application/json" {
			t.Errorf("%s: Accept-Query %q", name, rec.Header().Get("Accept-Query"))
		}
	}
	// A QUERY's stored query runs again by GET, and isn't another object's.
	loc := query.Header().Get("Location")
	if !strings.Contains(loc, "/objects/custom.project/records?query_id=query_") ||
		query.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("a QUERY's Location %q, Cache-Control %q", loc, query.Header().Get("Cache-Control"))
	}
	if got := recordNames(t, c.send(alice, http.MethodGet, loc, "")); !slices.Equal(got, []string{"p4", "p1"}) {
		t.Errorf("the stored query: %v", got)
	}
	if rec := c.send(alice, http.MethodGet, strings.Replace(loc, "custom.project", "custom.client", 1), ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("a project's stored query on clients: %d %s", rec.Code, rec.Body)
	}

	// A sort puts empty values last either way, the ID breaking ties, and pages walk to the end by Link, each page
	// counted; an unsorted list is newest first, as it was.
	for _, tc := range []struct {
		sort string
		want []string
	}{
		{"size", []string{"p2", "p4", "p1", "p3", "p5"}},
		{"-size", []string{"p1", "p4", "p2", "p5", "p3"}},
		{"", []string{"p5", "p4", "p3", "p2", "p1"}},
	} {
		first := c.send(alice, http.MethodPost, projects+"?limit=2&count=true", `{"sort": "`+tc.sort+`"}`, override...)
		if first.Header().Get("Total-Count") != "5" {
			t.Errorf("sort %q: Total-Count %q", tc.sort, first.Header().Get("Total-Count"))
		}
		if got := c.walk(alice, first); !slices.Equal(got, tc.want) {
			t.Errorf("sort %q, walked: %v, want %v", tc.sort, got, tc.want)
		}
	}
	plain := c.send(alice, http.MethodGet, projects+"?limit=2", "")
	if got := c.walk(alice, plain); !slices.Equal(got, []string{"p5", "p4", "p3", "p2", "p1"}) {
		t.Errorf("GET, walked: %v", got)
	}
	// A cursor is good only with the query that gave it.
	next, _, _ := strings.Cut(strings.TrimPrefix(plain.Header().Get("Link"), "<"), ">")
	if rec := c.send(alice, http.MethodGet, next+"&sort=size", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a cursor with another sort: %d %s", rec.Code, rec.Body)
	}

	// A filter reaches another custom object through a reference, and has over the records referring to one.
	if got := recordNames(t, c.send(alice, httpapi.QueryMethod, projects, `{"filter": {"field": "client.tier", "op": "eq",
		"value": "gold"}, "sort": "name"}`)); !slices.Equal(got, []string{"p1", "p4"}) {
		t.Errorf("projects of gold clients: %v", got)
	}
	if got := recordNames(t, c.send(alice, httpapi.QueryMethod, "/objects/custom.client/records", `{"filter": {"has": {
		"object": "custom.project", "via": "client", "where": {"field": "size", "op": "lte", "value": 1}}}}`)); !slices.Equal(got, []string{"Silver Co"}) {
		t.Errorf("clients with a small project: %v", got)
	}

	// A restricted field: shown to an admin, never to a member, who can't filter or sort by it either.
	adminRows := decodeAs[[]records.Record](t, c.send(alice, http.MethodGet, projects+"?name=p1", ""))
	memberRows := decodeAs[[]records.Record](t, c.send(bob, http.MethodGet, projects+"?name=p1", ""))
	if len(adminRows) != 1 || adminRows[0].Fields["cost"] == nil || len(memberRows) != 1 ||
		memberRows[0].Fields["cost"] != nil {
		t.Errorf("cost to an admin %+v, to a member %+v", adminRows, memberRows)
	}
	if got := recordNames(t, c.send(alice, http.MethodGet, projects+"?cost_gte=200", "")); !slices.Equal(got, []string{"p1"}) {
		t.Errorf("an admin's filter on cost: %v", got)
	}
	for what, rec := range map[string]*httptest.ResponseRecorder{
		"QUERY": c.send(bob, httpapi.QueryMethod, projects, `{"filter": {"field": "cost", "op": "gte", "value": 200}}`),
		"GET":   c.send(bob, http.MethodGet, projects+"?cost_gte=200", ""),
		"sort":  c.send(bob, http.MethodGet, projects+"?sort=-cost", ""),
		"path": c.send(bob, httpapi.QueryMethod, "/objects/custom.client/records", `{"filter": {"has": {
			"object": "custom.project", "via": "client", "where": {"field": "cost", "op": "gte", "value": 200}}}}`),
	} {
		if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "300") {
			t.Errorf("a member's %s by cost: %d %s, want 422", what, rec.Code, rec.Body)
		}
	}

	// Another workspace's records are never seen: not in its own list, not by filter, not by its path.
	if got := recordNames(t, c.send(carol, http.MethodGet, projects, "")); !slices.Equal(got, []string{"theirs"}) {
		t.Errorf("globex's projects: %v", got)
	}
	if got := recordNames(t, c.send(alice, http.MethodGet, projects+"?name=theirs", "")); len(got) != 0 {
		t.Errorf("acme's filter for globex's project: %v", got)
	}
	globexPath := "/workspaces/" + typeid.WorkspaceID(globex).String() + projects
	if rec := c.send(alice, http.MethodGet, globexPath, ""); rec.Code != http.StatusNotFound {
		t.Errorf("globex's list, by alice: %d", rec.Code)
	}
	if rec := c.send(alice, http.MethodGet, "/objects/custom.nothing/records", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an object there isn't: %d %s", rec.Code, rec.Body)
	}

	// A saved view of a custom object runs through its list, as the person opening it.
	rec := c.send(alice, http.MethodPost, "/views", `{"object": "custom.project", "name": "Sized",
		"owner_kind": "workspace", "definition": {"filter": {"field": "size", "op": "is_not_empty"}, "sort": "-size"}}`)
	c.created(rec, "a view of projects")
	v := decodeAs[search.View](t, rec)
	if got := c.walk(bob, c.send(bob, http.MethodGet, "/views/"+v.ID.String()+"/records?limit=2", "")); !slices.Equal(got,
		[]string{"p1", "p4", "p2"}) {
		t.Errorf("the view, walked by bob: %v", got)
	}
}

// Other services' lists reach a custom object's records through the records client (filter.ServeIDs), as the
// caller: its read permission and restricted fields held to them, in their workspace alone.
func TestCustomObjectsAnswerOtherServices(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice, bob, carol := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	people := viewPeople{
		alice: {Workspace: acme, Role: auth.RoleAdmin},
		bob:   {Workspace: acme, Role: auth.RoleMember},
		carol: {Workspace: globex, Role: auth.RoleOwner},
	}
	c := newCustomList(t, people)
	c.define(alice)
	c.define(carol)
	big := c.create(alice, "custom.project", `"name": "big", "size": 5, "cost": 9`)
	c.create(alice, "custom.project", `"name": "small", "size": 1`)
	c.create(carol, "custom.project", `"name": "theirs", "size": 5`)
	ask := func(user uuid.UUID, q filter.IDsQuery) ([]uuid.UUID, error) {
		m := people[user]
		ctx := auth.WithPrincipal(t.Context(), auth.Principal{User: user, Kind: credential.Session,
			CredentialID: user})
		ctx = tenancy.WithTenant(auth.WithMembership(ctx, m), m.Workspace)
		return c.records.IDs(ctx, q)
	}
	sized := filter.IDsQuery{Object: "custom.project", Filter: []byte(`{"field": "size", "op": "gte", "value": 2}`)}
	ids, err := ask(alice, sized)
	if err != nil || len(ids) != 1 || typeid.RecordID(ids[0]).String() != big {
		t.Errorf("acme's big projects: %v %v, want %s", ids, err, big)
	}
	if ids, err := ask(carol, sized); err != nil || len(ids) != 1 || typeid.RecordID(ids[0]).String() == big {
		t.Errorf("globex's big projects: %v %v", ids, err)
	}
	costly := filter.IDsQuery{Object: "custom.project", Filter: []byte(`{"field": "cost", "op": "gte", "value": 1}`)}
	if ids, err := ask(alice, costly); err != nil || len(ids) != 1 {
		t.Errorf("an admin asking by cost: %v %v", ids, err)
	}
	// An object there isn't is a problem with the query, as the owner answers one, not a failure.
	if _, err := ask(alice, filter.IDsQuery{Object: "custom.nothing"}); !isProblems(err) {
		t.Errorf("an object there isn't: %v", err)
	}
	if _, err := ask(bob, costly); !isProblems(err) {
		t.Errorf("a member asking by a restricted field: %v", err)
	}
}

// isProblems reports whether err is what's wrong with a query (fields.Problems), as an answer says, not a failure.
func isProblems(err error) bool {
	_, ok := errors.AsType[fields.Problems](err)
	return ok
}
