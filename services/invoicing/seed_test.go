package invoicing_test

import (
	"math/big"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/invoicing"
)

// demo puts the demo's customers, catalog and done jobs in ws's Customers, Catalog and Field service, as their
// seeders do.
func (h *harness) demo(ws typeid.WorkspaceID, jobs []seed.Job) {
	h.people.mu.Lock()
	defer h.people.mu.Unlock()
	h.people.people[ws.UUID()] = map[uuid.UUID]customersclient.Customer{}
	for _, c := range seed.DemoCustomers {
		h.people.people[ws.UUID()][c.ID.UUID()] = customersclient.Customer{ID: c.ID, Kind: "person", Name: c.Name,
			Currency: "USD"}
		h.people.places[ws.UUID()] = append(h.people.places[ws.UUID()], customersclient.Place{ID: c.Place.ID,
			Customer: c.ID, Label: "Home", Address: customersclient.Address{Country: c.Place.Country,
				Lines: c.Place.Lines, Locality: c.Place.Locality, Region: c.Place.Region,
				PostalCode: c.Place.PostalCode}})
	}
	for _, it := range seed.DemoItems {
		h.items.items[it.ID] = catalogclient.Item{ID: it.ID, Kind: it.Kind, Name: it.Name, Active: true,
			UnitPrice: money.Rate{Amount: it.Price, Currency: "USD", Per: it.Per}, TaxBehavior: "exclusive",
			TaxCode: "services"}
	}
	for _, j := range jobs {
		if j.Status != "done" {
			continue
		}
		fj := fieldserviceclient.Job{ID: j.ID, Summary: j.Summary, Status: j.Status, CustomerID: j.Customer.ID,
			PlaceID: j.Customer.Place.ID, Version: 1, Source: "request"}
		for _, l := range j.Lines {
			q, _ := new(big.Rat).SetString(l.Quantity)
			p, _ := new(big.Rat).SetString(l.Item.Price)
			amount, _ := new(big.Rat).Mul(q, p).Float64()
			fj.Lines = append(fj.Lines, fieldserviceclient.Line{ID: l.ID, ItemID: l.Item.ID, Name: l.Item.Name,
				Kind: l.Item.Kind, Quantity: money.Quantity{Value: l.Quantity, Unit: l.Item.Per},
				UnitPrice:   money.Rate{Amount: l.Item.Price, Currency: "USD", Per: l.Item.Per},
				TaxBehavior: "exclusive", TaxCode: "services", Amount: money.Amount{Amount: int64(amount), Currency: "USD"}})
		}
		h.jobs.done[ws.UUID()] = append(h.jobs.done[ws.UUID()], fj)
	}
}

// The demo's invoices are made, issued and paid as the API does it: numbered in order, due on the workspace's terms,
// at Delaware's rate of nothing, some paid, one in part, two overdue, and a job's billed from its lines. Seeding again
// changes none of it, in either mode, and doesn't pay twice. Another workspace sees none of it.
func TestSeeder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	jobs := seed.DemoJobs(today)
	h.demo(typeid.WorkspaceID(ws), jobs)
	want := seed.DemoInvoices(today, jobs)
	sd := h.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}, seed.DemoTaxRate,
		func() []seed.Invoice { return want })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	statuses, overdue, partial := map[string]int{}, 0, 0
	for i, w := range want {
		got := decode[invoicing.Invoice](t, h.want(h.do(ws, http.MethodGet, "/invoices/"+w.ID.String(), ""),
			http.StatusOK))
		statuses[got.Status]++
		if num := "INV-" + pad(i+1); got.Number != num {
			t.Errorf("%s: numbered %q, want %q", w.ID, got.Number, num)
		}
		if got.Total.Amount == 0 || len(got.Lines) == 0 {
			t.Errorf("%s: total %d, %d lines", got.Number, got.Total.Amount, len(got.Lines))
		}
		for _, l := range got.Lines {
			if l.Tax.Amount != 0 || l.TaxReason != "zero_rated" {
				t.Errorf("%s: a line taxed %d, %s", got.Number, l.Tax.Amount, l.TaxReason)
			}
		}
		if got.Status == invoicing.StatusOpen && got.DueOn != nil && *got.DueOn < today.Format(time.DateOnly) {
			overdue++
		}
		if got.Status == invoicing.StatusOpen && got.AmountPaid.Amount > 0 {
			partial++
		}
		if w.Paid != nil && w.Paid.Amount == 0 && got.Status != invoicing.StatusPaid {
			t.Errorf("%s: %s, paid in full by the seed", got.Number, got.Status)
		}
	}
	if overdue != 2 || partial != 1 || statuses[invoicing.StatusPaid] == 0 {
		t.Errorf("%v: %d overdue, %d partly paid", statuses, overdue, partial)
	}
	if got := decode[[]invoicing.Invoice](t, h.do(other, http.MethodGet, "/invoices", "")); len(got) != 0 {
		t.Errorf("another workspace sees %d invoices", len(got))
	}
}

func pad(n int) string {
	s := itoa(int64(n))
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}
