package payments

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ProviderStripe is Stripe's name, as an account names its provider.
const ProviderStripe = "stripe"

// Stripe is the Provider on Stripe, with each workspace's own account: customers, SetupIntents completed by the
// Payment Element in the browser (Stripe's hosted fields, so card and bank details go to Stripe alone), PaymentIntents
// confirmed off session, refunds, and webhook events signed with the account's endpoint secret.
type Stripe struct {
	backends *stripe.Backends
}

// The metadata keys a Stripe object carries Harbinger's IDs under, so its events name them back.
const (
	workspaceKey = "workspace_id"
	customerKey  = "customer_id"
	paymentKey   = "payment_id"
	setupKey     = "setup_id"
)

// NewStripe is the provider. apiURL, when given, is where it calls instead of Stripe's API: stripe-mock, in tests.
func NewStripe(apiURL string) *Stripe {
	cfg := &stripe.BackendConfig{HTTPClient: &http.Client{Timeout: 30 * time.Second},
		LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull}}
	if apiURL != "" {
		cfg.URL = stripe.String(apiURL)
	}
	return &Stripe{backends: stripe.NewBackendsWithConfig(cfg)}
}

func (s *Stripe) client(c Credentials) *stripe.Client {
	return stripe.NewClient(c.SecretKey, stripe.WithBackends(s.backends))
}

// SignatureHeader implements Provider.
func (s *Stripe) SignatureHeader() string { return "Stripe-Signature" }

// Check implements Provider: the account's balance, read, which any working secret or restricted key with that
// permission may.
func (s *Stripe) Check(ctx context.Context, c Credentials) error {
	if _, err := s.client(c).V1Balance.Retrieve(ctx, nil); err != nil {
		return fmt.Errorf("stripe: reading the balance: %w", err)
	}
	return nil
}

// Customer implements Provider.
func (s *Stripe) Customer(ctx context.Context, c Credentials, customer uuid.UUID) (string, error) {
	params := &stripe.CustomerCreateParams{Metadata: map[string]string{
		workspaceKey: typeid.WorkspaceID(c.Workspace).String(), customerKey: typeid.CustomerID(customer).String()}}
	params.SetIdempotencyKey("harbinger-customer-" + c.Account.String() + "-" + customer.String())
	cu, err := s.client(c).V1Customers.Create(ctx, params)
	if err != nil {
		return "", fmt.Errorf("stripe: creating a customer: %w", err)
	}
	return cu.ID, nil
}

// StartSetup implements Provider: a SetupIntent for off-session use, its payment methods those the account's
// dashboard turns on, none needing a redirect.
func (s *Stripe) StartSetup(ctx context.Context, c Credentials, setup uuid.UUID, customerRef string) (Setup, error) {
	params := &stripe.SetupIntentCreateParams{Customer: stripe.String(customerRef), Usage: stripe.String("off_session"),
		AutomaticPaymentMethods: &stripe.SetupIntentCreateAutomaticPaymentMethodsParams{Enabled: new(true),
			AllowRedirects: stripe.String("never")},
		Metadata: map[string]string{workspaceKey: typeid.WorkspaceID(c.Workspace).String(),
			setupKey: typeid.PaymentSetupID(setup).String()}}
	params.SetIdempotencyKey("harbinger-setup-" + setup.String())
	si, err := s.client(c).V1SetupIntents.Create(ctx, params)
	if err != nil {
		return Setup{}, fmt.Errorf("stripe: starting a setup: %w", err)
	}
	return Setup{Ref: si.ID, ClientSecret: si.ClientSecret}, nil
}

// FinishSetup implements Provider: the SetupIntent, read again from Stripe rather than believed from the browser.
func (s *Stripe) FinishSetup(ctx context.Context, c Credentials, setupRef, _ string) (Method, error) {
	params := &stripe.SetupIntentRetrieveParams{}
	params.AddExpand("payment_method")
	si, err := s.client(c).V1SetupIntents.Retrieve(ctx, setupRef, params)
	if err != nil {
		return Method{}, fmt.Errorf("stripe: reading a setup: %w", err)
	}
	if si.Status != stripe.SetupIntentStatusSucceeded || si.PaymentMethod == nil {
		return Method{}, ErrSetupIncomplete
	}
	return methodFrom(si.PaymentMethod)
}

// methodFrom is what's kept of a Stripe payment method: a card's brand, last four and expiry, or a US bank account's
// bank and last four.
func methodFrom(pm *stripe.PaymentMethod) (Method, error) {
	m := Method{Ref: pm.ID}
	switch {
	case pm.Card != nil:
		m.Kind, m.Brand, m.Last4 = KindCard, string(pm.Card.Brand), pm.Card.Last4
		m.ExpMonth, m.ExpYear = int32(pm.Card.ExpMonth), int32(pm.Card.ExpYear) //nolint:gosec // 1 to 12, and a year
	case pm.USBankAccount != nil:
		m.Kind, m.BankName, m.Last4 = KindBank, pm.USBankAccount.BankName, pm.USBankAccount.Last4
	default:
		return Method{}, fmt.Errorf("stripe: a payment method of type %s, which isn't taken here", pm.Type)
	}
	return m, nil
}

// threeDecimals are the currencies ISO 4217 gives three decimals, which Stripe takes in thousandths only in tens.
var threeDecimals = map[string]bool{"BHD": true, "JOD": true, "KWD": true, "OMR": true, "TND": true}

// stripeAmount is amount as Stripe takes it: its minor units are ISO 4217's for every currency it supports, but in a
// three-decimal currency only a multiple of ten (a whole hundredth), and in ISK only a whole krona as two decimals.
func stripeAmount(a money.Amount) (int64, string, error) {
	if err := a.Validate(); err != nil {
		return 0, "", ErrCurrency
	}
	switch {
	case threeDecimals[a.Currency] && a.Amount%10 != 0:
		return 0, "", ErrCurrency
	case a.Currency == "ISK":
		return a.Amount * 100, "isk", nil // Stripe writes ISK with two decimals, always zero
	}
	return a.Amount, strings.ToLower(a.Currency), nil
}

// Charge implements Provider: a PaymentIntent confirmed off session against the customer's method, with key as
// Stripe's idempotency key.
func (s *Stripe) Charge(ctx context.Context, c Credentials, ch Charge) (Charged, error) {
	amount, currency, err := stripeAmount(ch.Amount)
	if err != nil {
		return Charged{}, err
	}
	params := &stripe.PaymentIntentCreateParams{Amount: new(amount), Currency: stripe.String(currency),
		Customer: stripe.String(ch.CustomerRef), PaymentMethod: stripe.String(ch.MethodRef),
		Confirm: new(true), OffSession: new(true),
		Metadata: map[string]string{workspaceKey: typeid.WorkspaceID(c.Workspace).String(),
			paymentKey: typeid.PaymentID(ch.Payment).String()}}
	if ch.Description != "" {
		params.Description = stripe.String(ch.Description)
	}
	params.SetIdempotencyKey(ch.Key)
	pi, err := s.client(c).V1PaymentIntents.Create(ctx, params)
	if stripeErr, ok := errors.AsType[*stripe.Error](err); ok && stripeErr.Type == stripe.ErrorTypeCard {
		// A decline: an answer, not an error. Its PaymentIntent is kept, failed, to name.
		code := string(stripeErr.DeclineCode)
		if code == "" {
			code = string(stripeErr.Code)
		}
		out := Charged{Status: StatusFailed, Code: code, Decline: declineOf(code)}
		if stripeErr.PaymentIntent != nil {
			out.Ref = stripeErr.PaymentIntent.ID
		}
		return out, nil
	}
	if err != nil {
		return Charged{}, fmt.Errorf("stripe: taking a payment: %w", err)
	}
	return chargedFrom(pi), nil
}

// chargedFrom is how a PaymentIntent stands, in this service's words.
func chargedFrom(pi *stripe.PaymentIntent) Charged {
	out := Charged{Ref: pi.ID}
	switch pi.Status {
	case stripe.PaymentIntentStatusSucceeded:
		out.Status = StatusSucceeded
	case stripe.PaymentIntentStatusProcessing:
		out.Status = StatusProcessing
	default:
		// Off session, anything else (another method needed, an action the customer must take, cancelled) has
		// failed: nobody is there to finish it.
		out.Status, out.Code = StatusFailed, string(pi.Status)
		if pi.LastPaymentError != nil {
			out.Code = string(pi.LastPaymentError.DeclineCode)
			if out.Code == "" {
				out.Code = string(pi.LastPaymentError.Code)
			}
		}
		out.Decline = declineOf(out.Code)
	}
	return out
}

// Status implements Provider.
func (s *Stripe) Status(ctx context.Context, c Credentials, ref string) (Charged, error) {
	pi, err := s.client(c).V1PaymentIntents.Retrieve(ctx, ref, nil)
	if err != nil {
		return Charged{}, fmt.Errorf("stripe: reading a payment: %w", err)
	}
	return chargedFrom(pi), nil
}

// Refund implements Provider.
func (s *Stripe) Refund(ctx context.Context, c Credentials, paymentRef string, amount money.Amount,
	key string) (Refunded, error) {
	n, _, err := stripeAmount(amount)
	if err != nil {
		return Refunded{}, err
	}
	params := &stripe.RefundCreateParams{PaymentIntent: stripe.String(paymentRef), Amount: new(n)}
	params.SetIdempotencyKey(key)
	r, err := s.client(c).V1Refunds.Create(ctx, params)
	if err != nil {
		return Refunded{}, fmt.Errorf("stripe: refunding a payment: %w", err)
	}
	return Refunded{Ref: r.ID, Succeeded: r.Status == stripe.RefundStatusSucceeded || r.Status == stripe.RefundStatusPending}, nil
}

// Detach implements Provider.
func (s *Stripe) Detach(ctx context.Context, c Credentials, methodRef string) error {
	_, err := s.client(c).V1PaymentMethods.Detach(ctx, methodRef, nil)
	if stripeErr, ok := errors.AsType[*stripe.Error](err); ok && stripeErr.Code == stripe.ErrorCodeResourceMissing {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stripe: detaching a payment method: %w", err)
	}
	return nil
}

// eventObject is what's read of an event's object: its ID, and a PaymentIntent's status and last error.
type eventObject struct {
	ID               string `json:"id"`
	Status           string `json:"status"`
	LastPaymentError *struct {
		Code        string `json:"code"`
		DeclineCode string `json:"decline_code"`
	} `json:"last_payment_error"`
}

// ParseEvent implements Provider. The signature is checked against the account's endpoint secret within Stripe's
// default tolerance (five minutes), before anything is read, so a replayed old event is refused; the event's API
// version isn't, since only the few fields read here are used, each by name.
func (s *Stripe) ParseEvent(_ context.Context, c Credentials, payload []byte, signature string) (Event, error) {
	e, err := webhook.ConstructEventWithOptions(payload, signature, c.WebhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		return Event{}, ErrSignature
	}
	ev := Event{ID: e.ID, At: time.Unix(e.Created, 0).UTC()}
	var o eventObject
	if err := json.Unmarshal(e.Data.Raw, &o); err != nil {
		return Event{}, fmt.Errorf("stripe: reading an event's object: %w", err)
	}
	ev.Ref = o.ID
	switch e.Type { //nolint:exhaustive // every other event of Stripe's is ignored, by default
	case stripe.EventTypePaymentIntentSucceeded:
		ev.Kind, ev.Charged = EventPaymentSucceeded, Charged{Ref: o.ID, Status: StatusSucceeded}
	case stripe.EventTypePaymentIntentPaymentFailed:
		code := "payment_failed"
		if o.LastPaymentError != nil {
			code = o.LastPaymentError.DeclineCode
			if code == "" {
				code = o.LastPaymentError.Code
			}
		}
		ev.Kind = EventPaymentFailed
		ev.Charged = Charged{Ref: o.ID, Status: StatusFailed, Code: code, Decline: declineOf(code)}
	case stripe.EventTypeSetupIntentSucceeded:
		ev.Kind = EventSetupSucceeded
	case stripe.EventTypePaymentMethodDetached:
		ev.Kind = EventMethodDetached
	}
	return ev, nil
}
