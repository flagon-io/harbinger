package config

import (
	"errors"
	"fmt"
	"net/url"
)

// BillingProvider is who takes payment for a workspace's plan, or no one.
type BillingProvider string

// The providers, every one there is.
const (
	// BillingNone runs with no billing at all: no plans, no allowances, every workspace unlimited. What a self-hosted
	// installation gets unless it sets one up.
	BillingNone BillingProvider = "none"
	// BillingStripe takes payment through Stripe: plans, the free allowance and Free's caps apply.
	BillingStripe BillingProvider = "stripe"
)

// Billing is how the installation bills its workspaces.
type Billing struct {
	Provider BillingProvider
	// StripeSecretKey is the API key the provider calls Stripe with (STRIPE_SECRET_KEY). Never printed.
	StripeSecretKey string
	// StripeWebhookSecret signs the events Stripe sends (STRIPE_WEBHOOK_SECRET). Never printed.
	StripeWebhookSecret string
	// StripeAPIURL is where Stripe's API is called (STRIPE_API_URL), unset for Stripe's own: stripe-mock, locally and
	// in tests, so no request leaves the machine.
	StripeAPIURL string
}

// On says whether the installation bills its workspaces at all.
func (b Billing) On() bool { return b.Provider != BillingNone && b.Provider != "" }

// LoadBilling reads BILLING_PROVIDER, STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET and STRIPE_API_URL. It fails closed: outside local,
// BILLING_PROVIDER must say which, none included, so billing is never on or off because nobody set it; with stripe,
// both keys are required, checked only for being set, never printed. Locally, unset is none.
func LoadBilling(getenv func(string) string, env Env) (Billing, error) {
	value, err := LocalDefault(getenv, env, "BILLING_PROVIDER", string(BillingNone))
	if err != nil {
		return Billing{}, err
	}
	switch BillingProvider(value) {
	case BillingNone:
		return Billing{Provider: BillingNone}, nil
	case BillingStripe:
	default:
		return Billing{}, fmt.Errorf("BILLING_PROVIDER %q is not one of %s or %s", value, BillingNone, BillingStripe)
	}
	b := Billing{Provider: BillingStripe, StripeSecretKey: getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret: getenv("STRIPE_WEBHOOK_SECRET"), StripeAPIURL: getenv("STRIPE_API_URL")}
	if b.StripeAPIURL != "" {
		if u, err := url.Parse(b.StripeAPIURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return Billing{}, errors.New("STRIPE_API_URL is not an http(s) origin: unset it for Stripe's own API")
		}
	}
	// Their names, never their values.
	if b.StripeSecretKey == "" {
		return Billing{}, errors.New("STRIPE_SECRET_KEY is not set: BILLING_PROVIDER stripe needs it")
	}
	if b.StripeWebhookSecret == "" {
		return Billing{}, errors.New("STRIPE_WEBHOOK_SECRET is not set: BILLING_PROVIDER stripe needs it")
	}
	return b, nil
}
