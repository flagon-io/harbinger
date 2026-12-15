package invoicing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tax"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
)

const invoicesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/invoices"

// The statuses an invoice has.
const (
	StatusDraft         = "draft"
	StatusOpen          = "open"
	StatusPaid          = "paid"
	StatusVoid          = "void"
	StatusUncollectible = "uncollectible"
)

// Invoice is an invoice, as the API shows it.
type Invoice struct {
	ID             typeid.InvoiceID  `json:"id" doc:"The invoice's ID."`
	Number         string            `json:"number" doc:"Its number, given when it's issued, in the workspace's own gapless series: empty on a draft." example:"INV-0042"`
	Status         string            `json:"status" enum:"draft,open,paid,void,uncollectible" doc:"draft, still changing; open, issued and owed; paid, its payments and credits cover it; void, cancelled; or uncollectible, written off." example:"open"`
	Customer       typeid.CustomerID `json:"customer_id" doc:"Who it's to."`
	CustomerName   string            `json:"customer_name" doc:"The customer's name, as it was when the invoice was made." example:"Avery Example"`
	Place          *Place            `json:"place" doc:"Where the work was done, which its tax is worked out for; null when the customer has no place."`
	Currency       string            `json:"currency" doc:"Its currency, ISO 4217's code." example:"USD"`
	TaxBehavior    string            `json:"tax_behavior" enum:"exclusive,inclusive" doc:"Whether its lines' prices are before tax (exclusive, tax added) or include it (inclusive)." example:"exclusive"`
	Source         Source            `json:"source" doc:"What made it."`
	Memo           string            `json:"memo" doc:"A note shown on it." example:"Thank you for your business."`
	IssuedOn       *string           `json:"issued_on" format:"date" doc:"When it was issued, or null for a draft." example:"2026-12-10"`
	DueOn          *string           `json:"due_on" format:"date" doc:"When it's due: set on issue from the workspace's terms, unless given." example:"2027-01-09"`
	Subtotal       money.Amount      `json:"subtotal" doc:"Its lines' taxable amounts."`
	TaxTotal       money.Amount      `json:"tax_total" doc:"Its lines' taxes, each rounded on its own."`
	Total          money.Amount      `json:"total" doc:"What the customer pays: subtotal and tax."`
	AmountPaid     money.Amount      `json:"amount_paid" doc:"Payments applied to it."`
	AmountCredited money.Amount      `json:"amount_credited" doc:"Its credit notes' totals."`
	Balance        money.Amount      `json:"balance" doc:"What's left to pay: total less what's paid and credited."`
	Autopay        Autopay           `json:"autopay" doc:"Autopay on it."`
	Lines          []Line            `json:"lines" nullable:"false" doc:"Its lines, in order."`
	Payments       []AppliedPayment  `json:"payments" nullable:"false" doc:"Payments applied to it, oldest first."`
	CreditNotes    []CreditNote      `json:"credit_notes" nullable:"false" doc:"Its credit notes, oldest first."`
	Charges        []ChargeAttempt   `json:"charges" nullable:"false" doc:"Each charge of a payment method on file for it, autopay's and by hand, oldest first."`
	Version        int32             `json:"version" doc:"Its version: its ETag." example:"3"`
	CreatedAt      time.Time         `json:"created_at" doc:"When it was made." example:"2026-12-10T15:04:05Z"`
	PaidAt         *time.Time        `json:"paid_at" doc:"When it was paid in full, or null." example:"2026-12-11T15:04:05Z"`
	VoidedAt       *time.Time        `json:"voided_at" doc:"When it was voided, or null." example:"2026-12-11T15:04:05Z"`
}

// Place is where work was done, as an invoice keeps it.
type Place struct {
	ID         *typeid.PlaceID `json:"id" doc:"The customer's place, or null."`
	Country    string          `json:"country" doc:"Its country, ISO 3166-1 alpha-2." example:"US"`
	Region     string          `json:"region" doc:"Its region's code: a state, a province." example:"DE"`
	PostalCode string          `json:"postal_code" doc:"Its postal code." example:"19801"`
	Line       string          `json:"line" doc:"Its address, on one line." example:"1 Example Way, Wilmington, DE 19801"`
}

// Source is what made an invoice.
type Source struct {
	Kind string `json:"kind" enum:"manual,job,visit,agreement,late_fee" doc:"manual, made by hand; job, from a done job; visit, from a completed visit; agreement, an agreement's period; late_fee, a late fee on another invoice." example:"job"`
	Key  string `json:"key" doc:"What it was made from: a job's or a visit's ID, an agreement's ID and its period's start, or the late invoice's ID. Empty for manual." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
}

// Autopay is autopay on an invoice.
type Autopay struct {
	Status   string     `json:"status" enum:"off,scheduled,processing,succeeded,stopped" doc:"off; scheduled, an attempt due at next_attempt_at; processing, a bank debit on its way; succeeded; or stopped: a hard decline, its retries spent, or nothing to charge." example:"scheduled"`
	Attempts int32      `json:"attempts" doc:"How many times it has charged." example:"1"`
	NextAt   *time.Time `json:"next_attempt_at" doc:"When it charges next, or null." example:"2026-12-13T15:04:05Z"`
}

// Line is an invoice's line.
type Line struct {
	ID          typeid.InvoiceLineID `json:"id" doc:"The line's ID."`
	Kind        string               `json:"kind" enum:"item,free,late_fee" doc:"item, from the catalog; free, written in; or late_fee." example:"item"`
	Item        *typeid.ItemID       `json:"item_id" doc:"The catalog item, or null."`
	Description string               `json:"description" doc:"What it's for." example:"Seasonal tune-up"`
	Quantity    money.Quantity       `json:"quantity" doc:"How many."`
	UnitPrice   money.Rate           `json:"unit_price" doc:"The price of one."`
	Amount      money.Amount         `json:"amount" doc:"Quantity at the unit price, rounded half to even: before tax when exclusive, with it when inclusive."`
	TaxCode     string               `json:"tax_code" doc:"What it is, for tax: empty for the default." example:"services"`
	TaxRate     *string              `json:"tax_rate" doc:"Its tax rate, a decimal percent, or null with no rate on file where the work was done." example:"0"`
	TaxReason   string               `json:"tax_reason" enum:"taxable,zero_rated,not_registered,exempt" doc:"Why it's taxed as it is: taxable; zero_rated, a rate of zero there; not_registered, no rate on file there." example:"zero_rated"`
	Taxable     money.Amount         `json:"taxable" doc:"The amount taxed."`
	Tax         money.Amount         `json:"tax" doc:"Its tax, rounded half to even on its own."`
}

// AppliedPayment is a payment applied to an invoice.
type AppliedPayment struct {
	ID         typeid.InvoicePaymentID `json:"id" doc:"The applied payment's ID."`
	Amount     money.Amount            `json:"amount" doc:"How much."`
	Method     string                  `json:"method" enum:"card,bank,cash,check,other" doc:"How it was paid." example:"card"`
	Payment    *typeid.PaymentID       `json:"payment_id" doc:"The payment taken through payments, or null for one recorded by hand."`
	Reference  string                  `json:"reference" doc:"A check's number, a transfer's reference." example:"Check 1042"`
	ReceivedOn string                  `json:"received_on" format:"date" doc:"When it was received." example:"2026-12-10"`
	CreatedAt  time.Time               `json:"created_at" doc:"When it was recorded." example:"2026-12-10T15:04:05Z"`
}

// CreditNote is a credit note revising an issued invoice.
type CreditNote struct {
	ID        typeid.CreditNoteID `json:"id" doc:"The credit note's ID."`
	Number    string              `json:"number" doc:"Its number, in its own series." example:"CN-0003"`
	Reason    string              `json:"reason" doc:"Why." example:"Visit cut short"`
	Subtotal  money.Amount        `json:"subtotal" doc:"The amounts credited."`
	TaxTotal  money.Amount        `json:"tax_total" doc:"The tax credited, at the invoice's own rates."`
	Total     money.Amount        `json:"total" doc:"What it takes off the invoice."`
	Lines     []CreditLine        `json:"lines" nullable:"false" doc:"Each line credited."`
	CreatedAt time.Time           `json:"created_at" doc:"When it was made." example:"2026-12-10T15:04:05Z"`
}

// CreditLine is a credit note's line: part or all of an invoice's line.
type CreditLine struct {
	Line        typeid.InvoiceLineID `json:"invoice_line_id" doc:"The invoice's line."`
	Description string               `json:"description" doc:"The line's description." example:"Seasonal tune-up"`
	Amount      int64                `json:"amount" doc:"The amount credited, in the line's terms (before tax when exclusive), minor units." example:"2500"`
	Tax         int64                `json:"tax" doc:"The tax credited, at the line's rate, minor units." example:"0"`
}

// ChargeAttempt is a charge of a payment method on file for an invoice.
type ChargeAttempt struct {
	Autopay     bool              `json:"autopay" doc:"Whether autopay made it." example:"true"`
	Payment     *typeid.PaymentID `json:"payment_id" doc:"The payment, once asked for."`
	Status      string            `json:"status" enum:"pending,processing,succeeded,failed" doc:"How it stands." example:"failed"`
	FailureCode string            `json:"failure_code" doc:"Why it failed, as the provider says." example:"insufficient_funds"`
	Decline     string            `json:"decline" doc:"soft or hard, for a failure." example:"soft"`
	CreatedAt   time.Time         `json:"created_at" doc:"When it was made." example:"2026-12-10T15:04:05Z"`
}

// InvoiceChange is an invoice in the changes feed: a deleted draft is a tombstone.
type InvoiceChange struct {
	Invoice
	DeletedAt *time.Time `json:"deleted_at" doc:"When the draft was deleted, or null." example:"2026-12-10T15:04:05Z"`
}

func date(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

// view is an invoice with everything shown with it.
type view struct {
	row      store.InvoicingInvoice
	lines    []store.InvoicingInvoiceLine
	payments []store.InvoicingInvoicePayment
	credits  []store.InvoicingCreditNote
	attempts []store.InvoicingChargeAttempt
}

func load(ctx context.Context, q *store.Queries, rows []store.InvoicingInvoice) ([]view, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	out := make([]view, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	lines, err := q.LinesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	pays, err := q.PaymentsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	credits, err := q.CreditNotesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	attempts, err := q.AttemptsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		v := view{row: r}
		for _, l := range lines {
			if l.InvoiceID == r.ID {
				v.lines = append(v.lines, l)
			}
		}
		for _, p := range pays {
			if p.InvoiceID == r.ID {
				v.payments = append(v.payments, p)
			}
		}
		for _, c := range credits {
			if c.InvoiceID == r.ID {
				v.credits = append(v.credits, c)
			}
		}
		for _, a := range attempts {
			if a.InvoiceID == r.ID {
				v.attempts = append(v.attempts, a)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func balanceOf(r store.InvoicingInvoice) int64 { return r.Total - r.AmountPaid - r.AmountCredited }

func toInvoice(v view) Invoice {
	r := v.row
	amt := func(n int64) money.Amount { return money.Amount{Amount: n, Currency: r.Currency} }
	out := Invoice{ID: typeid.InvoiceID(r.ID), Status: r.Status, Customer: typeid.CustomerID(r.CustomerID),
		CustomerName: r.CustomerName, Currency: r.Currency, TaxBehavior: r.TaxBehavior,
		Source: Source{Kind: r.SourceKind}, Memo: r.Memo, IssuedOn: date(r.IssuedOn), DueOn: date(r.DueOn),
		Subtotal: amt(r.Subtotal), TaxTotal: amt(r.TaxTotal), Total: amt(r.Total), AmountPaid: amt(r.AmountPaid),
		AmountCredited: amt(r.AmountCredited), Balance: amt(balanceOf(r)),
		Autopay: Autopay{Status: r.AutopayStatus, Attempts: r.AutopayAttempts, NextAt: r.AutopayNextAt},
		Lines:   []Line{}, Payments: []AppliedPayment{}, CreditNotes: []CreditNote{}, Charges: []ChargeAttempt{},
		Version: r.Version, CreatedAt: r.CreatedAt.UTC(), PaidAt: r.PaidAt, VoidedAt: r.VoidedAt}
	if r.Number != nil {
		out.Number = *r.Number
	}
	if r.SourceKey != nil {
		out.Source.Key = *r.SourceKey
	}
	if r.Place != nil {
		var p Place
		if json.Unmarshal(r.Place, &p) == nil {
			if r.PlaceID != nil {
				id := typeid.PlaceID(*r.PlaceID)
				p.ID = &id
			}
			out.Place = &p
		}
	}
	for _, l := range v.lines {
		line := Line{ID: typeid.InvoiceLineID(l.ID), Kind: l.Kind, Description: l.Description,
			Quantity:  money.Quantity{Value: l.Quantity, Unit: l.Unit},
			UnitPrice: money.Rate{Amount: l.UnitPrice, Currency: r.Currency, Per: l.Unit}, Amount: amt(l.Amount),
			TaxCode: l.TaxCode, TaxRate: l.TaxPercent, TaxReason: l.TaxReason, Taxable: amt(l.Taxable),
			Tax: amt(l.Tax)}
		if l.ItemID != nil {
			id := typeid.ItemID(*l.ItemID)
			line.Item = &id
		}
		out.Lines = append(out.Lines, line)
	}
	for _, p := range v.payments {
		ap := AppliedPayment{ID: typeid.InvoicePaymentID(p.ID), Amount: amt(p.Amount), Method: p.Method,
			Reference: p.Reference, ReceivedOn: p.ReceivedOn.Format(time.DateOnly), CreatedAt: p.CreatedAt.UTC()}
		if p.PaymentID != nil {
			id := typeid.PaymentID(*p.PaymentID)
			ap.Payment = &id
		}
		out.Payments = append(out.Payments, ap)
	}
	for _, c := range v.credits {
		cn := CreditNote{ID: typeid.CreditNoteID(c.ID), Number: c.Number, Reason: c.Reason, Subtotal: amt(c.Subtotal),
			TaxTotal: amt(c.TaxTotal), Total: amt(c.Total), Lines: []CreditLine{}, CreatedAt: c.CreatedAt.UTC()}
		_ = json.Unmarshal(c.Lines, &cn.Lines) // written by us
		out.CreditNotes = append(out.CreditNotes, cn)
	}
	for _, a := range v.attempts {
		ca := ChargeAttempt{Autopay: a.Autopay, Status: a.Status, CreatedAt: a.CreatedAt.UTC()}
		if a.PaymentID != nil {
			id := typeid.PaymentID(*a.PaymentID)
			ca.Payment = &id
		}
		if a.FailureCode != nil {
			ca.FailureCode = *a.FailureCode
		}
		if a.Decline != nil {
			ca.Decline = *a.Decline
		}
		out.Charges = append(out.Charges, ca)
	}
	return out
}

func (s *Service) registerInvoices(api huma.API) {
	read, write := auth.Workspace(scope.InvoicesRead), auth.Workspace(scope.InvoicesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice", Method: http.MethodPost, Path: invoicesPath, Tags: tags, Security: write,
		DefaultStatus: http.StatusCreated,
		Extensions:    httpapi.Permission("invoicing.invoice:create", httpapi.App(App), httpapi.Tool()),
		Summary:       "Create an invoice",
		Description: "Makes a draft invoice to a customer: lines from catalog items (their name, price and tax code " +
			"unless given) or written in, or every line of a done job (`job_id`), each at the price it was added " +
			"at. Each line's tax is worked out where the work was done (the place given, or the customer's first), " +
			"from the workspace's tax rates, and rounded on its own, half to even; the tax is an estimate until " +
			"the invoice is issued. A job is invoiced once: another invoice for it is 409. Send `id` to give it the " +
			"ID you made, and an `Idempotency-Key` to retry safely.",
	}), s.createInvoice)
	huma.Register(api, huma.Operation{
		OperationID: "list-invoices", Method: http.MethodGet, Path: invoicesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App), httpapi.Tool(),
			httpapi.AppPage("invoices")),
		Summary: "List invoices",
		Description: "Invoices, newest first, each with its lines, payments and credit notes. Filter by `status`, " +
			"which may repeat, by `customer_id`, by `overdue` (open and past due today), or by `q`, in the " +
			"number or the customer's name. Reads only.",
	}, s.listInvoices)
	huma.Register(api, huma.Operation{
		OperationID: "list-invoice-changes", Method: http.MethodGet, Path: invoicesPath + "/changes", Tags: tags,
		Security: read,
		Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App),
			httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "Follow changes to invoices",
		Description: "Every invoice made or changed since the cursor, in the order they were made, a deleted draft " +
			"as a tombstone (`deleted_at` set): start with no cursor, then follow `Link`, on every page: an empty " +
			"page means you're caught up.",
	}, s.invoiceChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-invoice", Method: http.MethodGet, Path: invoicesPath + "/{invoiceId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App), httpapi.Tool()),
		Summary:     "Get an invoice",
		Description: "An invoice, with its lines, payments, credit notes and charges. Another workspace's is 404. Reads only.",
	}, s.getInvoice)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-invoice", Method: http.MethodPatch, Path: invoicesPath + "/{invoiceId}", Tags: tags,
		Security: write, Extensions: httpapi.Permission("invoicing.invoice:edit", httpapi.App(App), httpapi.Tool()),
		Summary: "Change a draft invoice",
		Description: "Changes a draft, as a JSON merge patch: its memo, due date, place, or its lines, which " +
			"replace them all and are taxed again. An issued invoice never changes: revise it with a credit note " +
			"(422). Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.updateInvoice)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-invoice", Method: http.MethodDelete, Path: invoicesPath + "/{invoiceId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("invoicing.invoice:delete", httpapi.App(App), httpapi.Tool()),
		Summary:    "Delete a draft invoice",
		Description: "Deletes a draft: what it was made from may be invoiced again. An issued invoice is voided " +
			"instead (422). Idempotent: one already gone is 204.",
	}), s.deleteInvoice)
}

// lineIn is a line as a create or a change sends it.
type lineIn struct {
	Item        *typeid.ItemID  `json:"item_id,omitempty" required:"false" doc:"A catalog item: its name, price, tax code and tax behavior are the line's unless given."`
	Description string          `json:"description,omitempty" required:"false" maxLength:"500" doc:"What it's for: required without an item." example:"Seasonal tune-up"`
	Quantity    *money.Quantity `json:"quantity,omitempty" required:"false" doc:"How many: one of the price's unit when not given."`
	UnitPrice   *money.Rate     `json:"unit_price,omitempty" required:"false" doc:"The price of one: required without an item."`
	TaxCode     *string         `json:"tax_code,omitempty" required:"false" maxLength:"64" doc:"What it is, for tax: the item's, or the default, when not given." example:"services"`
}

// draftLine is a line priced, before tax.
type draftLine struct {
	kind        string
	item        *uuid.UUID
	description string
	quantity    money.Quantity
	unitPrice   money.Rate
	amount      int64
	taxCode     string
	behavior    string
}

// priced is a draft's lines, priced and taxed.
type priced struct {
	lines    []draftLine
	taxes    []tax.Taxed
	rates    []tax.Rate
	behavior string
	subtotal int64
	taxTotal int64
	total    int64
}

// price prices lines in currency, reading the catalog for items.
func (s *Service) price(ctx context.Context, in []lineIn, currency string) ([]draftLine, error) {
	var ids []typeid.ItemID
	for _, l := range in {
		if l.Item != nil {
			ids = append(ids, *l.Item)
		}
	}
	items := map[typeid.ItemID]catalogItem{}
	if len(ids) > 0 {
		found, err := s.catalog.Items(ctx, ids)
		if err != nil {
			return nil, err
		}
		for id, it := range found {
			items[id] = catalogItem{name: it.Name, price: it.UnitPrice, code: it.TaxCode, behavior: it.TaxBehavior}
		}
	}
	out := make([]draftLine, 0, len(in))
	for i, l := range in {
		at := fmt.Sprintf("body.lines[%d]", i)
		d := draftLine{kind: "free", description: strings.TrimSpace(l.Description), behavior: tax.Exclusive}
		if l.Item != nil {
			it, ok := items[*l.Item]
			if !ok {
				return nil, httpapi.Invalid(at+".item_id", "isn't one of the workspace's catalog items")
			}
			u := l.Item.UUID()
			d.kind, d.item, d.unitPrice, d.taxCode = "item", &u, it.price, it.code
			if it.behavior != "" {
				d.behavior = it.behavior
			}
			if d.description == "" {
				d.description = it.name
			}
		}
		if l.UnitPrice != nil {
			d.unitPrice = *l.UnitPrice
		}
		if l.TaxCode != nil {
			d.taxCode = *l.TaxCode
		}
		if d.description == "" {
			return nil, httpapi.Invalid(at+".description", "is required for a line without an item")
		}
		if d.unitPrice.Currency == "" {
			return nil, httpapi.Invalid(at+".unit_price", "is required for a line without an item")
		}
		if d.unitPrice.Currency != currency {
			return nil, httpapi.Invalid(at+".unit_price", "isn't in the invoice's currency, "+currency)
		}
		d.quantity = money.Quantity{Value: "1", Unit: d.unitPrice.Per}
		if l.Quantity != nil {
			d.quantity = *l.Quantity
		}
		amount, err := d.unitPrice.Times(d.quantity)
		if err != nil {
			return nil, httpapi.Invalid(at+".quantity", "isn't a quantity of the price's unit: "+err.Error())
		}
		d.amount = amount.Amount
		out = append(out, d)
	}
	return out, nil
}

type catalogItem struct {
	name     string
	price    money.Rate
	code     string
	behavior string
}

// taxed works lines' taxes out at place, on a date, and totals them. A document's lines share one tax behavior.
func (s *Service) taxed(ctx context.Context, lines []draftLine, place *Place, on time.Time) (priced, error) {
	p := priced{lines: lines, behavior: tax.Exclusive}
	for i, l := range lines {
		if i == 0 {
			p.behavior = l.behavior
		} else if l.behavior != p.behavior {
			return p, httpapi.Invalid(fmt.Sprintf("body.lines[%d]", i), "has prices "+l.behavior+" of tax, and "+
				"the invoice's others "+p.behavior+": an invoice's lines are all one or the other")
		}
	}
	asked := make([]tax.Line, 0, len(lines))
	for _, l := range lines {
		asked = append(asked, tax.Line{Amount: money.Amount{Amount: l.amount, Currency: l.unitPrice.Currency},
			Behavior: l.behavior, Code: l.taxCode})
	}
	where := tax.Place{}
	if place != nil {
		where = tax.Place{Country: place.Country, Region: place.Region, PostalCode: place.PostalCode}
	}
	rates, err := s.tax.Rates(ctx, where, on.Format(time.DateOnly), asked)
	if err != nil {
		return p, err
	}
	p.rates = rates
	for i, l := range lines {
		t, err := tax.Apply(l.amount, l.behavior, rates[i].Percent)
		if err != nil {
			return p, err
		}
		p.taxes = append(p.taxes, t)
		p.subtotal += t.Taxable
		p.taxTotal += t.Tax
		p.total += t.Total
	}
	return p, nil
}

// writeLines replaces an invoice's lines with p's.
func writeLines(ctx context.Context, q *store.Queries, invoice uuid.UUID, p priced) error {
	if err := q.DeleteLines(ctx, invoice); err != nil {
		return err
	}
	for i, l := range p.lines {
		params := store.AddLineParams{ID: uuid.NewV7(), InvoiceID: invoice, Position: int32(i), Kind: l.kind,
			ItemID: l.item, Description: l.description, Quantity: l.quantity.Value, Unit: l.quantity.Unit,
			UnitPrice: l.unitPrice.Amount, Amount: l.amount, TaxCode: l.taxCode, TaxReason: p.rates[i].Reason,
			Taxable: p.taxes[i].Taxable, Tax: p.taxes[i].Tax}
		if p.rates[i].Reason != tax.NotRegistered {
			percent := p.rates[i].Percent
			params.TaxPercent = &percent
		}
		if err := q.AddLine(ctx, params); err != nil {
			return err
		}
	}
	return nil
}

// whereFor is where a customer's work was done: the place named, which must be theirs, or their first.
func (s *Service) whereFor(ctx context.Context, customer uuid.UUID, place *uuid.UUID) (*Place, *uuid.UUID, error) {
	ws := workspaceOf(ctx)
	var places []customersclient.Place
	var err error
	if place != nil {
		places, err = s.customers.Places(ctx, ws, []uuid.UUID{*place}, nil)
	} else {
		places, err = s.customers.Places(ctx, ws, nil, []uuid.UUID{customer})
	}
	if err != nil {
		return nil, nil, err
	}
	for _, p := range places {
		if p.Customer.UUID() != customer {
			continue
		}
		id := p.ID.UUID()
		a := p.Address
		line := strings.Join(append(slices.Clone(a.Lines), strings.TrimSpace(a.Locality+", "+a.Region+" "+a.PostalCode)), ", ")
		return &Place{Country: a.Country, Region: a.Region, PostalCode: a.PostalCode, Line: line}, &id, nil
	}
	if place != nil {
		return nil, nil, httpapi.Invalid("body.place_id", "isn't one of the customer's places")
	}
	return nil, nil, nil
}

type createInvoiceInput struct {
	httpapi.InWorkspace
	Body struct {
		ID       *typeid.InvoiceID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: an invoice_ TypeID over a UUIDv7."`
		Customer typeid.CustomerID `json:"customer_id" doc:"Who it's to: with a job, the job's customer."`
		Place    *typeid.PlaceID   `json:"place_id,omitempty" required:"false" doc:"Where the work was done, for its tax: the job's, or the customer's first place, when not given."`
		Job      *typeid.JobID     `json:"job_id,omitempty" required:"false" doc:"A done job to invoice: its lines become the invoice's, at the prices they were added at."`
		Currency string            `json:"currency,omitempty" required:"false" pattern:"^[A-Z]{3}$" doc:"Its currency: the customer's, or the lines', when not given." example:"USD"`
		Memo     string            `json:"memo,omitempty" required:"false" maxLength:"2000" doc:"A note shown on it." example:"Thank you for your business."`
		DueOn    *string           `json:"due_on,omitempty" required:"false" format:"date" doc:"When it's due: the workspace's terms from its issue when not given." example:"2027-01-09"`
		Lines    []lineIn          `json:"lines,omitempty" required:"false" maxItems:"200" doc:"Its lines, in order: with a job, after the job's."`
	}
}

type invoiceOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The invoice's version, quoted: send it in If-Match."`
	Body   Invoice
}

// draftArgs are what a draft is made from, by hand or by a batch.
type draftArgs struct {
	id         uuid.UUID
	customer   uuid.UUID
	place      *uuid.UUID
	currency   string
	memo       string
	dueOn      *time.Time
	lines      []lineIn
	sourceKind string
	sourceKey  string
	// prepriced are lines already priced (a job's, a visit's), before lines.
	prepriced []draftLine
}

var errSourceTaken = huma.Error409Conflict("That's invoiced already: void its invoice, or delete its draft, first.")

// makeDraft makes a draft invoice. It answers the invoice and whether it was made now (false: the same one again).
func (s *Service) makeDraft(ctx context.Context, a draftArgs) (store.InvoicingInvoice, bool, error) {
	found, err := s.customers.Lookup(ctx, workspaceOf(ctx), []uuid.UUID{a.customer})
	if err != nil {
		return store.InvoicingInvoice{}, false, err
	}
	c, ok := found[a.customer]
	if !ok || c.Deleted {
		return store.InvoicingInvoice{}, false, huma.Error404NotFound("We couldn't find that customer.")
	}
	currency := a.currency
	if currency == "" {
		currency = c.Currency
	}
	if currency == "" && len(a.prepriced) > 0 {
		currency = a.prepriced[0].unitPrice.Currency
	}
	if currency == "" {
		for _, l := range a.lines {
			if l.UnitPrice != nil {
				currency = l.UnitPrice.Currency
				break
			}
		}
	}
	if currency == "" {
		return store.InvoicingInvoice{}, false, httpapi.Invalid("body.currency", "is required: the customer has none")
	}
	lines, err := s.price(ctx, a.lines, currency)
	if err != nil {
		return store.InvoicingInvoice{}, false, err
	}
	for i, l := range a.prepriced {
		if l.unitPrice.Currency != currency {
			return store.InvoicingInvoice{}, false, httpapi.Invalid(fmt.Sprintf("lines[%d]", i),
				"isn't in the invoice's currency, "+currency)
		}
	}
	lines = append(slices.Clone(a.prepriced), lines...)
	where, placeID, err := s.whereFor(ctx, a.customer, a.place)
	if err != nil {
		return store.InvoicingInvoice{}, false, err
	}
	p, err := s.taxed(ctx, lines, where, s.today())
	if err != nil {
		return store.InvoicingInvoice{}, false, err
	}
	params := store.CreateInvoiceParams{ID: a.id, CustomerID: a.customer, CustomerName: c.Name, PlaceID: placeID,
		Currency: currency, TaxBehavior: p.behavior, SourceKind: a.sourceKind, Memo: a.memo, DueOn: a.dueOn,
		Subtotal: p.subtotal, TaxTotal: p.taxTotal, Total: p.total, CreatedBy: who(ctx)}
	if where != nil {
		params.Place, _ = json.Marshal(where)
	}
	if a.sourceKey != "" {
		params.SourceKey = &a.sourceKey
	}
	var row store.InvoicingInvoice
	made := true
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		row, err = q.CreateInvoice(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// Its ID is taken (the same create again answers it), or what it's made from is invoiced already.
			have, err := q.AnyInvoice(ctx, a.id)
			if err == nil {
				if have.CustomerID != a.customer || have.SourceKind != a.sourceKind {
					return httpapi.IDTaken()
				}
				row, made = have, false
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			return errSourceTaken
		}
		if err != nil {
			return err
		}
		return writeLines(ctx, q, row.ID, p)
	})
	return row, made, err
}

func (s *Service) createInvoice(ctx context.Context, in *createInvoiceInput) (*invoiceOutput, error) {
	b := in.Body
	a := draftArgs{id: uuid.NewV7(), customer: b.Customer.UUID(), currency: b.Currency, memo: strings.TrimSpace(b.Memo),
		lines: b.Lines, sourceKind: "manual"}
	if b.ID != nil {
		a.id = b.ID.UUID()
		if err := httpapi.CheckClientID(a.id, "body.id"); err != nil {
			return nil, err
		}
	}
	if b.Place != nil {
		p := b.Place.UUID()
		a.place = &p
	}
	if b.DueOn != nil {
		d, err := time.Parse(time.DateOnly, *b.DueOn)
		if err != nil {
			return nil, httpapi.Invalid("body.due_on", "must be a date, YYYY-MM-DD")
		}
		a.dueOn = &d
	}
	if b.Job != nil {
		jobs, err := s.jobs.Jobs(ctx, []typeid.JobID{*b.Job})
		if err != nil {
			return nil, err
		}
		j, ok := jobs[*b.Job]
		if !ok {
			return nil, httpapi.Invalid("body.job_id", "isn't one of the workspace's jobs")
		}
		if j.Status != "done" {
			return nil, httpapi.Invalid("body.job_id", "isn't done: a job is invoiced once it's done")
		}
		a.customer, a.sourceKind, a.sourceKey = j.CustomerID.UUID(), "job", j.ID.String()
		if a.place == nil && !j.PlaceID.IsZero() {
			p := j.PlaceID.UUID()
			a.place = &p
		}
		a.prepriced = jobLines(j.Lines)
	}
	if len(a.lines) == 0 && len(a.prepriced) == 0 {
		return nil, httpapi.Invalid("body.lines", "an invoice needs a line, or a job")
	}
	row, made, err := s.makeDraft(ctx, a)
	if err != nil {
		return nil, err
	}
	status := http.StatusCreated
	if !made {
		status = http.StatusOK
	}
	return s.answer(ctx, row.ID, status)
}

// answer is an invoice, read again, as an operation answers it.
func (s *Service) answer(ctx context.Context, id uuid.UUID, status int) (*invoiceOutput, error) {
	var v []view
	err := s.run(ctx, func(q *store.Queries) error {
		row, err := q.AnyInvoice(ctx, id)
		if err != nil {
			return err
		}
		v, err = load(ctx, q, []store.InvoicingInvoice{row})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &invoiceOutput{Status: status, ETag: httpapi.VersionTag(v[0].row.Version), Body: toInvoice(v[0])}, nil
}

type listInvoicesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Status   []string          `query:"status" enum:"draft,open,paid,void,uncollectible" doc:"Only invoices in these statuses: repeat it for more than one."`
	Customer typeid.CustomerID `query:"customer_id" required:"false" doc:"Only this customer's invoices."`
	Overdue  bool              `query:"overdue" doc:"Only open invoices past their due date." example:"true"`
	Q        string            `query:"q" maxLength:"200" doc:"Only invoices whose number or customer's name has this." example:"INV-00"`
}

type listInvoicesOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Invoice `nullable:"false"`
}

type createdKey struct {
	Created time.Time `json:"c"`
	ID      uuid.UUID `json:"i"`
}

func (s *Service) listInvoices(ctx context.Context, in *listInvoicesInput) (*listInvoicesOutput, error) {
	var after createdKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListInvoicesParams{Statuses: in.Status, RowLimit: in.Fetch()}
	if params.Statuses == nil {
		params.Statuses = []string{}
	}
	if !in.Customer.IsZero() {
		c := in.Customer.UUID()
		params.CustomerID = &c
	}
	if in.Overdue {
		t := s.today()
		params.OverdueOn = &t
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	if ok {
		params.AfterCreated, params.AfterID = &after.Created, &after.ID
	}
	out := []Invoice{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.ListInvoices(ctx, params)
		if err != nil {
			return err
		}
		if rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.InvoicingInvoice) any {
			return createdKey{Created: r.CreatedAt, ID: r.ID}
		}); err != nil {
			return err
		}
		views, err := load(ctx, q, rows)
		for _, v := range views {
			out = append(out, toInvoice(v))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listInvoicesOutput{Link: link, Body: out}, nil
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type invoiceChangesOutput struct {
	Link string          `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []InvoiceChange `nullable:"false"`
}

func (s *Service) invoiceChanges(ctx context.Context, in *changesInput) (*invoiceChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.InvoiceChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	out := []InvoiceChange{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.InvoiceChanges(ctx, params)
		if err != nil {
			return err
		}
		if rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.InvoicingInvoice) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		}); err != nil {
			return err
		}
		views, err := load(ctx, q, rows)
		for _, v := range views {
			out = append(out, InvoiceChange{Invoice: toInvoice(v), DeletedAt: v.row.DeletedAt})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &invoiceChangesOutput{Link: link, Body: out}, nil
}

type invoiceInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
}

var errNoSuchInvoice = huma.Error404NotFound("We couldn't find that invoice. It may have been deleted, or it's in " +
	"another workspace.")

func (s *Service) getInvoice(ctx context.Context, in *invoiceInput) (*invoiceOutput, error) {
	err := s.run(ctx, func(q *store.Queries) error {
		_, err := q.GetInvoice(ctx, in.InvoiceID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, in.InvoiceID.UUID(), http.StatusOK)
}

type updateInvoiceInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	httpapi.Precondition
	Body struct {
		Memo  httpapi.Patch[string]         `json:"memo" required:"false" maxLength:"2000" doc:"A note shown on it." example:"Thank you."`
		DueOn httpapi.Patch[string]         `json:"due_on" required:"false" format:"date" doc:"When it's due; null for the workspace's terms from its issue." example:"2027-01-09"`
		Place httpapi.Patch[typeid.PlaceID] `json:"place_id" required:"false" doc:"Where the work was done; null for the customer's first place."`
		Lines httpapi.Patch[[]lineIn]       `json:"lines" required:"false" maxItems:"200" doc:"Its lines, replacing them all."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateInvoice(ctx context.Context, in *updateInvoiceInput) (*invoiceOutput, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	var cur view
	err = s.run(ctx, func(q *store.Queries) error {
		row, err := q.GetInvoice(ctx, in.InvoiceID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		if err != nil {
			return err
		}
		v, err := load(ctx, q, []store.InvoicingInvoice{row})
		if err == nil {
			cur = v[0]
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	r := cur.row
	if r.Status != StatusDraft {
		return nil, httpapi.Invalid("path.invoiceId", "is issued, and an issued invoice never changes: revise it "+
			"with a credit note")
	}
	if check && r.Version != want {
		return nil, httpapi.PreconditionFailed()
	}
	b := in.Body
	memo, dueOn, place := r.Memo, r.DueOn, r.PlaceID
	if b.Memo.Set() {
		memo = strings.TrimSpace(b.Memo.Value)
	} else if b.Memo.Null {
		memo = ""
	}
	if b.DueOn.Null {
		dueOn = nil
	} else if b.DueOn.Set() {
		d, err := time.Parse(time.DateOnly, b.DueOn.Value)
		if err != nil {
			return nil, httpapi.Invalid("body.due_on", "must be a date, YYYY-MM-DD")
		}
		dueOn = &d
	}
	if b.Place.Null {
		place = nil
	} else if b.Place.Set() {
		p := b.Place.Value.UUID()
		place = &p
	}
	// The lines as they are, unless replaced; taxed again either way, for the place may have changed.
	var lines []draftLine
	if b.Lines.Set() {
		if lines, err = s.price(ctx, b.Lines.Value, r.Currency); err != nil {
			return nil, err
		}
	} else {
		for _, l := range cur.lines {
			lines = append(lines, draftLine{kind: l.Kind, item: l.ItemID, description: l.Description,
				quantity: money.Quantity{Value: l.Quantity, Unit: l.Unit}, amount: l.Amount, taxCode: l.TaxCode,
				unitPrice: money.Rate{Amount: l.UnitPrice, Currency: r.Currency, Per: l.Unit}, behavior: r.TaxBehavior})
		}
	}
	if len(lines) == 0 {
		return nil, httpapi.Invalid("body.lines", "an invoice needs a line")
	}
	where, placeID, err := s.whereFor(ctx, r.CustomerID, place)
	if err != nil {
		return nil, err
	}
	p, err := s.taxed(ctx, lines, where, s.today())
	if err != nil {
		return nil, err
	}
	params := store.UpdateDraftParams{Memo: memo, DueOn: dueOn, PlaceID: placeID, TaxBehavior: p.behavior,
		Subtotal: p.subtotal, TaxTotal: p.taxTotal, Total: p.total, ID: r.ID}
	if where != nil {
		params.Place, _ = json.Marshal(where)
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		locked, err := q.LockInvoice(ctx, r.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		if err != nil {
			return err
		}
		if locked.Version != r.Version {
			return httpapi.PreconditionFailed() // changed while this was worked out
		}
		if _, err := q.UpdateDraft(ctx, params); err != nil {
			return err
		}
		return writeLines(ctx, q, r.ID, p)
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, r.ID, http.StatusOK)
}

type deleteInvoiceInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	httpapi.Precondition
}

func (s *Service) deleteInvoice(ctx context.Context, in *deleteInvoiceInput) (*struct{}, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		r, err := q.LockInvoice(ctx, in.InvoiceID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.Status != StatusDraft {
			return httpapi.Invalid("path.invoiceId", "is issued: void it instead")
		}
		if check && r.Version != want {
			return httpapi.PreconditionFailed()
		}
		_, err = q.DeleteDraft(ctx, r.ID)
		return err
	})
	return nil, err
}
