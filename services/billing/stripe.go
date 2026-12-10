package billing

import (
	"github.com/flagon-io/harbinger/internal/typeid"

	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
)

// workspaceKey is the metadata key a customer and a setup carry the workspace's ID under.
const workspaceKey = "workspace_id"

// workspaceIn reads the workspace an object's metadata names; false when it names none, as on an object some other
// integration on the same account made.
func workspaceIn(metadata map[string]string) (uuid.UUID, bool) {
	id, err := typeid.Parse[typeid.WorkspaceID](metadata[workspaceKey])
	return id.UUID(), err == nil
}

// Stripe is the Provider on Stripe: customers, Checkout in setup mode for adding a card, and signed webhook events.
type Stripe struct {
	client        *stripe.Client
	webhookSecret string
}

// NewStripe is the provider with the secret key and the webhook's signing secret (STRIPE_SECRET_KEY,
// STRIPE_WEBHOOK_SECRET). apiURL, when given, is where it calls instead of Stripe's API: stripe-mock, in tests.
func NewStripe(secretKey, webhookSecret, apiURL string) *Stripe {
	cfg := &stripe.BackendConfig{HTTPClient: &http.Client{Timeout: 30 * time.Second},
		LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull}}
	if apiURL != "" {
		cfg.URL = stripe.String(apiURL)
	}
	return &Stripe{client: stripe.NewClient(secretKey, stripe.WithBackends(stripe.NewBackendsWithConfig(cfg))),
		webhookSecret: webhookSecret}
}

// CreateCustomer implements Provider.
func (s *Stripe) CreateCustomer(ctx context.Context, workspace uuid.UUID) (string, error) {
	params := &stripe.CustomerCreateParams{Metadata: map[string]string{workspaceKey: typeid.WorkspaceID(workspace).String()}}
	// One customer for one workspace, however often this is retried.
	params.SetIdempotencyKey("harbinger-customer-" + workspace.String())
	c, err := s.client.V1Customers.Create(ctx, params)
	if err != nil {
		return "", fmt.Errorf("stripe: creating a customer: %w", err)
	}
	return c.ID, nil
}

// StartSetup implements Provider: a Checkout session in setup mode, which saves a card to the customer and charges
// nothing.
func (s *Stripe) StartSetup(ctx context.Context, customer string, workspace uuid.UUID, returnURL string) (string,
	error) {
	meta := map[string]string{workspaceKey: typeid.WorkspaceID(workspace).String()}
	session, err := s.client.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModeSetup)), Customer: stripe.String(customer),
		Currency: stripe.String("usd"), SuccessURL: stripe.String(returnURL), CancelURL: stripe.String(returnURL),
		Metadata: meta, SetupIntentData: &stripe.CheckoutSessionCreateSetupIntentDataParams{Metadata: meta},
	})
	if err != nil {
		return "", fmt.Errorf("stripe: starting a setup: %w", err)
	}
	return session.URL, nil
}

// UseByDefault implements Provider.
func (s *Stripe) UseByDefault(ctx context.Context, customer, paymentMethod string) error {
	_, err := s.client.V1Customers.Update(ctx, customer, &stripe.CustomerUpdateParams{
		InvoiceSettings: &stripe.CustomerUpdateInvoiceSettingsParams{DefaultPaymentMethod: stripe.String(paymentMethod)},
	})
	if err != nil {
		return fmt.Errorf("stripe: making a payment method the default: %w", err)
	}
	return nil
}

// Detach implements Provider.
func (s *Stripe) Detach(ctx context.Context, paymentMethod string) error {
	_, err := s.client.V1PaymentMethods.Detach(ctx, paymentMethod, nil)
	if stripeErr, ok := errors.AsType[*stripe.Error](err); ok && stripeErr.Code == stripe.ErrorCodeResourceMissing {
		return nil // gone already
	}
	if err != nil {
		return fmt.Errorf("stripe: detaching a payment method: %w", err)
	}
	return nil
}

// DeleteCustomer implements Provider: deleting a Stripe customer takes every payment method off it too.
func (s *Stripe) DeleteCustomer(ctx context.Context, customer string) error {
	_, err := s.client.V1Customers.Delete(ctx, customer, nil)
	if stripeErr, ok := errors.AsType[*stripe.Error](err); ok && stripeErr.Code == stripe.ErrorCodeResourceMissing {
		return nil // gone already
	}
	if err != nil {
		return fmt.Errorf("stripe: deleting a customer: %w", err)
	}
	return nil
}

// setupIntent is what's read of a setup intent, as an event carries it: its customer and payment method by ID, and
// when it was made.
type setupIntent struct {
	Customer      string            `json:"customer"`
	PaymentMethod string            `json:"payment_method"`
	Created       int64             `json:"created"`
	Metadata      map[string]string `json:"metadata"`
}

// ParseEvent implements Provider. The signature is checked against the webhook's secret within Stripe's default
// tolerance (five minutes), so a replayed old event is refused; the event's API version isn't, since only the few
// fields read here are used, each by name.
func (s *Stripe) ParseEvent(ctx context.Context, payload []byte, signature string) (Event, error) {
	e, err := webhook.ConstructEventWithOptions(payload, signature, s.webhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		return Event{}, ErrSignature
	}
	ev := Event{ID: e.ID}
	switch e.Type {
	case stripe.EventTypeSetupIntentSucceeded:
		// The setup Checkout made: its metadata is the workspace's (setup_intent_data), and its payment method is
		// the one now saved to the customer.
		var si setupIntent
		if err := json.Unmarshal(e.Data.Raw, &si); err != nil {
			return Event{}, fmt.Errorf("stripe: reading a setup intent: %w", err)
		}
		workspace, ours := workspaceIn(si.Metadata)
		if !ours || si.Customer == "" || si.PaymentMethod == "" {
			return ev, nil
		}
		pm, err := s.client.V1PaymentMethods.Retrieve(ctx, si.PaymentMethod, nil)
		if err != nil {
			return Event{}, fmt.Errorf("stripe: reading a payment method: %w", err)
		}
		// Believed only while the payment method is still its customer's: one replaced or removed since was detached,
		// so a late or replayed event about it puts nothing back on file.
		if pm.Customer == nil || pm.Customer.ID != si.Customer {
			return ev, nil
		}
		ev.Kind, ev.Workspace, ev.Customer, ev.PaymentMethod = EventSetupCompleted, workspace, si.Customer, si.PaymentMethod
		ev.At = time.Unix(si.Created, 0).UTC()
		if pm.Card != nil {
			ev.Card = Card{Brand: string(pm.Card.Brand), Last4: pm.Card.Last4}
		}
		return ev, nil
	case stripe.EventTypePaymentMethodDetached:
		var pm struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(e.Data.Raw, &pm); err != nil {
			return Event{}, fmt.Errorf("stripe: reading a payment method: %w", err)
		}
		customer, _ := e.Data.PreviousAttributes["customer"].(string)
		if customer == "" || pm.ID == "" {
			return ev, nil
		}
		c, err := s.client.V1Customers.Retrieve(ctx, customer, nil)
		if err != nil {
			return Event{}, fmt.Errorf("stripe: reading a customer: %w", err)
		}
		workspace, ours := workspaceIn(c.Metadata)
		if !ours {
			return ev, nil
		}
		ev.Kind, ev.Workspace, ev.Customer, ev.PaymentMethod = EventPaymentMethodDetached, workspace, customer, pm.ID
		return ev, nil
	default:
		return ev, nil
	}
}
