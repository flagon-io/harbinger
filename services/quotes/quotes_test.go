package quotes_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/geoip/geoiptest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/quotes"
)

// The services a quote reads and makes things in stand in here, answering as their clients do: a service never
// imports another, its tests included. Each keeps every workspace apart, as the real ones do by row-level security.
type others struct {
	mu         sync.Mutex
	customers  map[uuid.UUID]map[uuid.UUID]customersclient.Customer
	places     map[uuid.UUID]map[uuid.UUID]customersclient.Place
	contacts   map[uuid.UUID]map[uuid.UUID]contactsclient.Contact
	items      map[uuid.UUID]map[typeid.ItemID]catalogclient.Item
	agreements map[uuid.UUID]map[typeid.AgreementID]agreementsclient.NewAgreement
	jobs       map[uuid.UUID]map[typeid.JobID]fieldserviceclient.JobCreation
	installed  map[uuid.UUID][]string
}

func (o *others) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
	error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := map[uuid.UUID]customersclient.Customer{}
	for _, id := range ids {
		if c, ok := o.customers[ws][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (o *others) Places(_ context.Context, ws uuid.UUID, ids, _ []uuid.UUID) ([]customersclient.Place, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := []customersclient.Place{}
	for _, id := range ids {
		if p, ok := o.places[ws][id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

type contactLookup struct{ o *others }

func (c contactLookup) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact,
	error) {
	c.o.mu.Lock()
	defer c.o.mu.Unlock()
	out := map[uuid.UUID]contactsclient.Contact{}
	for _, id := range ids {
		if k, ok := c.o.contacts[ws][id]; ok {
			out[id] = k
		}
	}
	return out, nil
}

func (o *others) Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error) {
	ws, _ := tenancy.FromContext(ctx)
	o.mu.Lock()
	defer o.mu.Unlock()
	out := map[typeid.ItemID]catalogclient.Item{}
	for _, id := range ids {
		if it, ok := o.items[ws][id]; ok {
			out[id] = it
		}
	}
	return out, nil
}

type agreementMaker struct{ o *others }

func (a agreementMaker) Create(_ context.Context, in agreementsclient.Creation) (agreementsclient.Made, error) {
	a.o.mu.Lock()
	defer a.o.mu.Unlock()
	ws := in.Workspace.UUID()
	if a.o.agreements[ws] == nil {
		a.o.agreements[ws] = map[typeid.AgreementID]agreementsclient.NewAgreement{}
	}
	a.o.agreements[ws][in.Agreement.ID] = in.Agreement
	return agreementsclient.Made{ID: in.Agreement.ID}, nil
}

type jobMaker struct{ o *others }

func (j jobMaker) Create(_ context.Context, in fieldserviceclient.JobCreation) (fieldserviceclient.Job, error) {
	j.o.mu.Lock()
	defer j.o.mu.Unlock()
	ws := in.Workspace.UUID()
	if j.o.jobs[ws] == nil {
		j.o.jobs[ws] = map[typeid.JobID]fieldserviceclient.JobCreation{}
	}
	j.o.jobs[ws][in.ID] = in
	return fieldserviceclient.Job{ID: in.ID, Summary: in.Summary, Status: "new"}, nil
}

func (o *others) Installed(_ context.Context, ws uuid.UUID, app string) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Contains(o.installed[ws], app), nil
}

func (o *others) WorkspaceName(_ context.Context, _ uuid.UUID) (name, slug string, err error) {
	return "Example Home Services", "example", nil
}

type api struct {
	t       *testing.T
	mux     *http.ServeMux
	svc     *quotes.Service
	pool    *pgxpool.Pool
	docs    *madeDocuments
	tenants []uuid.UUID
	others  *others
	mu      sync.Mutex
	now     time.Time
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := quotes.New(nil)
	pool := databasetest.Open(t, append(svc.Components(), migrate.Source{Schema: svc.Name(),
		FS: svc.Migrations()})...)
	o := &others{customers: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{},
		places:     map[uuid.UUID]map[uuid.UUID]customersclient.Place{},
		contacts:   map[uuid.UUID]map[uuid.UUID]contactsclient.Contact{},
		items:      map[uuid.UUID]map[typeid.ItemID]catalogclient.Item{},
		agreements: map[uuid.UUID]map[typeid.AgreementID]agreementsclient.NewAgreement{},
		jobs:       map[uuid.UUID]map[typeid.JobID]fieldserviceclient.JobCreation{},
		installed:  map[uuid.UUID][]string{}}
	a := &api{t: t, mux: http.NewServeMux(), others: o, now: time.Now(), pool: pool, docs: newMadeDocuments()}
	a.svc = quotes.New(pool).Using(o, contactLookup{o}, o, agreementMaker{o}, jobMaker{o}, o, o).
		WithSites(config.Sites{App: "https://app.example.test"}).WithClock(a.clock).WithDocuments(a.docs).
		WithLocator(locator(t))
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

// locator is a GeoIP database placing the address every request comes from (203.0.113.7).
func locator(t *testing.T) *geoip.Database {
	t.Helper()
	d, err := geoip.Open(geoiptest.Write(t, map[netip.Prefix]geoiptest.Place{
		netip.MustParsePrefix("203.0.113.0/24"): {Country: "US", Region: "California", City: "San Francisco"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func (a *api) clock() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.now
}

func (a *api) later(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.now = a.now.Add(d)
}

// request runs a request: in a workspace when tenant isn't zero, as the edge would put it there, or as anyone.
func (a *api) request(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	if tenant != (uuid.UUID{}) {
		path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	ctx := auth.WithClientIP(req.Context(), netip.MustParseAddr("203.0.113.7"))
	if tenant != (uuid.UUID{}) {
		ctx = tenancy.WithTenant(ctx, tenant)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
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

// world is one workspace with Quotes, its customer at their home, a contact who isn't one yet, and its catalog.
type world struct {
	tenant              uuid.UUID
	customer            customersclient.Customer
	place               customersclient.Place
	contact             contactsclient.Contact
	visit, filter, unit catalogclient.Item
}

func (a *api) world(apps ...string) world {
	o := a.others
	o.mu.Lock()
	defer o.mu.Unlock()
	w := world{tenant: databasetest.NewTenant()}
	// The runner claims only this test's workspaces' jobs: other tests' share the database.
	a.tenants = append(a.tenants, w.tenant)
	a.svc.WithWorkspaces(a.tenants...)
	o.installed[w.tenant] = append([]string{quotes.App}, apps...)
	w.customer = customersclient.Customer{ID: typeid.CustomerID(uuid.NewV7()), Kind: "person",
		Name: "Avery Example", Currency: "USD"}
	w.place = customersclient.Place{ID: typeid.PlaceID(uuid.NewV7()), Customer: w.customer.ID, Label: "Home",
		Address: customersclient.Address{Country: "US", Lines: []string{"1 Example Way"}, Locality: "Wilmington",
			Region: "DE", PostalCode: "19801"},
		Point: &customersclient.Point{Longitude: -75.55, Latitude: 39.74}}
	w.contact = contactsclient.Contact{ID: typeid.ContactID(uuid.NewV7()), Kind: "person", Name: "Blake Sample"}
	o.customers[w.tenant] = map[uuid.UUID]customersclient.Customer{w.customer.ID.UUID(): w.customer}
	o.places[w.tenant] = map[uuid.UUID]customersclient.Place{w.place.ID.UUID(): w.place}
	o.contacts[w.tenant] = map[uuid.UUID]contactsclient.Contact{w.contact.ID.UUID(): w.contact}
	hour, fourHours := int64(5400), int64(14400)
	item := func(kind, name, price string, duration *int64) catalogclient.Item {
		return catalogclient.Item{ID: typeid.ItemID(uuid.NewV7()), Kind: kind, Name: name,
			UnitPrice: money.Rate{Amount: price, Currency: "USD", Per: "each"}, TaxBehavior: "exclusive",
			TaxCode: "general", Duration: duration, Active: true}
	}
	w.visit = item("service", "Seasonal maintenance visit", "14900", &hour)
	w.filter = item("product", "Replacement filter", "2499", nil)
	w.unit = item("service", "Installation", "45000", &fourHours)
	o.items[w.tenant] = map[typeid.ItemID]catalogclient.Item{w.visit.ID: w.visit, w.filter.ID: w.filter,
		w.unit.ID: w.unit}
	return w
}

// plan is a quote for the customer at home: a quarterly visit at a plan price with a first visit at its own, and two
// filters once.
func (w world) plan(id typeid.QuoteID) string {
	return `{"id":"` + id.String() + `","title":"Quarterly maintenance plan","customer_id":"` + w.customer.ID.String() +
		`","place_id":"` + w.place.ID.String() + `","zone":"America/New_York","expires_on":"2099-01-31",
		"message":"Here's the plan we talked about.","lines":[
		{"item_id":"` + w.visit.ID.String() + `","billing":"recurring","per":"visit",
		 "unit_price":{"amount":"12900","currency":"USD","per":"each"},
		 "recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=3","starts":"2099-01-05T09:00:00","zone":"America/New_York"},
		 "initial":{"at":{"local":"2098-12-20T09:00:00","zone":"America/New_York"},"price":{"amount":8900,"currency":"USD"}}},
		{"item_id":"` + w.filter.ID.String() + `","quantity":"2"}]}`
}

func (a *api) create(tenant uuid.UUID, body string) quotes.Quote {
	a.t.Helper()
	rec := a.request(tenant, http.MethodPost, "/quotes", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /quotes: %d %s", rec.Code, rec.Body)
	}
	return decode[quotes.Quote](a.t, rec)
}

func (a *api) send(tenant uuid.UUID, q quotes.Quote) quotes.Delivery {
	a.t.Helper()
	rec := a.request(tenant, http.MethodPost, "/quotes/"+q.ID.String()+"/deliveries", `{"email":"avery@example.com"}`)
	if rec.Code != http.StatusOK {
		a.t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	return decode[quotes.Delivery](a.t, rec)
}

// token is a delivery's link's token.
func token(d quotes.Delivery) string { return d.Link[strings.LastIndex(d.Link, "/")+1:] }

func (a *api) accept(token string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.request(uuid.UUID{}, http.MethodPost, "/quote-links/"+token+"/acceptances",
		`{"signed_name":"Avery Example","signature":"data:image/png;base64,iVBORw0KGgo=","consent_version":"`+
			quotes.ConsentVersion+`"}`, "User-Agent", "Example Browser")
}

func TestAQuoteFromDraftToAgreement(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world("field-service"), a.world()
	id := typeid.QuoteID(uuid.NewV7())

	// A draft: no number, the customer's name and the place's address copied on, priced as asked.
	q := a.create(w.tenant, w.plan(id))
	if q.Status != "draft" || q.Number != nil || q.Revision != 1 || q.Customer.Name != "Avery Example" ||
		q.Place == nil || q.Place.Address.Lines[0] != "1 Example Way" || len(q.Lines) != 2 ||
		q.Lines[0].Amount.Amount != 12900 || *q.Lines[0].Per != "visit" || q.Lines[0].Initial == nil ||
		q.Lines[1].Amount.Amount != 4998 || q.Totals.OneTime.Amount != 4998+8900 || len(q.Totals.Recurring) != 1 ||
		q.Totals.Recurring[0].Amount != 12900 || q.ExpiresOn != "2099-01-31" || q.Version != 1 {
		t.Fatalf("the draft: %+v", q)
	}
	// The same create again is the same quote; another with its ID is 409; another workspace can't see it.
	if rec := a.request(w.tenant, http.MethodPost, "/quotes", w.plan(id)); rec.Code != http.StatusOK {
		t.Errorf("the same create again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(w.tenant, http.MethodPost, "/quotes", strings.Replace(w.plan(id), "Quarterly", "Monthly",
		1)); rec.Code != http.StatusConflict {
		t.Errorf("its ID for another quote: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(other.tenant, http.MethodGet, "/quotes/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's quote: %d", rec.Code)
	}
	// An item in another currency, a place that isn't the customer's, and a schedule in another zone are 422.
	for name, body := range map[string]string{
		"a place that isn't theirs": `{"title":"x","customer_id":"` + w.customer.ID.String() + `","place_id":"` +
			other.place.ID.String() + `"}`,
		"no one": `{"title":"x"}`,
		"another zone": `{"title":"x","customer_id":"` + w.customer.ID.String() + `","zone":"America/Denver",
			"lines":[{"item_id":"` + w.visit.ID.String() + `","billing":"recurring","recurrence":{"rule":"FREQ=WEEKLY",
			"starts":"2099-01-05T09:00:00","zone":"America/New_York"}}]}`,
		"a schedule on a one-time line": `{"title":"x","customer_id":"` + w.customer.ID.String() + `",
			"lines":[{"item_id":"` + w.visit.ID.String() + `","per":"P3M"}]}`,
	} {
		if rec := a.request(w.tenant, http.MethodPost, "/quotes", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	// A draft changes, If-Match checked.
	path := "/quotes/" + id.String()
	if rec := a.request(w.tenant, http.MethodPatch, path, `{"title":"Plan"}`, "If-Match", `"9"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale If-Match: %d", rec.Code)
	}
	rec := a.request(w.tenant, http.MethodPatch, path, `{"title":"Quarterly plan","message":null}`, "If-Match", `"1"`)
	if q = decode[quotes.Quote](t, rec); rec.Code != http.StatusOK || q.Title != "Quarterly plan" || q.Message != "" ||
		q.Version != 2 || len(q.Lines) != 2 {
		t.Fatalf("changed: %d %s", rec.Code, rec.Body)
	}

	// Sent: numbered, its link shown once; another sent after is the next number.
	d := a.send(w.tenant, q)
	if d.Quote.Status != "sent" || d.Quote.Number == nil || *d.Quote.Number != "Q-0001" || d.Delivered ||
		!strings.HasPrefix(d.Link, "https://app.example.test/quote/") || *d.Quote.SentTo != "avery@example.com" {
		t.Fatalf("sent: %+v", d)
	}
	second := a.send(w.tenant, a.create(w.tenant, strings.Replace(w.plan(typeid.QuoteID(uuid.NewV7())), "2099-01-31",
		"2099-02-28", 1)))
	if *second.Quote.Number != "Q-0002" {
		t.Errorf("the next quote sent is %s", *second.Quote.Number)
	}
	if rec := a.request(w.tenant, http.MethodPatch, path, `{"title":"x"}`); rec.Code != http.StatusConflict {
		t.Errorf("changing a sent quote: %d", rec.Code)
	}
	if rec := a.request(w.tenant, http.MethodDelete, path, ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting a sent quote: %d", rec.Code)
	}
	// Another workspace's first quote is its own Q-0001.
	if n := a.send(other.tenant, a.create(other.tenant, `{"title":"Filters","customer_id":"`+
		other.customer.ID.String()+`","lines":[{"item_id":"`+other.filter.ID.String()+`"}]}`)).Quote.Number; *n != "Q-0001" {
		t.Errorf("another workspace's first is %s", *n)
	}

	// Its link opens with no session, as its customer sees it.
	link := "/quote-links/" + token(d)
	rec = a.request(uuid.UUID{}, http.MethodGet, link, "")
	pub := decode[quotes.PublicQuote](t, rec)
	if rec.Code != http.StatusOK || pub.Status != "open" || pub.From != "Example Home Services" ||
		*pub.Number != "Q-0001" || pub.CustomerName != "Avery Example" || len(pub.Lines) != 2 ||
		pub.Consent.Version != quotes.ConsentVersion || !strings.Contains(pub.Consent.Text, "Example Home Services") {
		t.Fatalf("the link: %d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{"not-a-real-token-at-all", token(d)[:len(token(d))-2] + "AA"} {
		if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+bad, ""); rec.Code != http.StatusNotFound {
			t.Errorf("a link that isn't: %d", rec.Code)
		}
	}
	// Agreeing to other terms than the link's is 409.
	if rec := a.request(uuid.UUID{}, http.MethodPost, link+"/acceptances", `{"signed_name":"Avery Example",
		"signature":"data:image/png;base64,iVBORw0KGgo=","consent_version":"1999-01-01"}`); rec.Code != http.StatusConflict {
		t.Errorf("other terms: %d %s", rec.Code, rec.Body)
	}

	// Accepted: signed, with its evidence, and what it sold made just after, in its workspace alone.
	rec = a.accept(token(d))
	if pub = decode[quotes.PublicQuote](t, rec); rec.Code != http.StatusOK || pub.Status != "accepted" ||
		pub.Acceptance == nil || pub.Acceptance.SignedName != "Avery Example" {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	if rec := a.accept(token(d)); rec.Code != http.StatusOK {
		t.Errorf("accepted again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(uuid.UUID{}, http.MethodPost, link+"/declines", `{}`); rec.Code != http.StatusConflict {
		t.Errorf("declining an accepted quote: %d", rec.Code)
	}
	q = decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	if q.Status != "accepted" || q.Fulfilment == nil || *q.Fulfilment != "pending" || q.Acceptance == nil ||
		q.Acceptance.IPAddress == nil || *q.Acceptance.IPAddress != "203.0.113.7" ||
		q.Acceptance.UserAgent != "Example Browser" || len(q.Acceptance.DocumentSHA256) != 64 ||
		q.Lines[0].AgreementID == nil || q.JobID == nil {
		t.Fatalf("the accepted quote: %+v", q)
	}
	// The address's place, from the GeoIP database, kept beside it as evidence.
	if l := q.Acceptance.IPLocation; l == nil || l.Country != "US" || l.Region == nil || *l.Region != "California" ||
		l.City == nil || *l.City != "San Francisco" {
		t.Errorf("the acceptance's location: %+v", l)
	}
	if _, err := a.svc.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	q = decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, path, ""))
	if q.Fulfilment == nil || *q.Fulfilment != "done" {
		t.Fatalf("after making what it sold: %+v", q)
	}
	a.others.mu.Lock()
	made := a.others.agreements[w.tenant][*q.Lines[0].AgreementID]
	job := a.others.jobs[w.tenant][*q.JobID]
	theirAgreements := len(a.others.agreements[other.tenant])
	a.others.mu.Unlock()
	if made.Price.Amount != 12900 || made.Price.Per != "visit" || made.Customer.ID != w.customer.ID ||
		made.PlaceID != w.place.ID || made.Initial == nil || made.Initial.Price.Amount != 8900 ||
		made.Recurrence.Rule != "FREQ=MONTHLY;INTERVAL=3" || made.Service.DurationSeconds != 5400 ||
		made.Notes != "From quote Q-0001." {
		t.Errorf("the agreement: %+v", made)
	}
	if len(job.Lines) != 1 || job.Lines[0].ID.UUID() != q.Lines[1].ID.UUID() || job.Lines[0].Quantity.Value != "2" ||
		job.PlaceID != w.place.ID || theirAgreements != 0 {
		t.Errorf("the job: %+v", job)
	}

	// The events: sent twice here, accepted once, naming the agreement and the job.
	log := a.svc.EventLog()
	if _, err := log.RelayOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The log is every test's, side by side: read it all, a page at a time.
	counts := map[string]int{}
	for from := events.Position(0); ; {
		b, err := log.Read(context.Background(), from, events.Filter{}, events.ReadLimit, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range b.Events {
			if e.Workspace == w.tenant {
				counts[e.Type]++
			}
		}
		if len(b.Events) == 0 || b.Through == from {
			break
		}
		from = b.Through
	}
	if counts["quotes.quote.sent"] != 2 || counts["quotes.quote.accepted"] != 1 {
		t.Errorf("events %v", counts)
	}
}

func TestRevisingVoidingAndDeclining(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	q := a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7())))
	first := a.send(w.tenant, q)

	// A revision: a draft under the same number; the first's link works until the revision is sent.
	rec := a.request(w.tenant, http.MethodPost, "/quotes/"+q.ID.String()+"/revisions", `{}`)
	rev := decode[quotes.Quote](t, rec)
	if rec.Code != http.StatusCreated || rev.Status != "draft" || rev.Revision != 2 || *rev.Number != "Q-0001" ||
		rev.SupersedesID == nil || *rev.SupersedesID != q.ID || len(rev.Lines) != 2 ||
		rev.Lines[0].ID == q.Lines[0].ID {
		t.Fatalf("the revision: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(w.tenant, http.MethodPost, "/quotes/"+q.ID.String()+"/revisions", `{}`); rec.Code != http.StatusConflict {
		t.Errorf("revising twice: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(first), ""); rec.Code != http.StatusOK {
		t.Errorf("the first's link before the revision's sent: %d", rec.Code)
	}
	second := a.send(w.tenant, rev)
	if *second.Quote.Number != "Q-0001" || second.Quote.Revision != 2 {
		t.Errorf("the revision sent: %+v", second.Quote)
	}
	if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(first), ""); rec.Code != http.StatusNotFound {
		t.Errorf("the first's link, superseded: %d", rec.Code)
	}
	if got := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, "/quotes/"+q.ID.String(), "")); got.Status != "superseded" {
		t.Errorf("the first, after its revision was sent: %s", got.Status)
	}

	// Sending again makes a new link, and stops the last.
	again := a.send(w.tenant, second.Quote)
	if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(second), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a link sent over: %d", rec.Code)
	}

	// Declined with a reason; it may be revised, but not accepted.
	rec = a.request(uuid.UUID{}, http.MethodPost, "/quote-links/"+token(again)+"/declines", `{"reason":"Too much"}`)
	if pub := decode[quotes.PublicQuote](t, rec); rec.Code != http.StatusOK || pub.Status != "declined" {
		t.Fatalf("declined: %d %s", rec.Code, rec.Body)
	}
	if rec := a.accept(token(again)); rec.Code != http.StatusConflict {
		t.Errorf("accepting a declined quote: %d", rec.Code)
	}
	got := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, "/quotes/"+rev.ID.String(), ""))
	if got.Status != "declined" || got.DeclineReason == nil || *got.DeclineReason != "Too much" {
		t.Errorf("the declined quote: %+v", got)
	}

	// Voided: its link stops, and it keeps its number.
	other := a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7())))
	out := a.send(w.tenant, other)
	rec = a.request(w.tenant, http.MethodPost, "/quotes/"+other.ID.String()+"/status-changes",
		`{"status":"void","reason":"Sent to the wrong customer."}`)
	if v := decode[quotes.Quote](t, rec); rec.Code != http.StatusOK || v.Status != "void" || *v.Number != "Q-0002" {
		t.Fatalf("voided: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(out), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a void quote's link: %d", rec.Code)
	}

	// Past its expiry a sent quote is expired: its link says so, it can't be accepted, and it can be revised.
	late := a.create(w.tenant, strings.Replace(w.plan(typeid.QuoteID(uuid.NewV7())), `"expires_on":"2099-01-31",`,
		"", 1))
	if late.ExpiresOn == "" {
		t.Fatalf("no expiry by default: %+v", late)
	}
	sent := a.send(w.tenant, late)
	a.later(31 * 24 * time.Hour)
	if pub := decode[quotes.PublicQuote](t, a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(sent), "")); pub.Status != "expired" {
		t.Errorf("past its expiry, the link shows %s", pub.Status)
	}
	if rec := a.accept(token(sent)); rec.Code != http.StatusConflict {
		t.Errorf("accepting an expired quote: %d", rec.Code)
	}
	rec = a.request(w.tenant, http.MethodPost, "/quotes/"+late.ID.String()+"/revisions", `{}`)
	if r := decode[quotes.Quote](t, rec); rec.Code != http.StatusCreated || r.ExpiresOn <= late.ExpiresOn {
		t.Errorf("revising an expired quote: %d %s", rec.Code, rec.Body)
	}
}

func TestAQuoteForAContact(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world("field-service")
	// A contact has no place: a recurring line can't be sent, as an agreement needs where its visits are.
	q := a.create(w.tenant, `{"title":"A plan","contact_id":"`+w.contact.ID.String()+`","zone":"America/New_York",
		"lines":[{"item_id":"`+w.visit.ID.String()+`","billing":"recurring","recurrence":{"rule":"FREQ=WEEKLY",
		"starts":"2099-01-05T09:00:00","zone":"America/New_York"}}]}`)
	if q.Customer.ID != nil || q.Customer.Name != "Blake Sample" || q.ContactID == nil || q.Place != nil {
		t.Fatalf("a contact's quote: %+v", q)
	}
	if rec := a.request(w.tenant, http.MethodPost, "/quotes/"+q.ID.String()+"/deliveries", `{}`); rec.Code != http.StatusConflict {
		t.Errorf("sending a recurring line with no place: %d %s", rec.Code, rec.Body)
	}
	// One-time work is sent and accepted, making nothing: there's no customer to make a job for yet.
	rec := a.request(w.tenant, http.MethodPatch, "/quotes/"+q.ID.String(), `{"lines":[{"item_id":"`+
		w.unit.ID.String()+`"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("changing its lines: %d %s", rec.Code, rec.Body)
	}
	d := a.send(w.tenant, decode[quotes.Quote](t, rec))
	if rec := a.accept(token(d)); rec.Code != http.StatusOK {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	got := decode[quotes.Quote](t, a.request(w.tenant, http.MethodGet, "/quotes/"+q.ID.String(), ""))
	if got.Status != "accepted" || got.JobID != nil || got.Fulfilment == nil || *got.Fulfilment != "done" {
		t.Errorf("accepted, making nothing: %+v", got)
	}
	// A customer named on a contact's quote replaces the contact.
	draft := a.create(w.tenant, `{"title":"x","contact_id":"`+w.contact.ID.String()+`"}`)
	rec = a.request(w.tenant, http.MethodPatch, "/quotes/"+draft.ID.String(), `{"customer_id":"`+
		w.customer.ID.String()+`","place_id":"`+w.place.ID.String()+`","contact_id":null}`)
	if c := decode[quotes.Quote](t, rec); rec.Code != http.StatusOK || c.ContactID != nil || c.Customer.ID == nil ||
		c.Place == nil {
		t.Errorf("a contact's quote made a customer's: %d %s", rec.Code, rec.Body)
	}
}

func TestAWorkspaceWithoutQuotes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w := a.world()
	d := a.send(w.tenant, a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7()))))
	a.others.mu.Lock()
	a.others.installed[w.tenant] = nil
	a.others.mu.Unlock()
	if rec := a.request(uuid.UUID{}, http.MethodGet, "/quote-links/"+token(d), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a link once Quotes is gone: %d", rec.Code)
	}
}

func TestChangesAndDeletes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, other := a.world(), a.world()
	q := a.create(w.tenant, w.plan(typeid.QuoteID(uuid.NewV7())))
	a.create(other.tenant, other.plan(typeid.QuoteID(uuid.NewV7())))
	if rec := a.request(w.tenant, http.MethodDelete, "/quotes/"+q.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting a draft: %d %s", rec.Code, rec.Body)
	}
	if rec := a.request(w.tenant, http.MethodDelete, "/quotes/"+q.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("deleting it again: %d", rec.Code)
	}
	// The feed shows a change once every transaction older than it has ended: other tests' may be running.
	var rec *httptest.ResponseRecorder
	var feed []quotes.QuoteChange
	for range 50 {
		rec = a.request(w.tenant, http.MethodGet, "/quotes/changes", "")
		if feed = decode[[]quotes.QuoteChange](t, rec); len(feed) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if rec.Code != http.StatusOK || len(feed) != 1 || feed[0].DeletedAt == nil || feed[0].ID != q.ID {
		t.Errorf("the feed: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]quotes.Quote](t, a.request(w.tenant, http.MethodGet, "/quotes", "")); len(list) != 0 {
		t.Errorf("listed after its delete: %d", len(list))
	}
	if list := decode[[]quotes.Quote](t, a.request(other.tenant, http.MethodGet, "/quotes?status=draft", "")); len(list) != 1 {
		t.Errorf("the other workspace's drafts: %d", len(list))
	}
}
