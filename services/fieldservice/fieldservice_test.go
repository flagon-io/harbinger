package fieldservice_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/fieldservice"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// The services a job reads and books through stand in here, answering as their clients do: a service never imports
// another, its tests included. Each keeps every workspace apart, as the real ones do by row-level security.

type customers struct {
	mu     sync.Mutex
	people map[uuid.UUID]map[uuid.UUID]customersclient.Customer
	places map[uuid.UUID]map[uuid.UUID]customersclient.Place
}

func (c *customers) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer, error) {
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

// IDs answers no filter: these tests' jobs don't filter by their customer's fields.
func (c *customers) IDs(context.Context, filter.IDsQuery) ([]uuid.UUID, error) {
	return nil, filter.ErrUnreachable
}

func (c *customers) Places(_ context.Context, ws uuid.UUID, ids, _ []uuid.UUID) ([]customersclient.Place, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []customersclient.Place{}
	for _, id := range ids {
		if p, ok := c.places[ws][id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// add gives the workspace a customer with one place, and answers both.
func (c *customers) add(ws uuid.UUID, name, street string) (customersclient.Customer, customersclient.Place) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cu := customersclient.Customer{ID: typeid.CustomerID(uuid.NewV7()), Kind: "person", Name: name, Currency: "USD"}
	p := customersclient.Place{ID: typeid.PlaceID(uuid.NewV7()), Customer: cu.ID, Label: "Home",
		Address: customersclient.Address{Country: "US", Lines: []string{street}, Locality: "Wilmington", Region: "DE",
			PostalCode: "19801"}}
	if c.people[ws] == nil {
		c.people[ws], c.places[ws] = map[uuid.UUID]customersclient.Customer{}, map[uuid.UUID]customersclient.Place{}
	}
	c.people[ws][cu.ID.UUID()], c.places[ws][p.ID.UUID()] = cu, p
	return cu, p
}

type catalog struct {
	mu    sync.Mutex
	items map[uuid.UUID]map[typeid.ItemID]catalogclient.Item
}

func (c *catalog) Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error) {
	ws, _ := tenancy.FromContext(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[typeid.ItemID]catalogclient.Item{}
	for _, id := range ids {
		if it, ok := c.items[ws][id]; ok {
			out[id] = it
		}
	}
	return out, nil
}

func (c *catalog) add(ws uuid.UUID, kind, name, price, per string, duration *int64) catalogclient.Item {
	c.mu.Lock()
	defer c.mu.Unlock()
	it := catalogclient.Item{ID: typeid.ItemID(uuid.NewV7()), Kind: kind, Name: name,
		UnitPrice: money.Rate{Amount: price, Currency: "USD", Per: per}, TaxBehavior: "exclusive", TaxCode: "general",
		Duration: duration, Active: true}
	if c.items[ws] == nil {
		c.items[ws] = map[typeid.ItemID]catalogclient.Item{}
	}
	c.items[ws][it.ID] = it
	return it
}

type booking struct {
	schedulingclient.Booking
	cancelled bool
}

type scheduling struct {
	mu        sync.Mutex
	resources map[uuid.UUID]map[typeid.ResourceID]schedulingclient.Resource
	bookings  map[uuid.UUID]map[typeid.BookingID]*booking
}

func (s *scheduling) span(start localtime.Time, duration int64) (from, to time.Time, end localtime.Time) {
	from, _ = start.Instant()
	to = from.Add(time.Duration(duration) * time.Second)
	loc, _ := localtime.Location(start.Zone)
	return from, to, localtime.At(to, loc)
}

func (s *scheduling) free(ws uuid.UUID, self typeid.BookingID, resource typeid.ResourceID, from, to time.Time) bool {
	for id, b := range s.bookings[ws] {
		if id != self && !b.cancelled && b.ResourceID == resource && b.Start.Before(to) && from.Before(b.End) {
			return false
		}
	}
	return true
}

func (s *scheduling) Book(ctx context.Context, in schedulingclient.Book) (schedulingclient.Booking, error) {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.resources[ws][in.ResourceID]; !ok {
		return schedulingclient.Booking{}, schedulingclient.ErrInvalid
	}
	if b, ok := s.bookings[ws][in.ID]; ok {
		if b.cancelled {
			return schedulingclient.Booking{}, schedulingclient.ErrBooked // its ID is taken, as the service answers
		}
		return b.Booking, nil
	}
	from, to, end := s.span(in.StartAt, in.Duration)
	if !s.free(ws, in.ID, in.ResourceID, from, to) {
		return schedulingclient.Booking{}, schedulingclient.ErrBooked
	}
	if s.bookings[ws] == nil {
		s.bookings[ws] = map[typeid.BookingID]*booking{}
	}
	b := &booking{}
	b.Booking = schedulingclient.Booking{ID: in.ID, ResourceID: in.ResourceID, StartAt: in.StartAt,
		EndAt: end, Start: from, End: to, Title: in.Title, Subject: in.Subject, Version: 1}
	s.bookings[ws][in.ID] = b
	return b.Booking, nil
}

func (s *scheduling) Move(ctx context.Context, in schedulingclient.Move) (schedulingclient.Booking, error) {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[ws][in.ID]
	if !ok || b.cancelled {
		return schedulingclient.Booking{}, schedulingclient.ErrNotFound
	}
	from, to, end := s.span(*in.StartAt, *in.Duration)
	if !s.free(ws, in.ID, *in.ResourceID, from, to) {
		return schedulingclient.Booking{}, schedulingclient.ErrBooked
	}
	b.ResourceID, b.StartAt, b.EndAt, b.Start, b.End = *in.ResourceID, *in.StartAt, end, from, to
	b.Version++
	return b.Booking, nil
}

func (s *scheduling) Cancel(ctx context.Context, id typeid.BookingID) error {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.bookings[ws][id]; ok {
		b.cancelled = true
	}
	return nil
}

func (s *scheduling) Bookings(ctx context.Context, ids []typeid.BookingID) (map[typeid.BookingID]schedulingclient.Booking, error) {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[typeid.BookingID]schedulingclient.Booking{}
	for _, id := range ids {
		if b, ok := s.bookings[ws][id]; ok && !b.cancelled {
			out[id] = b.Booking
		}
	}
	return out, nil
}

func (s *scheduling) Resources(ctx context.Context, ids []typeid.ResourceID) (map[typeid.ResourceID]schedulingclient.Resource, error) {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[typeid.ResourceID]schedulingclient.Resource{}
	for _, id := range ids {
		if r, ok := s.resources[ws][id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

func (s *scheduling) SubjectBookings(ctx context.Context, object string, from, until time.Time) ([]schedulingclient.Booking, error) {
	ws, _ := tenancy.FromContext(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []schedulingclient.Booking{}
	for _, b := range s.bookings[ws] {
		if !b.cancelled && b.Subject != nil && b.Subject.Object == object && !b.Start.Before(from) && b.Start.Before(until) {
			out = append(out, b.Booking)
		}
	}
	return out, nil
}

func (s *scheduling) technician(ws uuid.UUID, name string) typeid.ResourceID {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := typeid.ResourceID(uuid.NewV7())
	if s.resources[ws] == nil {
		s.resources[ws] = map[typeid.ResourceID]schedulingclient.Resource{}
	}
	s.resources[ws][id] = schedulingclient.Resource{ID: id, Name: name, Zone: "America/New_York", Active: true}
	return id
}

func (s *scheduling) live(ws uuid.UUID, id typeid.BookingID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[ws][id]
	return ok && !b.cancelled
}

type api struct {
	t        *testing.T
	mux      *http.ServeMux
	client   *fieldserviceclient.Client
	people   *customers
	items    *catalog
	schedule *scheduling
	svc      *fieldservice.Service
	pool     *pgxpool.Pool
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, append(fieldservice.New(nil).Components(),
		migrate.Source{Schema: fieldservice.Name, FS: fieldservice.New(nil).Migrations()})...)
	a := &api{t: t, mux: http.NewServeMux(),
		people: &customers{people: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{},
			places: map[uuid.UUID]map[uuid.UUID]customersclient.Place{}},
		items: &catalog{items: map[uuid.UUID]map[typeid.ItemID]catalogclient.Item{}},
		schedule: &scheduling{resources: map[uuid.UUID]map[typeid.ResourceID]schedulingclient.Resource{},
			bookings: map[uuid.UUID]map[typeid.BookingID]*booking{}}}
	s := fieldservice.New(pool).Using(a.people, a.items, a.schedule)
	a.svc = s
	a.pool = pool
	s.Register(httpapi.New(a.mux, "", config.Sites{}))
	a.client = fieldserviceclient.New(rpc.InProcess("fieldservice", s.Internal(), servicetoken.Ephemeral()))
	return a
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(tenant).String()+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (a *api) job(tenant uuid.UUID, body string) fieldservice.Job {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/jobs", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /jobs: %d %s", rec.Code, rec.Body)
	}
	return decode[fieldservice.Job](a.t, rec)
}

func visit(resource typeid.ResourceID, local string) string {
	return `{"resource_id":"` + resource.String() + `","start_at":{"local":"` + local + `","zone":"America/New_York"}}`
}

// world is one workspace's customer, place, items and technicians.
type world struct {
	tenant          uuid.UUID
	customer        customersclient.Customer
	place           customersclient.Place
	tuneUp, filter  catalogclient.Item
	morgan, priya   typeid.ResourceID
	otherCustomer   customersclient.Customer
	otherPlace      customersclient.Place
	jobBodyForLines string
}

func (a *api) world() world {
	w := world{tenant: databasetest.NewTenant()}
	w.customer, w.place = a.people.add(w.tenant, "Avery Example", "1 Example Way")
	w.otherCustomer, w.otherPlace = a.people.add(w.tenant, "Blake Example", "2 Example Way")
	ninety := int64(5400)
	w.tuneUp = a.items.add(w.tenant, "service", "Seasonal tune-up", "12500", "each", &ninety)
	w.filter = a.items.add(w.tenant, "product", "Air filter", "1999", "each", nil)
	w.morgan = a.schedule.technician(w.tenant, "Morgan Hale")
	w.priya = a.schedule.technician(w.tenant, "Priya Nair")
	w.jobBodyForLines = `"customer_id":"` + w.customer.ID.String() + `","place_id":"` + w.place.ID.String() +
		`","lines":[{"item_id":"` + w.tuneUp.ID.String() + `"},{"item_id":"` + w.filter.ID.String() + `","quantity":"2"}]`
	return w
}

func TestJobs(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()

	// Priced from the catalog, with the customer's name and the place's address copied on.
	job := a.job(w.tenant, `{"summary":"Spring tune-up",`+w.jobBodyForLines+`}`)
	if job.Status != "new" || job.Customer.Name != "Avery Example" || job.Place.Address.Lines[0] != "1 Example Way" ||
		len(job.Lines) != 2 || job.Lines[1].Amount.Amount != 3998 || job.Lines[1].Quantity.Value != "2" ||
		len(job.Totals) != 1 || job.Totals[0].Amount != 16498 || job.Technician != nil || job.Visit != nil ||
		job.Version != 1 {
		t.Fatalf("the job: %+v", job)
	}
	// A place that isn't the customer's, and an item the catalog doesn't have, are 422.
	if rec := a.do(w.tenant, http.MethodPost, "/jobs", `{"summary":"x","customer_id":"`+w.customer.ID.String()+
		`","place_id":"`+w.otherPlace.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another customer's place: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, "/jobs/"+job.ID.String()+"/lines", `{"item_id":"`+
		typeid.ItemID(uuid.NewV7()).String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an item not in the catalog: %d %s", rec.Code, rec.Body)
	}

	// Scheduled on Morgan's Tuesday at 2pm, for the tune-up's 90 minutes.
	path := "/jobs/" + job.ID.String()
	rec := a.do(w.tenant, http.MethodPut, path+"/visit", visit(w.morgan, "2027-01-05T14:00:00"), "If-Match", `"1"`)
	job = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || job.Status != "scheduled" || job.Technician == nil ||
		job.Technician.Name != "Morgan Hale" || job.Visit == nil || job.Visit.EndAt.Local != "2027-01-05T15:30:00" ||
		job.Visit.Start.Format(time.RFC3339) != "2027-01-05T19:00:00Z" {
		t.Fatalf("scheduled: %d %s", rec.Code, rec.Body)
	}
	tuesday := *job.Visit.BookingID

	// Another job on Morgan's Tuesday at 3pm is 409, and stays new; with Priya it's booked.
	second := a.job(w.tenant, `{"summary":"Filter swap","customer_id":"`+w.otherCustomer.ID.String()+
		`","place_id":"`+w.otherPlace.ID.String()+`"}`)
	if rec := a.do(w.tenant, http.MethodPut, "/jobs/"+second.ID.String()+"/visit", visit(w.morgan, "2027-01-05T15:00:00")); rec.Code != http.StatusConflict {
		t.Errorf("a double booking: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPut, "/jobs/"+second.ID.String()+"/visit", visit(w.priya, "2027-01-05T15:00:00"))
	second = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || second.Visit == nil || second.Visit.EndAt.Local != "2027-01-05T16:00:00" {
		t.Errorf("an hour with Priya, with no services' times to go on: %d %s", rec.Code, rec.Body)
	}

	// Moving Tuesday's 2pm job to Thursday keeps its booking, and frees Tuesday.
	rec = a.do(w.tenant, http.MethodPut, path+"/visit", visit(w.morgan, "2027-01-07T14:00:00"))
	job = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || job.Visit == nil || job.Visit.BookingID == nil || *job.Visit.BookingID != tuesday ||
		job.Visit.StartAt.Local != "2027-01-07T14:00:00" {
		t.Fatalf("moved: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPut, "/jobs/"+second.ID.String()+"/visit", visit(w.morgan, "2027-01-05T14:00:00"))
	second = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || second.Visit == nil || second.Technician.Name != "Morgan Hale" {
		t.Fatalf("Tuesday's 2pm, freed: %d %s", rec.Code, rec.Body)
	}
	secondVisit := *second.Visit.BookingID

	// The status, through the day; the device's time is kept, a jump isn't allowed, and a done job is closed.
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"done"}`); rec.Code != http.StatusConflict {
		t.Errorf("scheduled to done: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"in_progress"}`,
		"Harbinger-Recorded-At", "2027-01-07T19:02:00Z")
	if rec.Code != http.StatusOK || decode[fieldservice.Job](t, rec).Status != "in_progress" {
		t.Errorf("started: %d %s", rec.Code, rec.Body)
	}
	// The same change again, as a device replaying its queue, changes nothing.
	again := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"in_progress"}`)
	if again.Code != http.StatusOK || decode[fieldservice.Job](t, again).Version != decode[fieldservice.Job](t, rec).Version {
		t.Errorf("started again: %d %s", again.Code, again.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"in_progress"}`, "Harbinger-Recorded-At", "yesterday"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a recorded time that isn't one: %d", rec.Code)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"done"}`); rec.Code != http.StatusOK {
		t.Errorf("done: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/lines", `{"item_id":"`+w.filter.ID.String()+`"}`); rec.Code != http.StatusConflict {
		t.Errorf("a line on a done job: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, path+"/status-changes", `{"status":"cancelled"}`); rec.Code != http.StatusConflict {
		t.Errorf("cancelling a done job: %d %s", rec.Code, rec.Body)
	}

	// Cancelling frees the technician's time; reopening makes it new again, with no visit.
	rec = a.do(w.tenant, http.MethodPost, "/jobs/"+second.ID.String()+"/status-changes", `{"status":"cancelled"}`)
	second = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || second.Status != "cancelled" || second.Visit == nil ||
		second.Visit.Status != "cancelled" || second.Visit.StatusReason == nil || *second.Visit.StatusReason != "customer_asked" ||
		second.Technician != nil || a.schedule.live(w.tenant, secondVisit) {
		t.Errorf("cancelled: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(w.tenant, http.MethodPost, "/jobs/"+second.ID.String()+"/status-changes", `{"status":"new"}`)
	if rec.Code != http.StatusOK || decode[fieldservice.Job](t, rec).Status != "new" {
		t.Errorf("reopened: %d %s", rec.Code, rec.Body)
	}
	// Scheduled again, it books a new visit: the cancelled one's ID isn't reused.
	rec = a.do(w.tenant, http.MethodPut, "/jobs/"+second.ID.String()+"/visit", visit(w.priya, "2027-01-08T09:00:00"))
	second = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || second.Status != "scheduled" || second.Visit == nil ||
		second.Visit.Status != "scheduled" || len(second.Visits) != 2 || second.Visits[0].Status != "cancelled" {
		t.Fatalf("rescheduled: %d %s", rec.Code, rec.Body)
	}
	// Unscheduled: the visit's cancelled, and it's new.
	booked := *second.Visit.BookingID
	if rec := a.do(w.tenant, http.MethodDelete, "/jobs/"+second.ID.String()+"/visit", ""); rec.Code != http.StatusNoContent {
		t.Errorf("unscheduled: %d %s", rec.Code, rec.Body)
	}
	second = decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs/"+second.ID.String(), ""))
	if second.Status != "new" || second.Visit == nil || second.Visit.Technician != nil || second.Visit.BookingID != nil ||
		second.Technician != nil || a.schedule.live(w.tenant, booked) {
		t.Errorf("after unscheduling: %+v", second)
	}

	// Lines: a quantity changed, one removed, each a new version.
	line := second.Lines
	rec = a.do(w.tenant, http.MethodPost, "/jobs/"+second.ID.String()+"/lines", `{"item_id":"`+w.filter.ID.String()+`","quantity":"3"}`)
	second = decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || len(second.Lines) != len(line)+1 || second.Totals[0].Amount != 5997 {
		t.Fatalf("a line added: %d %s", rec.Code, rec.Body)
	}
	lp := "/jobs/" + second.ID.String() + "/lines/" + second.Lines[0].ID.String()
	rec = a.do(w.tenant, http.MethodPatch, lp, `{"quantity":"1"}`, "If-Match", httpapi.VersionTag(second.Version))
	if rec.Code != http.StatusOK || decode[fieldservice.Job](t, rec).Totals[0].Amount != 1999 {
		t.Errorf("a quantity changed: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodDelete, lp, "", "If-Match", httpapi.VersionTag(second.Version)); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale removal: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodDelete, lp, ""); rec.Code != http.StatusNoContent {
		t.Errorf("a line removed: %d %s", rec.Code, rec.Body)
	}

	// Lists: by status, by technician, by IDs.
	done := decode[[]fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs?status=done", ""))
	if len(done) != 1 || done[0].ID != job.ID {
		t.Errorf("done jobs: %+v", done)
	}
	morgans := decode[[]fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs?technician="+w.morgan.String(), ""))
	if len(morgans) != 1 || morgans[0].ID != job.ID {
		t.Errorf("Morgan's jobs: %+v", morgans)
	}
	both := decode[[]fieldservice.Job](t, a.do(w.tenant, http.MethodGet, "/jobs?id="+job.ID.String()+","+second.ID.String(), ""))
	if len(both) != 2 {
		t.Errorf("by ID: %+v", both)
	}

	// Invoicing's seam: a done job's lines, through the client.
	found, err := a.client.Jobs(tenancy.WithTenant(t.Context(), w.tenant), []typeid.JobID{job.ID})
	if err != nil || found[job.ID].Status != "done" || len(found[job.ID].Lines) != 2 || found[job.ID].Lines[0].Amount.Amount != 12500 {
		t.Errorf("the client: %+v %v", found, err)
	}

	// Deleted: gone, its visit cancelled, and a tombstone in the feed.
	if rec := a.do(w.tenant, http.MethodDelete, "/jobs/"+second.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodGet, "/jobs/"+second.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted job: %d", rec.Code)
	}
	var feed []fieldservice.JobChange
	for range 50 {
		feed = decode[[]fieldservice.JobChange](t, a.do(w.tenant, http.MethodGet, "/jobs/changes", ""))
		if len(feed) == 2 && feed[1].DeletedAt != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(feed) != 2 || feed[0].ID != job.ID || feed[1].ID != second.ID || feed[1].DeletedAt == nil {
		t.Errorf("the feed: %+v", feed)
	}
}

// A job made with its ID offline: the same create again is 200, another is 409, a UUIDv4 is 422; and another
// workspace's job is 404 everywhere, while its ID is free to use in this one.
func TestJobsOfflineAndApart(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()

	id := typeid.JobID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","summary":"Spring tune-up",` + w.jobBodyForLines + `}`
	first := a.job(w.tenant, body)
	if rec := a.do(w.tenant, http.MethodPost, "/jobs", body); rec.Code != http.StatusOK || decode[fieldservice.Job](t, rec).ID != first.ID {
		t.Errorf("the same create again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, "/jobs", strings.Replace(body, "Spring", "Autumn", 1)); rec.Code != http.StatusConflict {
		t.Errorf("another create with its ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPost, "/jobs", `{"id":"`+typeid.JobID(uuid.NewV4()).String()+`","summary":"x",`+
		w.jobBodyForLines+`}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a UUIDv4 ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(w.tenant, http.MethodPatch, "/jobs/"+id.String(), `{"summary":"x"}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale change: %d %s", rec.Code, rec.Body)
	}
	rec := a.do(w.tenant, http.MethodPatch, "/jobs/"+id.String(), `{"place_id":"`+w.otherPlace.ID.String()+`","notes":"Side door."}`,
		"If-Match", `"1"`)
	moved := decode[fieldservice.Job](t, rec)
	if rec.Code != http.StatusOK || moved.Customer.Name != "Blake Example" || moved.Notes != "Side door." || moved.Version != 2 {
		t.Errorf("moved to another customer's place: %d %s", rec.Code, rec.Body)
	}

	// The other workspace: everything about this job is 404, and its own job may take the same ID.
	path := "/jobs/" + id.String()
	for _, req := range [][3]string{{http.MethodGet, path, ""}, {http.MethodPatch, path, `{"summary":"x"}`},
		{http.MethodPut, path + "/visit", visit(other.morgan, "2027-01-05T09:00:00")},
		{http.MethodPost, path + "/status-changes", `{"status":"in_progress"}`},
		{http.MethodPost, path + "/lines", `{"item_id":"` + other.filter.ID.String() + `"}`}} {
		if rec := a.do(other.tenant, req[0], req[1], req[2]); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s in another workspace: %d %s", req[0], req[1], rec.Code, rec.Body)
		}
	}
	if list := decode[[]fieldservice.Job](t, a.do(other.tenant, http.MethodGet, "/jobs", "")); len(list) != 0 {
		t.Errorf("another workspace's list: %+v", list)
	}
	theirs := a.job(other.tenant, `{"id":"`+id.String()+`","summary":"Theirs",`+other.jobBodyForLines+`}`)
	if theirs.ID != id || theirs.Customer.ID != other.customer.ID {
		t.Errorf("the same ID in another workspace: %+v", theirs)
	}
	if mine := decode[fieldservice.Job](t, a.do(w.tenant, http.MethodGet, path, "")); mine.Summary != "Spring tune-up" {
		t.Errorf("the first workspace's job after: %+v", mine)
	}
	// Its customer's place, named in this workspace, isn't one.
	if rec := a.do(w.tenant, http.MethodPost, "/jobs", `{"summary":"x","customer_id":"`+other.customer.ID.String()+
		`","place_id":"`+other.place.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another workspace's place: %d %s", rec.Code, rec.Body)
	}
}

// The demo's jobs seed, again and again: made once, put back by a reset, each with its lines, priced.
func TestSeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	jobs := func() []seed.Job { return seed.DemoJobs(time.Date(2027, 1, 6, 15, 0, 0, 0, time.UTC)) }
	sd := a.svc.Seeder(seed.Demo, seed.DemoResources, jobs)
	for _, mode := range []seed.Mode{seed.Missing, seed.Missing, seed.Reset} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	// A job seeded before jobs were seeded with their points is given its place's by seed.Missing, which otherwise
	// leaves it as it is.
	first := jobs()[0]
	su, err := pgx.Connect(t.Context(), databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = su.Close(context.Background()) }()
	if _, err := su.Exec(t.Context(), `UPDATE fieldservice.work_jobs SET longitude = NULL, latitude = NULL
		WHERE id = $1`, first.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	if err := sd.Seed(t.Context(), seed.Missing, nil); err != nil {
		t.Fatalf("seeding again: %v", err)
	}
	ws := seed.Demo.ID.UUID()
	var all []fieldservice.Job
	for path := "/jobs?limit=100"; ; {
		rec := a.do(ws, http.MethodGet, path, "")
		all = append(all, decode[[]fieldservice.Job](t, rec)...)
		link := rec.Header().Get("Link")
		if link == "" {
			break
		}
		path = strings.TrimPrefix(link[1:strings.Index(link, ">")], "/workspaces/"+seed.Demo.ID.String())
	}
	// The Demo workspace is shared with the other packages' tests, whose seeds (a quote's sold job among them) add
	// jobs beside these: only this seed's are counted, by their fixed IDs.
	mine := map[typeid.JobID]bool{}
	for _, j := range jobs() {
		mine[j.ID] = true
	}
	points := map[typeid.JobID]seed.Point{}
	for _, j := range jobs() {
		points[j.ID] = j.Customer.Place.Point
	}
	statuses, seen := map[string]int{}, 0
	for _, j := range all {
		if !mine[j.ID] {
			continue
		}
		seen++
		if want := points[j.ID]; j.Point == nil || j.Point.Longitude != want.Longitude ||
			j.Point.Latitude != want.Latitude {
			t.Errorf("seeded job %s at %+v, not its place's point %+v: no route could take it", j.ID, j.Point, want)
		}
		statuses[j.Status]++
		if len(j.Lines) == 0 || len(j.Totals) != 1 || j.Totals[0].Amount == 0 {
			t.Errorf("a seeded job without its lines priced: %+v", j)
		}
	}
	if seen != len(jobs()) || statuses["new"] != 6 || statuses["done"] == 0 || statuses["scheduled"] == 0 {
		t.Errorf("seeded %d jobs, by status %v", len(all), statuses)
	}
}

// Another service makes a job through the client, for work it sold, in the workspace it names: each line at the price
// it was sold at, not the catalog's now; the same ID again is the same job, and the workspace's alone.
func TestJobCreationsThroughTheClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	id := typeid.JobID(uuid.NewV7())
	in := fieldserviceclient.JobCreation{Workspace: typeid.WorkspaceID(w.tenant), ID: id,
		Summary: "New unit installation", Notes: "From quote Q-0001.", CustomerID: w.customer.ID,
		PlaceID: w.place.ID, Lines: []fieldserviceclient.SoldLine{{ID: typeid.JobLineID(uuid.NewV7()),
			ItemID: w.tuneUp.ID, Name: "Seasonal tune-up", Kind: "service",
			Quantity:  money.Quantity{Value: "2", Unit: "each"},
			UnitPrice: money.Rate{Amount: "9900", Currency: "USD", Per: "each"}, TaxBehavior: "exclusive",
			TaxCode: "general"}}}
	ctx := context.Background()
	job, err := a.client.Create(ctx, in)
	if err != nil || job.ID != id || len(job.Lines) != 1 || job.Lines[0].Amount.Amount != 19800 ||
		job.CustomerID != w.customer.ID || job.Status != "new" {
		t.Fatalf("made %+v: %v", job, err)
	}
	if again, err := a.client.Create(ctx, in); err != nil || again.ID != id || again.Version != job.Version {
		t.Errorf("made again: %+v %v", again, err)
	}
	rec := a.do(w.tenant, http.MethodGet, "/jobs/"+id.String(), "")
	if got := decode[fieldservice.Job](t, rec); rec.Code != http.StatusOK || got.Customer.Name != "Avery Example" ||
		got.Totals[0].Amount != 19800 {
		t.Errorf("read back: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other.tenant, http.MethodGet, "/jobs/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("from another workspace: %d", rec.Code)
	}
	changed := in
	changed.Summary = "Something else"
	if _, err := a.client.Create(ctx, changed); !errors.Is(err, fieldserviceclient.ErrTaken) {
		t.Errorf("its ID for another job: %v", err)
	}
	// Another workspace's place is no place here.
	elsewhere := in
	elsewhere.ID, elsewhere.CustomerID, elsewhere.PlaceID = typeid.JobID(uuid.NewV7()), other.customer.ID,
		other.place.ID
	if _, err := a.client.Create(ctx, elsewhere); !errors.Is(err, fieldserviceclient.ErrInvalid) {
		t.Errorf("another workspace's place: %v", err)
	}
}
