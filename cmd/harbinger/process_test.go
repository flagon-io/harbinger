package main

import (
	"crypto/sha256"
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// processEnv is everything serving needs in staging but the database, so serve stops at what a case leaves out, or
// at DATABASE_URL once nothing else is missing.
func processEnv() map[string]string {
	return map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test", "APP_PUBLIC_URL": "https://app.example.test",
		"SITE_PUBLIC_URL": "none", "DOCS_PUBLIC_URL": "none", "SUDO_PUBLIC_URL": "none",
		"PASSKEY_RP_ID": "example.test", "SUDO_GATE": "none", "MAIL_FROM": "hello@example.test",
		"RESEND_API_KEY": "set", "PWNED_PASSWORDS_URL": "https://pwned.example.test", "POSTHOG_KEY": "off",
		"ORIGIN_LOCK": "off", "CLIENT_IP_HEADER": "none", "BILLING_PROVIDER": "none", "AI_PROVIDER": "none", "ROUTING_TRAVEL_URL": "none", "ENCRYPTION_KEY": testEncryptionKey,
		"DATABASE_DIRECT_URL": testDirectURL}
}

// What a process runs is checked before anything connects: a name that's no service, a process without the API and
// no internal listener, a service both here and elsewhere, one this process needs with nowhere to reach it, and calls
// leaving or reaching the process without the keys their tokens need.
func TestServeChecksTheProcess(t *testing.T) {
	t.Parallel()
	_, public := servicetoken.NewKey()
	seed, _ := servicetoken.NewKey()
	urls := map[string]string{"IDENTITY_URL": "http://identity-x7q.internal:8081", "TENANTS_URL": "http://tenants-x7q.internal:8081",
		"APPS_URL": "http://apps-x7q.internal:8081", "BILLING_URL": "http://billing-x7q.internal:8081",
		"WEBHOOKS_URL": "http://webhooks-x7q.internal:8081", "AI_URL": "http://ai-x7q.internal:8081",
		"CONTACTS_URL": "http://contacts-x7q.internal:8081", "CUSTOMERS_URL": "http://customers-x7q.internal:8081",
		"SALES_URL":              "http://sales-x7q.internal:8081",
		"EXPORTS_URL":            "http://exports-x7q.internal:8081",
		"AGREEMENTS_URL":         "http://agreements-x7q.internal:8081",
		"APPLICATIONRECORDS_URL": "http://applicationrecords-x7q.internal:8081"}
		"SALES_URL":        "http://sales-x7q.internal:8081",
		"EXPORTS_URL":      "http://exports-x7q.internal:8081",
		"AGREEMENTS_URL":   "http://agreements-x7q.internal:8081",
		"CATALOG_URL":      "http://catalog-x7q.internal:8081",
		"SCHEDULING_URL":   "http://scheduling-x7q.internal:8081",
		"FIELDSERVICE_URL": "http://fieldservice-x7q.internal:8081"}
		"SALES_URL":      "http://sales-x7q.internal:8081",
		"EXPORTS_URL":    "http://exports-x7q.internal:8081",
		"AGREEMENTS_URL": "http://agreements-x7q.internal:8081",
		"OBJECTS_URL":    "http://objects-x7q.internal:8081", "RECORDS_URL": "http://records-x7q.internal:8081"}
		"AGREEMENTS_URL": "http://agreements-x7q.internal:8081", "CONNECTORS_URL": "http://connectors-x7q.internal:8081"}
		"AGREEMENTS_URL": "http://agreements-x7q.internal:8081", "ROUTING_URL": "http://routing-x7q.internal:8081"}
		"AGREEMENTS_URL": "http://agreements-x7q.internal:8081",
		"CATALOG_URL":    "http://catalog-x7q.internal:8081",
		"SCHEDULING_URL": "http://scheduling-x7q.internal:8081"}
		"CATALOG_URL":    "http://catalog-x7q.internal:8081"}
	for _, tc := range []struct {
		name  string
		flag  string
		env   map[string]string
		wants string
	}{
		{"an unknown name", "", map[string]string{"SERVICES": "api,crm"}, `"crm"`},
		{"an unknown name, by flag", "api,crm", map[string]string{"SERVICES": "all"}, `"crm"`},
		{"a name twice", "", map[string]string{"SERVICES": "tenants,tenants"}, "twice"},
		{"nothing", "", map[string]string{"SERVICES": " "}, "SERVICES"},
		{"a service alone, no internal listener", "", map[string]string{"SERVICES": "billing"}, "INTERNAL_PORT"},
		{"the API alone, nowhere to reach identity", "", map[string]string{"SERVICES": "api"}, "IDENTITY_URL"},
		{"tenants alone, nowhere to reach billing", "", map[string]string{"SERVICES": "tenants", "INTERNAL_PORT": "8081",
			"IDENTITY_URL": urls["IDENTITY_URL"], "APPS_URL": urls["APPS_URL"]}, "BILLING_URL"},
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,objects,records",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,objects,records",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,connectors,contacts,customers,sales,exports,agreements",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,connectors,contacts,customers,sales,exports,agreements",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,applicationrecords",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,applicationrecords",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,routing",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,routing",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling,fieldservice",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling,fieldservice",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling",
		{"a URL that isn't an origin", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog",
			"TENANTS_URL": "http://tenants-x7q.internal:8081/tenants"}, "TENANTS_URL"},
		{"calls out without a signing key", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog",
			"TENANTS_URL": urls["TENANTS_URL"]}, servicetoken.SigningKeySetting},
		{"calls in without public keys", "", map[string]string{"SERVICES": "all", "INTERNAL_PORT": "8081"},
			servicetoken.PublicKeysSetting},
		// Process groups share their settings: a URL for a service this process runs is another process's to use.
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,objects,records", map[string]string{
			"SERVICES": "tenants", "IDENTITY_URL": urls["IDENTITY_URL"], "TENANTS_URL": urls["TENANTS_URL"],
			"APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"], "WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"],
			"OBJECTS_URL": urls["OBJECTS_URL"], "RECORDS_URL": urls["RECORDS_URL"],
			servicetoken.SigningKeySetting: seed}, "DATABASE_URL"},
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,objects,records",
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,connectors,contacts,customers,sales,exports,agreements", map[string]string{
			"SERVICES": "tenants", "IDENTITY_URL": urls["IDENTITY_URL"], "TENANTS_URL": urls["TENANTS_URL"],
			"APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"], "WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"], "CONNECTORS_URL": urls["CONNECTORS_URL"],
			servicetoken.SigningKeySetting: seed}, "DATABASE_URL"},
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,connectors,contacts,customers,sales,exports,agreements",
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,applicationrecords", map[string]string{
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,routing", map[string]string{
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling,fieldservice", map[string]string{
			"SERVICES": "tenants", "IDENTITY_URL": urls["IDENTITY_URL"], "TENANTS_URL": urls["TENANTS_URL"],
			"APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"], "WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"], "CATALOG_URL": urls["CATALOG_URL"], "SCHEDULING_URL": urls["SCHEDULING_URL"], "FIELDSERVICE_URL": urls["FIELDSERVICE_URL"],
			servicetoken.SigningKeySetting: seed}, "DATABASE_URL"},
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,applicationrecords",
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,routing",
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling,fieldservice",
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling", map[string]string{
			"SERVICES": "tenants", "IDENTITY_URL": urls["IDENTITY_URL"], "TENANTS_URL": urls["TENANTS_URL"],
			"APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"], "WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"], "CATALOG_URL": urls["CATALOG_URL"], "SCHEDULING_URL": urls["SCHEDULING_URL"],
			servicetoken.SigningKeySetting: seed}, "DATABASE_URL"},
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog,scheduling",
		{"every URL, the services here among them", "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog", map[string]string{
			"SERVICES": "tenants", "IDENTITY_URL": urls["IDENTITY_URL"], "TENANTS_URL": urls["TENANTS_URL"],
			"APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"], "WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"], "CATALOG_URL": urls["CATALOG_URL"],
			servicetoken.SigningKeySetting: seed}, "DATABASE_URL"},
		{"the development key outside local", "", map[string]string{"SERVICES": "api,identity,webhooks,apps,billing,ai,contacts,customers,sales,exports,agreements,catalog",
			"TENANTS_URL": urls["TENANTS_URL"], servicetoken.SigningKeySetting: devKey(t)}, "development key"},
		{"a whole split API process, to the database", "", map[string]string{"SERVICES": "api", "IDENTITY_URL": urls["IDENTITY_URL"],
			"TENANTS_URL": urls["TENANTS_URL"], "APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"],
			"WEBHOOKS_URL": urls["WEBHOOKS_URL"], "AI_URL": urls["AI_URL"],
			"CONTACTS_URL": urls["CONTACTS_URL"], "CUSTOMERS_URL": urls["CUSTOMERS_URL"], "SALES_URL": urls["SALES_URL"],
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"],
			"OBJECTS_URL": urls["OBJECTS_URL"], "RECORDS_URL": urls["RECORDS_URL"], servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"], "CONNECTORS_URL": urls["CONNECTORS_URL"],
			servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"],
			"APPLICATIONRECORDS_URL": urls["APPLICATIONRECORDS_URL"], servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"], "ROUTING_URL": urls["ROUTING_URL"], servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"], "CATALOG_URL": urls["CATALOG_URL"], "SCHEDULING_URL": urls["SCHEDULING_URL"], "FIELDSERVICE_URL": urls["FIELDSERVICE_URL"], servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"], "CATALOG_URL": urls["CATALOG_URL"], "SCHEDULING_URL": urls["SCHEDULING_URL"], servicetoken.SigningKeySetting: seed},
			"EXPORTS_URL": urls["EXPORTS_URL"], "AGREEMENTS_URL": urls["AGREEMENTS_URL"], "CATALOG_URL": urls["CATALOG_URL"], servicetoken.SigningKeySetting: seed},
			"DATABASE_URL"},
		{"a whole service process, to the database", "", map[string]string{"SERVICES": "tenants", "INTERNAL_PORT": "8081",
			"IDENTITY_URL": urls["IDENTITY_URL"], "APPS_URL": urls["APPS_URL"], "BILLING_URL": urls["BILLING_URL"],
			servicetoken.SigningKeySetting: seed, servicetoken.PublicKeysSetting: public}, "DATABASE_URL"},
	} {
		env := processEnv()
		maps.Copy(env, tc.env)
		var args []string
		if tc.flag != "" {
			args = []string{"--services=" + tc.flag}
		}
		err := serve(t.Context(), func(k string) string { return env[k] }, args, keepDefault)
		if err == nil || !strings.Contains(err.Error(), tc.wants) {
			t.Errorf("%s: %v, want %s named", tc.name, err, tc.wants)
		}
		if err != nil && (strings.Contains(err.Error(), seed) || strings.Contains(err.Error(), "x7q")) {
			t.Errorf("%s: the error shows a setting's value: %v", tc.name, err)
		}
	}
	if err := serve(t.Context(), func(string) string { return "" }, []string{"--services=all", "extra"},
		keepDefault); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("serve with an extra argument: %v, want its usage", err)
	}
}

// devKey is the development signing key, which APP_ENV=local takes with nothing set: public on purpose
// (internal/servicetoken), so written out here as anyone could.
func devKey(t *testing.T) string {
	t.Helper()
	sum := sha256.Sum256([]byte("harbinger local service token key"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// A key pair is made with the signing key in a new file only its owner reads, as the setting's line, and the public
// key alone on the output: the signing key is never printed. An existing file is never written over.
func TestServiceTokenKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "service-token.env")
	var out strings.Builder
	if err := serviceTokenKey([]string{path}, &out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // the test's own temporary file
	if err != nil {
		t.Fatal(err)
	}
	seed, ok := strings.CutPrefix(strings.TrimSpace(string(data)), servicetoken.SigningKeySetting+"=")
	if !ok || seed == "" {
		t.Fatalf("the file: want %s=<key>", servicetoken.SigningKeySetting)
	}
	if strings.Contains(out.String(), seed) {
		t.Error("the signing key was printed")
	}
	env := map[string]string{servicetoken.SigningKeySetting: seed}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	env[servicetoken.PublicKeysSetting] = lines[len(lines)-1]
	keys, err := servicetoken.Load(func(k string) string { return env[k] }, "staging",
		servicetoken.Need{Sign: true, Verify: true})
	if err != nil {
		t.Fatalf("the pair doesn't load: %v", err)
	}
	if _, err := keys.Verifier.Verify(signed(t, keys.Signer), "tenants"); err != nil {
		t.Errorf("the public key doesn't verify the signing key's token: %v", err)
	}
	if runtime.GOOS != "windows" { // Windows has no permission bits to check
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the file's mode: %v %v, want 0600", info.Mode().Perm(), err)
		}
	}
	if err := serviceTokenKey([]string{path}, &out); err == nil {
		t.Error("written over an existing file")
	}
	if err := serviceTokenKey(nil, &out); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("no file: %v, want its usage", err)
	}
}

func signed(t *testing.T, s *servicetoken.Signer) string {
	t.Helper()
	token, err := s.Sign("tenants", servicetoken.Assertion{})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// The health check asks the API's port, or with --internal the internal listener's, which must be set; with nothing
// said, a process without the API is asked on its internal listener.
func TestHealthcheckUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--internal"}, {"--other"}, {"--internal", "extra"}} {
		if err := runHealthcheck(t.Context(), func(string) string { return "" }, args); err == nil ||
			!strings.Contains(err.Error(), "usage") {
			t.Errorf("healthcheck %v: %v, want its usage", args, err)
		}
	}
	for services, want := range map[string]bool{"": false, "all": false, "api": false, "tenants, api": false,
		"tenants": true, "tenants,identity": true} {
		if got := withoutAPI(services); got != want {
			t.Errorf("SERVICES=%q leaves the API out: %v, want %v", services, got, want)
		}
	}
}
