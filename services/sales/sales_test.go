package sales_test

import (
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/sales"
)

// records stands in for Contacts and Customers, which a service never imports: each workspace's contacts and
// customers, answered as their clients answer a lookup.
type records struct {
	mu        sync.Mutex
	contacts  map[uuid.UUID]map[uuid.UUID]contactsclient.Contact
	customers map[uuid.UUID]map[uuid.UUID]customersclient.Customer
}

type contactLookup struct{ r *records }

func (l contactLookup) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error) {
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	out := map[uuid.UUID]contactsclient.Contact{}
	for _, id := range ids {
		if c, ok := l.r.contacts[ws][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

type customerLookup struct{ r *records }

func (l customerLookup) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer, error) {
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	out := map[uuid.UUID]customersclient.Customer{}
	for _, id := range ids {
		if c, ok := l.r.customers[ws][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

type api struct {
	t   *testing.T
	mux *http.ServeMux
	r   *records
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, migrate.Source{Schema: sales.Name, FS: sales.New(nil).Migrations()})
	r := &records{contacts: map[uuid.UUID]map[uuid.UUID]contactsclient.Contact{},
		customers: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{}}
	s := sales.New(pool).WithRecords(contactLookup{r}, customerLookup{r})
	mux := http.NewServeMux()
	s.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, r: r}
}

func (a *api) contact(ws uuid.UUID, name string) typeid.ContactID {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	id := typeid.ContactID(uuid.NewV7())
	if a.r.contacts[ws] == nil {
		a.r.contacts[ws] = map[uuid.UUID]contactsclient.Contact{}
	}
	a.r.contacts[ws][id.UUID()] = contactsclient.Contact{ID: id, Kind: contactsclient.KindPerson, Name: name}
	return id
}

func (a *api) customer(ws uuid.UUID, name string) typeid.CustomerID {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	id := typeid.CustomerID(uuid.NewV7())
	if a.r.customers[ws] == nil {
		a.r.customers[ws] = map[uuid.UUID]customersclient.Customer{}
	}
	a.r.customers[ws][id.UUID()] = customersclient.Customer{ID: id, Name: name}
	return id
}

func workspace(tenant uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(tenant).String() }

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

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
}

func TestPipelinesAndDeals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()

	// A pipeline gets the default stages unless it's given its own.
	var p sales.Pipeline
	a.post(tenant, "/pipelines", `{"name":"Sales"}`, &p)
	if len(p.Stages) != 6 || p.Stages[0].Key != "lead" || p.Stages[4].Category != "won" || p.Version != 1 {
		t.Errorf("pipeline %+v", p)
	}
	for _, body := range []string{
		`{"name":"x","stages":[{"key":"won","label":"Won","category":"won"}]}`,
		`{"name":"x","stages":[{"key":"a","label":"A","category":"open"},{"key":"a","label":"B","category":"open"}]}`,
		`{"name":"x","stages":[{"key":"Bad Key","label":"A","category":"open"}]}`,
	} {
		if rec := a.do(tenant, http.MethodPost, "/pipelines", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("POST %s: %d %s", body, rec.Code, rec.Body)
		}
	}

	// A deal starts in the first stage, with its value in minor units, its customer and contacts.
	cust, maya, li := a.customer(tenant, "Brightwater Dental"), a.contact(tenant, "Maya"), a.contact(tenant, "Li")
	var d sales.Deal
	a.post(tenant, "/deals", `{"name":"Clinic refit","pipeline_id":"`+p.ID.String()+`","value":{"amount":1250000,"currency":"USD"},"expected_close_on":"2027-01-15","customer_id":"`+cust.String()+`","contact_ids":["`+maya.String()+`","`+li.String()+`"]}`, &d)
	if d.Stage != "lead" || d.StageCategory != "open" || d.Value == nil || d.Value.Amount != 1250000 ||
		d.ExpectedCloseOn == nil || *d.ExpectedCloseOn != "2027-01-15" || d.CustomerID == nil || *d.CustomerID != cust ||
		len(d.ContactIDs) != 2 || d.ContactIDs[0] != maya || d.Version != 1 {
		t.Errorf("deal %+v", d)
	}
	for name, body := range map[string]string{
		"a stage not the pipeline's": `{"name":"x","pipeline_id":"` + p.ID.String() + `","stage":"nope"}`,
		"another's customer":         `{"name":"x","pipeline_id":"` + p.ID.String() + `","customer_id":"` + typeid.CustomerID(uuid.NewV7()).String() + `"}`,
		"another's contact":          `{"name":"x","pipeline_id":"` + p.ID.String() + `","contact_ids":["` + typeid.ContactID(uuid.NewV7()).String() + `"]}`,
		"a contact twice":            `{"name":"x","pipeline_id":"` + p.ID.String() + `","contact_ids":["` + maya.String() + `","` + maya.String() + `"]}`,
		"no such pipeline":           `{"name":"x","pipeline_id":"` + typeid.PipelineID(uuid.NewV7()).String() + `"}`,
		"a negative value":           `{"name":"x","pipeline_id":"` + p.ID.String() + `","value":{"amount":-1,"currency":"USD"}}`,
		"not a day":                  `{"name":"x","pipeline_id":"` + p.ID.String() + `","expected_close_on":"2027-02-30"}`,
		"an ID of another type":      `{"name":"x","pipeline_id":"` + cust.String() + `"}`,
	} {
		if rec := a.do(tenant, http.MethodPost, "/deals", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	// Moving it on the board: a stage, then won; the version guards it.
	rec := a.do(tenant, http.MethodPatch, "/deals/"+d.ID.String(), `{"stage":"proposal"}`, http.Header{"If-Match": {`"1"`}})
	var moved sales.Deal
	decode(t, rec, &moved)
	if rec.Code != http.StatusOK || moved.Stage != "proposal" || moved.Version != 2 || !moved.StageChangedAt.After(d.StageChangedAt) ||
		rec.Header().Get("ETag") != `"2"` {
		t.Errorf("moving: %d %+v", rec.Code, moved)
	}
	if rec := a.do(tenant, http.MethodPatch, "/deals/"+d.ID.String(), `{"stage":"won"}`, http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale If-Match: %d", rec.Code)
	}
	rec = a.do(tenant, http.MethodPatch, "/deals/"+d.ID.String(), `{"stage":"won","value":null,"contact_ids":["`+li.String()+`"],"description":"Signed."}`)
	decode(t, rec, &moved)
	if rec.Code != http.StatusOK || moved.StageCategory != "won" || moved.Value != nil || len(moved.ContactIDs) != 1 ||
		moved.Description == nil || *moved.Description != "Signed." || moved.Name != "Clinic refit" {
		t.Errorf("winning: %d %+v", rec.Code, moved)
	}
	if rec := a.do(tenant, http.MethodPatch, "/deals/"+d.ID.String(), `{"stage":null}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("clearing the stage: %d", rec.Code)
	}

	// Lists filter by pipeline, stage, customer and contact, and by name.
	var other sales.Deal
	a.post(tenant, "/deals", `{"name":"Second site","pipeline_id":"`+p.ID.String()+`","stage":"qualified"}`, &other)
	for query, want := range map[string]int{
		"?pipeline_id=" + p.ID.String(): 2, "?stage=won": 1, "?customer_id=" + cust.String(): 1,
		"?contact_id=" + li.String(): 1, "?contact_id=" + maya.String(): 0, "?q=SITE": 1,
		"?id=" + d.ID.String() + "&id=" + other.ID.String(): 2,
	} {
		var list []sales.Deal
		rec := a.do(tenant, http.MethodGet, "/deals"+query, "")
		decode(t, rec, &list)
		if rec.Code != http.StatusOK || len(list) != want {
			t.Errorf("GET /deals%s: %d, %d deals, want %d", query, rec.Code, len(list), want)
		}
	}

	// A stage with deals can't be removed, nor a pipeline with deals deleted.
	if rec := a.do(tenant, http.MethodPatch, "/pipelines/"+p.ID.String(), `{"stages":[{"key":"lead","label":"Lead","category":"open"},{"key":"won","label":"Won","category":"won"}]}`); rec.Code != http.StatusConflict {
		t.Errorf("removing a stage with a deal: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(tenant, http.MethodPatch, "/pipelines/"+p.ID.String(), `{"name":"New business","stages":[{"key":"qualified","label":"Qualified","category":"open"},{"key":"won","label":"Closed","category":"won"}]}`)
	var renamed sales.Pipeline
	decode(t, rec, &renamed)
	if rec.Code != http.StatusOK || renamed.Name != "New business" || len(renamed.Stages) != 2 || renamed.Version != 2 {
		t.Errorf("changing the stages: %d %+v", rec.Code, renamed)
	}
	if rec := a.do(tenant, http.MethodDelete, "/pipelines/"+p.ID.String(), ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting a pipeline with deals: %d", rec.Code)
	}

	// Deleting a deal is 204, again too, and it's gone.
	for range 2 {
		if rec := a.do(tenant, http.MethodDelete, "/deals/"+d.ID.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("DELETE: %d", rec.Code)
		}
	}
	if rec := a.do(tenant, http.MethodGet, "/deals/"+d.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted deal: %d", rec.Code)
	}

	// Another workspace sees none of it.
	stranger := databasetest.NewTenant()
	for _, path := range []string{"/deals/" + other.ID.String(), "/pipelines/" + p.ID.String()} {
		if rec := a.do(stranger, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's %s: %d", path, rec.Code)
		}
	}
	for _, path := range []string{"/deals", "/pipelines"} {
		var list []map[string]any
		decode(t, a.do(stranger, http.MethodGet, path, ""), &list)
		if len(list) != 0 {
			t.Errorf("another workspace's %s: %d", path, len(list))
		}
	}
	if rec := a.do(stranger, http.MethodPatch, "/deals/"+other.ID.String(), `{"stage":"won"}`); rec.Code != http.StatusNotFound {
		t.Errorf("moving another workspace's deal: %d", rec.Code)
	}
}

// A deal made offline, with its own ID: the same create again is the deal as it is; another with that ID is 409.
func TestOfflineDeals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	var p sales.Pipeline
	a.post(tenant, "/pipelines", `{"name":"Sales"}`, &p)
	id := typeid.DealID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","name":"Offline","pipeline_id":"` + p.ID.String() + `"}`
	var d sales.Deal
	a.post(tenant, "/deals", body, &d)
	if d.ID != id {
		t.Errorf("made %s, want %s", d.ID, id)
	}
	if rec := a.do(tenant, http.MethodPost, "/deals", body); rec.Code != http.StatusOK {
		t.Errorf("the same create again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPost, "/deals", strings.Replace(body, "Offline", "Other", 1)); rec.Code != http.StatusConflict {
		t.Errorf("another create with its ID: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodPost, "/deals", `{"id":"`+typeid.DealID(uuid.NewV4()).String()+`","name":"x","pipeline_id":"`+p.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a UUIDv4: %d", rec.Code)
	}

	// The changes feed has the deal, and then its tombstone.
	feed := func(path string) []sales.Deal {
		t.Helper()
		var all []sales.Deal
		deadline := time.Now().Add(30 * time.Second)
		for {
			rec := a.do(tenant, http.MethodGet, path, "")
			var page []sales.Deal
			decode(t, rec, &page)
			all = page
			if len(page) > 0 || time.Now().After(deadline) {
				return all
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	got := feed("/deals/changes")
	if len(got) != 1 || got[0].ID != id || got[0].DeletedAt != nil {
		t.Fatalf("the feed: %+v", got)
	}
	if rec := a.do(tenant, http.MethodDelete, "/deals/"+id.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d", rec.Code)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		got = feed("/deals/changes")
		if (len(got) == 1 && got[0].DeletedAt != nil) || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(got) != 1 || got[0].DeletedAt == nil {
		t.Errorf("after deleting, the feed: %+v, want its tombstone", got)
	}
}

// The demo's deals are each in one of the stages its pipeline is seeded with.
func TestDemoDealsStages(t *testing.T) {
	t.Parallel()
	for _, d := range seed.DemoDeals {
		if !slices.ContainsFunc(sales.DefaultStages, func(s sales.Stage) bool { return s.Key == d.Stage }) {
			t.Errorf("%s: stage %q isn't one of the default stages", d.Name, d.Stage)
		}
	}
}

// Every operation is part of the Pipeline app, so the edge answers 404 for it in a workspace without it installed.
func TestEveryOperationIsTheApps(t *testing.T) {
	t.Parallel()
	api := httpapi.New(http.NewServeMux(), "", config.Sites{})
	sales.New(nil).Register(api)
	n := 0
	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Patch, item.Delete} {
			if op == nil || !strings.HasPrefix(path, "/workspaces/") {
				continue
			}
			n++
			if httpapi.AppOf(op) != sales.App {
				t.Errorf("%s %s: app %q, want %q", op.Method, path, httpapi.AppOf(op), sales.App)
			}
		}
	}
	if n != 12 {
		t.Errorf("%d operations, want 12", n)
	}
}
