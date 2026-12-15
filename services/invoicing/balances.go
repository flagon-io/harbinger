package invoicing

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
)

const (
	balancesPath    = "/workspaces/{" + httpapi.WorkspaceParam + "}/customer-balances"
	receivablesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/receivables"
)

// CustomerBalance is what a customer owes, and whether autopay charges them.
type CustomerBalance struct {
	Customer     typeid.CustomerID `json:"customer_id" doc:"The customer."`
	CustomerName string            `json:"customer_name" doc:"Their name, on their latest invoice." example:"Avery Example"`
	Balances     []money.Amount    `json:"balances" nullable:"false" doc:"What they owe on open invoices, one amount each currency: empty when nothing."`
	OpenInvoices int64             `json:"open_invoices" doc:"How many of their invoices are open." example:"2"`
	OldestDueOn  *string           `json:"oldest_due_on" format:"date" doc:"Their oldest open invoice's due date, or null." example:"2026-11-30"`
	Autopay      bool              `json:"autopay" doc:"Whether their default payment method is charged when an invoice is issued, and retried on a soft decline." example:"true"`
	Version      int32             `json:"version" doc:"The version of their billing choices: their ETag." example:"1"`
}

// Receivables is what's owed to the workspace as of a date, by how long it's been due, each currency apart.
type Receivables struct {
	AsOf       string  `json:"as_of" format:"date" doc:"The date it's as of." example:"2026-12-10"`
	Currencies []Aging `json:"currencies" nullable:"false" doc:"Each currency owed in."`
}

// Aging is what's owed in a currency, by how many days past due.
type Aging struct {
	Currency string `json:"currency" doc:"The currency, ISO 4217's code." example:"USD"`
	Current  int64  `json:"current" doc:"Not yet due, minor units." example:"125000"`
	Days30   int64  `json:"days_1_30" doc:"1 to 30 days past due." example:"40000"`
	Days60   int64  `json:"days_31_60" doc:"31 to 60 days past due." example:"0"`
	Days90   int64  `json:"days_61_90" doc:"61 to 90 days past due." example:"12500"`
	Over90   int64  `json:"days_over_90" doc:"More than 90 days past due." example:"0"`
	Total    int64  `json:"total" doc:"All of it." example:"177500"`
}

// The buckets an amount owed ages into.
const (
	BucketCurrent = "current"
	Bucket30      = "1_30"
	Bucket60      = "31_60"
	Bucket90      = "61_90"
	BucketOver90  = "over_90"
)

// bucket is the bucket an amount due on dueOn is in, as of asOf: current until the day after it's due, then by whole
// days past due.
func bucket(dueOn, asOf time.Time) string {
	days := int(asOf.Sub(dueOn).Hours() / 24)
	switch {
	case days <= 0:
		return BucketCurrent
	case days <= 30:
		return Bucket30
	case days <= 60:
		return Bucket60
	case days <= 90:
		return Bucket90
	}
	return BucketOver90
}

// age sums what's owed into each currency's buckets.
func age(rows []store.AgingRowsRow, asOf time.Time) []Aging {
	by := map[string]*Aging{}
	for _, r := range rows {
		if r.Owed <= 0 {
			continue
		}
		a := by[r.Currency]
		if a == nil {
			a = &Aging{Currency: r.Currency}
			by[r.Currency] = a
		}
		switch bucket(r.DueOn, asOf) {
		case BucketCurrent:
			a.Current += r.Owed
		case Bucket30:
			a.Days30 += r.Owed
		case Bucket60:
			a.Days60 += r.Owed
		case Bucket90:
			a.Days90 += r.Owed
		default:
			a.Over90 += r.Owed
		}
		a.Total += r.Owed
	}
	out := make([]Aging, 0, len(by))
	for _, a := range by {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Aging) int {
		if a.Currency < b.Currency {
			return -1
		}
		return 1
	})
	return out
}

func (s *Service) registerBalances(api huma.API) {
	read, write := auth.Workspace(scope.InvoicesRead), auth.Workspace(scope.InvoicesWrite)
	huma.Register(api, huma.Operation{
		OperationID: "list-customer-balances", Method: http.MethodGet, Path: balancesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App), httpapi.Tool(), httpapi.Briefing()),
		Summary:    "List what customers owe",
		Description: "Each customer with an open invoice, and what they owe in each currency, how many invoices " +
			"are open and the oldest's due date. Filter by `customer_id`, which may repeat. Reads only.",
	}, s.listBalances)
	huma.Register(api, huma.Operation{
		OperationID: "get-customer-balance", Method: http.MethodGet, Path: balancesPath + "/{customerId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App), httpapi.Tool()),
		Summary:     "Get what a customer owes",
		Description: "What a customer owes, and whether autopay charges them, owing or not. Another workspace's customer is 404. Reads only.",
	}, s.getBalance)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-customer-balance", Method: http.MethodPatch, Path: balancesPath + "/{customerId}",
		Tags: tags, Security: write,
		Extensions: httpapi.Permission("invoicing.autopay:manage", httpapi.App(App), httpapi.NotTool("turns "+
			"autopay on, which charges a customer's money: the customer agrees to it, and a person records that")),
		Summary: "Turn autopay on or off",
		Description: "Turns autopay on or off for a customer, as a JSON merge patch: on, their default payment " +
			"method is charged when each invoice is issued, and retried on a soft decline on the workspace's " +
			"schedule. Turn it on only with the customer's agreement. Send `If-Match` with the version you saw " +
			"to be refused (412) if it changed since.",
	}), s.updateBalance)
	huma.Register(api, huma.Operation{
		OperationID: "get-receivables", Method: http.MethodGet, Path: receivablesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("invoicing.invoice:read", httpapi.App(App), httpapi.Tool(), httpapi.Briefing()),
		Summary:    "Get receivables by age",
		Description: "What's owed to the workspace as of a date (`as_of`, today when not given), each currency " +
			"apart, by how long it's been due: current, 1 to 30, 31 to 60, 61 to 90, and over 90 days past due. " +
			"Worked out from the invoices issued by then, less what was paid and credited by then, so any past " +
			"date's answer is what it was that day. Reads only.",
	}, s.receivables)
}

type listBalancesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Customers []typeid.CustomerID `query:"customer_id" doc:"Only these customers: repeat it for more than one."`
}

type listBalancesOutput struct {
	Link string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []CustomerBalance `nullable:"false"`
}

type customerKey struct {
	ID uuid.UUID `json:"i"`
}

// gather folds balance rows, one each customer and currency, into each customer's.
func gather(rows []store.BalancesRow, billing []store.InvoicingCustomerBilling) []CustomerBalance {
	auto := map[uuid.UUID]store.InvoicingCustomerBilling{}
	for _, b := range billing {
		auto[b.CustomerID] = b
	}
	var out []CustomerBalance
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].Customer.UUID() != r.CustomerID {
			b := auto[r.CustomerID]
			out = append(out, CustomerBalance{Customer: typeid.CustomerID(r.CustomerID), CustomerName: r.CustomerName,
				Balances: []money.Amount{}, Autopay: b.Autopay, Version: max(b.Version, 1)})
		}
		c := &out[len(out)-1]
		c.Balances = append(c.Balances, money.Amount{Amount: r.Balance, Currency: r.Currency})
		c.OpenInvoices += r.OpenInvoices
		due := r.OldestDueOn
		if c.OldestDueOn == nil || due.Format(time.DateOnly) < *c.OldestDueOn {
			c.OldestDueOn = date(&due)
		}
	}
	return out
}

func (s *Service) listBalances(ctx context.Context, in *listBalancesInput) (*listBalancesOutput, error) {
	var after customerKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.BalancesParams{CustomerIds: []uuid.UUID{}, RowLimit: 10 * in.Fetch()}
	for _, c := range in.Customers {
		params.CustomerIds = append(params.CustomerIds, c.UUID())
	}
	if ok {
		params.AfterID = &after.ID
	}
	out := []CustomerBalance{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.Balances(ctx, params)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.CustomerID)
		}
		billing, err := q.CustomerBilling(ctx, ids)
		if err != nil {
			return err
		}
		all := gather(rows, billing)
		if len(rows) == int(params.RowLimit) && len(all) > 1 {
			all = all[:len(all)-1] // its currencies may go on past the page
		}
		all, link, err = httpapi.Paginate(ctx, in.Page, all, func(c CustomerBalance) any {
			return customerKey{ID: c.Customer.UUID()}
		})
		out = append(out, all...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listBalancesOutput{Link: link, Body: out}, nil
}

type balanceInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
}

type balanceOutput struct {
	ETag string `header:"ETag" doc:"The version of the customer's billing choices, quoted."`
	Body CustomerBalance
}

var errNoSuchCustomer = huma.Error404NotFound("We couldn't find that customer.")

func (s *Service) balanceOf(ctx context.Context, customer uuid.UUID) (CustomerBalance, error) {
	found, err := s.customers.Lookup(ctx, workspaceOf(ctx), []uuid.UUID{customer})
	if err != nil {
		return CustomerBalance{}, err
	}
	c, ok := found[customer]
	if !ok || c.Deleted {
		return CustomerBalance{}, errNoSuchCustomer
	}
	var out []CustomerBalance
	var billing []store.InvoicingCustomerBilling
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.Balances(ctx, store.BalancesParams{CustomerIds: []uuid.UUID{customer}, RowLimit: 100})
		if err != nil {
			return err
		}
		if billing, err = q.CustomerBilling(ctx, []uuid.UUID{customer}); err != nil {
			return err
		}
		out = gather(rows, billing)
		return nil
	})
	if err != nil {
		return CustomerBalance{}, err
	}
	if len(out) == 0 {
		b := CustomerBalance{Customer: typeid.CustomerID(customer), CustomerName: c.Name, Balances: []money.Amount{},
			Version: 1}
		if len(billing) == 1 {
			b.Autopay, b.Version = billing[0].Autopay, billing[0].Version
		}
		return b, nil
	}
	return out[0], nil
}

func (s *Service) getBalance(ctx context.Context, in *balanceInput) (*balanceOutput, error) {
	b, err := s.balanceOf(ctx, in.CustomerID.UUID())
	if err != nil {
		return nil, err
	}
	return &balanceOutput{ETag: httpapi.VersionTag(b.Version), Body: b}, nil
}

type updateBalanceInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	httpapi.Precondition
	Body struct {
		Autopay httpapi.Patch[bool] `json:"autopay" required:"false" doc:"Whether autopay charges them." example:"true"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateBalance(ctx context.Context, in *updateBalanceInput) (*balanceOutput, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	if in.Body.Autopay.Null {
		return nil, httpapi.Invalid("body.autopay", "is true or false")
	}
	cur, err := s.balanceOf(ctx, in.CustomerID.UUID())
	if err != nil {
		return nil, err
	}
	if check && cur.Version != want {
		return nil, httpapi.PreconditionFailed()
	}
	if in.Body.Autopay.Set() && in.Body.Autopay.Value != cur.Autopay {
		err = s.inTenant(ctx, func(tx pgx.Tx) error {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
			_, err := store.New(tx).SetCustomerAutopay(ctx, store.SetCustomerAutopayParams{
				CustomerID: in.CustomerID.UUID(), Autopay: in.Body.Autopay.Value})
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	b, err := s.balanceOf(ctx, in.CustomerID.UUID())
	if err != nil {
		return nil, err
	}
	return &balanceOutput{ETag: httpapi.VersionTag(b.Version), Body: b}, nil
}

type receivablesInput struct {
	httpapi.InWorkspace
	AsOf string `query:"as_of" format:"date" doc:"The date it's as of: today when not given." example:"2026-12-10"`
}

type receivablesOutput struct {
	Body Receivables
}

func (s *Service) receivables(ctx context.Context, in *receivablesInput) (*receivablesOutput, error) {
	asOf := s.today()
	if in.AsOf != "" {
		d, err := time.Parse(time.DateOnly, in.AsOf)
		if err != nil {
			return nil, httpapi.Invalid("query.as_of", "must be a date, YYYY-MM-DD")
		}
		asOf = d
	}
	var rows []store.AgingRowsRow
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.AgingRows(ctx, asOf)
		return err
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return &receivablesOutput{Body: Receivables{AsOf: asOf.Format(time.DateOnly), Currencies: age(rows, asOf)}}, nil
}
