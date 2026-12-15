package payments

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

// Customers is what payments asks the customers service: whether a customer is the workspace's.
type Customers interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer, error)
}

// WithCustomers returns the service checking customers through c: the customers service's client.
func (s *Service) WithCustomers(c Customers) *Service {
	s.customers = c
	return s
}

const (
	setupsPath  = "/workspaces/{" + httpapi.WorkspaceParam + "}/customer-payment-setups"
	methodsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/customer-payment-methods"
)

// PaymentSetup is a setup the provider opened for a method to be added in its hosted fields.
type PaymentSetup struct {
	ID       typeid.PaymentSetupID `json:"id" doc:"The setup's ID."`
	Customer typeid.CustomerID     `json:"customer_id" doc:"The customer the method is added for."`
	Provider string                `json:"provider" enum:"stripe,test" doc:"The provider whose hosted fields take the method." example:"stripe"`
	// PublishableKey and ClientSecret are what the hosted fields load with in the browser.
	PublishableKey string `json:"publishable_key" doc:"The provider's publishable key, for its hosted fields." example:"pk_test_51Example"`
	ClientSecret   string `json:"client_secret" doc:"The setup's client secret, for the provider's hosted fields in the browser, which take the card or bank details: they go to the provider alone, never to Harbinger." example:"seti_1Example_secret_Example"`
	Status         string `json:"status" enum:"open,completed" doc:"open, until the method is on file; then completed." example:"open"`
	MakeDefault    bool   `json:"make_default" doc:"Whether the method becomes the customer's default once on file." example:"true"`
	// TestMethods are the test provider's methods to choose from, in place of hosted fields.
	TestMethods []TestMethod `json:"test_methods" nullable:"false" doc:"With the test provider, the test methods to choose one of, in place of hosted fields: each says how a payment from it ends. Empty for any other provider."`
	CreatedAt   time.Time    `json:"created_at" doc:"When it was opened." example:"2026-12-10T15:04:05Z"`
}

// PaymentMethod is a customer's payment method on file: the provider's token, and what's shown of it.
type PaymentMethod struct {
	ID        typeid.PaymentMethodID `json:"id" doc:"The method's ID."`
	Customer  typeid.CustomerID      `json:"customer_id" doc:"Whose it is."`
	Kind      string                 `json:"kind" enum:"card,bank" doc:"A card or a bank account." example:"card"`
	Label     string                 `json:"label" doc:"How it's shown." example:"Visa ending 4242"`
	Brand     string                 `json:"brand" doc:"A card's brand, empty for a bank account." example:"visa"`
	Last4     string                 `json:"last4" doc:"Its last four digits: the rest stays with the provider." example:"4242"`
	ExpMonth  *int32                 `json:"exp_month" doc:"A card's expiry month, or null." example:"12"`
	ExpYear   *int32                 `json:"exp_year" doc:"A card's expiry year, or null." example:"2030"`
	BankName  string                 `json:"bank_name" doc:"A bank account's bank, empty for a card." example:""`
	IsDefault bool                   `json:"is_default" doc:"Whether it's the customer's default, the one charged when none is named (autopay's)." example:"true"`
	Version   int32                  `json:"version" doc:"Its version: its ETag." example:"1"`
	CreatedAt time.Time              `json:"created_at" doc:"When it went on file." example:"2026-12-10T15:04:05Z"`
}

// MethodChange is a method in the changes feed: a tombstone when deleted_at is set.
type MethodChange struct {
	PaymentMethod
	DeletedAt *time.Time `json:"deleted_at" doc:"When it was taken off file, or null." example:"2026-12-10T15:04:05Z"`
}

// labelOf is how a method is shown: "Visa ending 4242", "Test Bank ending 6789".
func labelOf(kind, brand, bank, last4 string) string {
	name := "Bank account"
	if kind == KindCard {
		name = cardBrand(brand)
	} else if bank != "" {
		name = bank
	}
	return name + " ending " + last4
}

func cardBrand(b string) string {
	switch b {
	case "visa":
		return "Visa"
	case "mastercard":
		return "Mastercard"
	case "amex":
		return "American Express"
	case "discover":
		return "Discover"
	case "":
		return "Card"
	}
	return string(b[0]-'a'+'A') + b[1:]
}

func toMethod(m store.PaymentsMethod) PaymentMethod {
	return PaymentMethod{ID: typeid.PaymentMethodID(m.ID), Customer: typeid.CustomerID(m.CustomerID), Kind: m.Kind,
		Label: labelOf(m.Kind, m.Brand, m.BankName, m.Last4), Brand: m.Brand, Last4: m.Last4, ExpMonth: m.ExpMonth,
		ExpYear: m.ExpYear, BankName: m.BankName, IsDefault: m.IsDefault, Version: m.Version,
		CreatedAt: m.CreatedAt.UTC()}
}

func (s *Service) registerMethods(api huma.API) {
	read, write := auth.Workspace(scope.PaymentsRead), auth.Workspace(scope.PaymentsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-customer-payment-setup", Method: http.MethodPost, Path: setupsPath, Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("payments.payment_method:create",
			httpapi.NotTool("a method is added in the provider's hosted fields, in a person's browser")),
		Summary: "Start adding a payment method",
		Description: "Opens a setup at the workspace's payment provider for a customer's card or bank account. " +
			"Its `client_secret` loads the provider's hosted fields in the browser, which take the details and " +
			"send them to the provider alone: they never reach Harbinger. Once the fields complete it, add the " +
			"method with Add a payment method, naming the setup; the provider's event adds it too, should the " +
			"browser not come back. With the test provider, the setup lists its test methods to choose from. Send " +
			"`id` to give it the ID you made, and an `Idempotency-Key` to retry safely. 409 when the workspace " +
			"has no payment provider connected.",
	}), s.createSetup)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-customer-payment-method", Method: http.MethodPost, Path: methodsPath, Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("payments.payment_method:create",
			httpapi.NotTool("a method is added in the provider's hosted fields, in a person's browser")),
		Summary: "Add a payment method",
		Description: "Puts on file the method a setup's hosted fields completed: the provider's token, and what's " +
			"shown of it (a card's brand, last four and expiry; a bank account's bank and last four). With the " +
			"test provider, name the test method chosen. The same setup again answers the same method (200). 422 " +
			"when the setup isn't complete at the provider.",
	}), s.createMethod)
	huma.Register(api, huma.Operation{
		OperationID: "list-customer-payment-methods", Method: http.MethodGet, Path: methodsPath, Tags: tags,
		Security: read, Extensions: httpapi.Permission("payments.payment_method:read", httpapi.Tool()),
		Summary: "List payment methods on file",
		Description: "Customers' cards and bank accounts on file, oldest first, each as it's shown: never its " +
			"number, which only the provider has. Filter by `customer_id`, which may repeat. Reads only.",
	}, s.listMethods)
	huma.Register(api, huma.Operation{
		OperationID: "list-customer-payment-method-changes", Method: http.MethodGet, Path: methodsPath + "/changes",
		Tags: tags, Security: read,
		Extensions: httpapi.Permission("payments.payment_method:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary:    "Follow changes to payment methods",
		Description: "Every method added, changed or taken off file since the cursor, in the order they were " +
			"made, a method taken off as a tombstone (`deleted_at` set): start with no cursor, then follow `Link`, " +
			"on every page: an empty page means you're caught up.",
	}, s.methodChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-customer-payment-method", Method: http.MethodGet, Path: methodsPath + "/{paymentMethodId}",
		Tags: tags, Security: read, Extensions: httpapi.Permission("payments.payment_method:read", httpapi.Tool()),
		Summary:     "Get a payment method",
		Description: "A payment method on file. One taken off, or another workspace's, is 404. Reads only.",
	}, s.getMethod)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-customer-payment-method", Method: http.MethodPatch,
		Path: methodsPath + "/{paymentMethodId}", Tags: tags, Security: write,
		Extensions: httpapi.Permission("payments.payment_method:edit", httpapi.Tool()),
		Summary:    "Make a payment method the default",
		Description: "Makes the method its customer's default, the one charged when none is named, autopay's " +
			"included; the customer's other methods stop being it. Send `is_default: true`, as a JSON merge patch. " +
			"Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.updateMethod)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-customer-payment-method", Method: http.MethodDelete,
		Path: methodsPath + "/{paymentMethodId}", Tags: tags, Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("payments.payment_method:delete",
			httpapi.NotTool("takes a customer's card or bank account off file at the provider: a person decides it")),
		Summary: "Take a payment method off file",
		Description: "Takes the method off file, here and at the provider, which forgets it. Payments made from it " +
			"stay. Idempotent: one already gone is 204.",
	}), s.deleteMethod)
}

type createSetupInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.PaymentSetupID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a paysetup_ TypeID over a UUIDv7."`
		Customer    typeid.CustomerID      `json:"customer_id" doc:"The customer the method is for."`
		MakeDefault bool                   `json:"make_default,omitempty" required:"false" doc:"Make it the customer's default once on file: a customer's first method is, whatever this says." example:"true"`
	}
}

type setupOutput struct {
	Status int
	Body   PaymentSetup
}

// checkCustomer is 404 for a customer that isn't the workspace's, or is deleted.
func (s *Service) checkCustomer(ctx context.Context, workspace, customer uuid.UUID) error {
	if s.customers == nil {
		return errors.New("payments: no customers client")
	}
	found, err := s.customers.Lookup(ctx, workspace, []uuid.UUID{customer})
	if err != nil {
		return err
	}
	if c, ok := found[customer]; !ok || c.Deleted {
		return huma.Error404NotFound("We couldn't find that customer.")
	}
	return nil
}

func (s *Service) toSetup(st store.PaymentsSetup, provider, publishable, secret string) PaymentSetup {
	out := PaymentSetup{ID: typeid.PaymentSetupID(st.ID), Customer: typeid.CustomerID(st.CustomerID),
		Provider: provider, PublishableKey: publishable, ClientSecret: secret, Status: st.Status,
		MakeDefault: st.MakeDefault, TestMethods: []TestMethod{}, CreatedAt: st.CreatedAt.UTC()}
	if provider == ProviderTest {
		out.TestMethods = TestMethods
	}
	return out
}

func (s *Service) createSetup(ctx context.Context, in *createSetupInput) (*setupOutput, error) {
	ws, _ := authWorkspace(ctx)
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	customer := in.Body.Customer.UUID()
	if err := s.checkCustomer(ctx, ws, customer); err != nil {
		return nil, err
	}
	// The workspace's account, and the customer's ID at the provider, made the first time.
	var a store.PaymentsAccount
	var p Provider
	var c Credentials
	var customerRef string
	err := s.run(ctx, func(q *store.Queries) error {
		var err error
		if a, p, c, err = s.connected(ctx, q); err != nil {
			return err
		}
		customerRef, err = q.ProviderCustomer(ctx, store.ProviderCustomerParams{AccountID: a.ID, CustomerID: customer})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if customerRef == "" {
		if customerRef, err = p.Customer(ctx, c, customer); err != nil {
			slog.WarnContext(ctx, "the payment provider refused a customer", "error", err.Error())
			return nil, errProvider
		}
	}
	// The provider's idempotency keys make both calls once, the setup's by its ID.
	opened, err := p.StartSetup(ctx, c, id, customerRef)
	if err != nil {
		slog.WarnContext(ctx, "the payment provider refused a setup", "error", err.Error())
		return nil, errProvider
	}
	status := http.StatusCreated
	var st store.PaymentsSetup
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.SaveProviderCustomer(ctx, store.SaveProviderCustomerParams{AccountID: a.ID, CustomerID: customer,
			ProviderRef: customerRef}); err != nil {
			return err
		}
		st, err = q.CreateSetup(ctx, store.CreateSetupParams{ID: id, AccountID: a.ID, CustomerID: customer,
			ProviderRef: opened.Ref, MakeDefault: in.Body.MakeDefault, CreatedBy: who(ctx)})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Its ID is taken: the same setup again answers it.
		st, err = q.GetSetup(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && (st.CustomerID != customer || st.ProviderRef != opened.Ref) {
			return httpapi.IDTaken()
		}
		status = http.StatusOK
		return err
	})
	if err != nil {
		return nil, err
	}
	return &setupOutput{Status: status, Body: s.toSetup(st, a.Provider, a.PublishableKey, opened.ClientSecret)}, nil
}

type createMethodInput struct {
	httpapi.InWorkspace
	Body struct {
		Setup      typeid.PaymentSetupID `json:"payment_setup_id" doc:"The setup the hosted fields completed."`
		TestMethod string                `json:"test_method,omitempty" required:"false" doc:"With the test provider, the test method chosen (its name); ignored otherwise." example:"visa"`
	}
}

type methodOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The method's version, quoted: send it in If-Match."`
	Body   PaymentMethod
}

func (s *Service) createMethod(ctx context.Context, in *createMethodInput) (*methodOutput, error) {
	var a store.PaymentsAccount
	var p Provider
	var c Credentials
	var st store.PaymentsSetup
	err := s.run(ctx, func(q *store.Queries) error {
		var err error
		if a, p, c, err = s.connected(ctx, q); err != nil {
			return err
		}
		st, err = q.GetSetup(ctx, in.Body.Setup.UUID())
		if errors.Is(err, pgx.ErrNoRows) || err == nil && st.AccountID != a.ID {
			return huma.Error404NotFound("We couldn't find that setup.")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	m, err := p.FinishSetup(ctx, c, st.ProviderRef, in.Body.TestMethod)
	if errors.Is(err, ErrSetupIncomplete) {
		return nil, httpapi.Invalid("body.payment_setup_id", "isn't complete at the provider: finish it in the "+
			"hosted fields first")
	}
	if err != nil {
		slog.WarnContext(ctx, "the payment provider couldn't read a setup", "error", err.Error())
		return nil, errProvider
	}
	var row store.PaymentsMethod
	var added bool
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		row, added, err = s.addMethod(ctx, store.New(tx), st, m)
		return err
	})
	if err != nil {
		return nil, err
	}
	status := http.StatusOK
	if added {
		status = http.StatusCreated
	}
	return &methodOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: toMethod(row)}, nil
}

// addMethod puts a completed setup's method on file, in the caller's transaction, once: from the browser or from the
// provider's event, whichever comes first. A customer's first method is their default.
func (s *Service) addMethod(ctx context.Context, q *store.Queries, setup store.PaymentsSetup, m Method) (
	store.PaymentsMethod, bool, error) {
	st, err := q.LockSetup(ctx, setup.ID)
	if err != nil {
		return store.PaymentsMethod{}, false, err
	}
	if st.Status == "completed" && st.MethodID != nil {
		row, err := q.GetMethod(ctx, *st.MethodID)
		if err == nil {
			return row, false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return row, false, err
		}
	}
	params := store.AddMethodParams{AccountID: st.AccountID, CustomerID: st.CustomerID, ProviderRef: m.Ref,
		Kind: m.Kind, Brand: m.Brand, Last4: m.Last4, BankName: m.BankName}
	if m.ExpMonth != 0 {
		params.ExpMonth, params.ExpYear = &m.ExpMonth, &m.ExpYear
	}
	row, err := q.AddMethod(ctx, params)
	if err != nil {
		return row, false, err
	}
	if err := q.CompleteSetup(ctx, store.CompleteSetupParams{MethodID: &row.ID, ID: st.ID}); err != nil {
		return row, false, err
	}
	_, err = q.DefaultMethod(ctx, st.CustomerID)
	if st.MakeDefault || errors.Is(err, pgx.ErrNoRows) {
		if err := q.ClearDefault(ctx, store.ClearDefaultParams{CustomerID: st.CustomerID, Keep: row.ID}); err != nil {
			return row, false, err
		}
		row, err = q.MakeDefault(ctx, row.ID)
		return row, true, err
	}
	return row, true, err
}

type listMethodsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Customers []typeid.CustomerID `query:"customer_id" doc:"Only these customers' methods: repeat it for more than one."`
}

type listMethodsOutput struct {
	Link string          `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []PaymentMethod `nullable:"false"`
}

type createdKey struct {
	Created time.Time `json:"c"`
	ID      uuid.UUID `json:"i"`
}

func (s *Service) listMethods(ctx context.Context, in *listMethodsInput) (*listMethodsOutput, error) {
	var after createdKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.CustomerMethodsParams{CustomerIds: []uuid.UUID{}, RowLimit: in.Fetch()}
	for _, c := range in.Customers {
		params.CustomerIds = append(params.CustomerIds, c.UUID())
	}
	if ok {
		params.AfterCreated, params.AfterID = &after.Created, &after.ID
	}
	out := []PaymentMethod{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.CustomerMethods(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.PaymentsMethod) any {
			return createdKey{Created: r.CreatedAt, ID: r.ID}
		})
		for _, r := range rows {
			out = append(out, toMethod(r))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listMethodsOutput{Link: link, Body: out}, nil
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type methodChangesOutput struct {
	Link string         `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []MethodChange `nullable:"false"`
}

func (s *Service) methodChanges(ctx context.Context, in *changesInput) (*methodChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.MethodChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	out := []MethodChange{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.MethodChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.PaymentsMethod) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		for _, r := range rows {
			out = append(out, MethodChange{PaymentMethod: toMethod(r), DeletedAt: r.DeletedAt})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &methodChangesOutput{Link: link, Body: out}, nil
}

type methodInput struct {
	httpapi.InWorkspace
	MethodID typeid.PaymentMethodID `path:"paymentMethodId" doc:"The method's ID."`
}

var errNoSuchMethod = huma.Error404NotFound("We couldn't find that payment method. It may have been taken off " +
	"file, or it's in another workspace.")

func (s *Service) getMethod(ctx context.Context, in *methodInput) (*methodOutput, error) {
	var m store.PaymentsMethod
	err := s.run(ctx, func(q *store.Queries) (err error) {
		m, err = q.GetMethod(ctx, in.MethodID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchMethod
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &methodOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(m.Version), Body: toMethod(m)}, nil
}

type updateMethodInput struct {
	httpapi.InWorkspace
	MethodID typeid.PaymentMethodID `path:"paymentMethodId" doc:"The method's ID."`
	httpapi.Precondition
	Body struct {
		IsDefault httpapi.Patch[bool] `json:"is_default" required:"false" doc:"true, to make it the default: a customer's default is changed by making another the default, never by unsetting it." example:"true"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateMethod(ctx context.Context, in *updateMethodInput) (*methodOutput, error) {
	if in.Body.IsDefault.Null || in.Body.IsDefault.Set() && !in.Body.IsDefault.Value {
		return nil, httpapi.Invalid("body.is_default", "can only be set to true: make another method the default "+
			"instead")
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	var m store.PaymentsMethod
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		m, err = q.LockMethod(ctx, in.MethodID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchMethod
		}
		if err != nil {
			return err
		}
		if check && m.Version != want {
			return httpapi.PreconditionFailed()
		}
		if !in.Body.IsDefault.Set() || m.IsDefault {
			return nil
		}
		if err := q.ClearDefault(ctx, store.ClearDefaultParams{CustomerID: m.CustomerID, Keep: m.ID}); err != nil {
			return err
		}
		m, err = q.MakeDefault(ctx, m.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &methodOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(m.Version), Body: toMethod(m)}, nil
}

type deleteMethodInput struct {
	httpapi.InWorkspace
	MethodID typeid.PaymentMethodID `path:"paymentMethodId" doc:"The method's ID."`
	httpapi.Precondition
}

func (s *Service) deleteMethod(ctx context.Context, in *deleteMethodInput) (*struct{}, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	var m store.PaymentsMethod
	var gone bool
	err = s.run(ctx, func(q *store.Queries) error {
		m, err = q.GetMethod(ctx, in.MethodID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			gone = true
			return nil
		}
		if err == nil && check && m.Version != want {
			return httpapi.PreconditionFailed()
		}
		return err
	})
	if err != nil || gone {
		return nil, err
	}
	// Forgotten at the provider first: a method kept here but gone there is only shown, never charged.
	err = s.run(ctx, func(q *store.Queries) error {
		a, err := q.GetAccount(ctx, m.AccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // its account is disconnected: nothing more is charged through it
		}
		if err != nil {
			return err
		}
		p, err := s.provider(a)
		if err != nil {
			return nil //nolint:nilerr // its provider is off here: nothing more is charged through it
		}
		c, err := s.credentials(a)
		if err != nil {
			return nil //nolint:nilerr // its keys are unreadable: nothing more is charged through it
		}
		if err := p.Detach(ctx, c, m.ProviderRef); err != nil {
			slog.WarnContext(ctx, "the payment provider couldn't forget a method", "error", err.Error())
			return errProvider
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		_, err := store.New(tx).DeleteMethod(ctx, m.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return nil, err
}

var _ = fmt.Sprint
