// Package config reads the API's configuration from its environment. It fails closed: APP_ENV has no default, and a
// value with a local default takes it only when APP_ENV is local. Anywhere else, a missing value stops the API from
// starting rather than running it on a guess.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
)

// Env is the environment the API runs in, always written out in full ("production", never "prod").
type Env string

// The environments, every one there is: APP_ENV naming another stops the process.
const (
	EnvLocal      Env = "local"
	EnvTest       Env = "test"
	EnvStaging    Env = "staging"
	EnvProduction Env = "production"
)

// envs are the known environments, in the order an error lists them.
var envs = []Env{EnvLocal, EnvTest, EnvStaging, EnvProduction}

// Config is what the API needs to run.
type Config struct {
	Env  Env
	Host string // the address to listen on: 127.0.0.1 locally and under test, every interface where deployed
	Port string
	// PublicURL is where callers reach the API (https://api.useharbinger.com): the root's links and the OpenAPI
	// document's server. Configured, never read from a request's Host header, which the caller controls.
	PublicURL string
	// MCPPublicURL is the MCP server's address, and its resource identifier as OAuth names it (RFC 8707, RFC 9728):
	// its own host's bare origin deployed (https://mcp.useharbinger.com), and locally the API's origin with the
	// endpoint at /mcp (http://localhost:8080/mcp), so no name has to resolve. The one place it's built: the MCP
	// server's routes, its resource metadata, its challenges and the tokens issued for it all read it. Configured,
	// never read from a request's Host header.
	MCPPublicURL string
	// Version is the build's version (the commit it was built from), for logs and traces.
	Version string
	// ComingSoon keeps the API closed before launch: it answers its probes and nothing else. A launch switch for an
	// install with a public site to launch (COMING_SOON, true or false): unset, it's open, so an install with no
	// launch to wait for never names it. Our own deployments say it either way (.deploy/fly), and a test holds them
	// to it.
	ComingSoon bool
	// WorkspaceMode is how many workspaces the install runs (WORKSPACE_MODE, LoadWorkspaceMode): multi unless it says
	// single.
	WorkspaceMode WorkspaceMode
	// Sites is the rest of the install, which the API links to (LoadSites): read only by serve, as Origin is.
	Sites Sites
	// Origin is the origin lock (LoadOrigin), and ClientIP where a request's client address comes from
	// (LoadClientIP): read only by serve, since nothing but serving takes requests. Zero: off, and the connection's
	// address.
	Origin   Origin
	ClientIP ClientIP
	// InternalToken is the environment's internal token (LoadInternal): a request carrying it is the app's, which
	// forwards the address of the person it calls for. Empty: no forwarded address is believed.
	InternalToken string
}

// Addr is the address to listen on.
func (c Config) Addr() string { return net.JoinHostPort(c.Host, c.Port) }

// LoadEnv reads APP_ENV alone: what a command that needs nothing else of Load's knows where it runs by.
func LoadEnv(getenv func(string) string) (Env, error) {
	env := Env(getenv("APP_ENV"))
	if env == "" {
		return "", fmt.Errorf("APP_ENV is not set: one of %v", envs)
	}
	if !slices.Contains(envs, env) {
		return "", fmt.Errorf("APP_ENV is not one of %v", envs)
	}
	return env, nil
}

// Load reads APP_ENV, PORT, PUBLIC_URL, MCP_PUBLIC_URL, COMING_SOON, WORKSPACE_MODE and VERSION.
func Load(getenv func(string) string) (Config, error) {
	env, err := LoadEnv(getenv)
	if err != nil {
		return Config{}, err
	}
	port, err := LocalDefault(getenv, env, "PORT", "8080")
	if err != nil {
		return Config{}, err
	}
	publicURL, err := LocalDefault(getenv, env, "PUBLIC_URL", "http://localhost:"+port)
	if err != nil {
		return Config{}, err
	}
	u, err := url.Parse(publicURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, errors.New("PUBLIC_URL is not an origin: it takes " + takes["PUBLIC_URL"])
	}
	if !httpAllowed(u, env) {
		return Config{}, errors.New("PUBLIC_URL is not https (http is for localhost alone): it takes " +
			takes["PUBLIC_URL"])
	}
	publicURL = strings.TrimSuffix(publicURL, "/")
	mcpURL, err := loadMCPPublicURL(getenv, env, publicURL)
	if err != nil {
		return Config{}, err
	}
	comingSoon, err := loadComingSoon(getenv)
	if err != nil {
		return Config{}, err
	}
	mode, err := LoadWorkspaceMode(getenv)
	if err != nil {
		return Config{}, err
	}
	// Only a deployment is reached from outside its machine. Locally and under test (the accessibility checks run the
	// API), loopback alone: nothing else on the network can reach it, and Windows doesn't ask to let it through its
	// firewall.
	host := "::"
	if env == EnvLocal || env == EnvTest {
		host = "127.0.0.1"
	}
	version := getenv("VERSION")
	if version == "" {
		version = "dev"
	}
	return Config{Env: env, Host: host, Port: port, PublicURL: publicURL, MCPPublicURL: mcpURL,
		Version: version, ComingSoon: comingSoon, WorkspaceMode: mode}, nil
}

// loadMCPPublicURL reads MCP_PUBLIC_URL: an http or https URL with no query or fragment, kept without a trailing
// slash and with its host in lower case, so the resource is spelled one way. Locally it defaults to publicURL's /mcp.
// On the API's own host it needs a path, or it would take the API's root.
func loadMCPPublicURL(getenv func(string) string, env Env, publicURL string) (string, error) {
	raw, err := LocalDefault(getenv, env, "MCP_PUBLIC_URL", publicURL+"/mcp")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("MCP_PUBLIC_URL is not a URL without a query: it takes " + takes["MCP_PUBLIC_URL"])
	}
	if !httpAllowed(u, env) {
		return "", errors.New("MCP_PUBLIC_URL is not https (http is for localhost alone): it takes " +
			takes["MCP_PUBLIC_URL"])
	}
	u.Host, u.Path, u.RawPath = strings.ToLower(u.Host), strings.TrimSuffix(u.Path, "/"), ""
	if api, _ := url.Parse(publicURL); strings.EqualFold(api.Host, u.Host) && u.Path == "" {
		return "", errors.New("MCP_PUBLIC_URL is PUBLIC_URL's host without a path: give it a host of its own, or a path")
	}
	return u.String(), nil
}

// loadComingSoon reads COMING_SOON: "true" or "false", and open when unset. Open is the safe default here: closing is
// only ever for a launch still to come, which an install that leaves the switch out doesn't have.
func loadComingSoon(getenv func(string) string) (bool, error) {
	switch getenv("COMING_SOON") {
	case "true":
		return true, nil
	case "false", "":
		return false, nil
	default:
		return false, errors.New("COMING_SOON is neither true nor false: true keeps the app closed, false opens it")
	}
}

// httpAllowed reports whether u, an http or https URL, may be where callers reach the install: https always, and plain
// http only locally, under test, or at a loopback host, whose traffic never leaves the machine. The web apps' rule
// too (addressSetting in @harbinger/config).
func httpAllowed(u *url.URL, env Env) bool {
	return u.Scheme == "https" || env == EnvLocal || env == EnvTest || isLoopback(u.Hostname())
}

// takes is what each setting LocalDefault reads takes, for the error that stops the process without it: whoever runs
// it learns what to set from the error alone.
var takes = map[string]string{
	"PORT":       "the port the API listens on, such as 8080",
	"PUBLIC_URL": "the API's origin, where callers reach it, such as https://api.example.com",
	"MCP_PUBLIC_URL": "the MCP server's URL, on a host of its own (https://mcp.example.com) or a path " +
		"(https://api.example.com/mcp)",
	"DATABASE_URL": "the app role's connection string, such as " +
		"postgres://harbinger_app:password@db.example.com:5432/harbinger",
	"DATABASE_OWNER_URL": "the owner role's connection string, straight to Postgres, such as " +
		"postgres://harbinger_owner:password@db.example.com:5432/harbinger",
	"DATABASE_DIRECT_URL": "the app role's connection string straight to Postgres, never through a pooler, for " +
		"LISTEN alone, such as postgres://harbinger_app:password@db.example.com:5432/harbinger",
	"MAIL_FROM":                   "the address email is from, such as \"Harbinger <hello@example.com>\"",
	"POSTHOG_HOST":                "PostHog's origin, such as https://us.i.posthog.com",
	"BREACH_CHECK_URL":            "Pwned Passwords' origin, https://api.pwnedpasswords.com",
	"AWS_ENDPOINT_URL_S3":         "the S3 API's origin, such as https://s3.example.com",
	"BUCKET_NAME":                 "the bucket's name",
	"AWS_REGION":                  "the region requests are signed for, such as us-east-1 (auto where the store has none)",
	"STORAGE_PUBLIC_URL":          "where the bucket's published objects are read, such as https://files.example.com",
	"AWS_ACCESS_KEY_ID":           "the bucket's access key ID",
	"AWS_SECRET_ACCESS_KEY":       "the bucket's secret access key",
	"FILES_AWS_ENDPOINT_URL_S3":   "the private files bucket's S3 API origin, such as https://s3.example.com",
	"FILES_BUCKET_NAME":           "the private files bucket's name, never the public bucket's",
	"FILES_AWS_REGION":            "the region the files bucket's requests are signed for, such as us-east-1 (auto where the store has none)",
	"FILES_AWS_ACCESS_KEY_ID":     "the files bucket's access key ID",
	"FILES_AWS_SECRET_ACCESS_KEY": "the files bucket's secret access key",
	"FILES_SCANNER": "what scans uploaded files: none, for no scanning (each file says it was skipped), or " +
		"clamd://host:port, a ClamAV daemon on your private network",
	"CLIENT_IP_HEADER": "none (the connection's own address), or the name of the header your proxy names the client in, such as X-Forwarded-For",
	"ORIGIN_LOCK":      "enforce, report or off",
	"BILLING_PROVIDER": "none, for no plans and every workspace unlimited, or stripe",
	"ROUTING_TRAVEL_URL": "the routing engine's travel times, Valhalla's origin on your private network, such as " +
		"http://routing.internal:8002, or none, for straight-line ordering with no engine",
	"GEOCODER_URL": "the geocoder addresses are placed with, Nominatim's origin on your private network, such as " +
		"http://geocoder.internal:8080, or none, for addresses placed by people's pins alone",
	"GEOIP_DATABASE": "the city database clients' addresses are placed with, a MaxMind DB file's path, such as " +
		"/usr/share/harbinger/geoip/dbip-city-lite.mmdb (the one the API's image ships), or none, for addresses kept " +
		"without their location",
	"DOCUMENTS_TYPESETTER": "the typesetter documents are rendered into PDFs with, a directory holding Typst and its " +
		"fonts, such as /usr/share/harbinger/typesetter (the one the API's image ships), or none, for no documents",
	"WEBAUTHN_RP_ID": "the domain passkeys are made for, which the app's host and the console's are at or under, " +
		"such as example.com, or none, for an install whose app is at an IP address",
	"SUDO_GATE": "who may reach the operators' console and its operations: none, networks (SUDO_ALLOWED_NETWORKS) " +
		"or proxy (an identity-aware proxy's signed assertion)",
	"SUDO_ALLOWED_NETWORKS": "the networks allowed to reach the console, comma-separated CIDRs, such as " +
		"203.0.113.0/24,2001:db8::/48",
	"SUDO_GATE_ISSUER":   "the issuer of the proxy's assertions, such as https://proxy.example.com",
	"SUDO_GATE_AUDIENCE": "the audience the proxy's assertions are for: the console's, as the proxy names it",
	"SUDO_GATE_KEYS_URL": "where the keys signing the proxy's assertions are, a JSON Web Key Set, such as " +
		"https://proxy.example.com/keys",
	"AI_PROVIDER": "none, for no assistant and the onboarding's questions as a form, or anthropic",
	"MESSAGING_EMAIL_PROVIDER": "resend, log (records each email and marks it delivered, sending nothing; never in " +
		"production) or none, for no workspace email",
	"MESSAGING_SMS_PROVIDER": "twilio, log (records each text and marks it delivered, sending nothing; never in " +
		"production) or none, for no workspace texts",
	"ENCRYPTION_KEY": "the keys secrets are sealed with at rest, comma-separated name:base64, each 32 random " +
		"bytes (openssl rand -base64 32), the first sealing and the rest only opening, such as k1:<base64>",
}

// Takes is what the setting name takes, as an error says it, or "" for a setting LocalDefault doesn't know.
func Takes(name string) string { return takes[name] }

// LocalDefault reads the variable name, falling back to localValue only when env is local. Anywhere else an unset
// variable is an error, which says what it takes.
func LocalDefault(getenv func(string) string, env Env, name, localValue string) (string, error) {
	if v := getenv(name); v != "" {
		return v, nil
	}
	if env == EnvLocal {
		return localValue, nil
	}
	if t := takes[name]; t != "" {
		return "", fmt.Errorf("%s is not set in %s: it takes %s", name, env, t)
	}
	return "", fmt.Errorf("%s is not set in %s", name, env)
}
