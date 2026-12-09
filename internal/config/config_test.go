package config

import "testing"

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestLoadFailsClosed(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"no APP_ENV":                     {"PORT": "8080"},
		"unknown APP_ENV":                {"APP_ENV": "prod", "PORT": "8080"},
		"no PORT outside local":          {"APP_ENV": "staging"},
		"no PORT in tests either":        {"APP_ENV": "test"},
		"no PUBLIC_URL":                  {"APP_ENV": "staging", "PORT": "8080"},
		"a PUBLIC_URL with a path":       {"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test/v1"},
		"a PUBLIC_URL without a scheme":  {"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "api.example.test"},
		"production without COMING_SOON": {"APP_ENV": "production", "PORT": "8080", "PUBLIC_URL": "https://api.example.test"},
		"a COMING_SOON neither true nor false": {"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
			"COMING_SOON": "yes"},
	} {
		if _, err := Load(env(vars)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLoadLocalDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"APP_ENV": "local"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr() != "127.0.0.1:8080" || c.Version != "dev" || c.PublicURL != "http://localhost:8080" {
		t.Errorf("local defaults: %+v", c)
	}
}

func TestLoadDeployed(t *testing.T) {
	for _, e := range []string{"staging", "production"} {
		c, err := Load(env(map[string]string{"APP_ENV": e, "PORT": "9000", "VERSION": "abc123", "PUBLIC_URL": "https://api.example.test/",
			"COMING_SOON": "false"}))
		if err != nil {
			t.Fatal(err)
		}
		if c.Env != Env(e) || c.Addr() != "[::]:9000" || c.Version != "abc123" || c.PublicURL != "https://api.example.test" {
			t.Errorf("%s: %+v", e, c)
		}
	}
}

// Coming soon is off unless set, outside production; production states it either way.
func TestLoadComingSoon(t *testing.T) {
	for _, tc := range []struct {
		env, value string
		want       bool
	}{
		{"local", "", false},
		{"staging", "", false},
		{"staging", "true", true},
		{"production", "true", true},
		{"production", "false", false},
	} {
		c, err := Load(env(map[string]string{"APP_ENV": tc.env, "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
			"COMING_SOON": tc.value}))
		if err != nil {
			t.Fatalf("%s, %q: %v", tc.env, tc.value, err)
		}
		if c.ComingSoon != tc.want {
			t.Errorf("%s, %q: coming soon %v, want %v", tc.env, tc.value, c.ComingSoon, tc.want)
		}
	}
}
