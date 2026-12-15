package invoicing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tax"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
)

func (s *Service) registerActions(api huma.API) {
	write := auth.Workspace(scope.InvoicesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice-status-change", Method: http.MethodPost,
		Path: invoicesPath + "/{invoiceId}/status-changes", Tags: tags, Security: write,
		DefaultStatus: http.StatusCreated,
		Extensions:    httpapi.Permission("invoicing.invoice:issue", httpapi.App(App), httpapi.Tool()),
		Summary:       "Issue, void or write off an invoice",
		Description: "Moves an invoice on. `open` issues a draft: it's numbered in the workspace's gapless series, " +
			"its tax worked out again and fixed, its due date set from the workspace's terms unless given, and, " +
			"when its customer has autopay, their default payment method is charged, retried on a soft decline " +
			"on the workspace's schedule. `void` cancels an open invoice with nothing paid on it. " +
			"`uncollectible` writes an open invoice off. Anything else is 422.",
	}), s.changeStatus)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice-payment", Method: http.MethodPost, Path: invoicesPath + "/{invoiceId}/payments",
		Tags: tags, Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("invoicing.invoice:record-payment", httpapi.App(App), httpapi.Tool()),
		Summary:    "Record a payment",
		Description: "Applies a payment received another way (cash, a check, a transfer) to an open invoice, all " +
			"of its balance or part: never more. Paid in full, the invoice is paid. Applied payments are never " +
			"changed. Send `id` to give it the ID you made, and an `Idempotency-Key` to retry safely.",
	}), s.recordPayment)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice-charge", Method: http.MethodPost, Path: invoicesPath + "/{invoiceId}/charges",
		Tags: tags, Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("invoicing.invoice:charge", httpapi.App(App),
			httpapi.NotTool("takes a customer's money: a person decides it")),
		Summary: "Charge a payment method on file",
		Description: "Charges an open invoice's balance to the customer's payment method on file (their default, " +
			"unless one is named), through the workspace's payment provider. Succeeded, the payment is applied; " +
			"a bank debit is processing, and applied once it settles; failed, the reason is kept with the " +
			"invoice. Send an `Idempotency-Key`: the same key never charges twice.",
	}), s.chargeInvoice)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice-credit-note", Method: http.MethodPost,
		Path: invoicesPath + "/{invoiceId}/credit-notes", Tags: tags, Security: write,
		DefaultStatus: http.StatusCreated,
		Extensions:    httpapi.Permission("invoicing.invoice:credit", httpapi.App(App), httpapi.Tool()),
		Summary:       "Credit an invoice",
		Description: "Revises an issued invoice with a credit note, its own record in its own numbered series: " +
			"each line credited, all or part, with its tax at the invoice's own rate, never more than the " +
			"invoice's balance. Credited in full, the invoice is paid. Send `id` to give it the ID you made.",
	}), s.creditInvoice)
}

type statusInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	httpapi.Precondition
	Body struct {
		Status   string  `json:"status" enum:"open,void,uncollectible" doc:"open, to issue a draft; void; or uncollectible." example:"open"`
		IssuedOn *string `json:"issued_on,omitempty" required:"false" format:"date" doc:"Issuing, the date it's issued on: today when not given." example:"2026-12-10"`
	}
}

func (s *Service) changeStatus(ctx context.Context, in *statusInput) (*invoiceOutput, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.InvoiceID.UUID()
	var cur view
	err = s.run(ctx, func(q *store.Queries) error {
		r, err := q.GetInvoice(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		if err != nil {
			return err
		}
		v, err := load(ctx, q, []store.InvoicingInvoice{r})
		if err == nil {
			cur = v[0]
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if check && cur.row.Version != want {
		return nil, httpapi.PreconditionFailed()
	}
	if cur.row.Status == in.Body.Status {
		return s.answer(ctx, id, http.StatusOK) // already there: the same change again
	}
	switch in.Body.Status {
	case StatusOpen:
		on := s.today()
		if in.Body.IssuedOn != nil {
			if on, err = time.Parse(time.DateOnly, *in.Body.IssuedOn); err != nil {
				return nil, httpapi.Invalid("body.issued_on", "must be a date, YYYY-MM-DD")
			}
		}
		err = s.issue(ctx, cur, on)
	case StatusVoid, StatusUncollectible:
		err = s.inTenant(ctx, func(tx pgx.Tx) error {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
			q := store.New(tx)
			r, err := q.LockInvoice(ctx, id)
			if err != nil {
				return err
			}
			if r.Status != StatusOpen {
				return httpapi.Invalid("body.status", "only an open invoice is voided or written off: this one is "+
					r.Status)
			}
			if in.Body.Status == StatusVoid && (r.AmountPaid > 0 || r.AmountCredited > 0) {
				return httpapi.Invalid("body.status", "the invoice has payments or credits applied: credit what's "+
					"left instead")
			}
			_, err = q.MoveInvoice(ctx, store.MoveInvoiceParams{ToStatus: in.Body.Status, ID: id,
				FromStatus: StatusOpen})
			return err
		})
	default:
		return nil, httpapi.Invalid("body.status", "must be open, void or uncollectible")
	}
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, id, http.StatusCreated)
}

// issue issues a draft on a date: taxed again and fixed, numbered, due, and autopay scheduled when the customer has it.
func (s *Service) issue(ctx context.Context, cur view, on time.Time) error {
	r := cur.row
	if r.Status != StatusDraft {
		return httpapi.Invalid("body.status", "only a draft is issued: this one is "+r.Status)
	}
	var where *Place
	if r.Place != nil {
		where = &Place{}
		_ = json.Unmarshal(r.Place, where)
	}
	lines := make([]draftLine, 0, len(cur.lines))
	for _, l := range cur.lines {
		lines = append(lines, draftLine{kind: l.Kind, item: l.ItemID, description: l.Description,
			quantity: money.Quantity{Value: l.Quantity, Unit: l.Unit}, amount: l.Amount, taxCode: l.TaxCode,
			unitPrice: money.Rate{Amount: l.UnitPrice, Currency: r.Currency, Per: l.Unit}, behavior: r.TaxBehavior})
	}
	p, err := s.taxed(ctx, lines, where, on)
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		locked, err := q.LockInvoice(ctx, r.ID)
		if err != nil {
			return err
		}
		if locked.Version != r.Version {
			return httpapi.PreconditionFailed()
		}
		set, err := settings(ctx, q)
		if err != nil {
			return err
		}
		n, err := numbers.Next(ctx, tx, "invoice")
		if err != nil {
			return err
		}
		number := fmt.Sprintf("%s%04d", set.NumberPrefix, n)
		due := r.DueOn
		if due == nil {
			d := on.AddDate(0, 0, int(set.NetDays))
			due = &d
		}
		params := store.IssueInvoiceParams{Number: &number, IssuedOn: &on, DueOn: due, Subtotal: p.subtotal,
			TaxTotal: p.taxTotal, Total: p.total, AutopayStatus: "off", ID: r.ID}
		billing, err := q.CustomerBilling(ctx, []uuid.UUID{r.CustomerID})
		if err != nil {
			return err
		}
		autopay := len(billing) == 1 && billing[0].Autopay && p.total > 0
		if autopay {
			now := s.now()
			params.AutopayStatus, params.AutopayNextAt = "scheduled", &now
		}
		if err := writeLines(ctx, q, r.ID, p); err != nil {
			return err
		}
		issued, err := q.IssueInvoice(ctx, params)
		if err != nil {
			return err
		}
		if _, err := invoicingclient.InvoiceIssued.Record(ctx, tx, s.events, typeid.InvoiceID(issued.ID),
			invoiceEvent(issued), typeid.CustomerID(issued.CustomerID)); err != nil {
			return err
		}
		if autopay {
			_, err = queue.Enqueue(ctx, tx, autopayKind, autopayPayload{Workspace: issued.TenantID, Invoice: issued.ID},
				jobs.Key("autopay:"+issued.ID.String()), jobs.MaxAttempts(20))
			if errors.Is(err, jobs.ErrDuplicate) {
				return nil
			}
		}
		return err
	})
}

func invoiceEvent(r store.InvoicingInvoice) invoicingclient.InvoiceEvent {
	e := invoicingclient.InvoiceEvent{Invoice: typeid.InvoiceID(r.ID), Customer: typeid.CustomerID(r.CustomerID),
		Total:   money.Amount{Amount: r.Total, Currency: r.Currency},
		Balance: money.Amount{Amount: balanceOf(r), Currency: r.Currency}, Status: r.Status}
	if r.Number != nil {
		e.Number = *r.Number
	}
	if r.DueOn != nil {
		e.DueOn = r.DueOn.Format(time.DateOnly)
	}
	return e
}

// applied is a payment to apply to an invoice.
type applied struct {
	id         uuid.UUID
	amount     int64
	method     string
	payment    *uuid.UUID
	reference  string
	receivedOn time.Time
}

var errOverpaid = httpapi.Invalid("body.amount", "is more than the invoice's balance")

// apply applies a payment to an invoice in tx, once: paid in full, the invoice is paid. A payment through payments
// already applied is nothing more.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, invoice uuid.UUID, a applied) error {
	q := store.New(tx)
	r, err := q.LockInvoice(ctx, invoice)
	if err != nil {
		return err
	}
	if r.Status != StatusOpen {
		return httpapi.Invalid("path.invoiceId", "isn't open: a payment is applied to an open invoice")
	}
	if _, err := q.AddPayment(ctx, store.AddPaymentParams{ID: a.id, InvoiceID: invoice, Amount: a.amount,
		Method: a.method, PaymentID: a.payment, Reference: a.reference, ReceivedOn: a.receivedOn,
		CreatedBy: who(ctx)}); errors.Is(err, pgx.ErrNoRows) {
		return nil // applied before
	} else if err != nil {
		return err
	}
	r, err = q.ApplyAmounts(ctx, store.ApplyAmountsParams{Paid: a.amount, ID: invoice})
	if errors.Is(err, pgx.ErrNoRows) {
		return errOverpaid
	}
	if err != nil {
		return err
	}
	err = s.paidOff(ctx, tx, r)
	return err
}

// paidOff moves an invoice with nothing left to pay to paid, with its event.
func (s *Service) paidOff(ctx context.Context, tx pgx.Tx, r store.InvoicingInvoice) error {
	if balanceOf(r) != 0 || r.Status != StatusOpen {
		return nil
	}
	q := store.New(tx)
	r, err := q.MoveInvoice(ctx, store.MoveInvoiceParams{ToStatus: StatusPaid, ID: r.ID, FromStatus: StatusOpen})
	if err != nil {
		return err
	}
	if r.AutopayStatus == "scheduled" || r.AutopayStatus == "processing" {
		if r, err = q.SetAutopay(ctx, store.SetAutopayParams{AutopayStatus: "stopped",
			AutopayAttempts: r.AutopayAttempts, ID: r.ID}); err != nil {
			return err
		}
	}
	_, err = invoicingclient.InvoicePaid.Record(ctx, tx, s.events, typeid.InvoiceID(r.ID), invoiceEvent(r),
		typeid.CustomerID(r.CustomerID))
	return err
}

type recordPaymentInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	Body      struct {
		ID         *typeid.InvoicePaymentID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: an invpay_ TypeID over a UUIDv7."`
		Amount     int64                    `json:"amount" minimum:"1" doc:"How much, in the invoice's currency's minor units." example:"5000"`
		Method     string                   `json:"method" enum:"cash,check,card,bank,other" doc:"How it was paid." example:"check"`
		Reference  string                   `json:"reference,omitempty" required:"false" maxLength:"200" doc:"A check's number, a transfer's reference." example:"Check 1042"`
		ReceivedOn *string                  `json:"received_on,omitempty" required:"false" format:"date" doc:"When it was received: today when not given." example:"2026-12-10"`
	}
}

func (s *Service) recordPayment(ctx context.Context, in *recordPaymentInput) (*invoiceOutput, error) {
	a := applied{id: uuid.NewV7(), amount: in.Body.Amount, method: in.Body.Method,
		reference: strings.TrimSpace(in.Body.Reference), receivedOn: s.today()}
	if in.Body.ID != nil {
		a.id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(a.id, "body.id"); err != nil {
			return nil, err
		}
	}
	if in.Body.ReceivedOn != nil {
		d, err := time.Parse(time.DateOnly, *in.Body.ReceivedOn)
		if err != nil {
			return nil, httpapi.Invalid("body.received_on", "must be a date, YYYY-MM-DD")
		}
		a.receivedOn = d
	}
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if have, err := store.New(tx).GetPayment(ctx, a.id); err == nil {
			if have.InvoiceID != in.InvoiceID.UUID() || have.Amount != a.amount {
				return httpapi.IDTaken()
			}
			return nil // the same payment again
		}
		err := s.apply(ctx, tx, in.InvoiceID.UUID(), a)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, in.InvoiceID.UUID(), http.StatusCreated)
}

type chargeInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	Body      struct {
		Method *typeid.PaymentMethodID `json:"payment_method_id,omitempty" required:"false" doc:"The customer's method on file to charge: their default when not given."`
		Key    string                  `json:"key,omitempty" required:"false" maxLength:"100" doc:"What makes the charge once, should the request be sent again without its Idempotency-Key: a new one for each charge you mean." example:"2026-12-10-first"`
	}
}

// chargeKey is the key a charge is asked for with: one per request, so a retry charges once.
func chargeKey(invoice uuid.UUID, key string) string {
	if key == "" {
		key = uuid.NewV7().String()
	}
	return "charge:" + invoice.String() + ":" + key
}

func (s *Service) chargeInvoice(ctx context.Context, in *chargeInput) (*invoiceOutput, error) {
	id := in.InvoiceID.UUID()
	var r store.InvoicingInvoice
	err := s.run(ctx, func(q *store.Queries) (err error) {
		r, err = q.GetInvoice(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if r.Status != StatusOpen || balanceOf(r) <= 0 {
		return nil, httpapi.Invalid("path.invoiceId", "has nothing to charge: only an open invoice's balance is")
	}
	var method *typeid.PaymentMethodID
	if in.Body.Method != nil {
		method = in.Body.Method
	}
	err = s.attempt(ctx, r, chargeKey(id, in.Body.Key), method, false)
	switch {
	case errors.Is(err, paymentsclient.ErrNoProvider):
		return nil, huma.Error409Conflict("The workspace has no payment provider connected. An owner or admin " +
			"connects one in Settings, Payments.")
	case errors.Is(err, paymentsclient.ErrNoMethod):
		return nil, httpapi.Invalid("body.payment_method_id", "isn't one of the customer's methods on file, or "+
			"the customer has none")
	case err != nil:
		return nil, err
	}
	return s.answer(ctx, id, http.StatusCreated)
}

// attempt charges an invoice's balance through payments, once by key, and applies the answer: a payment succeeded is
// applied; one processing is settled later by the settle job; one failed is recorded, with its event.
func (s *Service) attempt(ctx context.Context, r store.InvoicingInvoice, key string, method *typeid.PaymentMethodID,
	autopay bool) error {
	var at store.InvoicingChargeAttempt
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		at, err = store.New(tx).AddAttempt(ctx, store.AddAttemptParams{InvoiceID: r.ID, Key: key, Autopay: autopay})
		return err
	})
	if err != nil {
		return err
	}
	number := ""
	if r.Number != nil {
		number = *r.Number
	}
	p, err := s.payments.Charge(ctx, paymentsclient.ChargeRequest{Customer: typeid.CustomerID(r.CustomerID),
		Method: method, Amount: money.Amount{Amount: balanceOf(r), Currency: r.Currency}, Key: key,
		Description: strings.TrimSpace("Invoice " + number), Reference: typeid.InvoiceID(r.ID).String()})
	if errors.Is(err, paymentsclient.ErrNoProvider) || errors.Is(err, paymentsclient.ErrNoMethod) {
		code := "no_payment_method"
		if errors.Is(err, paymentsclient.ErrNoProvider) {
			code = "no_payment_provider"
		}
		failed := paymentsclient.Payment{Status: paymentsclient.StatusFailed, FailureCode: code,
			Decline: paymentsclient.DeclineHard, Amount: money.Amount{Amount: balanceOf(r), Currency: r.Currency}}
		if serr := s.settleAttempt(ctx, at, failed); serr != nil {
			return serr
		}
		return err
	}
	if err != nil {
		return err
	}
	return s.settleAttempt(ctx, at, p)
}

// settleAttempt applies a charge's answer to its attempt and invoice.
func (s *Service) settleAttempt(ctx context.Context, at store.InvoicingChargeAttempt, p paymentsclient.Payment) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		params := store.SettleAttemptParams{Status: p.Status, ID: at.ID}
		if !p.ID.IsZero() {
			id := p.ID.UUID()
			params.PaymentID = &id
		}
		if p.Status == paymentsclient.StatusFailed {
			params.FailureCode, params.Decline = &p.FailureCode, &p.Decline
		}
		at2, err := q.SettleAttempt(ctx, params)
		if err != nil {
			return err
		}
		switch p.Status {
		case paymentsclient.StatusSucceeded:
			err = s.apply(ctx, tx, at.InvoiceID, applied{id: uuid.NewV7(), amount: p.Amount.Amount,
				method: methodOf(p.MethodKind), payment: params.PaymentID, reference: p.MethodLabel,
				receivedOn: s.today()})
			if _, ok := errors.AsType[huma.StatusError](err); ok {
				// Paid another way meanwhile, or voided: the payment stays with payments, to refund.
				slog.WarnContext(ctx, "a charge succeeded on an invoice that couldn't take it", "error", err.Error())
				err = nil
			}
			if err == nil && at2.Autopay {
				r, err := q.GetInvoice(ctx, at.InvoiceID)
				if err == nil {
					_, err = q.SetAutopay(ctx, store.SetAutopayParams{AutopayStatus: "succeeded",
						AutopayAttempts: r.AutopayAttempts, ID: r.ID})
				}
				return err
			}
			return err
		case paymentsclient.StatusPending, paymentsclient.StatusProcessing:
			if at2.Autopay {
				r, err := q.GetInvoice(ctx, at.InvoiceID)
				if err != nil {
					return err
				}
				if _, err := q.SetAutopay(ctx, store.SetAutopayParams{AutopayStatus: "processing",
					AutopayAttempts: r.AutopayAttempts, ID: r.ID}); err != nil {
					return err
				}
			}
			_, err = queue.Enqueue(ctx, tx, settleKind, settlePayload{Workspace: workspaceOf(ctx), Attempt: at.ID},
				jobs.Key("settle:"+at.ID.String()), jobs.RunAt(s.now().Add(time.Hour)), jobs.MaxAttempts(60))
			if errors.Is(err, jobs.ErrDuplicate) {
				return nil
			}
			return err
		case paymentsclient.StatusFailed:
			return s.failed(ctx, tx, at2, p)
		}
		return nil
	})
}

// failed records a failed charge: autopay's next attempt, when its schedule has one and the decline is soft, and the
// event.
func (s *Service) failed(ctx context.Context, tx pgx.Tx, at store.InvoicingChargeAttempt, p paymentsclient.Payment) error {
	q := store.New(tx)
	r, err := q.GetInvoice(ctx, at.InvoiceID)
	if err != nil {
		return err
	}
	ev := invoicingclient.PaymentFailedEvent{Invoice: typeid.InvoiceID(r.ID), Customer: typeid.CustomerID(r.CustomerID),
		Amount: p.Amount, FailureCode: p.FailureCode, Decline: p.Decline, Autopay: at.Autopay,
		Attempt: int(r.AutopayAttempts)}
	if r.Number != nil {
		ev.Number = *r.Number
	}
	if !p.ID.IsZero() {
		id := p.ID
		ev.Payment = &id
	}
	if at.Autopay && r.Status == StatusOpen {
		set, err := settings(ctx, q)
		if err != nil {
			return err
		}
		params := store.SetAutopayParams{AutopayStatus: "stopped", AutopayAttempts: r.AutopayAttempts, ID: r.ID}
		if wait, ok := nextAutopay(int(r.AutopayAttempts), p.Decline, set.AutopayRetryDays); ok {
			next := s.now().Add(wait)
			params.AutopayStatus, params.AutopayNextAt, ev.NextAttemptAt = "scheduled", &next, &next
			if _, err := queue.Enqueue(ctx, tx, autopayKind, autopayPayload{Workspace: r.TenantID, Invoice: r.ID},
				jobs.Key("autopay:"+r.ID.String()+":"+fmt.Sprint(r.AutopayAttempts+1)), jobs.RunAt(next),
				jobs.MaxAttempts(20)); err != nil && !errors.Is(err, jobs.ErrDuplicate) {
				return err
			}
		}
		if _, err := q.SetAutopay(ctx, params); err != nil {
			return err
		}
	}
	_, err = invoicingclient.InvoicePaymentFailed.Record(ctx, tx, s.events, typeid.InvoiceID(r.ID), ev,
		typeid.CustomerID(r.CustomerID))
	return err
}

// nextAutopay is how long autopay waits after its attempt-th attempt failed with decline, on the workspace's schedule
// of days: a hard decline is never retried, and once the schedule is spent, autopay stops.
func nextAutopay(attempt int, decline string, schedule []int32) (time.Duration, bool) {
	if decline == paymentsclient.DeclineHard || attempt < 1 || attempt > len(schedule) {
		return 0, false
	}
	return time.Duration(schedule[attempt-1]) * 24 * time.Hour, true
}

func methodOf(kind string) string {
	if kind == "bank" {
		return "bank"
	}
	return "card"
}

const (
	autopayKind    = "invoicing.autopay"
	settleKind     = "invoicing.settle"
	agreementsKind = "invoicing.agreements"
)

type autopayPayload struct {
	Workspace uuid.UUID `json:"workspace"`
	Invoice   uuid.UUID `json:"invoice"`
}

type settlePayload struct {
	Workspace uuid.UUID `json:"workspace"`
	Attempt   uuid.UUID `json:"attempt"`
}

// autopayJob makes autopay's next attempt on an invoice, if it's still due one.
func (s *Service) autopayJob(ctx context.Context, j jobs.Job) error {
	var pl autopayPayload
	if err := j.Decode(&pl); err != nil {
		return jobs.Fail(err)
	}
	ctx = tenancy.WithTenant(ctx, pl.Workspace)
	var r store.InvoicingInvoice
	err := database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if r, err = q.LockInvoice(ctx, pl.Invoice); err != nil {
			return err
		}
		if r.Status != StatusOpen || r.AutopayStatus != "scheduled" || balanceOf(r) <= 0 {
			return nil
		}
		r, err = q.SetAutopay(ctx, store.SetAutopayParams{AutopayStatus: "scheduled",
			AutopayAttempts: r.AutopayAttempts + 1, ID: r.ID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if r.Status != StatusOpen || r.AutopayStatus != "scheduled" || balanceOf(r) <= 0 {
		return nil
	}
	err = s.attempt(ctx, r, fmt.Sprintf("autopay:%s:%d", r.ID, r.AutopayAttempts), nil, true)
	if errors.Is(err, paymentsclient.ErrNoProvider) || errors.Is(err, paymentsclient.ErrNoMethod) {
		return nil // recorded as a hard failure: autopay stopped
	}
	return err
}

// settleJob asks payments how a processing charge ended, and applies it.
func (s *Service) settleJob(ctx context.Context, j jobs.Job) error {
	var pl settlePayload
	if err := j.Decode(&pl); err != nil {
		return jobs.Fail(err)
	}
	ctx = tenancy.WithTenant(ctx, pl.Workspace)
	var at store.InvoicingChargeAttempt
	err := database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
		all, err := store.New(tx).AttemptByID(ctx, pl.Attempt)
		at = all
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if at.PaymentID == nil || (at.Status != "processing" && at.Status != "pending") {
		return nil
	}
	id := typeid.PaymentID(*at.PaymentID)
	found, err := s.payments.Payments(ctx, []typeid.PaymentID{id})
	if err != nil {
		return err
	}
	p, ok := found[id]
	if !ok {
		return jobs.Fail(errors.New("invoicing: a charge's payment isn't found"))
	}
	if p.Status == paymentsclient.StatusProcessing || p.Status == paymentsclient.StatusPending {
		return jobs.Again(6 * time.Hour)
	}
	return s.settleAttempt(ctx, at, p)
}

type creditInput struct {
	httpapi.InWorkspace
	InvoiceID typeid.InvoiceID `path:"invoiceId" doc:"The invoice's ID."`
	Body      struct {
		ID     *typeid.CreditNoteID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a credit_ TypeID over a UUIDv7."`
		Reason string               `json:"reason,omitempty" required:"false" maxLength:"500" doc:"Why." example:"Visit cut short"`
		Lines  []creditLineIn       `json:"lines" minItems:"1" maxItems:"200" doc:"The lines credited."`
	}
}

type creditLineIn struct {
	Line   typeid.InvoiceLineID `json:"invoice_line_id" doc:"The invoice's line."`
	Amount *int64               `json:"amount,omitempty" required:"false" minimum:"1" doc:"How much of it, in its terms (before tax when exclusive), minor units: all of it when not given." example:"2500"`
}

func (s *Service) creditInvoice(ctx context.Context, in *creditInput) (*invoiceOutput, error) {
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	invoice := in.InvoiceID.UUID()
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if have, err := q.GetCreditNote(ctx, id); err == nil {
			if have.InvoiceID != invoice {
				return httpapi.IDTaken()
			}
			return nil
		}
		r, err := q.LockInvoice(ctx, invoice)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchInvoice
		}
		if err != nil {
			return err
		}
		if r.Status != StatusOpen && r.Status != StatusPaid {
			return httpapi.Invalid("path.invoiceId", "isn't issued: a draft is changed, not credited")
		}
		lines, err := q.LinesOf(ctx, []uuid.UUID{invoice})
		if err != nil {
			return err
		}
		var out []CreditLine
		var subtotal, taxTotal, total int64
		for i, c := range in.Body.Lines {
			at := fmt.Sprintf("body.lines[%d]", i)
			var line *store.InvoicingInvoiceLine
			for k := range lines {
				if lines[k].ID == c.Line.UUID() {
					line = &lines[k]
				}
			}
			if line == nil {
				return httpapi.Invalid(at+".invoice_line_id", "isn't one of the invoice's lines")
			}
			amount := line.Amount
			if c.Amount != nil {
				amount = *c.Amount
			}
			if amount > line.Amount {
				return httpapi.Invalid(at+".amount", "is more than the line")
			}
			percent := ""
			if line.TaxPercent != nil {
				percent = *line.TaxPercent
			}
			t, err := tax.Apply(amount, r.TaxBehavior, percent)
			if err != nil {
				return err
			}
			subtotal, taxTotal, total = subtotal+t.Taxable, taxTotal+t.Tax, total+t.Total
			out = append(out, CreditLine{Line: c.Line, Description: line.Description, Amount: amount, Tax: t.Tax})
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		n, err := numbers.Next(ctx, tx, "credit_note")
		if err != nil {
			return err
		}
		if _, err := q.AddCreditNote(ctx, store.AddCreditNoteParams{ID: id, InvoiceID: invoice,
			Number: fmt.Sprintf("CN-%04d", n), Reason: strings.TrimSpace(in.Body.Reason), Subtotal: subtotal,
			TaxTotal: taxTotal, Total: total, Lines: raw, CreatedBy: who(ctx)}); err != nil {
			return err
		}
		r, err = q.ApplyAmounts(ctx, store.ApplyAmountsParams{Credited: total, ID: invoice})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Invalid("body.lines", "credit more than the invoice's balance: refund a payment "+
				"through payments first")
		}
		if err != nil {
			return err
		}
		err = s.paidOff(ctx, tx, r)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, invoice, http.StatusCreated)
}
