package config

import (
	"errors"
	"net/url"
)

// Payments is how the install's payments service reaches payment providers (docs/self-hosting/payments.md). A
// workspace connects its own provider account, whose keys it enters itself: the install holds none.
type Payments struct {
	// TestProvider offers the built-in test provider, which moves no money, for trying payments with no provider
	// account (PAYMENTS_TEST_PROVIDER, on or off): on by default locally, off by default everywhere else, and never on
	// in production, which refuses to start with it on.
	TestProvider bool
	// StripeAPIURL is where Stripe's API is called (PAYMENTS_STRIPE_API_URL): Stripe's own when empty. Another, such as
	// a local mock of Stripe's API, is refused in production.
	StripeAPIURL string
}

// LoadPayments reads the payments settings.
func LoadPayments(getenv func(string) string, env Env) (Payments, error) {
	var p Payments
	switch getenv("PAYMENTS_TEST_PROVIDER") {
	case "on":
		if env == EnvProduction {
			return Payments{}, errors.New("PAYMENTS_TEST_PROVIDER is on, and production never offers the test " +
				"payment provider: unset it")
		}
		p.TestProvider = true
	case "off":
	case "":
		p.TestProvider = env == EnvLocal
	default:
		return Payments{}, errors.New("PAYMENTS_TEST_PROVIDER is neither on nor off")
	}
	if raw := getenv("PAYMENTS_STRIPE_API_URL"); raw != "" {
		if env == EnvProduction {
			return Payments{}, errors.New("PAYMENTS_STRIPE_API_URL is set, and production calls Stripe's own API: " +
				"unset it")
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return Payments{}, errors.New("PAYMENTS_STRIPE_API_URL is not an http or https URL")
		}
		p.StripeAPIURL = raw
	}
	return p, nil
}
