package config

import (
	"maps"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// deployed is a complete staging environment, with overrides.
func deployed(overrides map[string]string) map[string]string {
	vars := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test"}
	maps.Copy(vars, overrides)
	return vars
}

func TestLoadFailsClosed(t *testing.T) {
	t.Parallel()
	for name, vars := range map[string]map[string]string{
		"no APP_ENV":                           {"PORT": "8080"},
		"unknown APP_ENV":                      {"APP_ENV": "prod", "PORT": "8080"},
		"no PORT outside local":                {"APP_ENV": "staging"},
		"no PORT in tests either":              {"APP_ENV": "test"},
		"no PUBLIC_URL":                        deployed(map[string]string{"PUBLIC_URL": ""}),
		"a PUBLIC_URL with a path":             deployed(map[string]string{"PUBLIC_URL": "https://api.example.test/v1"}),
		"a PUBLIC_URL without a scheme":        deployed(map[string]string{"PUBLIC_URL": "api.example.test"}),
		"a COMING_SOON neither true nor false": deployed(map[string]string{"COMING_SOON": "yes"}),
		"a PUBLIC_URL on http, off loopback":   deployed(map[string]string{"PUBLIC_URL": "http://api.example.test"}),
		"an MCP_PUBLIC_URL on http, off loopback": deployed(map[string]string{
			"MCP_PUBLIC_URL": "http://mcp.example.test"}),
		"in production too": deployed(map[string]string{"APP_ENV": "production",
			"PUBLIC_URL": "http://203.0.113.7:8080", "MCP_PUBLIC_URL": "http://203.0.113.7:8080/mcp"}),
		"no MCP_PUBLIC_URL":                  deployed(map[string]string{"MCP_PUBLIC_URL": ""}),
		"no MCP_PUBLIC_URL in tests either":  deployed(map[string]string{"APP_ENV": "test", "MCP_PUBLIC_URL": ""}),
		"an MCP_PUBLIC_URL without a scheme": deployed(map[string]string{"MCP_PUBLIC_URL": "mcp.example.test"}),
		"an MCP_PUBLIC_URL with a query":     deployed(map[string]string{"MCP_PUBLIC_URL": "https://mcp.example.test/?x=1"}),
		"an MCP_PUBLIC_URL with a fragment":  deployed(map[string]string{"MCP_PUBLIC_URL": "https://mcp.example.test/#x"}),
		"an MCP_PUBLIC_URL taking the API's root": deployed(map[string]string{
			"MCP_PUBLIC_URL": "https://API.example.test/"}),
	} {
		if _, err := Load(env(vars)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLoadLocalDefaults(t *testing.T) {
	t.Parallel()
	c, err := Load(env(map[string]string{"APP_ENV": "local"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr() != "127.0.0.1:8080" || c.Version != "dev" || c.PublicURL != "http://localhost:8080" ||
		c.MCPPublicURL != "http://localhost:8080/mcp" {
		t.Errorf("local defaults: %+v", c)
	}
}

// Under test the API listens on loopback alone, as it does locally: only a deployment is reached from elsewhere.
func TestLoadTestListensOnLoopback(t *testing.T) {
	t.Parallel()
	c, err := Load(env(deployed(map[string]string{"APP_ENV": "test", "PORT": "9000",
		"PUBLIC_URL": "http://127.0.0.1:9000", "MCP_PUBLIC_URL": "http://127.0.0.1:9000/mcp"})))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr() != "127.0.0.1:9000" {
		t.Errorf("test listens on %s, want 127.0.0.1:9000", c.Addr())
	}
}

func TestLoadDeployed(t *testing.T) {
	t.Parallel()
	for _, e := range []string{"staging", "production"} {
		c, err := Load(env(deployed(map[string]string{"APP_ENV": e, "PORT": "9000", "VERSION": "abc123",
			"PUBLIC_URL": "https://api.example.test/", "MCP_PUBLIC_URL": "https://MCP.example.test/",
			"COMING_SOON": "false"})))
		if err != nil {
			t.Fatal(err)
		}
		if c.Env != Env(e) || c.Addr() != "[::]:9000" || c.Version != "abc123" || c.PublicURL != "https://api.example.test" ||
			c.MCPPublicURL != "https://mcp.example.test" {
			t.Errorf("%s: %+v", e, c)
		}
	}
}

// The MCP server may share the API's host when it has a path of its own, as it does locally.
func TestLoadMCPOnTheAPIsHost(t *testing.T) {
	t.Parallel()
	c, err := Load(env(deployed(map[string]string{"MCP_PUBLIC_URL": "https://api.example.test/mcp/"})))
	if err != nil {
		t.Fatal(err)
	}
	if c.MCPPublicURL != "https://api.example.test/mcp" {
		t.Errorf("MCPPublicURL %q", c.MCPPublicURL)
	}
}

// An install tried on one machine is reached at a loopback address over plain http, as the web apps allow; anywhere
// else, callers reach it over https.
func TestLoadHTTPOnLoopbackAlone(t *testing.T) {
	t.Parallel()
	for _, api := range []string{"http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080"} {
		c, err := Load(env(deployed(map[string]string{"APP_ENV": "production", "PUBLIC_URL": api,
			"MCP_PUBLIC_URL": api + "/mcp"})))
		if err != nil {
			t.Errorf("%s: %v", api, err)
		} else if c.PublicURL != api {
			t.Errorf("%s: PublicURL %q", api, c.PublicURL)
		}
	}
	_, err := Load(env(deployed(map[string]string{"PUBLIC_URL": "http://api.example.test"})))
	if err == nil || !strings.HasPrefix(err.Error(), "PUBLIC_URL is not https (http is for localhost alone)") {
		t.Errorf("http off loopback: %v", err)
	}
}

// Coming soon is a launch switch: off unless set, in production as anywhere, and either way when it's said.
func TestLoadComingSoon(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		env, value string
		want       bool
	}{
		{"local", "", false},
		{"staging", "", false},
		{"production", "", false},
		{"staging", "true", true},
		{"production", "true", true},
		{"production", "false", false},
	} {
		c, err := Load(env(deployed(map[string]string{"APP_ENV": tc.env, "COMING_SOON": tc.value})))
		if err != nil {
			t.Fatalf("%s, %q: %v", tc.env, tc.value, err)
		}
		if c.ComingSoon != tc.want {
			t.Errorf("%s, %q: coming soon %v, want %v", tc.env, tc.value, c.ComingSoon, tc.want)
		}
	}
}
