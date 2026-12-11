package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/geoip/geoiptest"
)

// keepDefault leaves the process's default logger be: serve, in a test, mustn't change it under the tests beside it.
func keepDefault(*slog.Logger) {}

// Every service under services/ is hosted, under its directory's name, except the example, which no environment runs.
func TestHostsEveryService(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir("../../services")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "example" {
			want = append(want, e.Name())
		}
	}
	var got []string
	for _, svc := range hosted() {
		got = append(got, svc.Name())
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("hosted %v, services/ has %v", got, want)
	}
}

// Outside local, migrate needs the owner's connection: without it the release fails before the new code starts,
// rather than running code against a schema it expects but doesn't have.
func TestMigrateFailsClosed(t *testing.T) {
	t.Parallel()
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test"}
	err := runMigrate(t.Context(), func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_OWNER_URL") {
		t.Errorf("migrate without DATABASE_OWNER_URL: %v, want it named", err)
	}
}

// testEncryptionKey is an ENCRYPTION_KEY for the tests of serving: a key of the right shape, nobody's.
const testEncryptionKey = "test:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="

// So does serving, without each setting it needs: what this process runs (SERVICES, all or a list), where the
// client's address comes from (CLIENT_IP_HEADER, a header
// or "none"), the origin lock (ORIGIN_LOCK, a mode or "off"), the keys secrets are sealed with (ENCRYPTION_KEY),
// billing (BILLING_PROVIDER, a provider or "none"), the assistant's models (AI_PROVIDER, a provider or "none"),
// workspace messaging's providers (MESSAGING_EMAIL_PROVIDER and MESSAGING_SMS_PROVIDER, each a provider, "log" or
// "none"), the
// routing engine (ROUTING_TRAVEL_URL, an origin or "none"), the geocoder (GEOCODER_URL, an origin or "none"), the
// GeoIP database (GEOIP_DATABASE, a path or "none"), the typesetter (DOCUMENTS_TYPESETTER, a directory or "none"), the
// email it sends (MAIL_FROM, and RESEND_API_KEY here, where SMTP_URL would do), where new passwords are checked
// against breaches, error tracking (POSTHOG_KEY, a key or "off"), and the app role's connection.
func TestServeFailsClosed(t *testing.T) {
	t.Parallel()
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
		"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none"}
	for _, missing := range []string{"SERVICES", "CLIENT_IP_HEADER", "WEBAUTHN_RP_ID", "SUDO_GATE", "ORIGIN_LOCK",
		"ENCRYPTION_KEY", "BILLING_PROVIDER", "AI_PROVIDER", "MESSAGING_EMAIL_PROVIDER", "MESSAGING_SMS_PROVIDER",
		"ROUTING_TRAVEL_URL", "GEOCODER_URL", "GEOIP_DATABASE", "DOCUMENTS_TYPESETTER", "MAIL_FROM", "RESEND_API_KEY",
		"BREACH_CHECK_URL", "POSTHOG_KEY", "DATABASE_DIRECT_URL", "DATABASE_URL"} {
		err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault)
		if err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("serve without %s: %v, want it named", missing, err)
		}
		env[missing] = "set"
		switch missing {
		case "SERVICES":
			env[missing] = "all"
		case "CLIENT_IP_HEADER", "SUDO_GATE":
			env[missing] = "none"
		case "WEBAUTHN_RP_ID":
			env[missing] = "example.test"
		case "POSTHOG_KEY", "ORIGIN_LOCK":
			env[missing] = "off"
		case "BILLING_PROVIDER", "AI_PROVIDER", "ROUTING_TRAVEL_URL", "GEOCODER_URL", "GEOIP_DATABASE", "DOCUMENTS_TYPESETTER":
			env[missing] = "none"
		case "MESSAGING_EMAIL_PROVIDER", "MESSAGING_SMS_PROVIDER":
			env[missing] = "log"
		case "ENCRYPTION_KEY":
			env[missing] = testEncryptionKey
		case "DATABASE_DIRECT_URL":
			env[missing] = testDirectURL
		}
		if missing == "BREACH_CHECK_URL" {
			env[missing] = "https://pwned.example.test"
		}
		if missing == "MAIL_FROM" {
			env[missing] = "hello@example.test"
		}
	}
}

// Storage is off, not refused, while no bucket's credentials are set (avatars answer 503); with either set, every
// storage setting is required, and serving stops at the first missing.
func TestServeChecksStorageWhenConfigured(t *testing.T) {
	t.Parallel()
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
		"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none",
		"WEBAUTHN_RP_ID": "example.test", "SUDO_GATE": "none", "MAIL_FROM": "hello@example.test", "RESEND_API_KEY": "set", "BREACH_CHECK_URL": "https://pwned.example.test",
		"POSTHOG_KEY": "off", "ORIGIN_LOCK": "off", "CLIENT_IP_HEADER": "none", "BILLING_PROVIDER": "none", "AI_PROVIDER": "none", "MESSAGING_EMAIL_PROVIDER": "log", "MESSAGING_SMS_PROVIDER": "log", "ROUTING_TRAVEL_URL": "none", "GEOCODER_URL": "none", "GEOIP_DATABASE": "none", "DOCUMENTS_TYPESETTER": "none", "ENCRYPTION_KEY": testEncryptionKey,
		"SERVICES": "all", "DATABASE_DIRECT_URL": testDirectURL}
	if err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault); err == nil ||
		!strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("serve without storage: %v, want it past storage, stopping at DATABASE_URL", err)
	}
	env["AWS_ACCESS_KEY_ID"] = "set"
	if err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault); err == nil ||
		!strings.Contains(err.Error(), "AWS_ENDPOINT_URL_S3") {
		t.Errorf("serve with a credential and nothing else: %v, want AWS_ENDPOINT_URL_S3 named", err)
	}
}

// A GeoIP database that isn't there, or isn't a city database, stops the API, naming the setting.
func TestServeRefusesABadGeoIPDatabase(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{filepath.Join(t.TempDir(), "missing.mmdb"), geoiptest.WriteType(t, "GeoLite2-ASN", nil)} {
		env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
			"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
			"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none",
			"WEBAUTHN_RP_ID": "example.test", "SUDO_GATE": "none", "MAIL_FROM": "hello@example.test", "RESEND_API_KEY": "set", "BREACH_CHECK_URL": "https://pwned.example.test",
			"ORIGIN_LOCK": "off", "CLIENT_IP_HEADER": "none", "BILLING_PROVIDER": "none", "AI_PROVIDER": "none", "MESSAGING_EMAIL_PROVIDER": "log", "MESSAGING_SMS_PROVIDER": "log", "ROUTING_TRAVEL_URL": "none", "GEOCODER_URL": "none", "GEOIP_DATABASE": bad, "DOCUMENTS_TYPESETTER": "none", "ENCRYPTION_KEY": testEncryptionKey, "SERVICES": "all"}
		err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault)
		if err == nil || !strings.Contains(err.Error(), "GEOIP_DATABASE") {
			t.Errorf("serve with GEOIP_DATABASE at %s: %v, want it named", filepath.Base(bad), err)
		}
	}
}

// A typesetter that isn't there, or isn't pinned to the version the layout is written for, stops the API, naming the
// setting: a document set with other bytes is never kept.
func TestServeRefusesABadTypesetter(t *testing.T) {
	t.Parallel()
	pinned := t.TempDir()
	if err := os.WriteFile(filepath.Join(pinned, "PIN"), []byte("typst 0.0.1, no fonts\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{filepath.Join(t.TempDir(), "missing"), pinned} {
		env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
			"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
			"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none",
			"WEBAUTHN_RP_ID": "example.test", "SUDO_GATE": "none", "MAIL_FROM": "hello@example.test", "RESEND_API_KEY": "set", "BREACH_CHECK_URL": "https://pwned.example.test",
			"ORIGIN_LOCK": "off", "CLIENT_IP_HEADER": "none", "BILLING_PROVIDER": "none", "AI_PROVIDER": "none", "MESSAGING_EMAIL_PROVIDER": "log", "MESSAGING_SMS_PROVIDER": "log", "ROUTING_TRAVEL_URL": "none", "GEOCODER_URL": "none", "GEOIP_DATABASE": "none", "DOCUMENTS_TYPESETTER": bad, "ENCRYPTION_KEY": testEncryptionKey, "SERVICES": "all"}
		err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault)
		if err == nil || !strings.Contains(err.Error(), "DOCUMENTS_TYPESETTER") {
			t.Errorf("serve with DOCUMENTS_TYPESETTER at %s: %v, want it named", filepath.Base(bad), err)
		}
	}
}

// Where new passwords are checked is an origin, or the API doesn't start.
func TestServeRefusesABadPwnedPasswordsURL(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"pwned.example.test", "ftp://pwned.example.test", "https://pwned.example.test/range"} {
		env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
			"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
			"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none",
			"WEBAUTHN_RP_ID": "example.test", "SUDO_GATE": "none", "MAIL_FROM": "hello@example.test", "RESEND_API_KEY": "set", "BREACH_CHECK_URL": bad,
			"ORIGIN_LOCK": "off", "CLIENT_IP_HEADER": "none", "BILLING_PROVIDER": "none", "AI_PROVIDER": "none", "MESSAGING_EMAIL_PROVIDER": "log", "MESSAGING_SMS_PROVIDER": "log", "ROUTING_TRAVEL_URL": "none", "GEOCODER_URL": "none", "GEOIP_DATABASE": "none", "DOCUMENTS_TYPESETTER": "none", "ENCRYPTION_KEY": testEncryptionKey, "SERVICES": "all"}
		err := serve(t.Context(), func(k string) string { return env[k] }, nil, keepDefault)
		if err == nil || !strings.Contains(err.Error(), "BREACH_CHECK_URL") {
			t.Errorf("serve with BREACH_CHECK_URL %q: %v, want it named", bad, err)
		}
	}
}
