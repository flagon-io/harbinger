package config

import (
	"strings"
	"testing"
)

func TestPaymentsTestProviderIsLocalByDefaultAndNeverProduction(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		env     Env
		setting string
		on      bool
		fails   bool
	}{
		{EnvLocal, "", true, false}, {EnvLocal, "off", false, false},
		{EnvTest, "", false, false}, {EnvStaging, "", false, false}, {EnvStaging, "on", true, false},
		{EnvProduction, "", false, false}, {EnvProduction, "off", false, false}, {EnvProduction, "on", false, true},
		{EnvStaging, "yes", false, true},
	} {
		got, err := LoadPayments(env(map[string]string{"PAYMENTS_TEST_PROVIDER": c.setting}), c.env)
		if (err != nil) != c.fails || got.TestProvider != c.on {
			t.Errorf("%s with %q: on %v, error %v", c.env, c.setting, got.TestProvider, err)
		}
	}
}

func TestPaymentsStripeAPIURLIsNeverProduction(t *testing.T) {
	t.Parallel()
	got, err := LoadPayments(env(map[string]string{"PAYMENTS_STRIPE_API_URL": "http://127.0.0.1:12111"}), EnvTest)
	if err != nil || got.StripeAPIURL != "http://127.0.0.1:12111" {
		t.Fatalf("test: %+v, %v", got, err)
	}
	_, err = LoadPayments(env(map[string]string{"PAYMENTS_STRIPE_API_URL": "http://127.0.0.1:12111"}), EnvProduction)
	if err == nil || strings.Contains(err.Error(), "12111") {
		t.Fatalf("production: %v, want refused without the value", err)
	}
	if _, err := LoadPayments(env(map[string]string{"PAYMENTS_STRIPE_API_URL": "secret-ish"}), EnvStaging); err == nil ||
		strings.Contains(err.Error(), "secret-ish") {
		t.Fatalf("not a URL: %v", err)
	}
}
