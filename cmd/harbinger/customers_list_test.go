package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/customers"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/search"
)

// The customers' list through internal/filter (docs/engineering/filters.md#lists-sorting-and-paging), through the
// API's edge, with two workspaces: the query string's shorthand, QUERY and the POST override agree; a stored query
// runs again by GET; a sort puts empty values last either way and pages walk to the end by Link, counted; the list's
// own q, contact_id and id still narrow it; a saved view of customers runs through it; other services reach customers
// through the client's IDs, as the caller; and another workspace's customers are never seen.

// customerContacts stands in for Contacts, which customers checks a customer's holder through: each workspace's.
type customerContacts struct {
	mu sync.Mutex
	by map[uuid.UUID]map[uuid.UUID]contactsclient.Contact
}

func (d *customerContacts) Lookup(_ context.Context, workspace uuid.UUID,
	ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[uuid.UUID]contactsclient.Contact{}
	for _, id := range ids {
		if c, ok := d.by[workspace][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

// add makes a contact in the workspace: its ID.
func (d *customerContacts) add(workspace uuid.UUID, kind, name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := contactsclient.Contact{ID: typeid.ContactID(uuid.NewV7()), Kind: kind, Name: name}
	if d.by[workspace] == nil {
		d.by[workspace] = map[uuid.UUID]contactsclient.Contact{}
	}
	d.by[workspace][c.ID.UUID()] = c
	return c.ID.String()
}

// customerList is the objects, customers and search services behind the edge, as one process hosts them.
type customerList struct {
	*customList
	contacts *customerContacts
	client   *customersclient.Client
}

func newCustomerList(t *testing.T, people viewPeople) *customerList {
	t.Helper()
	o, cu, v := objects.New(nil), customers.New(nil), search.New(nil)
	sources := []migrate.Source{{Schema: o.Name(), FS: o.Migrations()}}
	sources = append(append(sources, cu.Components()...), v.Components()...)
	sources = append(sources, migrate.Source{Schema: cu.Name(), FS: cu.Migrations()},
		migrate.Source{Schema: v.Name(), FS: v.Migrations()})
	pool := databasetest.Open(t, sources...)
	o, err := objects.New(pool).WithCatalog(customersclient.App, customersclient.Objects()...)
	if err != nil {
		t.Fatal(err)
	}
	keys := servicetoken.Ephemeral()
	contacts := &customerContacts{by: map[uuid.UUID]map[uuid.UUID]contactsclient.Contact{}}
	cu = customers.New(pool).WithContacts(contacts)
	v = search.New(pool).WithObjects(objectsclient.New(rpc.InProcess("objects", o.Internal(), keys)))
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: customPeople{people}, Workspaces: people}, o, cu, v)
	v.WithLists(h)
	return &customerList{customList: &customList{t: t, h: h, people: people}, contacts: contacts,
		client: customersclient.New(rpc.InProcess("customers", cu.Internal(), keys))}
}

// customer makes a customer as user, held by a new contact of kind named name, with the body's other fields: its ID.
func (c *customerList) customer(user uuid.UUID, kind, name, fields string) string {
	c.t.Helper()
	contact := c.contacts.add(c.people[user].Workspace, kind, name)
	rec := c.send(user, http.MethodPost, "/customers", `{"contact_id": "`+contact+`"`+fields+`}`)
	c.created(rec, "customer "+name)
	return decodeAs[customers.Customer](c.t, rec).ID.String()
}

// customerNames reads a page of customers: each one's name.
func customerNames(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("a page of customers: %d %s", rec.Code, rec.Body)
	}
	out := []string{}
	for _, cu := range decodeAs[[]customers.Customer](t, rec) {
		out = append(out, cu.Name)
	}
	return out
}

// walkCustomers follows a list from its first answer by Link to the end, as user: every customer's name, in order.
func (c *customerList) walkCustomers(user uuid.UUID, first *httptest.ResponseRecorder) []string {
	c.t.Helper()
	var out []string
	rec := first
	for page := 0; ; page++ {
		if page > 20 {
			c.t.Fatal("more than 20 pages")
		}
		out = append(out, customerNames(c.t, rec)...)
		link := rec.Header().Get("Link")
		if link == "" {
			return out
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(link, "<"), ">")
		rec = c.send(user, http.MethodGet, next, "")
	}
}

func TestCustomersListThroughTheFilter(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice, bob, carol := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	c := newCustomerList(t, viewPeople{
		alice: {Workspace: acme, Role: auth.RoleAdmin},
		bob:   {Workspace: acme, Role: auth.RoleMember},
		carol: {Workspace: globex, Role: auth.RoleOwner},
	})
	owned := `, "owner_id": "` + typeid.UserID(alice).String() + `"`
	zephyr := c.customer(alice, "organization", "Zephyr Labs", `, "currency": "USD"`+owned)
	c.customer(alice, "person", "apple orchard", "")
	bright := c.customer(alice, "organization", "Brightwater Dental", `, "currency": "EUR"`)
	c.customer(alice, "person", "Maya Okafor", `, "currency": "GBP"`)
	c.customer(alice, "organization", "Null Co", "")
	theirs := c.customer(carol, "organization", "Theirs Inc", `, "currency": "USD"`)
	override := []string{httpapi.MethodOverrideHeader, httpapi.QueryMethod}

	// Every door gives the same customers: the shorthand, QUERY and the override.
	get := c.send(bob, http.MethodGet, "/customers?kind=organization&currency=USD,EUR&sort=name", "")
	body := `{"filter": {"and": [{"field": "kind", "op": "eq", "value": "organization"},
		{"field": "currency", "op": "in", "value": ["USD", "EUR"]}]}, "sort": "name"}`
	query := c.send(bob, httpapi.QueryMethod, "/customers", body)
	post := c.send(bob, http.MethodPost, "/customers", body, override...)
	for name, rec := range map[string]*httptest.ResponseRecorder{"GET": get, "QUERY": query, "override": post} {
		if got := customerNames(t, rec); !slices.Equal(got, []string{"Brightwater Dental", "Zephyr Labs"}) {
			t.Errorf("%s: %v, want Brightwater Dental, Zephyr Labs", name, got)
		}
		if rec.Header().Get("Accept-Query") != "application/json" {
			t.Errorf("%s: Accept-Query %q", name, rec.Header().Get("Accept-Query"))
		}
	}
	// A QUERY's stored query runs again by GET.
	loc := query.Header().Get("Location")
	if !strings.Contains(loc, "/customers?query_id=query_") || query.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("a QUERY's Location %q, Cache-Control %q", loc, query.Header().Get("Cache-Control"))
	}
	if got := customerNames(t, c.send(bob, http.MethodGet, loc, "")); !slices.Equal(got,
		[]string{"Brightwater Dental", "Zephyr Labs"}) {
		t.Errorf("the stored query: %v", got)
	}
	// Whoever's asking: is_me is them.
	if got := customerNames(t, c.send(alice, httpapi.QueryMethod, "/customers",
		`{"filter": {"field": "owner_id", "op": "is_me"}}`)); !slices.Equal(got, []string{"Zephyr Labs"}) {
		t.Errorf("alice's customers: %v", got)
	}

	// A sort puts empty values last either way, the ID breaking ties, and pages walk to the end by Link, each page
	// counted; with no sort, by name, A to Z in the workspace's collation, as the list always was.
	for _, tc := range []struct {
		sort string
		want []string
	}{
		{"currency", []string{"Brightwater Dental", "Maya Okafor", "Zephyr Labs", "apple orchard", "Null Co"}},
		{"-currency", []string{"Zephyr Labs", "Maya Okafor", "Brightwater Dental", "Null Co", "apple orchard"}},
		{"", []string{"apple orchard", "Brightwater Dental", "Maya Okafor", "Null Co", "Zephyr Labs"}},
		{"kind,-name", []string{"Maya Okafor", "apple orchard", "Zephyr Labs", "Null Co", "Brightwater Dental"}},
	} {
		first := c.send(bob, http.MethodPost, "/customers?limit=2&count=true", `{"sort": "`+tc.sort+`"}`, override...)
		if first.Header().Get("Total-Count") != "5" {
			t.Errorf("sort %q: Total-Count %q", tc.sort, first.Header().Get("Total-Count"))
		}
		if got := c.walkCustomers(bob, first); !slices.Equal(got, tc.want) {
			t.Errorf("sort %q, walked: %v, want %v", tc.sort, got, tc.want)
		}
	}
	plain := c.send(bob, http.MethodGet, "/customers?limit=2&sort=-currency", "")
	if got := c.walkCustomers(bob, plain); !slices.Equal(got,
		[]string{"Zephyr Labs", "Maya Okafor", "Brightwater Dental", "Null Co", "apple orchard"}) {
		t.Errorf("GET -currency, walked: %v", got)
	}
	// A cursor is good only with the query that gave it.
	next, _, _ := strings.Cut(strings.TrimPrefix(plain.Header().Get("Link"), "<"), ">")
	if rec := c.send(bob, http.MethodGet, strings.Replace(next, "sort=-currency", "sort=currency", 1), ""); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a cursor with another sort: %d %s", rec.Code, rec.Body)
	}
	// A field that isn't the customer's, or an operator its type doesn't take, is 422 where it is.
	for what, rec := range map[string]*httptest.ResponseRecorder{
		"a field there isn't": c.send(bob, http.MethodGet, "/customers?nickname=x", ""),
		"a sort there isn't":  c.send(bob, http.MethodGet, "/customers?sort=contact_id", ""),
		"an operator":         c.send(bob, httpapi.QueryMethod, "/customers", `{"filter": {"field": "kind", "op": "contains", "value": "x"}}`),
	} {
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", what, rec.Code, rec.Body)
		}
	}

	// The list's own parameters still narrow it, and are part of the pages' identity: q, a name containing it, case
	// aside; contact_id, its holder; id, by ID.
	qPage := c.send(bob, http.MethodGet, "/customers?q=O&limit=2", "")
	if got := c.walkCustomers(bob, qPage); !slices.Equal(got,
		[]string{"apple orchard", "Maya Okafor", "Null Co"}) {
		t.Errorf("q=O, walked: %v", got)
	}
	next, _, _ = strings.Cut(strings.TrimPrefix(qPage.Header().Get("Link"), "<"), ">")
	if rec := c.send(bob, http.MethodGet, strings.Replace(next, "q=O", "q=e", 1), ""); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a cursor with another q: %d %s", rec.Code, rec.Body)
	}
	if got := customerNames(t, c.send(bob, http.MethodGet, "/customers?id="+zephyr+"&id="+bright+"&id="+theirs,
		"")); !slices.Equal(got, []string{"Brightwater Dental", "Zephyr Labs"}) {
		t.Errorf("by ID, another workspace's among them: %v", got)
	}
	if rec := c.send(bob, http.MethodGet, "/customers?id=contact_01kc5d0ksweqhgkcb9mqsmyq4v", ""); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("an ID of another type: %d %s", rec.Code, rec.Body)
	}
	if rec := c.send(bob, http.MethodGet, loc+"&q=x", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a stored query with q: %d %s", rec.Code, rec.Body)
	}

	// Another workspace's customers are never seen: not in its own list, not by filter, not by its path.
	if got := customerNames(t, c.send(carol, http.MethodGet, "/customers", "")); !slices.Equal(got, []string{"Theirs Inc"}) {
		t.Errorf("globex's customers: %v", got)
	}
	if got := customerNames(t, c.send(alice, http.MethodGet, "/customers?name=Theirs%20Inc", "")); len(got) != 0 {
		t.Errorf("acme's filter for globex's customer: %v", got)
	}
	if rec := c.send(alice, http.MethodGet, "/workspaces/"+typeid.WorkspaceID(globex).String()+"/customers", ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("globex's list, by alice: %d", rec.Code)
	}

	// A saved view of customers runs through their list, as the person opening it.
	rec := c.send(alice, http.MethodPost, "/views", `{"object": "customers.customer", "name": "Billed",
		"owner_kind": "workspace", "definition": {"filter": {"field": "currency", "op": "is_not_empty"},
		"sort": "-name"}}`)
	c.created(rec, "a view of customers")
	v := decodeAs[search.View](t, rec)
	if got := c.walkCustomers(bob, c.send(bob, http.MethodGet, "/views/"+v.ID.String()+"/records?limit=2", "")); !slices.Equal(got,
		[]string{"Zephyr Labs", "Maya Okafor", "Brightwater Dental"}) {
		t.Errorf("the view, walked by bob: %v", got)
	}
}

// Other services' lists reach customers through the customers client (filter.ServeIDs), as the caller, in their
// workspace alone.
func TestCustomersAnswerOtherServices(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice, carol := uuid.NewV7(), uuid.NewV7()
	people := viewPeople{
		alice: {Workspace: acme, Role: auth.RoleMember},
		carol: {Workspace: globex, Role: auth.RoleOwner},
	}
	c := newCustomerList(t, people)
	ours := c.customer(alice, "organization", "Ours Ltd", `, "currency": "USD"`)
	c.customer(alice, "person", "Pat Home", "")
	theirs := c.customer(carol, "organization", "Theirs Inc", `, "currency": "USD"`)
	ask := func(user uuid.UUID, q filter.IDsQuery) ([]uuid.UUID, error) {
		m := people[user]
		ctx := auth.WithPrincipal(t.Context(), auth.Principal{User: user, Kind: credential.Session,
			CredentialID: user})
		ctx = tenancy.WithTenant(auth.WithMembership(ctx, m), m.Workspace)
		return c.client.IDs(ctx, q)
	}
	billed := filter.IDsQuery{Object: "customers.customer",
		Filter: []byte(`{"field": "currency", "op": "eq", "value": "USD"}`)}
	if ids, err := ask(alice, billed); err != nil || len(ids) != 1 || typeid.CustomerID(ids[0]).String() != ours {
		t.Errorf("acme's customers billed in USD: %v %v, want %s", ids, err, ours)
	}
	if ids, err := ask(carol, billed); err != nil || len(ids) != 1 || typeid.CustomerID(ids[0]).String() != theirs {
		t.Errorf("globex's customers billed in USD: %v %v, want %s", ids, err, theirs)
	}
	// A condition the owner can't answer is a problem with the query, not a failure; an object it doesn't list is
	// no answer at all.
	if _, err := ask(alice, filter.IDsQuery{Object: "customers.customer",
		Filter: []byte(`{"field": "nickname", "op": "eq", "value": "x"}`)}); !isProblems(err) {
		t.Errorf("a field there isn't: %v", err)
	}
	if _, err := ask(alice, filter.IDsQuery{Object: "customers.place"}); err == nil {
		t.Error("an object customers doesn't list: answered")
	}
}
