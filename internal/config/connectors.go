package config

import (
	"errors"
	"regexp"
)

// OAuthApp is an OAuth app the install registered at another system, for its connectors to connect people's accounts
// there: its client's ID and secret. The zero value is no app: those connectors aren't configured on the install, and
// say so, rather than stopping it from starting.
type OAuthApp struct {
	ClientID string
	// ClientSecret is the client's secret. Never printed.
	ClientSecret string
}

// Configured says whether the install has the app.
func (a OAuthApp) Configured() bool { return a.ClientID != "" && a.ClientSecret != "" }

// Connectors is the OAuth apps the install's connectors use (docs/self-hosting/connectors.md). Each is optional: a
// connector whose app isn't set is off, which is failing closed for that one feature, never for the install.
type Connectors struct {
	// Google connects Google Calendar and Google Contacts (GOOGLE_OAUTH_CLIENT_ID, GOOGLE_OAUTH_CLIENT_SECRET).
	Google OAuthApp
	// Microsoft connects Microsoft 365's calendars and contacts (MICROSOFT_OAUTH_CLIENT_ID,
	// MICROSOFT_OAUTH_CLIENT_SECRET).
	Microsoft OAuthApp
	// MicrosoftTenant is which Microsoft Entra accounts may connect (MICROSOFT_OAUTH_TENANT): common, the default,
	// for any work, school or personal account; organizations; consumers; or one directory's ID or domain.
	MicrosoftTenant string
	// TestProviders lists the test connectors, backed by a built-in fake provider with made-up data, for trying
	// connections with no account (CONNECTORS_TEST_PROVIDERS, on or off): on by default locally, off by default
	// everywhere else, and never on in production, which refuses to start with it on.
	TestProviders bool
}

var microsoftTenant = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)

// LoadConnectors reads the connectors' OAuth apps. Each pair is all or nothing: an ID without its secret, or a secret
// without its ID, is an error naming the setting that's missing, never a value, so a half-made setting never passes
// for an app that's off.
func LoadConnectors(getenv func(string) string, env Env) (Connectors, error) {
	c := Connectors{
		Google:          OAuthApp{ClientID: getenv("GOOGLE_OAUTH_CLIENT_ID"), ClientSecret: getenv("GOOGLE_OAUTH_CLIENT_SECRET")},
		Microsoft:       OAuthApp{ClientID: getenv("MICROSOFT_OAUTH_CLIENT_ID"), ClientSecret: getenv("MICROSOFT_OAUTH_CLIENT_SECRET")},
		MicrosoftTenant: getenv("MICROSOFT_OAUTH_TENANT"),
	}
	if err := pair("GOOGLE_OAUTH_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_SECRET", c.Google); err != nil {
		return Connectors{}, err
	}
	if err := pair("MICROSOFT_OAUTH_CLIENT_ID", "MICROSOFT_OAUTH_CLIENT_SECRET", c.Microsoft); err != nil {
		return Connectors{}, err
	}
	switch getenv("CONNECTORS_TEST_PROVIDERS") {
	case "on":
		if env == EnvProduction {
			return Connectors{}, errors.New("CONNECTORS_TEST_PROVIDERS is on, and production never lists test " +
				"connectors: unset it")
		}
		c.TestProviders = true
	case "off":
	case "":
		c.TestProviders = env == EnvLocal
	default:
		return Connectors{}, errors.New("CONNECTORS_TEST_PROVIDERS is neither on nor off")
	}
	if c.MicrosoftTenant == "" {
		c.MicrosoftTenant = "common"
	}
	if !microsoftTenant.MatchString(c.MicrosoftTenant) {
		return Connectors{}, errors.New("MICROSOFT_OAUTH_TENANT is not common, organizations, consumers, a " +
			"directory's ID or its domain")
	}
	return c, nil
}

func pair(id, secret string, a OAuthApp) error {
	switch {
	case a.ClientID != "" && a.ClientSecret == "":
		return errors.New(secret + " is not set: " + id + " needs it, or unset both " +
			"to leave the connectors off")
	case a.ClientID == "" && a.ClientSecret != "":
		return errors.New(id + " is not set: " + secret + " needs it, or unset both " +
			"to leave the connectors off")
	}
	return nil
}
