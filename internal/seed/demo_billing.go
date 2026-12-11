package seed

import (
	"fmt"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's billing: Delaware's sales tax rate, which is zero (DemoTaxRate, Invoicing's); a payment provider account
// on the built-in test provider, which moves no money (DemoPaymentAccount, Payments'); and invoices for the work it
// did, paid, open and overdue (DemoInvoices, Invoicing's). Every ID is fixed: invoices 019b0000-5eed-7000-8043-N,
// their payments -8044-N, the tax rate -8045-1 and the payment account -8046-1.

// TaxRate is a sales tax rate the demo has on file: a country and region, and its percent.
type TaxRate struct {
	ID      typeid.TaxRateID
	Country string
	Region  string
	Percent string
	Label   string
}

// DemoTaxRate is Delaware's: it has no sales tax, so a line there is zero-rated rather than untaxed for want of a
// rate.
var DemoTaxRate = TaxRate{ID: typeid.TaxRateID(fixed(0x45, 1)), Country: "US", Region: "DE", Percent: "0",
	Label: "Delaware (no sales tax)"}

// DemoPaymentAccount is the demo's payment provider account: the built-in test provider, which needs no keys and moves
// no money, where the install offers it (PAYMENTS_TEST_PROVIDER). Payments seeds it only there: a Stripe account would
// need the workspace's own keys, which nothing seeded ever holds.
var DemoPaymentAccount = typeid.PaymentAccountID(fixed(0x46, 1))

// Invoice is one of the demo's invoices to a customer: for a done job, or for lines from the catalog; issued on a
// day, and paid in full, in part, or not yet.
type Invoice struct {
	ID       typeid.InvoiceID
	Customer Customer
	// Job is the done job it bills, its lines the job's; nil for one billed by its Lines.
	Job   *Job
	Lines []InvoiceLine
	Memo  string
	// IssuedOn is the day it was issued, in DemoZone; it's due thirty days after, the workspace's terms.
	IssuedOn time.Time
	// Paid is what's been paid on it: nil for nothing yet.
	Paid *InvoicePayment
}

// InvoiceLine is an invoice's line: a catalog item, and how many.
type InvoiceLine struct {
	Item     Item
	Quantity string
}

// InvoicePayment is a payment recorded on a demo invoice: Amount in cents, 0 for the whole balance; how it was paid
// (card, check, cash, bank), its reference, and when it came in.
type InvoicePayment struct {
	ID         typeid.InvoicePaymentID
	Amount     int64
	Method     string
	Reference  string
	ReceivedOn time.Time
}

// DemoInvoices are the demo's invoices, dated around today in DemoZone: one for each job done the working day before
// today (jobs, as DemoJobs makes them), issued that day, some paid at the door, some by check, the rest open; and a
// dozen for plan visits over the two and a half months before, nearly all paid, one paid in part and two overdue.
// Field service must have the jobs done before Invoicing bills them.
func DemoInvoices(today time.Time, jobs []Job) []Invoice {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	now := today.In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var out []Invoice
	// The plan visits before, oldest first, so the numbers run with the days.
	visit, filter := DemoItems[0], DemoItems[4]
	for i := 11; i >= 0; i-- {
		issued := day.AddDate(0, 0, -(8 + i*6))
		for !workday(issued) {
			issued = issued.AddDate(0, 0, -1)
		}
		c := DemoCustomers[2+i*4]
		inv := Invoice{ID: typeid.InvoiceID(fixed(0x43, 100+i)), Customer: c,
			Lines:    []InvoiceLine{{Item: visit, Quantity: "1"}},
			Memo:     "Seasonal maintenance visit on " + issued.Format("Monday, January 2") + ". Thank you!",
			IssuedOn: issued}
		if i%3 == 0 {
			inv.Lines = append(inv.Lines, InvoiceLine{Item: filter, Quantity: "2"})
		}
		pay := &InvoicePayment{ID: typeid.InvoicePaymentID(fixed(0x44, 100+i)), Method: "card",
			ReceivedOn: issued.AddDate(0, 0, 3+i%9)}
		switch {
		case i == 7 || i == 10:
			pay = nil // overdue: thirty days' terms, and more than that since
		case i == 2:
			pay.Amount, pay.Method, pay.Reference = 5000, "check", fmt.Sprintf("Check %d", 1040+i)
		case i%2 == 1:
			pay.Method, pay.Reference = "check", fmt.Sprintf("Check %d", 1040+i)
		}
		if pay != nil && pay.ReceivedOn.After(day) {
			pay.ReceivedOn = day
		}
		inv.Paid = pay
		out = append(out, inv)
	}
	for _, j := range jobs {
		if j.Status != "done" || len(j.Start) < 10 || j.Start[:10] >= now.Format("2006-01-02") {
			continue
		}
		issued, err := time.Parse("2006-01-02", j.Start[:10])
		if err != nil {
			continue
		}
		n := int(j.ID.UUID()[15]) // the job's number, under 256
		inv := Invoice{ID: typeid.InvoiceID(fixed(0x43, n)), Customer: j.Customer, Job: &j,
			Memo: "For " + j.Summary + " on " + issued.Format("Monday, January 2") + ". Thank you!", IssuedOn: issued}
		switch n % 3 {
		case 0:
			inv.Paid = &InvoicePayment{ID: typeid.InvoicePaymentID(fixed(0x44, n)), Method: "card",
				ReceivedOn: issued}
		case 2:
			inv.Paid = &InvoicePayment{ID: typeid.InvoicePaymentID(fixed(0x44, n)), Method: "check",
				Reference: fmt.Sprintf("Check %d", 2200+n), ReceivedOn: issued}
		}
		out = append(out, inv)
	}
	return out
}
