package config

import (
	"strings"
	"testing"
)

var testServices = []string{"identity", "tenants", "apps", "billing", "webhooks"}

// A service's URL is the origin of the process running it; the internal token, when set, is long enough.
func TestLoadInternal(t *testing.T) {
	t.Parallel()
	token := strings.Repeat("t", 32)
	for name, vars := range map[string]map[string]string{
		"a short token":                {"INTERNAL_TOKEN": "tiny-value"},
		"a URL that isn't one":         {"IDENTITY_URL": "harbinger.internal:8081"},
		"a URL with a path":            {"APPS_URL": "http://h:8081/apps"},
		"a URL with a query":           {"APPS_URL": "http://h?x=1"},
		"a URL with credentials in it": {"APPS_URL": "http://a:b@h"},
	} {
		if _, err := LoadInternal(env(vars), testServices); err == nil {
			t.Errorf("%s: want an error", name)
		} else if strings.Contains(err.Error(), "tiny-value") || strings.Contains(err.Error(), "a:b") {
			t.Errorf("%s: the error prints the value: %v", name, err)
		}
	}
	in, err := LoadInternal(env(map[string]string{}), testServices)
	if err != nil || len(in.URLs) != 0 || in.Port != "" {
		t.Errorf("in process: %+v %v", in, err)
	}
	in, err = LoadInternal(env(map[string]string{"APPS_URL": "http://h:8081/", "INTERNAL_PORT": "8081",
		"INTERNAL_TOKEN": token}), testServices)
	if err != nil || in.URLs["apps"] != "http://h:8081" || in.Port != "8081" || in.Token != token {
		t.Errorf("remote: %+v %v", in, err)
	}
}

// What a process runs is said outside local, in names it knows, and the flag wins over the setting.
func TestLoadSelection(t *testing.T) {
	t.Parallel()
	if _, err := LoadSelection(env(nil), EnvStaging, "", testServices); err == nil ||
		!strings.Contains(err.Error(), "SERVICES") {
		t.Errorf("staging without SERVICES: %v, want it named", err)
	}
	if s, err := LoadSelection(env(nil), EnvLocal, "", testServices); err != nil || !s.API || len(s.Services) != 5 {
		t.Errorf("local without SERVICES: %+v %v, want all", s, err)
	}
	for _, bad := range []string{"tenant", "api,api", "tenants,,apps", "API"} {
		if _, err := LoadSelection(env(map[string]string{"SERVICES": bad}), EnvStaging, "", testServices); err == nil {
			t.Errorf("SERVICES=%q: want an error", bad)
		}
	}
	s, err := LoadSelection(env(map[string]string{"SERVICES": "all"}), EnvProduction, "tenants, apps", testServices)
	if err != nil || s.API || !s.Hosts("tenants") || !s.Hosts("apps") || s.Hosts("identity") {
		t.Errorf("--services=tenants,apps over SERVICES=all: %+v %v", s, err)
	}
}

// A process can serve only what it can reach: the API every service, a service each it calls, and a process without
// the API on its internal port.
func TestTopology(t *testing.T) {
	t.Parallel()
	calls := map[string][]string{"tenants": {"identity"}}
	all := Selection{API: true, Services: testServices}
	url := func(names ...string) map[string]string {
		m := map[string]string{}
		for _, n := range names {
			m[n] = "http://" + n
		}
		return m
	}
	for name, c := range map[string]struct {
		sel  Selection
		in   Internal
		want string
	}{
		"everything here":                 {all, Internal{URLs: url()}, ""},
		"a hosted service's URL too":      {all, Internal{URLs: url("tenants")}, ""},
		"the API missing a service":       {Selection{API: true, Services: []string{"identity", "apps", "billing", "webhooks"}}, Internal{URLs: url()}, "TENANTS_URL is not set"},
		"the API with tenants elsewhere":  {Selection{API: true, Services: []string{"identity", "apps", "billing", "webhooks"}}, Internal{URLs: url("tenants")}, ""},
		"a service without its port":      {Selection{Services: []string{"identity"}}, Internal{URLs: url()}, "INTERNAL_PORT"},
		"tenants without identity":        {Selection{Services: []string{"tenants"}}, Internal{Port: "8081", URLs: url()}, "IDENTITY_URL is not set"},
		"tenants with identity elsewhere": {Selection{Services: []string{"tenants"}}, Internal{Port: "8081", URLs: url("identity")}, ""},
		"tenants with identity beside it": {Selection{Services: []string{"tenants", "identity"}}, Internal{Port: "8081", URLs: url()}, ""},
		"nothing at all":                  {Selection{}, Internal{Port: "8081"}, "runs nothing"},
	} {
		err := Topology(c.sel, c.in, testServices, calls)
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// A service's own database takes both its connections, or neither.
func TestServiceDatabase(t *testing.T) {
	t.Parallel()
	if _, own, err := ServiceDatabase(env(nil), "tenants"); own || err != nil {
		t.Errorf("unset: %v %v, want the shared one", own, err)
	}
	for _, vars := range []map[string]string{
		{"TENANTS_DATABASE_URL": "postgres://app:secret@pooled/t"},
		{"TENANTS_DATABASE_OWNER_URL": "postgres://owner:secret@direct/t"},
	} {
		if _, _, err := ServiceDatabase(env(vars), "tenants"); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%v: %v, want an error without the value", vars, err)
		}
	}
	db, own, err := ServiceDatabase(env(map[string]string{"TENANTS_DATABASE_URL": "a",
		"TENANTS_DATABASE_OWNER_URL": "b"}), "tenants")
	if !own || err != nil || db.URL != "a" || db.OwnerURL != "b" {
		t.Errorf("both: %+v %v %v", db, own, err)
	}
}
