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

// testDirectURL is a direct connection's URL, for what checks it without connecting.
const testDirectURL = "postgres://harbinger_app:hunter2@direct.abc123.flympg.net/fly-db"

// LISTEN needs a session of its own: DATABASE_DIRECT_URL, for each database a hosted service uses, optional until the
// followers that listen ship, and refused on the pooler's host, naming the setting and never the URL. Locally, the
// shared one defaults to compose.yml's Postgres.
func TestDirectURLsFailClosed(t *testing.T) {
	t.Parallel()
	all := []string{"identity", "tenants"}
	// Optional while nothing listens: unset is none.
	if d, err := loadDirects(func(string) string { return "" }, "staging", all); err != nil || len(d) != 0 {
		t.Errorf("unset in staging: %v (%v), want none", d.kinds(), err)
	}
	pooled := map[string]string{"DATABASE_DIRECT_URL": "postgres://harbinger_app:hunter2@pgbouncer.abc123.flympg.net/fly-db"}
	_, err := loadDirects(func(k string) string { return pooled[k] }, "staging", all)
	if err == nil || !strings.Contains(err.Error(), "pooler") || strings.Contains(err.Error(), "hunter2") ||
		strings.Contains(err.Error(), "abc123") {
		t.Errorf("on the pooler: %v, want a refusal without the URL", err)
	}
	// A service with a database of its own needs its own direct URL beside it.
	own := map[string]string{"DATABASE_DIRECT_URL": testDirectURL,
		"TENANTS_DATABASE_URL":       "postgres://app:hunter2@pgbouncer.tenants.flympg.net/tenants",
		"TENANTS_DATABASE_OWNER_URL": "postgres://owner:hunter2@direct.tenants.flympg.net/tenants"}
	own["TENANTS_DATABASE_DIRECT_URL"] = "postgres://app:hunter2@pgbouncer.tenants.flympg.net/tenants"
	if _, err := loadDirects(func(k string) string { return own[k] }, "production", all); err == nil ||
		!strings.Contains(err.Error(), "TENANTS_DATABASE_DIRECT_URL") {
		t.Errorf("a service's own direct URL on the pooler: %v, want it named", err)
	}
	own["TENANTS_DATABASE_DIRECT_URL"] = "postgres://app:hunter2@direct.tenants.flympg.net/tenants"
	d, err := loadDirects(func(k string) string { return own[k] }, "production", all)
	if err != nil || len(d) != 2 || d["tenants"] != own["TENANTS_DATABASE_DIRECT_URL"] || d[""] != testDirectURL {
		t.Errorf("both set: %v (%v)", d.kinds(), err)
	}
	// Nothing hosted here uses a database: nothing to listen on, nothing required.
	if d, err := loadDirects(func(string) string { return "" }, "staging", nil); err != nil || len(d) != 0 {
		t.Errorf("hosting nothing: %v (%v), want none", d.kinds(), err)
	}
	if d, err := loadDirects(func(string) string { return "" }, "local", all); err != nil ||
		d[""] != localDirectURL {
		t.Errorf("locally: %v (%v), want compose's Postgres", d.kinds(), err)
	}
}

// database-hosts names each URL's kind of host, or that it isn't set, and nothing else of it.
func TestDatabaseHostsShowsKindsAlone(t *testing.T) {
	t.Parallel()
	env := map[string]string{"DATABASE_URL": "postgres://harbinger_app:hunter2@pgbouncer.abc123.flympg.net/fly-db"}
	var out strings.Builder
	databaseHosts(&out, func(k string) string { return env[k] })
	if want := "DATABASE_URL: pooled\nDATABASE_OWNER_URL: not set\nDATABASE_DIRECT_URL: not set\n"; out.String() != want {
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
	// tenants' schema holds five sources: its job queue, its outbox, its import ledger, its event log, then its own
	// migrations.
	if got := schemas(ts[1]); !slices.Equal(got,
		[]string{"ratelimit", "securitylog", "tenants", "tenants", "tenants", "tenants", "tenants"}) {
		t.Errorf("tenants' database's schemas: %v, want the platform's, then tenants' job queue, outbox, import "+
			"ledger, event log and migrations", got)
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
