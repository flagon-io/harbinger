package config

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

// Outside local, where the client's address comes from is a choice: unset, or set wrongly, the process doesn't
// start, and the error names the setting and what it takes.
func TestLoadClientIPFailsClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		env   Env
		vars  map[string]string
		names string
	}{
		{"staging without CLIENT_IP_HEADER", EnvStaging, nil, "CLIENT_IP_HEADER"},
		{"production without CLIENT_IP_HEADER", EnvProduction, nil, "CLIENT_IP_HEADER"},
		{"tests without CLIENT_IP_HEADER", EnvTest, nil, "CLIENT_IP_HEADER"},
		{"a header without TRUSTED_PROXIES", EnvProduction, map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For"},
			"TRUSTED_PROXIES"},
		{"a header that isn't a name", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "X-Real IP", "TRUSTED_PROXIES": "10.0.0.0/8"}, "CLIENT_IP_HEADER"},
		{"the app's own header", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "harbinger-client-ip", "TRUSTED_PROXIES": "10.0.0.0/8"},
			"CLIENT_IP_HEADER"},
		{"a proxy that isn't a network", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "10.0.0.0/8, proxy.internal"},
			"TRUSTED_PROXIES"},
		{"an empty entry", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "10.0.0.0/8,"}, "TRUSTED_PROXIES"},
		{"proxies trusted for no header", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "none", "TRUSTED_PROXIES": "10.0.0.0/8"}, "TRUSTED_PROXIES"},
	} {
		_, err := LoadClientIP(env(tc.vars), tc.env)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
		}
	}
}

// Each documented setup loads as itself: the connection's address (none, and local's default), a header a proxy sets,
// and X-Forwarded-For with its trusted proxies.
func TestLoadClientIP(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		env     Env
		vars    map[string]string
		header  string
		proxies []string
	}{
		{"local, unset: the connection", EnvLocal, nil, "", nil},
		{"none, said outright", EnvProduction, map[string]string{"CLIENT_IP_HEADER": "none"}, "", nil},
		{"none, in any case", EnvStaging, map[string]string{"CLIENT_IP_HEADER": "None"}, "", nil},
		{"a proxy's single header, from anywhere", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "cf-connecting-ip", "TRUSTED_PROXIES": "0.0.0.0/0,::/0"},
			"Cf-Connecting-Ip", []string{"0.0.0.0/0", "::/0"}},
		{"X-Forwarded-For behind a reverse proxy", EnvProduction,
			map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For", "TRUSTED_PROXIES": " 10.0.0.0/8 , 127.0.0.1, ::1"},
			ForwardedFor, []string{"10.0.0.0/8", "127.0.0.1/32", "::1/128"}},
		{"a network written unmasked is masked", EnvStaging,
			map[string]string{"CLIENT_IP_HEADER": "X-Real-IP", "TRUSTED_PROXIES": "192.168.1.7/24"},
			"X-Real-Ip", []string{"192.168.1.0/24"}},
	} {
		got, err := LoadClientIP(env(tc.vars), tc.env)
		var proxies []string
		for _, p := range got.TrustedProxies {
			proxies = append(proxies, p.String())
		}
		if err != nil || got.Header != tc.header || !slices.Equal(proxies, tc.proxies) {
			t.Errorf("%s: %q %v, %v", tc.name, got.Header, proxies, err)
		}
	}
}

func TestClientIPTrusts(t *testing.T) {
	t.Parallel()
	c, err := LoadClientIP(env(map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For",
		"TRUSTED_PROXIES": "10.0.0.0/8,2001:db8:ff::/48"}), EnvProduction)
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]bool{"10.1.2.3": true, "11.0.0.1": false, "2001:db8:ff:1::1": true,
		"2001:db8:fe::1": false} {
		if got := c.Trusts(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Trusts(%s): %v, want %v", addr, got, want)
		}
	}
}
