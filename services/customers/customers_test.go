package customers_test

import (
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/customers"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
)

// api is Customers' routes, and its client as other services reach it.
type api struct {
	t      *testing.T
	mux    *http.ServeMux
	client *customersclient.Client
	people *directory
}

// directory stands in for Contacts, which a service never imports: the contacts each workspace has, answered as its
// client answers a lookup.
type directory struct {
	mu       sync.Mutex
	contacts map[uuid.UUID]map[uuid.UUID]contactsclient.Contact
}

func (d *directory) Lookup(_ context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[uuid.UUID]contactsclient.Contact{}
	for _, id := range ids {
		if c, ok := d.contacts[workspace][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

// contact adds a contact to the workspace, as Contacts would make it.
func (a *api) contact(workspace uuid.UUID, kind, name string) contactsclient.Contact {
	a.people.mu.Lock()
	defer a.people.mu.Unlock()
	c := contactsclient.Contact{ID: typeid.ContactID(uuid.NewV7()), Kind: kind, Name: name}
	if a.people.contacts[workspace] == nil {
		a.people.contacts[workspace] = map[uuid.UUID]contactsclient.Contact{}
	}
	a.people.contacts[workspace][c.ID.UUID()] = c
	return c
}

func newAPI(t *testing.T) *api {
	t.Helper()
	return newAPIWith(t, nil)
}

// newAPIWith is the API with places standing in for Places, or without Places when nil.
func newAPIWith(t *testing.T, places customers.Places) *api {
	t.Helper()
	pool := databasetest.Open(t, append(customers.New(nil).Components(),
		migrate.Source{Schema: customers.Name, FS: customers.New(nil).Migrations()})...)
	people := &directory{contacts: map[uuid.UUID]map[uuid.UUID]contactsclient.Contact{}}
	cu := customers.New(pool).WithContacts(people)
	if places != nil {
		cu.WithPlaces(places)
	}
	mux := http.NewServeMux()
	cu.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, people: people,
		client: customersclient.New(rpc.InProcess("customers", cu.Internal(), servicetoken.Ephemeral()))}
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, workspace(tenant)+path, nil)
	} else {
		req = httptest.NewRequest(method, workspace(tenant)+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range headers {
		maps.Copy(req.Header, h)
	}
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a *api) post(tenant uuid.UUID, path, body string, v any) {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, path, body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST %s %s: %d %s", path, body, rec.Code, rec.Body)
	}
	decode(a.t, rec, v)
}

func workspace(tenant uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(tenant).String() }

func TestCustomers(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	org, person := a.contact(tenant, "organization", "Brightwater Dental"), a.contact(tenant, "person", "Maya Okafor")

	// The holder's kind and name, unless a name is given.
	var acct, home customers.Customer
	a.post(tenant, "/customers", `{"contact_id":"`+org.ID.String()+`","currency":"USD"}`, &acct)
	a.post(tenant, "/customers", `{"contact_id":"`+person.ID.String()+`","name":"Okafor household"}`, &home)
	if acct.Kind != "organization" || acct.Name != "Brightwater Dental" || acct.Currency == nil || *acct.Currency != "USD" ||
		home.Kind != "person" || home.Name != "Okafor household" || home.Version != 1 {
		t.Errorf("created %+v and %+v", acct, home)
	}

	// Places, with their addresses as entered, tidied.
	var site customers.Place
	a.post(tenant, "/customers/"+acct.ID.String()+"/places",
		`{"label":"Main office","address":{"country":"US","lines":["  1550 Market St ","","Suite 200"],"locality":"Denver","region":"CO","postal_code":"80202"},"point":{"latitude":39.7392004,"longitude":-104.9903},"notes":"Ring at the side door."}`, &site)
	if site.Address.Country != "US" || len(site.Address.Lines) != 2 || site.Address.Lines[0] != "1550 Market St" ||
		site.Point == nil || site.Point.Longitude != -104.9903 || site.Point.Latitude != 39.7392 {
		t.Errorf("place %+v", site)
	}
	rec := a.do(tenant, http.MethodPatch, "/customers/"+acct.ID.String()+"/places/"+site.ID.String(), `{"notes":null}`)
	var moved customers.Place
	decode(t, rec, &moved)
	if rec.Code != http.StatusOK || moved.Notes != nil || moved.Version != 2 || moved.Label != "Main office" ||
		moved.Point == nil {
		t.Errorf("PATCH place: %d %+v", rec.Code, moved)
	}
	// A point off the earth is 422; null clears it.
	rec = a.do(tenant, http.MethodPatch, "/customers/"+acct.ID.String()+"/places/"+site.ID.String(),
		`{"point":{"latitude":95,"longitude":-104.99}}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a latitude of 95: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(tenant, http.MethodPatch, "/customers/"+acct.ID.String()+"/places/"+site.ID.String(), `{"point":null}`)
	decode(t, rec, &moved)
	if rec.Code != http.StatusOK || moved.Point != nil || moved.Version != 3 {
		t.Errorf("clearing the point: %d %+v", rec.Code, moved)
	}
	// A place is found only under its own customer.
	if rec := a.do(tenant, http.MethodGet, "/customers/"+home.ID.String()+"/places/"+site.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a place under another customer: %d", rec.Code)
	}

	// Roles: the person acts for the organization's account; the same role twice is 409.
	var billing customers.CustomerRole
	a.post(tenant, "/customers/"+acct.ID.String()+"/roles", `{"contact_id":"`+person.ID.String()+`","role":"billing"}`, &billing)
	if rec := a.do(tenant, http.MethodPost, "/customers/"+acct.ID.String()+"/roles",
		`{"contact_id":"`+person.ID.String()+`","role":"billing"}`); rec.Code != http.StatusConflict {
		t.Errorf("the same role again: %d %s", rec.Code, rec.Body)
	}
	var list []customers.Customer
	decode(t, a.do(tenant, http.MethodGet, "/customers?contact_id="+person.ID.String(), ""), &list)
	if len(list) != 2 || list[0].ID != acct.ID || list[1].ID != home.ID {
		t.Errorf("a contact's customers: %+v", list)
	}
	decode(t, a.do(tenant, http.MethodGet, "/customers?q=okafor", ""), &list)
	if len(list) != 1 || list[0].ID != home.ID {
		t.Errorf("search: %+v", list)
	}

	// The client finds them for other apps.
	found, err := a.client.Lookup(t.Context(), tenant, []uuid.UUID{acct.ID.UUID()})
	if err != nil || found[acct.ID.UUID()].Name != "Brightwater Dental" || found[acct.ID.UUID()].Currency != "USD" {
		t.Errorf("client lookup: %+v %v", found, err)
	}
	ps, err := a.client.Places(t.Context(), tenant, nil, []uuid.UUID{acct.ID.UUID()})
	if err != nil || len(ps) != 1 || ps[0].ID != site.ID || ps[0].Address.Locality != "Denver" {
		t.Errorf("client places: %+v %v", ps, err)
	}

	// Deleting the customer takes its places and roles with it, each a tombstone in its feed.
	if rec := a.do(tenant, http.MethodDelete, "/customers/"+acct.ID.String(), "", http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodGet, "/customers/"+acct.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET a deleted customer: %d", rec.Code)
	}
	// A change shows in a feed once every transaction older than it has finished: other tests' share the database.
	var custFeed []customers.Customer
	for range 50 {
		decode(t, a.do(tenant, http.MethodGet, "/customers/changes", ""), &custFeed)
		if len(custFeed) == 2 && custFeed[1].DeletedAt != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var placeFeed []customers.Place
	decode(t, a.do(tenant, http.MethodGet, "/customer-places/changes", ""), &placeFeed)
	if len(placeFeed) != 1 || placeFeed[0].DeletedAt == nil {
		t.Errorf("places' feed: %+v", placeFeed)
	}
	var roleFeed []customers.CustomerRole
	decode(t, a.do(tenant, http.MethodGet, "/customer-roles/changes", ""), &roleFeed)
	if len(roleFeed) != 1 || roleFeed[0].DeletedAt == nil {
		t.Errorf("roles' feed: %+v", roleFeed)
	}
	if len(custFeed) != 2 || custFeed[1].ID != acct.ID || custFeed[1].DeletedAt == nil {
		t.Errorf("customers' feed: %+v", custFeed)
	}
}

// A customer names only the workspace's own contacts; another workspace's customers are 404 everywhere.
func TestAnotherWorkspace(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	org := a.contact(owner, "organization", "Mine")
	var c customers.Customer
	a.post(owner, "/customers", `{"contact_id":"`+org.ID.String()+`"}`, &c)

	if rec := a.do(other, http.MethodPost, "/customers", `{"contact_id":"`+org.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a customer of another workspace's contact: %d", rec.Code)
	}
	for _, r := range []struct{ method, path, body string }{
		{http.MethodGet, "/customers/" + c.ID.String(), ""},
		{http.MethodPatch, "/customers/" + c.ID.String(), `{"name":"theirs"}`},
		{http.MethodGet, "/customers/" + c.ID.String() + "/places", ""},
		{http.MethodPost, "/customers/" + c.ID.String() + "/places", `{"label":"x","address":{"country":"US","lines":["1 Main St"]}}`},
	} {
		if rec := a.do(other, r.method, r.path, r.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s in another workspace: %d", r.method, r.path, rec.Code)
		}
	}
	found, err := a.client.Lookup(t.Context(), other, []uuid.UUID{c.ID.UUID()})
	if err != nil || len(found) != 0 {
		t.Errorf("another workspace's lookup: %+v %v", found, err)
	}
	var list []customers.Customer
	decode(t, a.do(other, http.MethodGet, "/customers", ""), &list)
	if len(list) != 0 {
		t.Errorf("another workspace's list: %+v", list)
	}
}

func TestCreateCustomerWithClientID(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	org := a.contact(tenant, "organization", "Northgate")
	id := typeid.CustomerID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","contact_id":"` + org.ID.String() + `"}`
	var first customers.Customer
	a.post(tenant, "/customers", body, &first)
	if rec := a.do(tenant, http.MethodPost, "/customers", body); rec.Code != http.StatusOK {
		t.Errorf("the same create again: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodPost, "/customers", `{"id":"`+id.String()+`","contact_id":"`+org.ID.String()+`","name":"x"}`); rec.Code != http.StatusConflict {
		t.Errorf("another create with the ID: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodPatch, "/customers/"+first.ID.String(), `{"name":"Northgate Supply"}`,
		http.Header{"If-Match": {`"7"`}}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale If-Match: %d", rec.Code)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
}
