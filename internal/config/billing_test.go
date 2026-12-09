package config

import (
	"strings"
	"testing"
)

const stripeKey, stripeWebhook = "sk_test_s3cr3tk3y", "whsec_s3cr3th00k"

// Outside local, billing is a choice: unset, unknown, or stripe without its keys, the process doesn't start, and the
// error names the setting, never a key.
func TestLoadBillingFailsClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		env   Env
		vars  map[string]string
		names string
	}{
		{"staging without BILLING_PROVIDER", EnvStaging, nil, "BILLING_PROVIDER"},
		{"production without BILLING_PROVIDER", EnvProduction, nil, "BILLING_PROVIDER"},
		{"tests without BILLING_PROVIDER", EnvTest, nil, "BILLING_PROVIDER"},
		{"an unknown provider", EnvStaging, map[string]string{"BILLING_PROVIDER": "on"}, "BILLING_PROVIDER"},
		{"stripe without a secret key", EnvProduction, map[string]string{"BILLING_PROVIDER": "stripe",
			"STRIPE_WEBHOOK_SECRET": stripeWebhook}, "STRIPE_SECRET_KEY"},
		{"stripe without a webhook secret", EnvProduction, map[string]string{"BILLING_PROVIDER": "stripe",
			"STRIPE_SECRET_KEY": stripeKey}, "STRIPE_WEBHOOK_SECRET"},
		{"locally, stripe still needs its keys", EnvLocal, map[string]string{"BILLING_PROVIDER": "stripe"},
			"STRIPE_SECRET_KEY"},
		{"an API URL that isn't one", EnvStaging, map[string]string{"BILLING_PROVIDER": "stripe",
			"STRIPE_SECRET_KEY": stripeKey, "STRIPE_WEBHOOK_SECRET": stripeWebhook, "STRIPE_API_URL": "127.0.0.1:12111"},
			"STRIPE_API_URL"},
	} {
		_, err := LoadBilling(env(tc.vars), tc.env)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
			continue
		}
		if strings.Contains(err.Error(), "s3cr3t") {
			t.Errorf("%s: the error shows a key: %v", tc.name, err)
		}
	}
}

func TestLoadBilling(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"BILLING_PROVIDER": "stripe", "STRIPE_SECRET_KEY": stripeKey,
		"STRIPE_WEBHOOK_SECRET": stripeWebhook}
	for _, tc := range []struct {
		name string
		env  Env
		vars map[string]string
		want Billing
	}{
		{"local, unset: none", EnvLocal, nil, Billing{Provider: BillingNone}},
		{"none, said outright, needs no keys", EnvProduction, map[string]string{"BILLING_PROVIDER": "none"},
			Billing{Provider: BillingNone}},
		{"none keeps no keys", EnvStaging, map[string]string{"BILLING_PROVIDER": "none",
			"STRIPE_SECRET_KEY": stripeKey, "STRIPE_WEBHOOK_SECRET": stripeWebhook}, Billing{Provider: BillingNone}},
		{"stripe", EnvProduction, keys, Billing{Provider: BillingStripe, StripeSecretKey: stripeKey,
			StripeWebhookSecret: stripeWebhook}},
		{"stripe, through stripe-mock", EnvTest, map[string]string{"BILLING_PROVIDER": "stripe",
			"STRIPE_SECRET_KEY": stripeKey, "STRIPE_WEBHOOK_SECRET": stripeWebhook,
			"STRIPE_API_URL": "http://127.0.0.1:12111"}, Billing{Provider: BillingStripe, StripeSecretKey: stripeKey,
			StripeWebhookSecret: stripeWebhook, StripeAPIURL: "http://127.0.0.1:12111"}},
	} {
		got, err := LoadBilling(env(tc.vars), tc.env)
		if err != nil || got != tc.want {
			t.Errorf("%s: %q on %v, %v", tc.name, got.Provider, got.On(), err)
		}
	}
	if (Billing{Provider: BillingNone}).On() || !(Billing{Provider: BillingStripe}).On() {
		t.Error("On: none is off and stripe is on")
	}
}
