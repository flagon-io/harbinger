package main

import (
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
