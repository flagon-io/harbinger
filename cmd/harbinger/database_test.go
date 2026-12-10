package main

import (
	"slices"
	"strings"
	"testing"
)

// Migrating through the pooler would leave its session lock on a server connection others are handed: an owner URL
// on the pooler's host is refused before anything connects, without saying the URL.
func TestMigrateRefusesThePooler(t *testing.T) {
	t.Parallel()
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL":     "https://mcp.example.test",
		"DATABASE_OWNER_URL": "postgres://fly-user:hunter2@pgbouncer.abc123.flympg.net/fly-db"}
	err := runMigrate(t.Context(), func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "direct") {
		t.Fatalf("migrating through the pooler: %v, want a refusal", err)
	}
	if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "abc123") {
		t.Errorf("the refusal shows the URL: %v", err)
	}
}

// database-hosts names each URL's kind of host, or that it isn't set, and nothing else of it.
func TestDatabaseHostsShowsKindsAlone(t *testing.T) {
	t.Parallel()
	env := map[string]string{"DATABASE_URL": "postgres://harbinger_app:hunter2@pgbouncer.abc123.flympg.net/fly-db"}
	var out strings.Builder
	databaseHosts(&out, func(k string) string { return env[k] })
	if want := "DATABASE_URL: pooled\nDATABASE_OWNER_URL: not set\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

// A service with a database of its own (<NAME>_DATABASE_URL and <NAME>_DATABASE_OWNER_URL) is migrated there, beside
// the platform's schemas its transactions write to, and nowhere else; the shared database keeps everyone else's. Every
// target's URL is checked for the pooler before any is touched, and a refusal names the setting, never the URL.
func TestMigrateTargetsEachServicesDatabase(t *testing.T) {
	t.Parallel()
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL":             "https://mcp.example.test",
		"DATABASE_OWNER_URL":         "postgres://owner:hunter2@shared.example.test:5432/harbinger",
		"TENANTS_DATABASE_URL":       "postgres://app:hunter2@pooler.example.test:6432/tenants",
		"TENANTS_DATABASE_OWNER_URL": "postgres://owner:hunter2@tenants.example.test:5432/tenants"}
	ts, err := targets(func(k string) string { return env[k] }, "staging")
	if err != nil {
		t.Fatal(err)
	}
	schemas := func(tg target) []string {
		var out []string
		for _, src := range tg.sources {
			out = append(out, src.Schema)
		}
		return out
	}
	if len(ts) != 2 || ts[0].setting != "DATABASE_OWNER_URL" || ts[1].setting != "TENANTS_DATABASE_OWNER_URL" {
		t.Fatalf("targets: %+v", ts)
	}
	if got := schemas(ts[0]); slices.Contains(got, "tenants") || !slices.Contains(got, "identity") {
		t.Errorf("the shared database's schemas: %v, want every service's but tenants", got)
	}
	// tenants' schema holds two sources: its job queue, then its own migrations.
	if got := schemas(ts[1]); !slices.Equal(got, []string{"ratelimit", "securitylog", "tenants", "tenants"}) {
		t.Errorf("tenants' database's schemas: %v, want the platform's, then tenants' job queue and migrations", got)
	}
	env["TENANTS_DATABASE_OWNER_URL"] = "postgres://owner:hunter2@pgbouncer.abc123.flympg.net/tenants"
	err = runMigrate(t.Context(), func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "TENANTS_DATABASE_OWNER_URL") ||
		strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "abc123") {
		t.Errorf("migrating tenants through the pooler: %v, want the setting named, and its URL not", err)
	}
	delete(env, "TENANTS_DATABASE_OWNER_URL")
	if _, err := targets(func(k string) string { return env[k] }, "staging"); err == nil ||
		!strings.Contains(err.Error(), "TENANTS_DATABASE_OWNER_URL") {
		t.Errorf("one of a service's two settings: %v, want the other named", err)
	}
}
