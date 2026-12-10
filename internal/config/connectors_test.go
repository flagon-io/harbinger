package config

import (
	"strings"
	"testing"
)

func connectorsEnv(env map[string]string) func(string) string {
	return func(k string) string { return env[k] }
}

func TestConnectorsAreOptionalAndAllOrNothing(t *testing.T) {
	t.Parallel()
	c, err := LoadConnectors(connectorsEnv(nil), EnvProduction)
	if err != nil || c.Google.Configured() || c.Microsoft.Configured() || c.MicrosoftTenant != "common" {
		t.Fatalf("none set: %+v, %v", c, err)
	}
	for _, half := range []map[string]string{
		{"GOOGLE_OAUTH_CLIENT_ID": "an-id-value"}, {"GOOGLE_OAUTH_CLIENT_SECRET": "a-secret-value"},
		{"MICROSOFT_OAUTH_CLIENT_ID": "an-id-value"}, {"MICROSOFT_OAUTH_CLIENT_SECRET": "a-secret-value"},
	} {
		_, err := LoadConnectors(connectorsEnv(half), EnvStaging)
		if err == nil {
			t.Fatalf("%v: a half-set app passed", half)
		}
		if strings.Contains(err.Error(), "a-secret-value") || strings.Contains(err.Error(), "an-id-value") {
			t.Fatalf("the error printed a value: %v", err)
		}
	}
	c, err = LoadConnectors(connectorsEnv(map[string]string{"GOOGLE_OAUTH_CLIENT_ID": "id",
		"GOOGLE_OAUTH_CLIENT_SECRET": "secret", "MICROSOFT_OAUTH_TENANT": "contoso.example"}), EnvStaging)
	if err != nil || !c.Google.Configured() || c.Microsoft.Configured() || c.MicrosoftTenant != "contoso.example" {
		t.Fatalf("google set: %+v, %v", c, err)
	}
	_, err = LoadConnectors(connectorsEnv(map[string]string{"MICROSOFT_OAUTH_TENANT": "a/b"}), EnvStaging)
	if err == nil {
		t.Fatal("a tenant with a slash passed")
	}
}

func TestTestProvidersAreLocalByDefaultAndNeverProduction(t *testing.T) {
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
		got, err := LoadConnectors(connectorsEnv(map[string]string{"CONNECTORS_TEST_PROVIDERS": c.setting}), c.env)
		if (err != nil) != c.fails || got.TestProviders != c.on {
			t.Errorf("%s with %q: on %v, error %v", c.env, c.setting, got.TestProviders, err)
		}
	}
}
