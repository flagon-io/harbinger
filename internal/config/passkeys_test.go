package config

import (
	"strings"
	"testing"
)

// Passkeys' domain is the install's: the app and the console under it, by whole labels, or the API doesn't start.
func TestLoadPasskeys(t *testing.T) {
	t.Parallel()
	sites := Sites{App: "https://app.useharbinger.com", Sudo: "https://sudo.useharbinger.com"}
	p, err := LoadPasskeys(env(map[string]string{"WEBAUTHN_RP_ID": "UseHarbinger.com."}), EnvProduction, sites)
	if err != nil || p != (Passkeys{RPID: "useharbinger.com", App: sites.App, Console: sites.Sudo}) {
		t.Errorf("the install's domain: %+v, %v", p, err)
	}
	p, err = LoadPasskeys(env(nil), EnvLocal, Sites{App: "http://localhost:3002"})
	if err != nil || p != (Passkeys{RPID: "localhost", App: "http://localhost:3002"}) {
		t.Errorf("local, with no console: %+v, %v, want the app's host", p, err)
	}
	for _, raw := range []string{"none", "None"} {
		if p, err := LoadPasskeys(env(map[string]string{"WEBAUTHN_RP_ID": raw}), EnvProduction, sites); err != nil ||
			p.On() {
			t.Errorf("%s: %+v, %v, want passkeys off", raw, p, err)
		}
	}
	if p, err := LoadPasskeys(env(nil), EnvLocal, Sites{App: "http://127.0.0.1:3002"}); err != nil || p.On() {
		t.Errorf("local, at an address: %+v, %v, want passkeys off", p, err)
	}
	for _, tc := range []struct {
		name  string
		rpID  string
		sites Sites
		want  string
	}{
		{"unset", "", sites, "WEBAUTHN_RP_ID"},
		{"a URL", "https://useharbinger.com", sites, "WEBAUTHN_RP_ID"},
		{"a single label", "com", sites, "WEBAUTHN_RP_ID"},
		{"an address", "127.0.0.1", Sites{App: "http://127.0.0.1:3002"}, "WEBAUTHN_RP_ID"},
		{"another domain", "example.com", sites, "APP_PUBLIC_URL"},
		{"a domain ending the same, not by whole labels", "harbinger.com", sites, "APP_PUBLIC_URL"},
		{"the console elsewhere", "useharbinger.com",
			Sites{App: sites.App, Sudo: "https://sudo.example.com"}, "SUDO_PUBLIC_URL"},
	} {
		_, err := LoadPasskeys(env(map[string]string{"WEBAUTHN_RP_ID": tc.rpID}), EnvProduction, tc.sites)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.want)
		}
	}
}
