package payments

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

const paymentsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/payments"

// Payment is a payment, as the API shows it.
type Payment struct {
	ID             typeid.PaymentID       `json:"id" doc:"The payment's ID."`
	Customer       typeid.CustomerID      `json:"customer_id" doc:"Whose payment it is."`
	Method         typeid.PaymentMethodID `json:"payment_method_id" doc:"The method on file it was taken from."`
	MethodKind     string                 `json:"method_kind" enum:"card,bank" doc:"A card or a bank account." example:"card"`
	MethodLabel    string                 `json:"method_label" doc:"How the method is shown." example:"Visa ending 4242"`
	Amount         money.Amount           `json:"amount" doc:"How much, in the currency's minor units."`
	AmountRefunded money.Amount           `json:"amount_refunded" doc:"How much of it was given back."`
	Status         string                 `json:"status" enum:"pending,processing,succeeded,failed" doc:"pending: recorded, the provider's answer not yet in; processing: a bank debit on its way, days; succeeded; or failed." example:"succeeded"`
	FailureCode    string                 `json:"failure_code" doc:"The provider's reason for a failure: empty otherwise." example:""`
	Decline        string                 `json:"decline" enum:"soft,hard," doc:"A failure's kind: soft, which trying again later may fix (insufficient funds); hard, which needs another method (an expired card). Empty otherwise." example:""`
	Description    string                 `json:"description" doc:"What it's for, as the customer's statement may show it." example:"Invoice INV-0042"`
	Reference      string                 `json:"reference" doc:"What it pays for, in its maker's words: an invoice's ID." example:"invoice_01kc54x3swfmn9p7jcbnq7z2mv"`
	Refunds        []Refund               `json:"refunds" nullable:"false" doc:"The refunds given on it, oldest first."`
	Version        int32                  `json:"version" doc:"Its version: its ETag." example:"2"`
	CreatedAt      time.Time              `json:"created_at" doc:"When it was asked for." example:"2026-12-10T15:04:05Z"`
	SettledAt      *time.Time             `json:"settled_at" doc:"When it succeeded or failed, or null." example:"2026-12-10T15:04:06Z"`
}

// Refund is money given back on a payment.
type Refund struct {
	ID        typeid.RefundID `json:"id" doc:"The refund's ID."`
	Amount    money.Amount    `json:"amount" doc:"How much."`
	Status    string          `json:"status" enum:"pending,succeeded,failed" doc:"pending, succeeded or failed." example:"succeeded"`
	Reason    string          `json:"reason" doc:"Why, in the workspace's words." example:"Visit cancelled"`
	CreatedAt time.Time       `json:"created_at" doc:"When it was asked for." example:"2026-12-10T15:04:05Z"`
}

// PaymentChange is a payment in the changes feed. Payments are never deleted.
type PaymentChange struct {
	Payment
	DeletedAt *time.Time `json:"deleted_at" doc:"Always null: payments stay." example:"2026-12-10T15:04:05Z"`
}

func toRefund(r store.PaymentsRefund) Refund {
	return Refund{ID: typeid.RefundID(r.ID), Amount: money.Amount{Amount: r.Amount, Currency: r.Currency},
		Status: r.Status, Reason: r.Reason, CreatedAt: r.CreatedAt.UTC()}
}

// present shows payments with their methods and refunds.
func present(ctx context.Context, q *store.Queries, rows []store.PaymentsPayment) ([]Payment, error) {
	out := make([]Payment, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids, methodIDs := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids, methodIDs = append(ids, r.ID), append(methodIDs, r.MethodID)
	}
	methods, err := q.MethodsByID(ctx, methodIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]store.PaymentsMethod, len(methods))
	for _, m := range methods {
		byID[m.ID] = m
	}
	refunds, err := q.RefundsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	of := map[uuid.UUID][]Refund{}
	for _, r := range refunds {
		of[r.PaymentID] = append(of[r.PaymentID], toRefund(r))
	}
	for _, r := range rows {
		m := byID[r.MethodID]
		p := Payment{ID: typeid.PaymentID(r.ID), Customer: typeid.CustomerID(r.CustomerID),
			Method: typeid.PaymentMethodID(r.MethodID), MethodKind: m.Kind,
			MethodLabel:    labelOf(m.Kind, m.Brand, m.BankName, m.Last4),
			Amount:         money.Amount{Amount: r.Amount, Currency: r.Currency},
			AmountRefunded: money.Amount{Amount: r.AmountRefunded, Currency: r.Currency}, Status: r.Status,
			Description: r.Description, Reference: r.Reference, Refunds: of[r.ID], Version: r.Version,
			CreatedAt: r.CreatedAt.UTC(), SettledAt: r.SettledAt}
		if p.Refunds == nil {
			p.Refunds = []Refund{}
		}
		if r.FailureCode != nil {
			p.FailureCode = *r.FailureCode
		}
		if r.Decline != nil {
			p.Decline = *r.Decline
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) registerPayments(api huma.API) {
	read, write := auth.Workspace(scope.PaymentsRead), auth.Workspace(scope.PaymentsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-payment", Method: http.MethodPost, Path: paymentsPath, Tags: tags, Security: write,
		DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("payments.payment:charge",
			httpapi.NotTool("takes a customer's money: a person decides it")),
		Summary: "Take a payment",
		Description: "Charges a customer's method on file, or their default when none is named, through the " +
			"workspace's payment provider. The payment is recorded before the provider is asked, with a key, so " +
			"a retry, or an answer lost on the way, never charges twice: send an `Idempotency-Key`. It answers " +
			"however it ended: `succeeded`; `failed`, with the provider's reason and whether trying again later " +
			"may work (`decline`); `processing`, a bank debit taking days, which its events settle; or `pending`, " +
			"the provider's answer not yet in, asked again shortly. 409 when no provider is connected; 422 when " +
			"the customer has no such method on file.",
	}), s.createPayment)
	huma.Register(api, huma.Operation{
		OperationID: "list-payments", Method: http.MethodGet, Path: paymentsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("payments.payment:read", httpapi.Tool()),
		Summary:    "List payments",
		Description: "Payments taken, newest first, each with its method as it's shown and its refunds. Filter by " +
			"`customer_id` and by `status`, which may repeat. Reads only.",
	}, s.listPayments)
	huma.Register(api, huma.Operation{
		OperationID: "list-payment-changes", Method: http.MethodGet, Path: paymentsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("payments.payment:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "Follow changes to payments",
		Description: "Every payment made or moved since the cursor, in the order they were made: start with no " +
			"cursor, then follow `Link`, on every page: an empty page means you're caught up. Payments are never " +
			"deleted.",
	}, s.paymentChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-payment", Method: http.MethodGet, Path: paymentsPath + "/{paymentId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("payments.payment:read", httpapi.Tool()),
		Summary:     "Get a payment",
		Description: "A payment, with its method as it's shown and its refunds. Another workspace's is 404. Reads only.",
	}, s.getPayment)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-payment-refund", Method: http.MethodPost, Path: paymentsPath + "/{paymentId}/refunds",
		Tags: tags, Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("payments.payment:refund",
			httpapi.NotTool("gives a customer's money back: a person decides it")),
		Summary: "Refund a payment",
		Description: "Gives money back on a succeeded payment, all of it or part, never more than is left of it. " +
			"A refund is its own record; the payment keeps what it was. Send `id` to give it the ID you made, and " +
			"an `Idempotency-Key` to retry safely.",
	}), s.createRefund)
}

// chargeArgs are a payment asked for, from the API or another service.
type chargeArgs struct {
	ID          uuid.UUID
	Customer    uuid.UUID
	Method      *uuid.UUID
	Amount      money.Amount
	Key         string
	Description string
	Reference   string
}

var (
	errNoMethod = huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
		Location: "body.payment_method_id", Message: "isn't one of the customer's methods on file, or the customer " +
			"has no default"})
	errKeyReused = huma.Error409Conflict("That key was used for another payment.")
)

// checkPayload is the check job's: a payment to ask the provider about again.
type checkPayload struct {
	Workspace uuid.UUID `json:"workspace"`
	Payment   uuid.UUID `json:"payment"`
}

const checkKind = "payments.check"

// charge takes a payment, once by its key: recorded pending, the provider asked with the payment's own key, and the
// answer applied. A provider that can't be reached leaves it pending, for the check job.
func (s *Service) charge(ctx context.Context, workspace uuid.UUID, args chargeArgs) (store.PaymentsPayment, error) {
	if err := args.Amount.Validate(); err != nil || args.Amount.Amount <= 0 {
		return store.PaymentsPayment{}, httpapi.Invalid("body.amount", "must be a positive amount in a currency")
	}
	var row store.PaymentsPayment
	var p Provider
	var c Credentials
	var customerRef, methodRef string
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var a store.PaymentsAccount
		var err error
		if a, p, c, err = s.connected(ctx, q); err != nil {
			return err
		}
		if have, err := q.PaymentByKey(ctx, args.Key); err == nil {
			if have.CustomerID != args.Customer || have.Amount != args.Amount.Amount ||
				have.Currency != args.Amount.Currency {
				return errKeyReused
			}
			row = have
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var m store.PaymentsMethod
		switch {
		case row.ID != uuid.Nil():
			m, err = q.GetMethod(ctx, row.MethodID)
		case args.Method != nil:
			m, err = q.GetMethod(ctx, *args.Method)
			if err == nil && m.CustomerID != args.Customer {
				err = pgx.ErrNoRows
			}
		default:
			m, err = q.DefaultMethod(ctx, args.Customer)
		}
		if errors.Is(err, pgx.ErrNoRows) || err == nil && m.AccountID != a.ID {
			return errNoMethod
		}
		if err != nil {
			return err
		}
		methodRef = m.ProviderRef
		if customerRef, err = q.ProviderCustomer(ctx, store.ProviderCustomerParams{AccountID: a.ID,
			CustomerID: args.Customer}); err != nil {
			return err
		}
		if row.ID != uuid.Nil() {
			return nil
		}
		row, err = q.CreatePayment(ctx, store.CreatePaymentParams{ID: args.ID, AccountID: a.ID,
			CustomerID: args.Customer, MethodID: m.ID, Amount: args.Amount.Amount, Currency: args.Amount.Currency,
			Description: args.Description, Reference: args.Reference, Key: args.Key, CreatedBy: who(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		if err := q.RecordTransition(ctx, store.RecordTransitionParams{PaymentID: row.ID, ToStatus: StatusPending,
			Source: "request"}); err != nil {
			return err
		}
		// Asked about again should the answer below be lost.
		_, err = queue.Enqueue(ctx, tx, checkKind, checkPayload{Workspace: workspace, Payment: row.ID},
			jobs.Key(row.ID.String()), jobs.RunAt(time.Now().Add(time.Minute)), jobs.MaxAttempts(50))
		if errors.Is(err, jobs.ErrDuplicate) {
			return nil
		}
		return err
	})
	if err != nil || row.Status != StatusPending {
		return row, err
	}
	charged, err := p.Charge(ctx, c, Charge{Key: providerKey(row.ID), Amount: args.Amount, CustomerRef: customerRef,
		MethodRef: methodRef, Description: row.Description, Payment: row.ID})
	switch {
	case errors.Is(err, ErrCurrency):
		charged = Charged{Status: StatusFailed, Code: "currency_not_supported", Decline: DeclineHard}
	case err != nil:
		slog.WarnContext(ctx, "the payment provider couldn't be asked for a payment", "error", err.Error())
		return row, nil // pending: the check job asks again with the same key
	}
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		moved, err := s.settle(ctx, tx, row.ID, charged, "request", nil)
		if err == nil {
			row = moved
		}
		return err
	})
	return row, err
}

// providerKey is the provider's idempotency key for a payment: its own ID, whoever asks how often.
func providerKey(payment uuid.UUID) string { return "harbinger-payment-" + payment.String() }

// settle applies the provider's answer to a payment, in tx: a guarded transition, so an answer late, repeated or out
// of order moves nothing, with its event. It returns the payment as it stands.
func (s *Service) settle(ctx context.Context, tx pgx.Tx, id uuid.UUID, charged Charged, source string,
	event *string) (store.PaymentsPayment, error) {
	q := store.New(tx)
	cur, err := q.LockPayment(ctx, id)
	if err != nil {
		return cur, err
	}
	allowed := map[string][]string{StatusPending: {StatusProcessing, StatusSucceeded, StatusFailed},
		StatusProcessing: {StatusSucceeded, StatusFailed}}
	ok := false
	for _, to := range allowed[cur.Status] {
		ok = ok || to == charged.Status
	}
	if !ok {
		return cur, nil
	}
	params := store.MovePaymentParams{ToStatus: charged.Status, ID: id, FromStatus: cur.Status}
	if charged.Ref != "" {
		params.ProviderRef = &charged.Ref
	}
	if charged.Status == StatusFailed {
		code, decline := charged.Code, charged.Decline
		if code == "" {
			code = "declined"
		}
		if decline == "" {
			decline = declineOf(code)
		}
		params.FailureCode, params.Decline = &code, &decline
	}
	row, err := q.MovePayment(ctx, params)
	if err != nil {
		return row, err
	}
	from := cur.Status
	if err := q.RecordTransition(ctx, store.RecordTransitionParams{PaymentID: id, FromStatus: &from,
		ToStatus: row.Status, Source: source, ProviderEvent: event}); err != nil {
		return row, err
	}
	data := paymentsclient.PaymentEvent{Payment: typeid.PaymentID(row.ID), Customer: typeid.CustomerID(row.CustomerID),
		Method: typeid.PaymentMethodID(row.MethodID), Amount: money.Amount{Amount: row.Amount, Currency: row.Currency},
		Status: row.Status, Reference: row.Reference}
	if row.FailureCode != nil {
		data.FailureCode = *row.FailureCode
	}
	if row.Decline != nil {
		data.Decline = *row.Decline
	}
	switch row.Status {
	case StatusSucceeded:
		_, err = paymentsclient.PaymentSucceeded.Record(ctx, tx, s.events, typeid.PaymentID(row.ID), data,
			typeid.CustomerID(row.CustomerID))
	case StatusFailed:
		_, err = paymentsclient.PaymentFailed.Record(ctx, tx, s.events, typeid.PaymentID(row.ID), data,
			typeid.CustomerID(row.CustomerID))
	}
	return row, err
}

// checkJob asks the provider again about a payment whose answer was lost (pending, with the same key, so it's never
// taken twice) or that's processing, until it settles.
func (s *Service) checkJob(ctx context.Context, j jobs.Job) error {
	var pl checkPayload
	if err := j.Decode(&pl); err != nil {
		return jobs.Fail(err)
	}
	var row store.PaymentsPayment
	var a store.PaymentsAccount
	var customerRef, methodRef string
	err := database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if row, err = q.GetPayment(ctx, pl.Payment); err != nil {
			return err
		}
		if a, err = q.GetAccount(ctx, row.AccountID); err != nil {
			return err
		}
		m, err := q.GetMethod(ctx, row.MethodID)
		if err != nil {
			return err
		}
		methodRef = m.ProviderRef
		customerRef, err = q.ProviderCustomer(ctx, store.ProviderCustomerParams{AccountID: a.ID,
			CustomerID: row.CustomerID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Its account or method is gone: never asked, it's failed; asked, its events still settle it.
		if row.Status == StatusPending {
			return database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
				_, err := s.settle(ctx, tx, row.ID, Charged{Status: StatusFailed, Code: "method_unavailable",
					Decline: DeclineHard}, "check", nil)
				return err
			})
		}
		return nil
	}
	if err != nil {
		return err
	}
	if row.Status != StatusPending && row.Status != StatusProcessing {
		return nil
	}
	p, err := s.provider(a)
	if err != nil {
		return jobs.Again(time.Hour)
	}
	c, err := s.credentials(a)
	if err != nil {
		return jobs.Fail(err)
	}
	var charged Charged
	if row.Status == StatusPending {
		charged, err = p.Charge(ctx, c, Charge{Key: providerKey(row.ID),
			Amount: money.Amount{Amount: row.Amount, Currency: row.Currency}, CustomerRef: customerRef,
			MethodRef: methodRef, Description: row.Description, Payment: row.ID})
	} else {
		charged, err = p.Status(ctx, c, *row.ProviderRef)
	}
	if errors.Is(err, ErrCurrency) {
		charged, err = Charged{Status: StatusFailed, Code: "currency_not_supported", Decline: DeclineHard}, nil
	}
	if err != nil {
		return err // tried again with the kind's backoff
	}
	err = database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
		row, err = s.settle(ctx, tx, row.ID, charged, "check", nil)
		return err
	})
	if err != nil {
		return err
	}
	if row.Status == StatusProcessing {
		return jobs.Again(checkBackoff(j.Attempt))
	}
	return nil
}

// checkBackoff is how long a processing payment waits to be asked about again: a bank debit takes days, so from an
// hour, doubling, to a day.
func checkBackoff(attempt int) time.Duration {
	d := time.Hour
	for i := 1; i < attempt && d < 24*time.Hour; i++ {
		d *= 2
	}
	return min(d, 24*time.Hour)
}

type createPaymentInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.PaymentID       `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a payment_ TypeID over a UUIDv7."`
		Customer    typeid.CustomerID       `json:"customer_id" doc:"Whose method to charge."`
		Method      *typeid.PaymentMethodID `json:"payment_method_id,omitempty" required:"false" doc:"The method on file to charge: the customer's default when not given."`
		Amount      money.Amount            `json:"amount" doc:"How much, in the currency's minor units."`
		Description string                  `json:"description,omitempty" required:"false" maxLength:"200" doc:"What it's for." example:"Invoice INV-0042"`
		Reference   string                  `json:"reference,omitempty" required:"false" maxLength:"200" doc:"What it pays for, in your words." example:"invoice_01kc54x3swfmn9p7jcbnq7z2mv"`
	}
}

type paymentOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The payment's version, quoted."`
	Body   Payment
}

func (s *Service) createPayment(ctx context.Context, in *createPaymentInput) (*paymentOutput, error) {
	ws, _ := authWorkspace(ctx)
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	args := chargeArgs{ID: id, Customer: in.Body.Customer.UUID(), Amount: in.Body.Amount,
		Key: "api:" + id.String(), Description: strings.TrimSpace(in.Body.Description),
		Reference: strings.TrimSpace(in.Body.Reference)}
	if in.Body.Method != nil {
		m := in.Body.Method.UUID()
		args.Method = &m
	}
	row, err := s.charge(ctx, ws, args)
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, row, http.StatusCreated)
}

func (s *Service) answer(ctx context.Context, row store.PaymentsPayment, status int) (*paymentOutput, error) {
	var out []Payment
	err := s.run(ctx, func(q *store.Queries) (err error) {
		out, err = present(ctx, q, []store.PaymentsPayment{row})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &paymentOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: out[0]}, nil
}

type listPaymentsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Customer typeid.CustomerID `query:"customer_id" required:"false" doc:"Only this customer's payments."`
	Status   []string          `query:"status" enum:"pending,processing,succeeded,failed" doc:"Only payments in these statuses: repeat it for more than one."`
}

type listPaymentsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Payment `nullable:"false"`
}

func (s *Service) listPayments(ctx context.Context, in *listPaymentsInput) (*listPaymentsOutput, error) {
	var after createdKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListPaymentsParams{Statuses: in.Status, RowLimit: in.Fetch()}
	if params.Statuses == nil {
		params.Statuses = []string{}
	}
	if in.Customer.UUID() != uuid.Nil() {
		c := in.Customer.UUID()
		params.CustomerID = &c
	}
	if ok {
		params.AfterCreated, params.AfterID = &after.Created, &after.ID
	}
	var out []Payment
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.ListPayments(ctx, params)
		if err != nil {
			return err
		}
		if rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.PaymentsPayment) any {
			return createdKey{Created: r.CreatedAt, ID: r.ID}
		}); err != nil {
			return err
		}
		out, err = present(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listPaymentsOutput{Link: link, Body: out}, nil
}

type paymentChangesOutput struct {
	Link string          `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []PaymentChange `nullable:"false"`
}

func (s *Service) paymentChanges(ctx context.Context, in *changesInput) (*paymentChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.PaymentChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	out := []PaymentChange{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.PaymentChanges(ctx, params)
		if err != nil {
			return err
		}
		if rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.PaymentsPayment) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		}); err != nil {
			return err
		}
		shown, err := present(ctx, q, rows)
		for _, p := range shown {
			out = append(out, PaymentChange{Payment: p})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &paymentChangesOutput{Link: link, Body: out}, nil
}

type paymentInput struct {
	httpapi.InWorkspace
	PaymentID typeid.PaymentID `path:"paymentId" doc:"The payment's ID."`
}

var errNoSuchPayment = huma.Error404NotFound("We couldn't find that payment. It may be in another workspace.")

func (s *Service) getPayment(ctx context.Context, in *paymentInput) (*paymentOutput, error) {
	var out []Payment
	var version int32
	err := s.run(ctx, func(q *store.Queries) error {
		row, err := q.GetPayment(ctx, in.PaymentID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchPayment
		}
		if err != nil {
			return err
		}
		version = row.Version
		out, err = present(ctx, q, []store.PaymentsPayment{row})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &paymentOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(version), Body: out[0]}, nil
}

type createRefundInput struct {
	httpapi.InWorkspace
	PaymentID typeid.PaymentID `path:"paymentId" doc:"The payment's ID."`
	Body      struct {
		ID     *typeid.RefundID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a refund_ TypeID over a UUIDv7."`
		Amount *int64           `json:"amount,omitempty" required:"false" minimum:"1" doc:"How much, in the payment's currency's minor units: what's left of the payment when not given." example:"2500"`
		Reason string           `json:"reason,omitempty" required:"false" maxLength:"200" doc:"Why, in your words." example:"Visit cancelled"`
	}
}

type refundOutput struct {
	Status int
	Body   Refund
}

func (s *Service) createRefund(ctx context.Context, in *createRefundInput) (*refundOutput, error) {
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	key := "api:" + id.String()
	var r store.PaymentsRefund
	var pay store.PaymentsPayment
	var p Provider
	var c Credentials
	status := http.StatusCreated
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		pay, err = q.LockPayment(ctx, in.PaymentID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchPayment
		}
		if err != nil {
			return err
		}
		if have, err := q.RefundByKey(ctx, key); err == nil {
			if have.PaymentID != pay.ID {
				return httpapi.IDTaken()
			}
			r, status = have, http.StatusOK
			return nil
		}
		if pay.Status != StatusSucceeded || pay.ProviderRef == nil {
			return httpapi.Invalid("path.paymentId", "isn't a succeeded payment: only money taken is given back")
		}
		amount := pay.Amount - pay.AmountRefunded
		if in.Body.Amount != nil {
			amount = *in.Body.Amount
		}
		if amount <= 0 {
			return httpapi.Invalid("body.amount", "nothing is left of the payment to give back")
		}
		a, err := q.GetAccount(ctx, pay.AccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoAccount
		}
		if err != nil {
			return err
		}
		if p, err = s.provider(a); err != nil {
			return err
		}
		if c, err = s.credentials(a); err != nil {
			return err
		}
		if _, err := q.AddRefunded(ctx, store.AddRefundedParams{Amount: amount, ID: pay.ID}); errors.Is(err,
			pgx.ErrNoRows) {
			return httpapi.Invalid("body.amount", "is more than is left of the payment to give back")
		} else if err != nil {
			return err
		}
		r, err = q.CreateRefund(ctx, store.CreateRefundParams{ID: id, PaymentID: pay.ID, Amount: amount,
			Currency: pay.Currency, Reason: strings.TrimSpace(in.Body.Reason), Key: key, CreatedBy: who(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		return err
	})
	if err != nil || r.Status != "pending" {
		if err != nil {
			return nil, err
		}
		return &refundOutput{Status: status, Body: toRefund(r)}, nil
	}
	got, err := p.Refund(ctx, c, *pay.ProviderRef, money.Amount{Amount: r.Amount, Currency: r.Currency},
		"harbinger-refund-"+r.ID.String())
	if err != nil {
		slog.WarnContext(ctx, "the payment provider refused a refund", "error", err.Error())
		return nil, errProvider // pending: the same request again asks again, with the same key
	}
	settled := "failed"
	if got.Succeeded {
		settled = StatusSucceeded
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if r, err = q.SettleRefund(ctx, store.SettleRefundParams{Status: settled, ProviderRef: &got.Ref,
			ID: r.ID}); err != nil {
			return err
		}
		if settled != StatusSucceeded {
			_, err = q.AddRefunded(ctx, store.AddRefundedParams{Amount: -r.Amount, ID: pay.ID})
			return err
		}
		_, err = paymentsclient.PaymentRefunded.Record(ctx, tx, s.events, typeid.PaymentID(pay.ID),
			paymentsclient.RefundEvent{Refund: typeid.RefundID(r.ID), Payment: typeid.PaymentID(pay.ID),
				Amount: money.Amount{Amount: r.Amount, Currency: r.Currency}}, typeid.CustomerID(pay.CustomerID))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &refundOutput{Status: status, Body: toRefund(r)}, nil
}
