package agreements_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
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
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
)

// The services Agreements reads and makes work through stand in here, answering as their clients do: a service never
// imports another, its tests included. Each keeps every workspace apart, as the real ones do by row-level security.

type customers struct {
	mu     sync.Mutex
	people map[uuid.UUID]map[uuid.UUID]customersclient.Customer
	places map[uuid.UUID][]customersclient.Place
}

func (c *customers) add(ws uuid.UUID, name, street string) (customersclient.Customer, customersclient.Place) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cu := customersclient.Customer{ID: typeid.CustomerID(uuid.NewV7()), Kind: "person", Name: name}
	p := customersclient.Place{ID: typeid.PlaceID(uuid.NewV7()), Customer: cu.ID, Label: "Home",
		Address: customersclient.Address{Country: "US", Lines: []string{street}, Locality: "Newark", Region: "DE",
			PostalCode: "19711"},
		Point: &customersclient.Point{Longitude: -75.75, Latitude: 39.68}}
	if c.people[ws] == nil {
		c.people[ws] = map[uuid.UUID]customersclient.Customer{}
	}
	c.people[ws][cu.ID.UUID()] = cu
	c.places[ws] = append(c.places[ws], p)
	return cu, p
}

func (c *customers) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
	error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[uuid.UUID]customersclient.Customer{}
	for _, id := range ids {
		if cu, ok := c.people[ws][id]; ok {
			out[id] = cu
		}
	}
	return out, nil
}

func (c *customers) Places(_ context.Context, ws uuid.UUID, ids, _ []uuid.UUID) ([]customersclient.Place, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []customersclient.Place
	for _, p := range c.places[ws] {
		for _, id := range ids {
			if p.ID.UUID() == id {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

type catalog struct {
	mu    sync.Mutex
	items map[uuid.UUID]map[typeid.ItemID]catalogclient.Item
}

func (c *catalog) add(ws uuid.UUID, kind, name string, duration *int64) catalogclient.Item {
	c.mu.Lock()
	defer c.mu.Unlock()
	it := catalogclient.Item{ID: typeid.ItemID(uuid.NewV7()), Kind: kind, Name: name, Duration: duration, Active: true,
		UnitPrice: money.Rate{Amount: "5900", Currency: "USD", Per: "each"}}
	if c.items[ws] == nil {
		c.items[ws] = map[typeid.ItemID]catalogclient.Item{}
	}
	c.items[ws][it.ID] = it
	return it
}

func (c *catalog) Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ws, _ := tenancy.FromContext(ctx)
	out := map[typeid.ItemID]catalogclient.Item{}
	for _, id := range ids {
		if it, ok := c.items[ws][id]; ok {
			out[id] = it
		}
	}
	return out, nil
}

// fieldservice stands in for Field service's occurrence jobs: one job an occurrence, ever, as the real one keeps.
type fieldservice struct {
	mu   sync.Mutex
	jobs map[uuid.UUID]map[typeid.OccurrenceID]*fsJob
	// clash is set when an occurrence is sent with another job ID than it had: a reservation that didn't hold.
	clash bool
	down  bool
}

type fsJob struct {
	id     typeid.JobID
	status string
	want   string
	visit  fieldserviceclient.VisitState
	gone   bool
}

func (f *fieldservice) Occurrences(ctx context.Context, items []fieldserviceclient.OccurrenceJob) (
	[]fieldserviceclient.OccurrenceJobState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, context.DeadlineExceeded
	}
	ws, _ := tenancy.FromContext(ctx)
	if f.jobs[ws] == nil {
		f.jobs[ws] = map[typeid.OccurrenceID]*fsJob{}
	}
	out := make([]fieldserviceclient.OccurrenceJobState, 0, len(items))
	for _, it := range items {
		j := f.jobs[ws][it.OccurrenceID]
		if j != nil && j.id != it.ID {
			f.clash = true
		}
		untouched := j != nil && j.status == "new" && j.visit.ResourceID == nil
		switch it.Want {
		case fieldserviceclient.WantOpen:
			if j == nil {
				j = &fsJob{id: it.ID}
				f.jobs[ws][it.OccurrenceID] = j
			}
			if j.gone || j.status == "" || j.status == "cancelled" {
				j.gone, j.status = false, "new"
				j.visit = fieldserviceclient.VisitState{ID: typeid.VisitID(uuid.NewV7()), Status: "scheduled"}
			}
		case fieldserviceclient.WantCancelled:
			if j != nil && (j.status == "new" || j.status == "scheduled") {
				j.status, j.visit.Status = "cancelled", "cancelled"
				j.visit.StatusReason = new("customer_asked")
			}
		case fieldserviceclient.WantWithdrawn:
			if j != nil && (untouched || j.status == "cancelled") {
				j.gone = true
			}
		}
		st := fieldserviceclient.OccurrenceJobState{OccurrenceID: it.OccurrenceID}
		if j != nil {
			j.want = it.Want
			if !j.gone {
				id, v := j.id, j.visit
				st.JobID, st.Status, st.Visit = &id, j.status, &v
				st.Kept = it.Want == fieldserviceclient.WantWithdrawn
			}
		}
		out = append(out, st)
	}
	return out, nil
}

func (f *fieldservice) Events() events.Source { return nil }

// went sets how the occurrence's job's visit went, as a technician would there.
func (f *fieldservice) went(ws uuid.UUID, occ typeid.OccurrenceID, status string, reason *string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := f.jobs[ws][occ]
	j.visit.Status, j.visit.StatusReason = status, reason
	switch status {
	case "completed":
		j.status = "done"
	case "not_completed":
		j.status = "new"
	}
}

func (f *fieldservice) job(ws uuid.UUID, occ typeid.OccurrenceID) *fsJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[ws][occ]
}

// now is the tests' today: a Monday morning in Delaware.
var start = time.Date(2027, 1, 4, 14, 0, 0, 0, time.UTC)

type api struct {
	t      *testing.T
	svc    *agreements.Service
	mux    *http.ServeMux
	people *customers
	items  *catalog
	fs     *fieldservice
	mu     sync.Mutex
	now    time.Time
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, append(agreements.New(nil).Components(),
		migrate.Source{Schema: agreements.Name, FS: agreements.New(nil).Migrations()})...)
	a := &api{t: t, mux: http.NewServeMux(), now: start,
		people: &customers{people: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{},
			places: map[uuid.UUID][]customersclient.Place{}},
		items: &catalog{items: map[uuid.UUID]map[typeid.ItemID]catalogclient.Item{}},
		fs:    &fieldservice{jobs: map[uuid.UUID]map[typeid.OccurrenceID]*fsJob{}}}
	a.svc = agreements.New(pool).WithClock(a.clock).Using(a.people, a.items, a.fs)
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

func (a *api) clock() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.now
}

func (a *api) setClock(t time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.now = t
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	maps.Copy(req.Header, h)
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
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

// world is one workspace's customer, its place, and the services it sells.
type world struct {
	tenant   uuid.UUID
	customer customersclient.Customer
	place    customersclient.Place
	other    customersclient.Customer
	service  catalogclient.Item
	product  catalogclient.Item
}

func (a *api) world() world {
	w := world{tenant: databasetest.NewTenant()}
	w.customer, w.place = a.people.add(w.tenant, "Sample Customer", "1418  Larkspur Lane")
	w.other, _ = a.people.add(w.tenant, "Another Customer", "2 Example Way")
	minutes := int64(2700)
	w.service = a.items.add(w.tenant, "service", "Quarterly exterior service", &minutes)
	w.product = a.items.add(w.tenant, "product", "Bait station", nil)
	return w
}

// quarterly is a quarterly exterior service on the second Tuesday, priced per visit, with an initial visit.
func (w world) quarterly(id string) string {
	idPart := ""
	if id != "" {
		idPart = `"id":"` + id + `",`
	}
	return `{` + idPart + `"customer":{"id":"` + w.customer.ID.String() + `"},"place_id":"` + w.place.ID.String() + `",
		"service":{"id":"` + w.service.ID.String() + `"},
		"recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU","starts":"2027-01-12T09:00:00","zone":"America/New_York"},
		"initial":{"at":{"local":"2027-01-06T13:00:00","zone":"America/New_York"},"price":{"amount":14900,"currency":"USD"}},
		"price":{"amount":5900,"currency":"USD","per":"visit"},"horizon_days":200,"arrival_window_seconds":14400}`
}

func (a *api) create(tenant uuid.UUID, body string) agreements.Agreement {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/agreements", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /agreements: %d %s", rec.Code, rec.Body)
	}
	return decode[agreements.Agreement](a.t, rec)
}

func (a *api) occurrences(tenant uuid.UUID, ag agreements.Agreement) []agreements.Occurrence {
	a.t.Helper()
	rec := a.do(tenant, http.MethodGet, "/agreements/"+ag.ID.String()+"/occurrences", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("occurrences: %d %s", rec.Code, rec.Body)
	}
	return decode[[]agreements.Occurrence](a.t, rec)
}

func statuses(os []agreements.Occurrence) string {
	var out []string
	for _, o := range os {
		out = append(out, o.Due.Local[:10]+" "+o.Kind+" "+o.Status)
	}
	return strings.Join(out, ", ")
}

// An agreement copies its customer, place and service from Customers and the Catalog, makes its occurrences out to
// its horizon, and those inside its job horizon become jobs in Field service; rolling again makes nothing twice.
func TestAgreementMakesItsOccurrences(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	ag := a.create(w.tenant, w.quarterly(""))
	if ag.Status != "active" || ag.Version != 1 || ag.StartsOn != "2027-01-12" || ag.Address.Country != "US" ||
		ag.Address.Lines[0] != "1418  Larkspur Lane" || ag.Customer.ID != w.customer.ID ||
		ag.Customer.Name != "Sample Customer" || ag.Service.ID == nil || *ag.Service.ID != w.service.ID ||
		ag.Service.DurationSeconds != 2700 || ag.JobHorizonDays != 28 || ag.Point == nil {
		t.Errorf("created %+v", ag)
	}
	os := a.occurrences(w.tenant, ag)
	want := "2027-01-06 initial open, 2027-01-12 recurring open, 2027-04-13 recurring upcoming, " +
		"2027-07-13 recurring upcoming"
	if got := statuses(os); got != want {
		t.Fatalf("occurrences %s, want %s", got, want)
	}
	if os[0].Price.Amount != 14900 || os[1].Price.Amount != 5900 || os[1].DueAt.Format(time.RFC3339) != "2027-01-12T14:00:00Z" ||
		os[1].JobID == nil || os[1].VisitID == nil || os[2].JobID != nil {
		t.Errorf("occurrences %+v", os[:3])
	}
	if j := a.fs.job(w.tenant, os[1].ID); j == nil || j.id != *os[1].JobID || j.status != "new" {
		t.Errorf("the job in Field service: %+v", j)
	}
	made, err := a.svc.Roll(tenancy.WithTenant(context.Background(), w.tenant))
	if err != nil || made != 0 {
		t.Errorf("roll again: %d %v, want nothing made", made, err)
	}
	if got := statuses(a.occurrences(w.tenant, ag)); got != want {
		t.Errorf("after the roll %s", got)
	}
	// Three weeks on, the next one is inside the job horizon: it gets its job.
	a.setClock(start.AddDate(0, 0, 80))
	if _, err := a.svc.Roll(tenancy.WithTenant(context.Background(), w.tenant)); err != nil {
		t.Fatal(err)
	}
	if os := a.occurrences(w.tenant, ag); os[2].Status != "open" || os[2].JobID == nil {
		t.Errorf("April's, inside the job horizon: %+v", os[2])
	}
}

// Each agreement's next visit, however far ahead: only its first occurrence owed in the period, for the agreements
// asked about, and none of another workspace's.
func TestEachAgreementsNextOccurrence(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	one, two := a.create(w.tenant, w.quarterly("")), a.create(w.tenant, w.quarterly(""))
	a.create(other.tenant, other.quarterly(""))
	next := "/occurrences?from=2027-02-01T00:00:00Z&until=2028-01-01T00:00:00Z&status=upcoming,open,booked&first=true"
	list := decode[[]agreements.Occurrence](t, a.do(w.tenant, http.MethodGet, next, ""))
	if len(list) != 2 || list[0].Due.Local[:10] != "2027-04-13" || list[1].Due.Local[:10] != "2027-04-13" ||
		list[0].AgreementID == list[1].AgreementID {
		t.Errorf("each agreement's next: %s", statuses(list))
	}
	list = decode[[]agreements.Occurrence](t, a.do(w.tenant, http.MethodGet, next+"&agreement_id="+two.ID.String(), ""))
	if len(list) != 1 || list[0].AgreementID != two.ID || list[0].Due.Local[:10] != "2027-04-13" {
		t.Errorf("the second's next: %s", statuses(list))
	}
	if list := decode[[]agreements.Occurrence](t, a.do(other.tenant, http.MethodGet,
		next+"&agreement_id="+one.ID.String(), "")); len(list) != 0 {
		t.Errorf("another workspace's agreement's next: %s", statuses(list))
	}
	all := decode[[]agreements.Occurrence](t, a.do(w.tenant, http.MethodGet,
		"/occurrences?from=2027-02-01T00:00:00Z&until=2028-01-01T00:00:00Z", ""))
	if len(all) != 4 {
		t.Errorf("without first, every occurrence: %s", statuses(all))
	}
}

// What an agreement names is checked as it's written: an ID of another type is 422, and a customer, place or
// service that isn't the workspace's (another workspace's included) is 404.
func TestAgreementReferences(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	body := w.quarterly("")
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"a place's ID as the customer's": {strings.Replace(body, `"customer":{"id":"`+w.customer.ID.String(),
			`"customer":{"id":"`+w.place.ID.String(), 1), http.StatusUnprocessableEntity},
		"another workspace's customer": {strings.Replace(body, w.customer.ID.String(), other.customer.ID.String(), 1),
			http.StatusNotFound},
		"another customer's place": {strings.Replace(body, w.customer.ID.String(), w.other.ID.String(), 1),
			http.StatusNotFound},
		"another workspace's service": {strings.Replace(body, w.service.ID.String(), other.service.ID.String(), 1),
			http.StatusNotFound},
		"a product as the service": {strings.Replace(body, w.service.ID.String(), w.product.ID.String(), 1),
			http.StatusNotFound},
	} {
		if rec := a.do(w.tenant, http.MethodPost, "/agreements", c.body); rec.Code != c.code {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, c.code)
		}
	}
	// Moving it to another customer needs one of that customer's places.
	ag := a.create(w.tenant, body)
	if rec := a.do(w.tenant, http.MethodPatch, "/agreements/"+ag.ID.String(), `{"customer":{"id":"`+
		w.other.ID.String()+`"}}`, "If-Match", `"1"`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another customer, no place: %d %s", rec.Code, rec.Body)
	}
}

// Rolls and writes racing each other give each occurrence one job: its ID is reserved once, and sent the same every
// time.
func TestRollingOutConcurrently(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	a.fs.mu.Lock()
	a.fs.down = true // made with no jobs yet: the rolls below race to make them
	a.fs.mu.Unlock()
	ag := a.create(w.tenant, w.quarterly(""))
	a.fs.mu.Lock()
	a.fs.down = false
	a.fs.mu.Unlock()
	ctx := tenancy.WithTenant(context.Background(), w.tenant)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			if i%2 == 0 {
				_, errs[i] = a.svc.Roll(ctx)
			} else {
				errs[i] = a.svc.SyncJobs(ctx, ag.ID.UUID())
			}
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("%d: %v", i, err)
		}
	}
	if a.fs.clash {
		t.Error("an occurrence was sent with two job IDs")
	}
	os := a.occurrences(w.tenant, ag)
	if got := statuses(os); !strings.HasPrefix(got, "2027-01-06 initial open, 2027-01-12 recurring open, ") {
		t.Errorf("occurrences %s", got)
	}
	if len(a.fs.jobs[w.tenant]) != 2 {
		t.Errorf("%d jobs in Field service, want 2", len(a.fs.jobs[w.tenant]))
	}
}

// How each visit went comes back: completed; open again for a make-up when nobody was home, then missed once the
// next occurrence has come; skipped when the customer called it off.
func TestOutcomes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	ag := a.create(w.tenant, w.quarterly(""))
	b := a.create(w.tenant, w.quarterly(""))
	os, bs := a.occurrences(w.tenant, ag), a.occurrences(w.tenant, b)
	a.fs.went(w.tenant, os[0].ID, "not_completed", new("not_home"))
	a.fs.went(w.tenant, os[1].ID, "completed", nil)
	a.fs.went(w.tenant, bs[0].ID, "cancelled", new("customer_declined"))
	ctx := tenancy.WithTenant(context.Background(), w.tenant)

	// The day after the first visit: nobody was home, so it's open again for a make-up.
	a.setClock(time.Date(2027, 1, 7, 14, 0, 0, 0, time.UTC))
	if _, err := a.svc.Roll(ctx); err != nil {
		t.Fatal(err)
	}
	if os = a.occurrences(w.tenant, ag); os[0].Status != "open" || os[0].StatusReason == nil ||
		*os[0].StatusReason != "not_home" {
		t.Errorf("the day after: %s %+v", statuses(os), os[0])
	}
	if bs = a.occurrences(w.tenant, b); bs[0].Status != "skipped" {
		t.Errorf("called off: %s", statuses(bs))
	}

	// The next occurrence has come: the make-up was never made, so it's missed.
	a.setClock(time.Date(2027, 1, 13, 14, 0, 0, 0, time.UTC))
	if _, err := a.svc.Roll(ctx); err != nil {
		t.Fatal(err)
	}
	os = a.occurrences(w.tenant, ag)
	if os[0].Status != "missed" || os[0].StatusReason == nil || *os[0].StatusReason != "not_home" ||
		os[1].Status != "completed" {
		t.Errorf("after the roll: %s %+v", statuses(os), os[0])
	}
	if j := a.fs.job(w.tenant, os[0].ID); j.want != fieldserviceclient.WantWithdrawn {
		t.Errorf("the missed one's job: %+v", j)
	}
}

// A create with the client's ID is idempotent on it; a pause cancels the occurrences to come and their jobs, with
// its reason kept; resuming brings them back and reopens their jobs; cancelling is for good.
func TestPauseResumeCancel(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	id := typeid.AgreementID(uuid.NewV7()).String()
	first := a.create(w.tenant, w.quarterly(id))
	rec := a.do(w.tenant, http.MethodPost, "/agreements", w.quarterly(id))
	again := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || again.ID != first.ID || again.Version != 1 {
		t.Errorf("the same ID again made %+v", again)
	}
	jan := a.occurrences(w.tenant, first)[1]

	path := "/agreements/" + id
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"Away for the winter"}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("pause against a stale version: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"Away for the winter","until":"2027-03-01"}`, "If-Match", `"1"`)
	paused := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || paused.Status != "paused" || *paused.StatusReason != "Away for the winter" ||
		*paused.PausedUntil != "2027-03-01" || paused.Version != 2 {
		t.Fatalf("pause: %d %s", rec.Code, rec.Body)
	}
	if got := statuses(a.occurrences(w.tenant, first)); !strings.Contains(got, "2027-01-12 recurring cancelled") {
		t.Errorf("paused occurrences %s", got)
	}
	if j := a.fs.job(w.tenant, jan.ID); j.status != "cancelled" {
		t.Errorf("January's job, paused: %+v", j)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"again"}`); rec.Code != http.StatusConflict {
		t.Errorf("pause a paused agreement: %d", rec.Code)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"active"}`); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body)
	}
	if got := statuses(a.occurrences(w.tenant, first)); strings.Contains(got, "cancelled") ||
		!strings.Contains(got, "2027-01-12 recurring open") {
		t.Errorf("resumed occurrences %s", got)
	}
	if j := a.fs.job(w.tenant, jan.ID); j.status != "new" {
		t.Errorf("January's job, resumed: %+v", j)
	}
	rec = a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"cancelled","reason":"Moved away"}`)
	if c := decode[agreements.Agreement](t, rec); rec.Code != http.StatusOK || c.Status != "cancelled" {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
	}
	if j := a.fs.job(w.tenant, jan.ID); j.status != "cancelled" {
		t.Errorf("January's job, cancelled: %+v", j)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"active"}`); rec.Code != http.StatusConflict {
		t.Errorf("resume a cancelled agreement: %d", rec.Code)
	}
	hist := decode[[]agreements.HistoryEntry](t, a.do(w.tenant, http.MethodGet, path+"/events", ""))
	var kinds []string
	for _, h := range hist {
		kinds = append(kinds, h.Kind)
	}
	if strings.Join(kinds, ",") != "cancelled,resumed,paused,created" || *hist[2].Reason != "Away for the winter" {
		t.Errorf("history %v", kinds)
	}
}

// A change to the recurrence makes the occurrences again as it now says, withdrawing the jobs of those taken back.
func TestChangingTheRecurrence(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	ag := a.create(w.tenant, w.quarterly(""))
	jan := a.occurrences(w.tenant, ag)[1]
	rec := a.do(w.tenant, http.MethodPatch, "/agreements/"+ag.ID.String(),
		`{"recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=2;BYDAY=1WE","starts":"2027-01-06T09:00:00","zone":"America/New_York"}}`,
		"If-Match", `"1"`)
	if rec.Code != http.StatusOK {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	got := statuses(a.occurrences(w.tenant, ag))
	want := "2027-01-06 initial open, 2027-03-03 recurring upcoming, 2027-05-05 recurring upcoming, " +
		"2027-07-07 recurring upcoming"
	if got != want {
		t.Errorf("occurrences %s, want %s", got, want)
	}
	if j := a.fs.job(w.tenant, jan.ID); !j.gone {
		t.Errorf("January's job, taken back: %+v", j)
	}
}

// The changes feed hands out every change once, tombstones included, and always links where to ask next, an empty
// page meaning caught up. A create replayed with its ID answers the agreement unchanged (200), another body is 409,
// and a record's ETag is its version.
func TestChangesFeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	one := a.create(w.tenant, w.quarterly(""))
	two := a.create(w.tenant, w.quarterly(""))
	rec := a.await(2, func() *httptest.ResponseRecorder { return a.do(w.tenant, http.MethodGet, "/agreements/changes", "") })
	feed := decode[[]agreements.Agreement](t, rec)
	if len(feed) != 2 || feed[0].ID != one.ID || feed[1].ID != two.ID {
		t.Fatalf("feed %+v", feed)
	}
	if rec := a.do(w.tenant, http.MethodDelete, "/agreements/"+two.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	deleted := rec
	rec = a.await(1, func() *httptest.ResponseRecorder { return a.follow(w.tenant, deleted) })
	next := decode[[]agreements.Agreement](t, rec)
	if len(next) != 1 || next[0].ID != two.ID || next[0].DeletedAt == nil {
		t.Fatalf("after the delete %+v", next)
	}
	link := rec.Header().Get("Link")
	rec = a.follow(w.tenant, rec)
	if empty := decode[[]agreements.Agreement](t, rec); len(empty) != 0 || rec.Header().Get("Link") != link {
		t.Errorf("nothing new %+v, link %q, want %q", empty, rec.Header().Get("Link"), link)
	}
	if rec := a.do(w.tenant, http.MethodGet, "/agreements/"+two.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted agreement: %d", rec.Code)
	}
	occ := a.await(8, func() *httptest.ResponseRecorder { return a.do(w.tenant, http.MethodGet, "/occurrences/changes", "") })
	if feed := decode[[]agreements.Occurrence](t, occ); len(feed) < 8 {
		t.Errorf("the occurrences' feed: %d", len(feed))
	}

	if rec := a.do(w.tenant, http.MethodPost, "/agreements", w.quarterly(one.ID.String())); rec.Code != http.StatusOK ||
		rec.Header().Get("ETag") != `"1"` {
		t.Errorf("the same create again: %d, ETag %s, want 200 and 1", rec.Code, rec.Header().Get("ETag"))
	}
	other := strings.Replace(w.quarterly(one.ID.String()), "FREQ=MONTHLY;INTERVAL=3", "FREQ=MONTHLY;INTERVAL=2", 1)
	if rec := a.do(w.tenant, http.MethodPost, "/agreements", other); rec.Code != http.StatusConflict {
		t.Errorf("another create with its ID: %d %s", rec.Code, rec.Body)
	}
}

// await asks get until its page holds at least want items, for up to thirty seconds: a changes feed holds back what's
// newer than the oldest transaction still running, and the tests running beside this one keep some open.
func (a *api) await(want int, get func() *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		rec := get()
		var page []jsontext.Value
		if json.Unmarshal(rec.Body.Bytes(), &page) == nil && len(page) >= want || time.Now().After(deadline) {
			return rec
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// follow asks for the page rec's Link names.
func (a *api) follow(tenant uuid.UUID, rec *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	link := rec.Header().Get("Link")
	target, _, ok := strings.Cut(strings.TrimPrefix(link, "<"), ">")
	prefix := "/workspaces/" + typeid.WorkspaceID(tenant).String()
	if !ok || !strings.HasPrefix(target, prefix) {
		a.t.Fatalf("Link %q: want the next page in the workspace", link)
	}
	return a.do(tenant, http.MethodGet, strings.TrimPrefix(target, prefix), "")
}

// Another workspace's agreements and occurrences are 404, and its lists and feeds never show them.
func TestAnotherWorkspacesAreNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	ag := a.create(w.tenant, w.quarterly(""))
	o := a.occurrences(w.tenant, ag)[0]
	for _, path := range []string{"/agreements/" + ag.ID.String(), "/agreements/" + ag.ID.String() + "/occurrences",
		"/occurrences/" + o.ID.String()} {
		if rec := a.do(other.tenant, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	if rec := a.do(other.tenant, http.MethodPost, "/agreements/"+ag.ID.String()+"/status-changes", `{"status":"paused","reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("pause: %d", rec.Code)
	}
	if list := decode[[]agreements.Agreement](t, a.do(other.tenant, http.MethodGet, "/agreements", "")); len(list) != 0 {
		t.Errorf("list %d", len(list))
	}
	if feed := decode[[]agreements.Occurrence](t, a.do(other.tenant, http.MethodGet, "/occurrences/changes", "")); len(feed) != 0 {
		t.Errorf("feed %d", len(feed))
	}
	period := "/occurrences?from=2027-01-01T00:00:00Z&until=2027-02-01T00:00:00Z"
	if list := decode[[]agreements.Occurrence](t, a.do(other.tenant, http.MethodGet, period, "")); len(list) != 0 {
		t.Errorf("occurrences %d", len(list))
	}
	if list := decode[[]agreements.Occurrence](t, a.do(w.tenant, http.MethodGet, period+"&status=open", "")); len(list) != 2 {
		t.Errorf("the owner's open occurrences %d", len(list))
	}
	// An ID is unique in its workspace: another making one with the same ID makes its own, never reaching the first's.
	if rec := a.do(other.tenant, http.MethodPost, "/agreements", other.quarterly(ag.ID.String())); rec.Code != http.StatusCreated {
		t.Errorf("another's ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodGet, "/agreements/"+ag.ID.String(), ""); rec.Code != http.StatusOK ||
		decode[agreements.Agreement](t, rec).Version != ag.Version {
		t.Errorf("the first workspace's, after another made one with its ID: %d %s", rec.Code, rec.Body)
	}
}

// Another service makes an agreement through the client, in the workspace it names: as the public create makes one,
// its ID sent again the same agreement, and in that workspace alone.
func TestCreationsThroughTheClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	client := agreementsclient.New(rpc.InProcess("agreements", a.svc.Internal(), servicetoken.Ephemeral()))
	w, other := a.world(), a.world()
	tenant := w.tenant
	id := typeid.AgreementID(uuid.NewV7())
	in := agreementsclient.Creation{Workspace: typeid.WorkspaceID(tenant), Agreement: agreementsclient.NewAgreement{
		ID: id, Customer: agreementsclient.Customer{ID: w.customer.ID}, PlaceID: w.place.ID,
		Service: agreementsclient.Service{ID: w.service.ID, DurationSeconds: 3600},
		Recurrence: recurrence.Rule{Rule: "FREQ=MONTHLY;INTERVAL=3", Starts: "2027-02-01T09:00:00",
			Zone: "America/New_York", Exclusions: []string{}, Additions: []string{}},
		Initial: &agreementsclient.Initial{
			At:    agreementsclient.LocalTime{Local: "2027-01-12T09:00:00", Zone: "America/New_York"},
			Price: agreementsclient.Amount{Amount: 8900, Currency: "USD"}},
		Price: agreementsclient.Price{Amount: 12900, Currency: "USD", Per: "visit"},
		Notes: "From quote Q-0001."}}
	ctx := context.Background()
	made, err := client.Create(ctx, in)
	if err != nil || made.ID != id {
		t.Fatalf("made %v: %v", made.ID, err)
	}
	if again, err := client.Create(ctx, in); err != nil || again.ID != id {
		t.Errorf("made again: %v %v", again.ID, err)
	}
	rec := a.do(tenant, http.MethodGet, "/agreements/"+id.String(), "")
	ag := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || ag.Notes != "From quote Q-0001." {
		t.Errorf("read back: %d %s", rec.Code, rec.Body)
	}
	if got := len(a.occurrences(tenant, ag)); got < 2 {
		t.Errorf("%d occurrences made, want the initial and the recurring", got)
	}
	if rec := a.do(other.tenant, http.MethodGet, "/agreements/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("from another workspace: %d", rec.Code)
	}
	changed := in
	changed.Agreement.Price.Amount = 1
	if _, err := client.Create(ctx, changed); !errors.Is(err, agreementsclient.ErrTaken) {
		t.Errorf("its ID for another agreement: %v", err)
	}
	invalid := in
	invalid.Agreement.ID = typeid.AgreementID(uuid.NewV7())
	invalid.Agreement.Recurrence.Zone = "Nowhere/Else"
	if _, err := client.Create(ctx, invalid); !errors.Is(err, agreementsclient.ErrInvalid) {
		t.Errorf("an agreement that can't be: %v", err)
	}
}
