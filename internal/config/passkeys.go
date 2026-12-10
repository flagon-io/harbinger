package config

import (
	"errors"
	"net/url"
	"strings"
)

// Passkeys is where passkeys and security keys are made and used (WebAuthn): the relying party's ID, a domain every
// page asking for one is at or under, and the origins those pages are at, the app's and the console's. A key made in
// the app's settings signs an operator in to the console, so both are under the one ID
// (docs/engineering/operators.md#signing-in).
type Passkeys struct {
	// RPID is the relying party's ID: the install's domain (useharbinger.com), or the app's host where it has no
	// other.
	RPID string
	// App is the app's origin: the one origin a key is added from.
	App string
	// Console is the console's origin, or empty where the install runs none: the one origin an operator signs in and
	// confirms an action from.
	Console string
}

// LoadPasskeys reads PASSKEY_RP_ID, required outside local, where it's the app's host: a domain the app and the
// console (Sites) are both at or under, by whole labels, so a key made at one is used at the other. A domain either
// isn't under, or one that isn't a domain, stops the API: no key could be made for it. An error never says the value.
func LoadPasskeys(getenv func(string) string, env Env, sites Sites) (Passkeys, error) {
	app, err := url.Parse(sites.App)
	if err != nil || app.Hostname() == "" {
		return Passkeys{}, errors.New("passkeys need the app's address (APP_PUBLIC_URL)")
	}
	raw, err := LocalDefault(getenv, env, "PASSKEY_RP_ID", app.Hostname())
	if err != nil {
		return Passkeys{}, err
	}
	id := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if id == "" || strings.ContainsAny(id, ":/ @") || strings.HasPrefix(id, ".") ||
		(!strings.Contains(id, ".") && id != "localhost") {
		return Passkeys{}, errors.New("PASSKEY_RP_ID is not a domain: it takes " + takes["PASSKEY_RP_ID"])
	}
	if !under(app.Hostname(), id) {
		return Passkeys{}, errors.New("PASSKEY_RP_ID is not the app's domain: APP_PUBLIC_URL's host must be it, or " +
			"under it")
	}
	p := Passkeys{RPID: id, App: sites.App}
	if sites.Sudo != "" {
		sudo, err := url.Parse(sites.Sudo)
		if err != nil || !under(sudo.Hostname(), id) {
			return Passkeys{}, errors.New("PASSKEY_RP_ID is not the console's domain: SUDO_PUBLIC_URL's host must be " +
				"it, or under it")
		}
		p.Console = sites.Sudo
	}
	return p, nil
}

// under reports whether host is domain, or under it by whole labels.
func under(host, domain string) bool {
	host = strings.ToLower(host)
	return host == domain || strings.HasSuffix(host, "."+domain)
}
