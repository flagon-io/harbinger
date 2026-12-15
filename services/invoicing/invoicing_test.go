package invoicing_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/invoicing"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
)

// The services Invoicing reads and charges through stand in here, answering as their clients do, each workspace apart.

type customers struct {
	mu     sync.Mutex
	people map[uuid.UUID]map[uuid.UUID]customersclient.Customer
	places map[uuid.UUID][]customersclient.Place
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

func (c *customers) Places(_ context.Context, ws uuid.UUID, ids, of []uuid.UUID) ([]customersclient.Place, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []customersclient.Place
	for _, p := range c.places[ws] {
		for _, id := range ids {
			if p.ID.UUID() == id {
				out = append(out, p)
			}
		}
		for _, id := range of {
			if p.Customer.UUID() == id {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (c *customers) add(ws uuid.UUID, region string) typeid.CustomerID {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := typeid.CustomerID(uuid.NewV7())
	if c.people[ws] == nil {
		c.people[ws] = map[uuid.UUID]customersclient.Customer{}
	}
	c.people[ws][id.UUID()] = customersclient.Customer{ID: id, Kind: "person", Name: "Avery Example", Currency: "USD"}
	c.places[ws] = append(c.places[ws], customersclient.Place{ID: typeid.PlaceID(uuid.NewV7()), Customer: id,
		Label: "Home", Address: customersclient.Address{Country: "US", Lines: []string{"1 Example Way"},
			Locality: "Wilmington", Region: region, PostalCode: "19801"}})
	return id
}

type catalog struct {
	items map[typeid.ItemID]catalogclient.Item
}

func (c *catalog) Items(_ context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error) {
	out := map[typeid.ItemID]catalogclient.Item{}
	for _, id := range ids {
		if it, ok := c.items[id]; ok {
			out[id] = it
		}
	}
	return out, nil
}

// payments answers charges by a script, once per key, as payments does.
type payments struct {
	mu      sync.Mutex
	script  []paymentsclient.Payment
	byKey   map[string]paymentsclient.Payment
	charged int
}

func (p *payments) Charge(_ context.Context, r paymentsclient.ChargeRequest) (paymentsclient.Payment, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if have, ok := p.byKey[r.Key]; ok {
		return have, nil
	}
	out := paymentsclient.Payment{Status: paymentsclient.StatusSucceeded}
	if len(p.script) > 0 {
		out, p.script = p.script[0], p.script[1:]
	}
	out.ID, out.Customer, out.Amount, out.MethodKind = typeid.PaymentID(uuid.NewV7()), r.Customer, r.Amount, "card"
	p.byKey[r.Key] = out
	p.charged++
	return out, nil
}

func (p *payments) Payments(_ context.Context, ids []typeid.PaymentID) (map[typeid.PaymentID]paymentsclient.Payment,
	error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[typeid.PaymentID]paymentsclient.Payment{}
	for _, v := range p.byKey {
		for _, id := range ids {
			if v.ID == id {
				out[id] = v
			}
		}
	}
	return out, nil
}

type jobs struct {
	done map[uuid.UUID][]fieldserviceclient.Job
}

func (j *jobs) Jobs(ctx context.Context, ids []typeid.JobID) (map[typeid.JobID]fieldserviceclient.Job, error) {
	ws, _ := tenancy.FromContext(ctx)
	out := map[typeid.JobID]fieldserviceclient.Job{}
	for _, job := range j.done[ws] {
		for _, id := range ids {
			if job.ID == id {
				out[id] = job
			}
		}
	}
	return out, nil
}

func (j *jobs) DoneJobs(ctx context.Context, _, _ time.Time) ([]fieldserviceclient.Job, error) {
	ws, _ := tenancy.FromContext(ctx)
	return j.done[ws], nil
}

type agreements struct{}

func (agreements) Billable(context.Context, typeid.WorkspaceID, time.Time, time.Time) (agreementsclient.Billables,
	error) {
	return agreementsclient.Billables{}, nil
}

type harness struct {
	t      *testing.T
	mux    *http.ServeMux
	svc    *invoicing.Service
	people *customers
	items  *catalog
	pay    *payments
	jobs   *jobs
	item   typeid.ItemID
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	svc := invoicing.New(nil)
	pool := databasetest.Open(t, append([]migrate.Source{{Schema: invoicing.Name, FS: svc.Migrations()}},
		svc.Components()...)...)
	h := &harness{t: t, mux: http.NewServeMux(),
		people: &customers{people: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{},
			places: map[uuid.UUID][]customersclient.Place{}},
		items: &catalog{items: map[typeid.ItemID]catalogclient.Item{}},
		pay:   &payments{byKey: map[string]paymentsclient.Payment{}},
		jobs:  &jobs{done: map[uuid.UUID][]fieldserviceclient.Job{}}, item: typeid.ItemID(uuid.NewV7())}
	h.items.items[h.item] = catalogclient.Item{ID: h.item, Kind: "service", Name: "Seasonal tune-up",
		UnitPrice: money.Rate{Amount: "12500", Currency: "USD", Per: "each"}, TaxBehavior: "exclusive",
		TaxCode: "services", Active: true}
	h.svc = invoicing.New(pool).Using(h.people, h.items, h.pay, h.jobs, agreements{})
	h.svc.Register(httpapi.New(h.mux, "", config.Sites{}))
	return h
}

func (h *harness) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(tenant).String()+path,
		strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	// Served without the edge: the context is as it would leave it for an owner, the tenant and what they may do.
	req = req.WithContext(access.WithAccess(tenancy.WithTenant(req.Context(), tenant),
		access.Builtin(auth.RoleOwner)))
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, req)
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

func (h *harness) want(rec *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
	h.t.Helper()
	if rec.Code != status {
		h.t.Fatalf("got %d, want %d: %s", rec.Code, status, rec.Body)
	}
	return rec
}

// draft makes a draft of the tune-up and a free line for a customer.
func (h *harness) draft(tenant uuid.UUID, customer typeid.CustomerID) invoicing.Invoice {
	h.t.Helper()
	rec := h.do(tenant, http.MethodPost, "/invoices", `{"customer_id":"`+customer.String()+`","lines":[`+
		`{"item_id":"`+h.item.String()+`"},`+
		`{"description":"Filter","quantity":{"value":"2","unit":"each"},"unit_price":{"amount":"1999",`+
		`"currency":"USD","per":"each"}}]}`)
	return decode[invoicing.Invoice](h.t, h.want(rec, http.StatusCreated))
}

func (h *harness) issue(tenant uuid.UUID, id typeid.InvoiceID, on string) invoicing.Invoice {
	h.t.Helper()
	body := `{"status":"open"}`
	if on != "" {
		body = `{"status":"open","issued_on":"` + on + `"}`
	}
	rec := h.do(tenant, http.MethodPost, "/invoices/"+id.String()+"/status-changes", body)
	return decode[invoicing.Invoice](h.t, h.want(rec, http.StatusCreated))
}

func (h *harness) rate(tenant uuid.UUID, region, percent string) {
	h.t.Helper()
	h.want(h.do(tenant, http.MethodPost, "/tax-rates", `{"country":"US","region":"`+region+`","percent":"`+percent+
		`"}`), http.StatusCreated)
}

func TestInvoicesKeepWorkspacesApart(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a, b := databasetest.NewTenant(), databasetest.NewTenant()
	ca, cb := h.people.add(a, "DE"), h.people.add(b, "DE")
	inv := h.draft(a, ca)
	if inv.Status != "draft" || inv.Total.Amount != 12500+3998 || len(inv.Lines) != 2 ||
		inv.Lines[0].Description != "Seasonal tune-up" {
		t.Fatalf("draft: %+v", inv)
	}
	h.want(h.do(b, http.MethodGet, "/invoices/"+inv.ID.String(), ""), http.StatusNotFound)
	h.want(h.do(b, http.MethodPost, "/invoices/"+inv.ID.String()+"/status-changes", `{"status":"open"}`),
		http.StatusNotFound)
	if got := decode[[]invoicing.Invoice](t, h.do(b, http.MethodGet, "/invoices", "")); len(got) != 0 {
		t.Fatalf("workspace b sees %d invoices", len(got))
	}
	// Another workspace's customer is 404.
	h.want(h.do(b, http.MethodPost, "/invoices", `{"customer_id":"`+ca.String()+`","lines":[{"item_id":"`+
		h.item.String()+`"}]}`), http.StatusNotFound)
	// Numbering is each workspace's own, gapless.
	if got := h.issue(a, inv.ID, ""); got.Number != "INV-0001" || got.DueOn == nil {
		t.Fatalf("issued: %+v", got)
	}
	if got := h.issue(a, h.draft(a, ca).ID, ""); got.Number != "INV-0002" {
		t.Fatalf("second: %s", got.Number)
	}
	if got := h.issue(b, h.draft(b, cb).ID, ""); got.Number != "INV-0001" {
		t.Fatalf("workspace b's first: %s", got.Number)
	}
	// An issued invoice never changes.
	h.want(h.do(a, http.MethodPatch, "/invoices/"+inv.ID.String(), `{"memo":"x"}`), http.StatusUnprocessableEntity)
	h.want(h.do(a, http.MethodDelete, "/invoices/"+inv.ID.String(), ""), http.StatusUnprocessableEntity)
	// The same create again answers the same draft.
	id := typeid.InvoiceID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","customer_id":"` + ca.String() + `","lines":[{"item_id":"` +
		h.item.String() + `"}]}`
	h.want(h.do(a, http.MethodPost, "/invoices", body), http.StatusCreated)
	h.want(h.do(a, http.MethodPost, "/invoices", body), http.StatusOK)
	h.want(h.do(a, http.MethodDelete, "/invoices/"+id.String(), ""), http.StatusNoContent)
	// The feed shows a change once every transaction older than it has ended, other tests' included: wait for it.
	gone := false
	for deadline := time.Now().Add(30 * time.Second); !gone && time.Now().Before(deadline); {
		for _, c := range decode[[]invoicing.InvoiceChange](t, h.do(a, http.MethodGet, "/invoices/changes", "")) {
			gone = gone || c.ID == id && c.DeletedAt != nil
		}
		if !gone {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if !gone {
		t.Fatal("no tombstone for the deleted draft")
	}
}

// Each line's tax is rounded on its own, half to even, at the most particular rate where the work was done.
func TestTaxPerLine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws := databasetest.NewTenant()
	de, ny := h.people.add(ws, "DE"), h.people.add(ws, "NY")
	h.rate(ws, "DE", "0")
	h.rate(ws, "NY", "8.875")
	inv := h.draft(ws, de)
	for _, l := range inv.Lines {
		if l.TaxReason != "zero_rated" || l.Tax.Amount != 0 {
			t.Fatalf("Delaware: %+v", l)
		}
	}
	rec := h.do(ws, http.MethodPost, "/invoices", `{"customer_id":"`+ny.String()+`","lines":[`+
		`{"description":"Part","unit_price":{"amount":"1999","currency":"USD","per":"each"}},`+
		`{"description":"Part","unit_price":{"amount":"1999","currency":"USD","per":"each"}},`+
		`{"description":"Part","unit_price":{"amount":"1999","currency":"USD","per":"each"}}]}`)
	inv = decode[invoicing.Invoice](t, h.want(rec, http.StatusCreated))
	// 177.41 each, rounded to 177: 531, never round(532.24) = 532.
	if inv.TaxTotal.Amount != 531 || inv.Total.Amount != 3*1999+531 || inv.Lines[0].TaxReason != "taxable" {
		t.Fatalf("New York: %+v", inv)
	}
	// No rate on file: not registered, no tax.
	tx := h.people.add(ws, "TX")
	inv = h.draft(ws, tx)
	if inv.TaxTotal.Amount != 0 || inv.Lines[0].TaxReason != "not_registered" || inv.Lines[0].TaxRate != nil {
		t.Fatalf("Texas: %+v", inv.Lines[0])
	}
}

func TestPartialPaymentsAndBalances(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	c := h.people.add(ws, "DE")
	inv := h.issue(ws, h.draft(ws, c).ID, "")
	path := "/invoices/" + inv.ID.String() + "/payments"
	got := decode[invoicing.Invoice](t, h.want(h.do(ws, http.MethodPost, path,
		`{"amount":5000,"method":"check","reference":"Check 1042"}`), http.StatusCreated))
	if got.Status != "open" || got.Balance.Amount != inv.Total.Amount-5000 || len(got.Payments) != 1 {
		t.Fatalf("partly paid: %+v", got)
	}
	h.want(h.do(ws, http.MethodPost, path, `{"amount":999999,"method":"cash"}`), http.StatusUnprocessableEntity)
	h.want(h.do(other, http.MethodPost, path, `{"amount":1,"method":"cash"}`), http.StatusNotFound)
	bal := decode[invoicing.CustomerBalance](t, h.want(h.do(ws, http.MethodGet, "/customer-balances/"+c.String(), ""),
		http.StatusOK))
	if len(bal.Balances) != 1 || bal.Balances[0].Amount != inv.Total.Amount-5000 || bal.OpenInvoices != 1 {
		t.Fatalf("balance: %+v", bal)
	}
	h.want(h.do(other, http.MethodGet, "/customer-balances/"+c.String(), ""), http.StatusNotFound)
	// Voiding an invoice with a payment on it is refused: credit it instead.
	h.want(h.do(ws, http.MethodPost, "/invoices/"+inv.ID.String()+"/status-changes", `{"status":"void"}`),
		http.StatusUnprocessableEntity)
	got = decode[invoicing.Invoice](t, h.want(h.do(ws, http.MethodPost, path, `{"amount":`+
		itoa(got.Balance.Amount)+`,"method":"cash"}`), http.StatusCreated))
	if got.Status != "paid" || got.Balance.Amount != 0 || got.PaidAt == nil {
		t.Fatalf("paid: %+v", got)
	}
	if list := decode[[]invoicing.CustomerBalance](t, h.do(ws, http.MethodGet, "/customer-balances", "")); len(list) != 0 {
		t.Fatalf("balances after paying: %+v", list)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestCreditNotes(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws := databasetest.NewTenant()
	h.rate(ws, "NY", "10")
	c := h.people.add(ws, "NY")
	inv := h.issue(ws, h.draft(ws, c).ID, "")
	path := "/invoices/" + inv.ID.String() + "/credit-notes"
	got := decode[invoicing.Invoice](t, h.want(h.do(ws, http.MethodPost, path, `{"reason":"Cut short","lines":[`+
		`{"invoice_line_id":"`+inv.Lines[0].ID.String()+`","amount":2500}]}`), http.StatusCreated))
	if len(got.CreditNotes) != 1 || got.CreditNotes[0].Total.Amount != 2750 || got.CreditNotes[0].Number != "CN-0001" ||
		got.AmountCredited.Amount != 2750 {
		t.Fatalf("credited: %+v", got.CreditNotes)
	}
	// The rest of both lines: nothing left, so paid.
	got = decode[invoicing.Invoice](t, h.want(h.do(ws, http.MethodPost, path, `{"lines":[`+
		`{"invoice_line_id":"`+inv.Lines[0].ID.String()+`","amount":10000},`+
		`{"invoice_line_id":"`+inv.Lines[1].ID.String()+`"}]}`), http.StatusCreated))
	if got.Status != "paid" || got.Balance.Amount != 0 {
		t.Fatalf("credited in full: %+v", got)
	}
	h.want(h.do(ws, http.MethodPost, path, `{"lines":[{"invoice_line_id":"`+inv.Lines[1].ID.String()+`"}]}`),
		http.StatusUnprocessableEntity)
}

func TestAgingBuckets(t *testing.T) {
	t.Parallel()
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	for _, c := range []struct{ due, asOf, want string }{
		{"2026-12-10", "2026-12-01", invoicing.BucketCurrent},
		{"2026-12-10", "2026-12-10", invoicing.BucketCurrent},
		{"2026-12-10", "2026-12-11", invoicing.Bucket30},
		{"2026-12-10", "2027-01-09", invoicing.Bucket30},
		{"2026-12-10", "2027-01-10", invoicing.Bucket60},
		{"2026-12-10", "2027-02-08", invoicing.Bucket60},
		{"2026-12-10", "2027-02-09", invoicing.Bucket90},
		{"2026-12-10", "2027-03-10", invoicing.Bucket90},
		{"2026-12-10", "2027-03-11", invoicing.BucketOver90},
	} {
		if got := invoicing.Bucket(day(c.due), day(c.asOf)); got != c.want {
			t.Errorf("due %s as of %s: %s, want %s", c.due, c.asOf, got, c.want)
		}
	}
	h := newHarness(t)
	ws := databasetest.NewTenant()
	c := h.people.add(ws, "DE")
	h.want(h.do(ws, http.MethodPatch, "/invoicing-settings", `{"net_days":30}`), http.StatusOK)
	old := h.issue(ws, h.draft(ws, c).ID, "2026-09-01") // due 2026-10-01
	recent := h.issue(ws, h.draft(ws, c).ID, "2026-12-01")
	h.want(h.do(ws, http.MethodPost, "/invoices/"+old.ID.String()+"/payments",
		`{"amount":1000,"method":"cash","received_on":"2026-12-20"}`), http.StatusCreated)
	r := decode[invoicing.Receivables](t, h.want(h.do(ws, http.MethodGet, "/receivables?as_of=2026-12-15", ""),
		http.StatusOK))
	if len(r.Currencies) != 1 {
		t.Fatalf("receivables: %+v", r)
	}
	got := r.Currencies[0]
	// As of the 15th, the payment of the 20th wasn't in yet: the old one is 75 days past due, whole.
	if got.Days90 != old.Total.Amount || got.Current != recent.Total.Amount || got.Total != old.Total.Amount+recent.Total.Amount {
		t.Fatalf("aging: %+v", got)
	}
	r = decode[invoicing.Receivables](t, h.do(ws, http.MethodGet, "/receivables?as_of=2026-08-01", ""))
	if len(r.Currencies) != 0 {
		t.Fatalf("before anything was issued: %+v", r)
	}
	other := decode[invoicing.Receivables](t, h.do(databasetest.NewTenant(), http.MethodGet, "/receivables", ""))
	if len(other.Currencies) != 0 {
		t.Fatal("another workspace's receivables")
	}
}

func TestAutopayRetrySchedule(t *testing.T) {
	t.Parallel()
	schedule := []int32{3, 7, 14}
	for _, c := range []struct {
		attempt int
		decline string
		wait    time.Duration
		retry   bool
	}{
		{1, "soft", 3 * 24 * time.Hour, true},
		{2, "soft", 7 * 24 * time.Hour, true},
		{3, "soft", 14 * 24 * time.Hour, true},
		{4, "soft", 0, false},
		{1, "hard", 0, false},
	} {
		wait, retry := invoicing.NextAutopay(c.attempt, c.decline, schedule)
		if wait != c.wait || retry != c.retry {
			t.Errorf("attempt %d %s: %s %v", c.attempt, c.decline, wait, retry)
		}
	}

	h := newHarness(t)
	ws := databasetest.NewTenant()
	c := h.people.add(ws, "DE")
	h.want(h.do(ws, http.MethodPatch, "/customer-balances/"+c.String(), `{"autopay":true}`), http.StatusOK)
	h.pay.script = []paymentsclient.Payment{
		{Status: paymentsclient.StatusFailed, FailureCode: "insufficient_funds", Decline: paymentsclient.DeclineSoft},
		{Status: paymentsclient.StatusSucceeded},
	}
	inv := h.issue(ws, h.draft(ws, c).ID, "")
	if inv.Autopay.Status != "scheduled" {
		t.Fatalf("issued with autopay: %+v", inv.Autopay)
	}
	if err := h.svc.RunAutopay(t.Context(), ws, inv.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	got := decode[invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices/"+inv.ID.String(), ""))
	if got.Autopay.Status != "scheduled" || got.Autopay.Attempts != 1 || got.Autopay.NextAt == nil ||
		time.Until(*got.Autopay.NextAt) < 71*time.Hour || len(got.Charges) != 1 ||
		got.Charges[0].Decline != "soft" {
		t.Fatalf("after a soft decline: %+v %+v", got.Autopay, got.Charges)
	}
	if err := h.svc.RunAutopay(t.Context(), ws, inv.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	got = decode[invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices/"+inv.ID.String(), ""))
	if got.Status != "paid" || got.Autopay.Status != "succeeded" || got.Autopay.Attempts != 2 || len(got.Payments) != 1 {
		t.Fatalf("after the retry: %s %+v", got.Status, got.Autopay)
	}
	// Run again: nothing more is charged.
	if err := h.svc.RunAutopay(t.Context(), ws, inv.ID.UUID()); err != nil || h.pay.charged != 2 {
		t.Fatalf("charged %d, %v", h.pay.charged, err)
	}

	// A hard decline stops autopay at once.
	h.pay.script = []paymentsclient.Payment{{Status: paymentsclient.StatusFailed, FailureCode: "expired_card",
		Decline: paymentsclient.DeclineHard}}
	inv = h.issue(ws, h.draft(ws, c).ID, "")
	if err := h.svc.RunAutopay(t.Context(), ws, inv.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	got = decode[invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices/"+inv.ID.String(), ""))
	if got.Autopay.Status != "stopped" || got.Status != "open" {
		t.Fatalf("after a hard decline: %+v", got.Autopay)
	}
}

// A charge by hand, sent twice with one Idempotency-Key, charges once.
func TestChargeIsIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws := databasetest.NewTenant()
	c := h.people.add(ws, "DE")
	inv := h.issue(ws, h.draft(ws, c).ID, "")
	path := "/invoices/" + inv.ID.String() + "/charges"
	h.want(h.do(ws, http.MethodPost, path, `{}`, "Idempotency-Key", "charge-1"), http.StatusCreated)
	h.want(h.do(ws, http.MethodPost, path, `{}`, "Idempotency-Key", "charge-1"), http.StatusCreated)
	if h.pay.charged != 1 {
		t.Fatalf("charged %d times", h.pay.charged)
	}
	got := decode[invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices/"+inv.ID.String(), ""))
	if got.Status != "paid" || len(got.Payments) != 1 || got.Payments[0].Payment == nil {
		t.Fatalf("charged: %+v", got)
	}
	h.want(h.do(ws, http.MethodPost, path, `{}`), http.StatusUnprocessableEntity) // nothing left to charge
}

func TestBatchBillsEachJobOnce(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	c := h.people.add(ws, "DE")
	job := fieldserviceclient.Job{ID: typeid.JobID(uuid.NewV7()), Summary: "Tune-up", Status: "done", CustomerID: c,
		Lines: []fieldserviceclient.Line{{ID: typeid.JobLineID(uuid.NewV7()), ItemID: h.item, Name: "Seasonal tune-up",
			Kind: "service", Quantity: money.Quantity{Value: "1", Unit: "each"},
			UnitPrice: money.Rate{Amount: "12500", Currency: "USD", Per: "each"}, TaxBehavior: "exclusive",
			Amount: money.Amount{Amount: 12500, Currency: "USD"}}}}
	h.jobs.done[ws] = []fieldserviceclient.Job{job}
	body := `{"source":"jobs","from":"2026-12-01","until":"2027-01-01","issue":true}`
	b := decode[invoicing.Batch](t, h.want(h.do(ws, http.MethodPost, "/invoice-batches", body), http.StatusOK))
	if len(b.Created) != 1 || b.Skipped != 0 {
		t.Fatalf("first: %+v", b)
	}
	b = decode[invoicing.Batch](t, h.want(h.do(ws, http.MethodPost, "/invoice-batches", body), http.StatusOK))
	if len(b.Created) != 0 || b.Skipped != 1 {
		t.Fatalf("again: %+v", b)
	}
	inv := decode[invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices/"+b2(t, h, ws).String(), ""))
	if inv.Status != "open" || inv.Source.Kind != "job" || inv.Total.Amount != 12500 {
		t.Fatalf("from the job: %+v", inv)
	}
	// One job, one invoice: by hand too.
	h.want(h.do(ws, http.MethodPost, "/invoices", `{"customer_id":"`+c.String()+`","job_id":"`+job.ID.String()+`"}`),
		http.StatusConflict)
	b = decode[invoicing.Batch](t, h.want(h.do(other, http.MethodPost, "/invoice-batches", body), http.StatusOK))
	if len(b.Created) != 0 {
		t.Fatal("another workspace billed the job")
	}
}

func b2(t *testing.T, h *harness, ws uuid.UUID) typeid.InvoiceID {
	t.Helper()
	list := decode[[]invoicing.Invoice](t, h.do(ws, http.MethodGet, "/invoices", ""))
	if len(list) != 1 {
		t.Fatalf("%d invoices", len(list))
	}
	return list[0].ID
}

func TestAgreementPeriods(t *testing.T) {
	t.Parallel()
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	got := invoicing.PeriodStarts("2026-01-31", "", "P1M", day("2026-12-01"), day("2027-03-31"))
	var s []string
	for _, d := range got {
		s = append(s, d.Format(time.DateOnly))
	}
	// Each period from the start, by calendar months: never drifting from the 31st.
	if strings.Join(s, ",") != "2026-12-31,2027-01-31,2027-02-28" {
		t.Fatalf("monthly: %v", s)
	}
	if got := invoicing.PeriodStarts("2026-01-01", "2026-06-01", "P3M", day("2026-01-01"), day("2027-01-01")); len(got) != 2 {
		t.Fatalf("quarterly until June: %v", got)
	}
}
