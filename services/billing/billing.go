// Package billing is the billing service: a workspace's account with the payment provider, the payment method on
// file, and the provider's word about it, by signed webhook events. It keeps no plan: tenants does, and is told, over
// HTTP through its client, when a payment method goes on file (Pay as you go) or comes off (Free).
//
// It's inert until the installation configures a provider (BILLING_PROVIDER stripe): without one, every operation is
// 404, and the installation has no plans at all (docs/engineering/billing.md).
package billing

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/billing/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Name is the service's name and its schema's.
const Name = "billing"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the billing service.
type Service struct {
	pool *pgxpool.Pool
	// provider is the payment provider, nil where the installation doesn't bill.
	provider Provider
	// tenants is tenants' client: told when a workspace's plan moves.
	tenants *tenantsclient.Client
	// sites is where the app is: what the provider's hosted page comes back to.
	sites config.Sites
}

// New returns the service, querying through pool as the app role. Without a provider (WithProvider), it's off.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WithProvider is the service on the payment provider; nil leaves it off.
func (s *Service) WithProvider(p Provider) *Service {
	s.provider = p
	return s
}

// WithTenants is the service telling tenants, through its client, when a workspace's plan moves.
func (s *Service) WithTenants(c *tenantsclient.Client) *Service {
	s.tenants = c
	return s
}

// WithSites is where the rest of the install is: the app is where the provider's hosted page comes back to.
func (s *Service) WithSites(sites config.Sites) *Service {
	s.sites = sites
	return s
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Billing",
		Description: "A workspace's payment method, kept by the payment provider, where the installation bills. " +
			"Where it doesn't, each of these is 404."})
	tags := []string{"Billing"}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-payment-methods", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/payment-methods", Tags: tags,
		Middlewares: noStore,
		Summary:     "List a workspace's payment methods",
		Description: "The payment method on file, for the workspace's owners: one at most, shown by its brand and its " +
			"last four digits, never more. `[]` when there's none. A page at a time: `limit` of them (25 unless it " +
			"says, 100 at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listPaymentMethods)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-payment-method-setup", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/payment-method-setups", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Start adding a payment method",
		Description: "Opens the payment provider's hosted page for adding a payment method to the workspace, for its " +
			"owners: send the person to `url`. They come back to `return_path` on the app, finished or not. The " +
			"method is on file once the provider says so, by its signed event, and then the workspace is on Pay as you " +
			"go; until then a workspace waiting for one stays pending. A method already on file is replaced. Nothing " +
			"is charged.",
	}, s.createSetup)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-payment-method", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/payment-methods/{paymentMethodId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a workspace's payment method",
		Description: "Takes the payment method off file, for the workspace's owners, which moves it to Free: its " +
			"members and data all stay, and only adding past Free's limits is refused. 422 when Free isn't open to " +
			"it: one of its owners owns a Free workspace already, and a person can own one.",
	}, s.deletePaymentMethod)
	huma.Register(api, huma.Operation{
		OperationID: "create-billing-event",
		Method:      http.MethodPost, Path: "/billing-events", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Receive the payment provider's event",
		Description: "Where the payment provider sends its events, signed with the webhook's secret: a payment method " +
			"added on its hosted page, or taken off. Anything unsigned, signed otherwise or more than five minutes " +
			"old is 400; an event of no use here is 204, and nothing is done. Each is handled so that the same event " +
			"twice leaves things as once.",
	}, s.receiveEvent)
}

var (
	errOff      = huma.Error404NotFound("Billing isn't set up on this installation: every workspace is unlimited.")
	errSignIn   = huma.Error401Unauthorized("Sign in to continue.")
	errOwners   = huma.Error403Forbidden("Your role in this workspace doesn't let you manage its billing.")
	errNoMethod = huma.Error404NotFound("There's no such payment method on file.")
)

// owner is the caller and their workspace, when billing is on and they own it.
func (s *Service) owner(ctx context.Context) (uuid.UUID, auth.Membership, error) {
	if s.provider == nil {
		return uuid.UUID{}, auth.Membership{}, errOff
	}
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return user, m, errSignIn
	}
	if m.Role != auth.RoleOwner {
		return user, m, errOwners
	}
	return user, m, nil
}

// PaymentMethod is a payment method on file, as the API shows it.
type PaymentMethod struct {
	ID    string `json:"id" doc:"The payment method's ID at the provider." example:"pm_1QxExample"`
	Brand string `json:"brand" doc:"Its brand, as the provider names it." example:"visa"`
	Last4 string `json:"last4" doc:"Its last four digits." example:"4242"`
}

type listPaymentMethodsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listPaymentMethodsOutput struct {
	Link string          `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []PaymentMethod `nullable:"false"`
}

func (s *Service) listPaymentMethods(ctx context.Context, in *listPaymentMethodsInput) (*listPaymentMethodsOutput,
	error) {
	_, m, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := in.After(ctx, new(string)); err != nil {
		return nil, err
	}
	account, err := s.account(ctx, m.Workspace)
	if err != nil {
		return nil, err
	}
	out := []PaymentMethod{}
	if account != nil && account.PaymentMethodID != nil && in.Cursor == "" {
		out = append(out, PaymentMethod{ID: *account.PaymentMethodID, Brand: deref(account.CardBrand),
			Last4: deref(account.CardLast4)})
	}
	return &listPaymentMethodsOutput{Body: out}, nil
}

func (s *Service) account(ctx context.Context, workspace uuid.UUID) (*store.BillingAccount, error) {
	var a store.BillingAccount
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		a, err = store.New(tx).Account(ctx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

type createSetupInput struct {
	httpapi.InWorkspace
	Body struct {
		ReturnPath string `json:"return_path" minLength:"1" maxLength:"500" doc:"Where on the app the person comes back to, finished or not: a path, starting with one slash." example:"/acme/settings/billing"`
	}
}

type setupOutput struct {
	Body struct {
		URL string `json:"url" format:"uri" doc:"The provider's hosted page: send the person there." example:"https://checkout.stripe.com/c/pay/cs_test_example"`
	}
}

func (s *Service) createSetup(ctx context.Context, in *createSetupInput) (*setupOutput, error) {
	_, m, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	returnURL, err := s.returnURL(in.Body.ReturnPath)
	if err != nil {
		return nil, err
	}
	var customer string
	// The account's customer, made the first time: under the account's lock, so two at once make one.
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if err == nil {
			customer = a.CustomerID
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if customer, err = s.provider.CreateCustomer(ctx, m.Workspace); err != nil {
			return err
		}
		_, err = q.CreateAccount(ctx, customer)
		return err
	})
	if err != nil {
		return nil, err
	}
	page, err := s.provider.StartSetup(ctx, customer, m.Workspace, returnURL)
	if err != nil {
		return nil, err
	}
	out := &setupOutput{}
	out.Body.URL = page
	return out, nil
}

// returnURL is the app's page at path: a path alone, so the provider can only send someone back to the app.
func (s *Service) returnURL(path string) (string, error) {
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) ||
		u.Scheme != "" || u.Host != "" {
		return "", huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "body.return_path", Message: "isn't a path on the app: start it with one slash"})
	}
	return s.sites.AppURL(path), nil
}

type paymentMethodInput struct {
	httpapi.InWorkspace
	PaymentMethodID string `path:"paymentMethodId" maxLength:"255" doc:"The payment method's ID at the provider." example:"pm_1QxExample"`
}

func (s *Service) deletePaymentMethod(ctx context.Context, in *paymentMethodInput) (*struct{}, error) {
	user, m, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	account, err := s.account(ctx, m.Workspace)
	if err != nil {
		return nil, err
	}
	if account == nil || account.PaymentMethodID == nil || *account.PaymentMethodID != in.PaymentMethodID {
		return nil, errNoMethod
	}
	// To Free first: refused, the card stays and nothing changes.
	_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: m.Workspace,
		Plan: string(entitlements.Free), Status: string(entitlements.Active), By: user})
	if errors.Is(err, tenantsclient.ErrFreeTaken) {
		return nil, huma.Error422UnprocessableEntity("Free isn't open to this workspace: one of its owners owns a " +
			"Free workspace already, and a person can own one. Keep a payment method on file, or delete a workspace.")
	}
	if err != nil {
		return nil, err
	}
	if err := s.provider.Detach(ctx, in.PaymentMethodID); err != nil {
		return nil, err
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		n, err := store.New(tx).ClearPaymentMethod(ctx, &in.PaymentMethodID)
		if err != nil || n == 0 {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{
			Action: securitylog.PaymentMethodRemoved, User: user})
	})
	return nil, err
}

type eventInput struct {
	Signature string `header:"Stripe-Signature" required:"true" maxLength:"2048" doc:"The provider's signature over the event: its timestamp and its HMAC with the webhook's secret." example:"t=1765296000,v1=5257a869e7ecebeda32affa62cdca3fa51cad7e77a0e56ff536d0ce8e108d8bd"`
	// RawBody is the event exactly as sent: what the signature is checked over.
	RawBody []byte
	Body    struct {
		_    struct{}       `json:"-" additionalProperties:"true"` //nolint:revive // the schema's tags, which Huma reads from _
		ID   string         `json:"id" maxLength:"255" doc:"The event's ID at the provider." example:"evt_1QxExample"`
		Type string         `json:"type" maxLength:"255" doc:"What happened, as the provider names it: setup_intent.succeeded and payment_method.detached are acted on, and every other is ignored." example:"payment_method.detached"`
		Data map[string]any `json:"data" doc:"The object the event is about, as the provider sends it." example:"{\"object\":{\"id\":\"pm_1QxExample\",\"object\":\"payment_method\"},\"previous_attributes\":{\"customer\":\"cus_Example\"}}"`
	}
}

func (s *Service) receiveEvent(ctx context.Context, in *eventInput) (*struct{}, error) {
	if s.provider == nil {
		return nil, errOff
	}
	ev, err := s.provider.ParseEvent(ctx, in.RawBody, in.Signature)
	if errors.Is(err, ErrSignature) {
		return nil, huma.Error400BadRequest("The event isn't signed by the payment provider, or is too old.")
	}
	if err != nil {
		return nil, err // the provider couldn't be asked: 500, and it sends the event again
	}
	switch ev.Kind {
	case EventSetupCompleted:
		return nil, s.onFile(ctx, ev)
	case EventPaymentMethodDetached:
		return nil, s.offFile(ctx, ev)
	default:
		return nil, nil
	}
}

// ours reports whether ev's customer is the one the workspace's account has: the provider's metadata names the
// workspace, and this checks the two agree before anything is believed.
func ours(a store.BillingAccount, ev Event) bool { return a.CustomerID == ev.Customer }

// onFile is a payment method on file: kept, made the customer's default, the one before it detached, and the
// workspace moved to Pay as you go.
func (s *Service) onFile(ctx context.Context, ev Event) error {
	var before *string
	err := database.InTenant(ctx, s.pool, ev.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotOurs
		}
		if err != nil {
			return err
		}
		if !ours(a, ev) {
			return errNotOurs
		}
		if a.PaymentMethodID != nil && *a.PaymentMethodID == ev.PaymentMethod {
			return nil // the same event again
		}
		before = a.PaymentMethodID
		if err := s.provider.UseByDefault(ctx, ev.Customer, ev.PaymentMethod); err != nil {
			return err
		}
		if _, err := q.SetPaymentMethod(ctx, store.SetPaymentMethodParams{PaymentMethodID: &ev.PaymentMethod,
			CardBrand: &ev.Card.Brand, CardLast4: last4(ev.Card.Last4)}); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ev.Workspace, securitylog.Event{
			Action: securitylog.PaymentMethodAdded})
	})
	if errors.Is(err, errNotOurs) {
		slog.WarnContext(ctx, "a billing event for a customer the workspace doesn't have", "event_id", ev.ID)
		return nil
	}
	if err != nil {
		return err
	}
	if before != nil {
		if err := s.provider.Detach(ctx, *before); err != nil {
			slog.ErrorContext(ctx, "detaching a replaced payment method", "error", err.Error())
		}
	}
	_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: ev.Workspace,
		Plan: string(entitlements.PayAsYouGo), Status: string(entitlements.Active)})
	return err
}

// offFile is a payment method taken off at the provider: forgotten, if it's the one on file, and the workspace moved
// to Free, or, where Free isn't open to it, to Pay as you go pending: Free's capacity, and nothing lost either way.
func (s *Service) offFile(ctx context.Context, ev Event) error {
	var cleared int64
	err := database.InTenant(ctx, s.pool, ev.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ours(a, ev)) {
			return errNotOurs
		}
		if err != nil {
			return err
		}
		if cleared, err = q.ClearPaymentMethod(ctx, &ev.PaymentMethod); err != nil || cleared == 0 {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ev.Workspace, securitylog.Event{
			Action: securitylog.PaymentMethodRemoved})
	})
	if errors.Is(err, errNotOurs) || (err == nil && cleared == 0) {
		return nil // not ours, or not the one on file: removed through us already, or replaced
	}
	if err != nil {
		return err
	}
	_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: ev.Workspace,
		Plan: string(entitlements.Free), Status: string(entitlements.Active), OrPending: true})
	return err
}

var errNotOurs = errors.New("billing: the event's customer isn't the workspace's")

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// last4 is what's kept of a card's number: four digits, or nothing.
func last4(s string) *string {
	if len(s) != 4 || strings.Trim(s, "0123456789") != "" {
		return nil
	}
	return &s
}
