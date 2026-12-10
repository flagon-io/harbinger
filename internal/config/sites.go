package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// NoAddress is what SITE_PUBLIC_URL or DOCS_PUBLIC_URL says for an install without a site, or without docs.
const NoAddress = "none"

// Sites is where the API's links to the rest of the install go: the app, always, and the public site and the docs,
// each optional. Configured (LoadSites), never derived from PUBLIC_URL or read from a request's Host header, so an
// install links only to its own.
type Sites struct {
	// App is the app's origin (https://app.useharbinger.com): emails' buttons, the OAuth consent page, the MCP
	// server's sign-in.
	App string
	// Site is the public site's origin (https://useharbinger.com), or empty where the install has none: emails'
	// wordmark and home go to the app then.
	Site string
	// Docs is the docs' origin (https://docs.useharbinger.com), or empty where the install has none: the links to the
	// API's reference are left out then.
	Docs string
	// Sudo is the operators' console's origin (https://sudo.useharbinger.com), or empty where the install runs none
	// (docs/engineering/operators.md): its operators then have the commands alone, and no operator session starts.
	Sudo string
}

// AppURL is the app's page at path.
func (s Sites) AppURL(path string) string { return s.App + path }

// AuthorizeURL is where an app sends a person to authorize it: the app's consent page, which needs the person's
// session, and only the app holds that.
func (s Sites) AuthorizeURL() string { return s.AppURL("/oauth/authorize") }

// DocsURL is the docs' page at path, or empty where the install has no docs.
func (s Sites) DocsURL(path string) string {
	if s.Docs == "" {
		return ""
	}
	return s.Docs + path
}

// ReferenceURL is the API's reference, on the docs, or empty where the install has no docs.
func (s Sites) ReferenceURL() string { return s.DocsURL("/api/reference") }

// Home is where a link home goes: the public site, or with none, the app.
func (s Sites) Home() string {
	if s.Site != "" {
		return s.Site
	}
	return s.App
}

// LoadSites reads APP_PUBLIC_URL, SITE_PUBLIC_URL, DOCS_PUBLIC_URL and SUDO_PUBLIC_URL, the same settings the web apps
// read. Each is required outside local, where it's `make dev`'s; the site, the docs and the console may say "none",
// and must say it, so none is left out by a setting someone forgot. Each is an origin, HTTPS outside local and test but for a loopback host. An
// error names the setting and what it takes, never its value.
func LoadSites(getenv func(string) string, env Env) (Sites, error) {
	var s Sites
	for _, a := range []struct {
		name, local, example string
		optional             bool
		to                   *string
	}{
		{"APP_PUBLIC_URL", "http://localhost:3002", "https://app.example.com", false, &s.App},
		{"SITE_PUBLIC_URL", "http://localhost:3000", "https://example.com", true, &s.Site},
		{"DOCS_PUBLIC_URL", "http://localhost:3001", "https://docs.example.com", true, &s.Docs},
		{"SUDO_PUBLIC_URL", "http://localhost:3003", "https://sudo.example.com", true, &s.Sudo},
	} {
		takes := "an origin, such as " + a.example
		if a.optional {
			takes += ", or " + NoAddress
		}
		raw := getenv(a.name)
		if raw == "" && env == EnvLocal {
			raw = a.local
		}
		switch {
		case raw == "":
			return Sites{}, fmt.Errorf("%s is not set in %s: it takes %s", a.name, env, takes)
		case raw == NoAddress && a.optional:
			continue
		case raw == NoAddress:
			return Sites{}, fmt.Errorf("%s can't be %s: it takes %s", a.name, NoAddress, takes)
		}
		origin, err := addressOrigin(a.name, raw, env, takes)
		if err != nil {
			return Sites{}, err
		}
		*a.to = origin
	}
	return s, nil
}

// isLoopback reports whether host, a URL's hostname, is this machine: localhost, or a loopback address.
func isLoopback(host string) bool { return host == "localhost" || net.ParseIP(host).IsLoopback() }

// addressOrigin is raw as an origin, its host in lower case, or why it isn't one.
func addressOrigin(name, raw string, env Env, takes string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%s is not a URL: it takes %s", name, takes)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !httpAllowed(u, env)) {
		return "", fmt.Errorf("%s is not https (http is for localhost alone): it takes %s", name, takes)
	}
	if strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("%s is more than an origin: it takes %s", name, takes)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}
