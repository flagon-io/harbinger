package config

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

// The console's gate is a choice outside local: unset, or set without what its mode needs, the API doesn't start, and
// the error names the setting without saying its value.
func TestLoadGateFailsClosed(t *testing.T) {
	t.Parallel()
	proxy := map[string]string{"SUDO_GATE": "proxy", "SUDO_GATE_ISSUER": "https://proxy.example.test",
		"SUDO_GATE_AUDIENCE": "harbinger-sudo", "SUDO_GATE_KEYS_URL": "https://proxy.example.test/keys"}
	without := func(name string) map[string]string {
		m := map[string]string{}
		for k, v := range proxy {
			if k != name {
				m[k] = v
			}
		}
		return m
	}
	for _, tc := range []struct {
		name  string
		vars  map[string]string
		names string
	}{
		{"no gate", nil, "SUDO_GATE"},
		{"a gate that isn't one", map[string]string{"SUDO_GATE": "vpn"}, "SUDO_GATE"},
		{"networks without any", map[string]string{"SUDO_GATE": "networks"}, "SUDO_ALLOWED_NETWORKS"},
		{"a network that isn't a CIDR", map[string]string{"SUDO_GATE": "networks",
			"SUDO_ALLOWED_NETWORKS": "10.0.0.0/8, office.example.test"}, "SUDO_ALLOWED_NETWORKS"},
		{"a proxy without an issuer", without("SUDO_GATE_ISSUER"), "SUDO_GATE_ISSUER"},
		{"a proxy without an audience", without("SUDO_GATE_AUDIENCE"), "SUDO_GATE_AUDIENCE"},
		{"a proxy without its keys", without("SUDO_GATE_KEYS_URL"), "SUDO_GATE_KEYS_URL"},
		{"a proxy's keys over http", func() map[string]string {
			m := without("SUDO_GATE_KEYS_URL")
			m["SUDO_GATE_KEYS_URL"] = "http://proxy.example.test/keys"
			return m
		}(), "SUDO_GATE_KEYS_URL"},
	} {
		_, err := LoadGate(env(tc.vars), EnvProduction)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
		}
		for _, v := range tc.vars {
			if err != nil && len(v) > 8 && strings.Contains(err.Error(), v) {
				t.Errorf("%s: the error says a value: %v", tc.name, err)
			}
		}
	}
}

// Each gate reads what it needs; local has none by default.
func TestLoadGate(t *testing.T) {
	t.Parallel()
	g, err := LoadGate(env(nil), EnvLocal)
	if err != nil || g.Mode != GateNone {
		t.Errorf("local: %+v, %v, want none", g, err)
	}
	g, err = LoadGate(env(map[string]string{"SUDO_GATE": "networks",
		"SUDO_ALLOWED_NETWORKS": "203.0.113.7/24, 2001:db8::/32"}), EnvProduction)
	want := []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("2001:db8::/32")}
	if err != nil || g.Mode != GateNetworks || !slices.Equal(g.Networks, want) {
		t.Errorf("networks: %+v, %v, want %v", g, err, want)
	}
	g, err = LoadGate(env(map[string]string{"SUDO_GATE": "proxy", "SUDO_GATE_ISSUER": "https://proxy.example.test",
		"SUDO_GATE_AUDIENCE": "harbinger-sudo", "SUDO_GATE_KEYS_URL": "https://proxy.example.test/keys"}),
		EnvProduction)
	if err != nil || g.Mode != GateProxy || g.Issuer != "https://proxy.example.test" || g.Audience != "harbinger-sudo" ||
		g.KeysURL != "https://proxy.example.test/keys" {
		t.Errorf("proxy: %+v, %v", g, err)
	}
}
