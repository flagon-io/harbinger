package config

import (
	"strings"
	"testing"
)

func cloudSites(name, value string) func(string) string {
	env := map[string]string{
		"APP_PUBLIC_URL":  "https://app.useharbinger.com",
		"SITE_PUBLIC_URL": "https://useharbinger.com",
		"DOCS_PUBLIC_URL": "https://docs.useharbinger.com",
		"SUDO_PUBLIC_URL": "https://sudo.useharbinger.com",
	}
	if name != "" {
		env[name] = value
	}
	return func(k string) string { return env[k] }
}

func TestSitesAreSettingsNeverDerived(t *testing.T) {
	t.Parallel()
	s, err := LoadSites(cloudSites("", ""), EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	if s.AuthorizeURL() != "https://app.useharbinger.com/oauth/authorize" ||
		s.ReferenceURL() != "https://docs.useharbinger.com/api/reference" || s.Home() != "https://useharbinger.com" {
		t.Errorf("LoadSites = %+v", s)
	}
	// Locally, `make dev`'s.
	local, err := LoadSites(func(string) string { return "" }, EnvLocal)
	if err != nil || local != (Sites{App: "http://localhost:3002", Site: "http://localhost:3000",
		Docs: "http://localhost:3001", Sudo: "http://localhost:3003"}) {
		t.Errorf("local: %+v, %v", local, err)
	}
	// A self-hosted install names its own: an app on any host, with a trailing slash and capitals.
	own, err := LoadSites(cloudSites("APP_PUBLIC_URL", "https://Harbinger.Example.com/"), EnvProduction)
	if err != nil || own.App != "https://harbinger.example.com" {
		t.Errorf("own app: %+v, %v", own, err)
	}
}

func TestSitesAreRequiredOutsideLocal(t *testing.T) {
	t.Parallel()
	for _, env := range []Env{EnvTest, EnvStaging, EnvProduction} {
		for _, name := range []string{"APP_PUBLIC_URL", "SITE_PUBLIC_URL", "DOCS_PUBLIC_URL", "SUDO_PUBLIC_URL"} {
			_, err := LoadSites(cloudSites(name, ""), env)
			if err == nil || !strings.HasPrefix(err.Error(), name+" is not set in "+string(env)+": it takes") {
				t.Errorf("%s unset in %s: %v", name, env, err)
			}
		}
	}
}

func TestTheSiteAndTheDocsMayBeNoneSaidOutright(t *testing.T) {
	t.Parallel()
	get := func(k string) string {
		if k == "APP_PUBLIC_URL" {
			return "https://harbinger.example.com"
		}
		return NoAddress
	}
	s, err := LoadSites(get, EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	if s.Site != "" || s.Docs != "" || s.ReferenceURL() != "" || s.Home() != "https://harbinger.example.com" {
		t.Errorf("none: %+v", s)
	}
	if _, err := LoadSites(cloudSites("APP_PUBLIC_URL", NoAddress), EnvProduction); err == nil ||
		!strings.Contains(err.Error(), "APP_PUBLIC_URL can't be none") {
		t.Errorf("app none: %v", err)
	}
}

func TestASiteIsAnHTTPSOriginButOnLoopback(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"http://localhost:3002", "http://127.0.0.1:3002", "http://[::1]:3002"} {
		if _, err := LoadSites(cloudSites("APP_PUBLIC_URL", ok), EnvProduction); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for value, want := range map[string]string{
		"http://harbinger.internal":           "is not https",
		"harbinger.internal":                  "is not a URL",
		"https://harbinger.internal/app":      "is more than an origin",
		"https://harbinger.internal?x=1":      "is more than an origin",
		"https://user:hunter2@harbinger.test": "is more than an origin",
	} {
		_, err := LoadSites(cloudSites("APP_PUBLIC_URL", value), EnvProduction)
		if err == nil || !strings.Contains(err.Error(), "APP_PUBLIC_URL "+want) || strings.Contains(err.Error(), value) {
			t.Errorf("%s: %v, want %q and no value", value, err, want)
		}
	}
	if _, err := LoadSites(cloudSites("APP_PUBLIC_URL", "http://app.test"), EnvTest); err != nil {
		t.Errorf("http under test: %v", err)
	}
}
