// Package billing is the billing service: a workspace's account with the payment provider, the payment method on
// file, and the provider's word about it, by signed webhook events. It keeps no plan: tenants does, and is told, over
// HTTP through its client, when a payment method goes on file (Pay as you go) or comes off (Free).
//
// The provider's side is inert until the installation configures one (BILLING_PROVIDER stripe): without one, its
// operations are 404, and the installation has no plans at all (docs/engineering/billing.md). The usage ledger
// (usage.go) and a workspace's month (month.go) work either way.
package billing

import (
	"bytes"
	"context"
	"embed"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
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
	// ensured is when each workspace's retention job was last made sure of (retention.go).
	ensured ensured
	// holds are each workspace's legal holds, which retention asks for: tenants' client (WithTenants), or
	// WithHolds'. Nil, retention removes nothing.
	holds retention.Holds
	// prices are the models' prices AI's tokens are rated at (rating.go): ai's client, WithModelPrices.
	prices ModelPrices
}

// New returns the service, querying through pool as the app role. Without a provider (WithProvider), it's off.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WithProvider is the service on the payment provider; nil leaves it off.
func (s *Service) WithProvider(p Provider) *Service {
	s.provider = p
	return s
}

// WithTenants is the service telling tenants, through its client, when a workspace's plan moves, and asking it for a
// workspace's legal holds before retention removes its usage.
func (s *Service) WithTenants(c *tenantsclient.Client) *Service {
	s.tenants = c
	if c != nil {
		s.holds = c
	}
	return s
}

// WithModelPrices is where the service finds the models' prices it rates AI's tokens at: ai's client.
func (s *Service) WithModelPrices(p ModelPrices) *Service {
	s.prices = p
	return s
}

// WithHolds returns the service asking holds for each workspace's legal holds before its retention removes anything,
// in place of tenants' client.
func (s *Service) WithHolds(holds retention.Holds) *Service {
	s.holds = holds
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
		Description: "A workspace's payment method, kept by the payment provider, where the installation bills: " +
			"where it doesn't, those operations are 404. And its month's usage and what it comes to, in either case."})
	tags := []string{"Billing"}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-payment-methods", Security: auth.SessionOnly(),
		Extensions: httpapi.Permission("billing:see"),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/payment-methods", Tags: tags,
		Middlewares: noStore,
		Summary:     "List a workspace's payment methods",
		Description: "The payment method on file, for the workspace's owners: one at most, shown by its brand and its " +
			"last four digits, never more. `[]` when there's none. A page at a time: `limit` of them (25 unless it " +
			"says, 100 at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listPaymentMethods)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-payment-method-setup", Security: auth.SessionOnly(),
		Extensions: httpapi.Permission("billing:manage"),
		Method:     http.MethodPost, Path: "/workspaces/{workspaceId}/payment-method-setups", Tags: tags,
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
		Extensions: httpapi.Permission("billing:manage"),
		Method:     http.MethodDelete, Path: "/workspaces/{workspaceId}/payment-methods/{paymentMethodId}", Tags: tags,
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
		Middlewares:   append(huma.Middlewares{s.signedFirst(api)}, noStore...),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Receive the payment provider's event",
		Description: "Where the payment provider sends its events, signed with the webhook's secret: a payment method " +
			"added on its hosted page, or taken off. The signature is checked over the body as sent before anything " +
			"else: anything unsigned, signed otherwise or more than five minutes old is 400, whatever its body. An " +
			"event of no use here is 204, and nothing is done; so is one about a setup older than the payment method " +
			"on file, or a payment method no longer its customer's. Each is handled so that the same event twice " +
			"leaves things as once.",
	}, s.receiveEvent)
	s.registerMonth(api, tags)
}

var (
	errOff      = huma.Error404NotFound("Billing isn't set up on this installation: every workspace is unlimited.")
	errSignIn   = huma.Error401Unauthorized("Sign in to continue.")
	errOwners   = huma.Error403Forbidden("Your role in this workspace doesn't let you manage its billing.")
	errNoMethod = huma.Error404NotFound("There's no such payment method on file.")
)

// owner is the caller and their workspace, when billing is on and they hold permission there.
func (s *Service) owner(ctx context.Context, permission string) (uuid.UUID, auth.Membership, error) {
	if s.provider == nil {
		return uuid.UUID{}, auth.Membership{}, errOff
	}
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return user, m, errSignIn
	}
	if !access.Can(ctx, permission) {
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
	_, m, err := s.owner(ctx, billingclient.SeeBilling)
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
	_, m, err := s.owner(ctx, billingclient.ManageBilling)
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
	user, m, err := s.owner(ctx, billingclient.ManageBilling)
	if err != nil {
		return nil, err
	}
	// The whole removal holds the account's lock, so a payment method going on file meanwhile (onFile, which takes
	// it too) lands before it or after it, never between its steps.
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (a.PaymentMethodID == nil ||
			*a.PaymentMethodID != in.PaymentMethodID)) {
			return errNoMethod
		}
		if err != nil {
			return err
		}
		// To Free first: refused, the card stays and nothing changes.
		_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: typeid.WorkspaceID(m.Workspace),
			Plan: string(entitlements.Free), Status: string(entitlements.Active), By: typeid.UserID(user)})
		if errors.Is(err, tenantsclient.ErrFreeTaken) {
			return huma.Error422UnprocessableEntity("Free isn't open to this workspace: one of its owners owns a " +
				"Free workspace already, and a person can own one. Keep a payment method on file, or delete a workspace.")
		}
		if err != nil {
			return err
		}
		// Then off at the provider. Failing, the workspace goes back to Pay as you go, its card still on file: never
		// on Free with a card kept.
		if err := s.provider.Detach(ctx, in.PaymentMethodID); err != nil {
			if _, back := s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: typeid.WorkspaceID(m.Workspace),
				Plan: string(entitlements.PayAsYouGo), Status: string(entitlements.Active), By: typeid.UserID(user)}); back != nil {
				slog.ErrorContext(ctx, "moving a workspace back to Pay as you go", "error", back.Error())
			}
			return err
		}
		if _, err := q.ClearPaymentMethod(ctx, &in.PaymentMethodID); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{
			Action: securitylog.PaymentMethodRemoved, User: user})
	})
	return nil, err
}

type eventInput struct {
	Signature string `header:"Stripe-Signature" required:"true" maxLength:"2048" doc:"The provider's signature over the event: its timestamp and its HMAC with the webhook's secret." example:"t=1765296000,v1=5257a869e7ecebeda32affa62cdca3fa51cad7e77a0e56ff536d0ce8e108d8bd"`
	Body      struct {
		_    struct{}       `json:"-" additionalProperties:"true"` //nolint:revive // the schema's tags, which Huma reads from _
		ID   string         `json:"id" maxLength:"255" doc:"The event's ID at the provider." example:"evt_1QxExample"`
		Type string         `json:"type" maxLength:"255" doc:"What happened, as the provider names it: setup_intent.succeeded and payment_method.detached are acted on, and every other is ignored." example:"payment_method.detached"`
		Data map[string]any `json:"data" doc:"The object the event is about, as the provider sends it." example:"{\"object\":{\"id\":\"pm_1QxExample\",\"object\":\"payment_method\"},\"previous_attributes\":{\"customer\":\"cus_Example\"}}"`
	}
}

// eventKey carries the event, as the provider read it from the signed bytes, from signedFirst to receiveEvent.
type eventKey struct{}

// maxEvent is the most of an event that's read: the provider's are a few kilobytes.
const maxEvent = 1 << 20

// signedFirst checks an event's signature over its bytes as sent, before Huma parses or validates any of them:
// unsigned, signed otherwise or too old is 400 whatever the body is, never a schema's 422 telling someone who can't
// sign what an event looks like. The event, as the provider read it, goes on to receiveEvent; Huma reads the same
// bytes after.
func (s *Service) signedFirst(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if s.provider == nil {
			next(ctx) // receiveEvent answers that billing is off
			return
		}
		body, err := io.ReadAll(io.LimitReader(ctx.BodyReader(), maxEvent+1))
		if err != nil || len(body) > maxEvent {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "The event couldn't be read.")
			return
		}
		ev, err := s.provider.ParseEvent(ctx.Context(), body, ctx.Header("Stripe-Signature"))
		if errors.Is(err, ErrSignature) {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest,
				"The event isn't signed by the payment provider, or is too old.")
			return
		}
		if err != nil { // the provider couldn't be asked: 500, and it sends the event again
			slog.ErrorContext(ctx.Context(), "reading a billing event", "error", err.Error())
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "The event couldn't be handled. Send it again.")
			return
		}
		next(withBody{request: huma.WithValue(ctx, eventKey{}, ev), body: body})
	}
}

// withBody is a request's context with its body, already read, to read again.
type withBody struct {
	request
	body []byte
}

// request is huma.Context by another name, so withBody embeds it without a field named Context, which would hide the
// interface's Context method.
type request = huma.Context

func (c withBody) BodyReader() io.Reader { return bytes.NewReader(c.body) }

func (s *Service) receiveEvent(ctx context.Context, _ *eventInput) (*struct{}, error) {
	ev, ok := ctx.Value(eventKey{}).(Event)
	if s.provider == nil || !ok {
		return nil, errOff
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

// onFile is a payment method on file: kept, the workspace moved to Pay as you go, the one before detached, and the
// one on file made the customer's default. A setup no later than the last one on file is never believed over it,
// however late or often its event comes: an older one, or the last one again once it's been removed. The decision and the write are one short transaction under the account's lock, tenants
// told inside it so a removal can't land between; the provider is called only after it commits.
func (s *Service) onFile(ctx context.Context, ev Event) error {
	var before *string
	err := database.InTenant(ctx, s.pool, ev.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ours(a, ev)) {
			return errNotOurs
		}
		if err != nil {
			return err
		}
		same := a.PaymentMethodID != nil && *a.PaymentMethodID == ev.PaymentMethod // the same event again
		// A setup no later than the last one on file: older, or that one again after it came off.
		if !same && a.PaymentMethodAt != nil && !ev.At.After(*a.PaymentMethodAt) {
			return errStale
		}
		if !same {
			before = a.PaymentMethodID
			if _, err := q.SetPaymentMethod(ctx, store.SetPaymentMethodParams{PaymentMethodID: &ev.PaymentMethod,
				CardBrand: &ev.Card.Brand, CardLast4: last4(ev.Card.Last4), PaymentMethodAt: &ev.At}); err != nil {
				return err
			}
			if err := securitylog.ForWorkspace(ctx, tx, ev.Workspace, securitylog.Event{
				Action: securitylog.PaymentMethodAdded}); err != nil {
				return err
			}
		}
		_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: typeid.WorkspaceID(ev.Workspace),
			Plan: string(entitlements.PayAsYouGo), Status: string(entitlements.Active)})
		return err
	})
	switch {
	case errors.Is(err, errNotOurs):
		slog.WarnContext(ctx, "a billing event for a customer the workspace doesn't have", "event_id", ev.ID)
		return nil
	case errors.Is(err, errStale):
		slog.InfoContext(ctx, "a billing event older than the payment method on file", "event_id", ev.ID)
		return nil
	case errors.Is(err, auth.ErrNoWorkspace):
		// The workspace was deleted while its card was being added: the card comes off, and that's the end of it.
		return s.provider.Detach(ctx, ev.PaymentMethod)
	case err != nil:
		return err
	}
	if before != nil {
		if err := s.provider.Detach(ctx, *before); err != nil {
			slog.ErrorContext(ctx, "detaching a replaced payment method", "error", err.Error())
		}
	}
	return s.useOnFile(ctx, ev.Workspace)
}

// useOnFile makes the payment method on file the customer's default at the provider, outside any transaction: read,
// set, and read again, until what's on file held still across the call. Of two at once, the last to finish has read
// the one on file after the other's call, so the default ends as what's on file. Failing, the event is answered 500,
// and the provider's retry comes through here again.
func (s *Service) useOnFile(ctx context.Context, workspace uuid.UUID) error {
	for range 5 {
		a, err := s.account(ctx, workspace)
		if err != nil || a == nil || a.PaymentMethodID == nil {
			return err
		}
		if err := s.provider.UseByDefault(ctx, a.CustomerID, *a.PaymentMethodID); err != nil {
			return err
		}
		after, err := s.account(ctx, workspace)
		if err != nil || after == nil || after.PaymentMethodID == nil || *after.PaymentMethodID == *a.PaymentMethodID {
			return err
		}
	}
	return errors.New("billing: the payment method on file kept changing")
}

// offFile is a payment method taken off at the provider: forgotten, if it's the one on file, and the workspace moved
// to Free, or, where Free isn't open to it, to Pay as you go pending: nothing lost either way. Under the account's
// lock, as onFile, with tenants told inside it.
func (s *Service) offFile(ctx context.Context, ev Event) error {
	err := database.InTenant(ctx, s.pool, ev.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ours(a, ev)) {
			return errNotOurs
		}
		if err != nil {
			return err
		}
		cleared, err := q.ClearPaymentMethod(ctx, &ev.PaymentMethod)
		if err != nil || cleared == 0 {
			return err // not the one on file: removed through us already, or replaced
		}
		if err := securitylog.ForWorkspace(ctx, tx, ev.Workspace, securitylog.Event{
			Action: securitylog.PaymentMethodRemoved}); err != nil {
			return err
		}
		_, err = s.tenants.MovePlan(ctx, tenantsclient.PlanMove{Workspace: typeid.WorkspaceID(ev.Workspace),
			Plan: string(entitlements.Free), Status: string(entitlements.Active), OrPending: true})
		return err
	})
	if errors.Is(err, errNotOurs) || errors.Is(err, auth.ErrNoWorkspace) {
		return nil // not ours, or its workspace is gone: nothing to move
	}
	return err
}

// Forget is a deleted workspace's billing, gone with it: its customer deleted at the provider, every payment method
// with it, so nothing of it is charged again, and its account deleted. tenants', through billing's client, before the
// workspace's deletion commits. Under the account's lock, so no setup makes another customer meanwhile. Its usage
// ledger goes too, billing or not. Forgetting one with no account, or twice, changes nothing more. Where the
// installation doesn't bill there's no provider to ask.
func (s *Service) Forget(ctx context.Context, workspace uuid.UUID) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.DeleteUsage(ctx); err != nil {
			return err
		}
		if err := queue.Cancel(ctx, tx, retentionKind, workspace.String()); err != nil {
			return err
		}
		if s.provider == nil {
			return nil
		}
		if err := q.LockAccount(ctx); err != nil {
			return err
		}
		a, err := q.Account(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.provider.DeleteCustomer(ctx, a.CustomerID); err != nil {
			return err
		}
		_, err = q.DeleteAccount(ctx, a.CustomerID)
		return err
	})
}

// Internal is the service's internal endpoints, for other services through its client (services/billing/client), in
// process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+billingclient.ForgottenWorkspacesPath, s.forgetEndpoint)
	mux.HandleFunc("POST "+billingclient.UsageEventsPath, s.usageEndpoint)
	// Its part of a workspace's export, by the contract every part keeps (export.go).
	export.Mount(mux, s.exportKinds()...)
	return mux
}

func (s *Service) forgetEndpoint(w http.ResponseWriter, r *http.Request) {
	var in billingclient.ForgottenWorkspace
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := s.Forget(r.Context(), in.Workspace.UUID()); err != nil {
		slog.ErrorContext(r.Context(), "forgetting a deleted workspace's billing", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var (
	errNotOurs = errors.New("billing: the event's customer isn't the workspace's")
	errStale   = errors.New("billing: the event's setup is older than the payment method on file")
)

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
