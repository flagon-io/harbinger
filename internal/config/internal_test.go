package config

import (
	"strings"
	"testing"
)

// Calling or serving internal endpoints over the network needs the internal token; in process needs nothing.
func TestLoadInternal(t *testing.T) {
	t.Parallel()
	token := strings.Repeat("t", 32)
	for name, vars := range map[string]map[string]string{
		"a URL without a token":        {"APPS_URL": "http://harbinger.internal:8081/apps"},
		"a port without a token":       {"INTERNAL_PORT": "8081"},
		"a short token":                {"TENANTS_URL": "http://harbinger.internal:8081/tenants", "INTERNAL_TOKEN": "short"},
		"a short token alone":          {"INTERNAL_TOKEN": "short"},
		"a URL that isn't one":         {"IDENTITY_URL": "harbinger.internal:8081", "INTERNAL_TOKEN": token},
		"a URL with a query":           {"APPS_URL": "http://h/apps?x=1", "INTERNAL_TOKEN": token},
		"a URL with credentials in it": {"APPS_URL": "http://a:b@h/apps", "INTERNAL_TOKEN": token},
	} {
		if _, err := LoadInternal(env(vars)); err == nil {
			t.Errorf("%s: want an error", name)
		} else if strings.Contains(err.Error(), token) {
			t.Errorf("%s: the error prints the token", name)
		}
	}
	in, err := LoadInternal(env(map[string]string{}))
	if err != nil || len(in.URLs) != 0 || in.Port != "" {
		t.Errorf("in process: %+v %v", in, err)
	}
	in, err = LoadInternal(env(map[string]string{"APPS_URL": "http://h:8081/apps", "INTERNAL_PORT": "8081",
		"INTERNAL_TOKEN": token}))
	if err != nil || in.URLs["apps"] != "http://h:8081/apps" || in.Port != "8081" || in.Token != token {
		t.Errorf("remote: %v", err)
	}
}
