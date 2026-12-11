package main

import (
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
)

// Seeding refuses production, and any environment nobody named, before it reads where the database is.
func TestSeedRefusesProduction(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"production", "", "prod"} {
		read := false
		getenv := func(k string) string {
			switch k {
			case "APP_ENV":
				return env
			case "DATABASE_URL":
				read = true
				return "postgres://nobody@127.0.0.1:1/none"
			}
			return ""
		}
		for _, args := range [][]string{nil, {"--missing"}, {"--reset"}} {
			if err := runSeed(t.Context(), getenv, args); err == nil {
				t.Errorf("seeding %v in %q: want a refusal", args, env)
			}
		}
		if read {
			t.Errorf("seeding in %q read DATABASE_URL: want a refusal first", env)
		}
	}
}

func TestSeedFlags(t *testing.T) {
	t.Parallel()
	getenv := func(k string) string { return map[string]string{"APP_ENV": "test"}[k] }
	for _, args := range [][]string{{"--missing", "--reset"}, {"--wipe"}, {"extra"}} {
		if err := runSeed(t.Context(), getenv, args); err == nil || !strings.Contains(err.Error(), "seed") {
			t.Errorf("seed %v: %v, want a usage error", args, err)
		}
	}
}

// Production's release migrates and never seeds: it never even asks where the app role's database is.
func TestReleaseInProductionOnlyMigrates(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skipped without a test database, as every test needing one is
	env := map[string]string{"APP_ENV": "production", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test", "COMING_SOON": "true", "DATABASE_OWNER_URL": databasetest.OwnerURL()}
	read := false
	err := release(t.Context(), func(k string) string {
		if k == "DATABASE_URL" {
			read = true
		}
		return env[k]
	})
	if err != nil || read {
		t.Errorf("releasing production: %v, DATABASE_URL read %v: want migrated alone", err, read)
	}
}

// The seeded accounts themselves, through the command: released (migrated, then what's missing seeded) twice, then
// reset, each is there with its workspaces, two of them, and nobody else's.
func TestSeedTheAccounts(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	env := map[string]string{"APP_ENV": "test", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL":     "https://mcp.example.test",
		"DATABASE_OWNER_URL": databasetest.OwnerURL(), "DATABASE_URL": databasetest.AppURL()}
	getenv := func(k string) string { return env[k] }
	for range 2 {
		if err := release(t.Context(), getenv); err != nil {
			t.Fatalf("releasing: %v", err)
		}
	}
	// The release publishes Harbinger's own apps, once however often it runs.
	var published int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.apps
		WHERE source = 'first_party' AND slug IN ('pipeline', 'contacts', 'crm-bundle')`).Scan(&published); err != nil ||
		published != 3 {
		t.Errorf("released Harbinger's apps: %d of 3 (%v)", published, err)
	}
	if err := runSeed(t.Context(), getenv, nil); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	workspaces := map[string]bool{}
	for _, a := range seed.Accounts {
		var exists bool
		if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM identity.emails
			WHERE user_id = $1 AND email = $2 AND is_primary)`, a.ID, a.Email).Scan(&exists); err != nil || !exists {
			t.Errorf("%s: seeded %v (%v)", a.Email, exists, err)
		}
		var held []string
		err := database.AsUser(t.Context(), pool, a.ID.UUID(), func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `SELECT w.slug || ':' || m.role FROM tenants.memberships m
				JOIN tenants.workspaces w ON w.id = m.tenant_id WHERE m.user_id = $1 ORDER BY 1`, a.ID)
			if err != nil {
				return err
			}
			held, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if err != nil || len(held) != len(a.Memberships) {
			t.Errorf("%s holds %v (%v), want %d workspaces", a.Email, held, err, len(a.Memberships))
		}
		for _, m := range a.Memberships {
			workspaces[m.Workspace.Slug] = true
			if !strings.Contains(strings.Join(held, " "), m.Workspace.Slug+":"+string(m.Role)) {
				t.Errorf("%s holds %v, want %s as %s", a.Email, held, m.Workspace.Slug, m.Role)
			}
		}
	}
	if len(workspaces) < 2 {
		t.Errorf("%d seeded workspaces, want two", len(workspaces))
	}
	// A workspace's verified domain is there, verified, and claimed: no other workspace can verify it.
	withDomains := map[seed.Workspace]bool{}
	for _, a := range seed.Accounts {
		for _, m := range a.Memberships {
			if m.Workspace.VerifiedDomain != "" {
				withDomains[m.Workspace] = true
			}
		}
	}
	for w := range withDomains {
		var verified, claimed bool
		err := database.InTenant(t.Context(), pool, w.ID.UUID(), func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT
				EXISTS (SELECT 1 FROM tenants.domains WHERE domain = $1 AND verified_at IS NOT NULL),
				EXISTS (SELECT 1 FROM tenants.claimed_domains WHERE domain = $1)`, w.VerifiedDomain).
				Scan(&verified, &claimed)
		})
		if err != nil || !verified || !claimed {
			t.Errorf("%s's %s: verified %v, claimed %v (%v)", w.Slug, w.VerifiedDomain, verified, claimed, err)
		}
	}
	// A workspace's operator grant is there, as billing's override would set it.
	for _, a := range seed.Accounts {
		for _, m := range a.Memberships {
			if m.Workspace.Complimentary == "" {
				continue
			}
			var grant *string
			err := database.InTenant(t.Context(), pool, m.Workspace.ID.UUID(), func(tx pgx.Tx) error {
				return tx.QueryRow(t.Context(), `SELECT complimentary FROM tenants.workspaces WHERE id = $1`,
					m.Workspace.ID).Scan(&grant)
			})
			if err != nil || grant == nil || *grant != string(m.Workspace.Complimentary) {
				t.Errorf("%s's grant: %v (%v), want %s", m.Workspace.Slug, grant, err, m.Workspace.Complimentary)
			}
		}
	}
	if len(withDomains) == 0 {
		t.Error("no seeded workspace has a verified domain: want Harbinger's, which publishes its apps")
	}
	// Each seeded app is there, its workspace's, with version 1 current; installed where it's seeded installed, and
	// asked for, pending, where it's seeded asked for.
	for _, app := range seed.Apps {
		var owner *uuid.UUID
		var current *uuid.UUID
		var visibility string
		if err := pool.QueryRow(t.Context(), `SELECT owner_id, current_version_id, visibility FROM apps.apps
			WHERE id = $1 AND slug = $2 AND status = 'active'`, app.ID, app.Slug).Scan(&owner, &current,
			&visibility); err != nil || owner == nil || *owner != app.Owner.ID.UUID() || current == nil ||
			*current != app.VersionID.UUID() || (visibility == "public") != app.Public {
			t.Errorf("%s: owner %v, current %v, %s (%v)", app.Slug, owner, current, visibility, err)
		}
		for _, i := range app.Installations {
			var installed bool
			err := database.InTenant(t.Context(), pool, i.Workspace.ID.UUID(), func(tx pgx.Tx) error {
				return tx.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM apps.installations WHERE id = $1
					AND app_id = $2 AND app_version_id = $3 AND status = 'active')`, i.ID, app.ID, app.VersionID).
					Scan(&installed)
			})
			if err != nil || !installed {
				t.Errorf("%s on %s: installed %v (%v)", app.Slug, i.Workspace.Slug, installed, err)
			}
		}
		for _, r := range app.Requests {
			var pending bool
			err := database.InTenant(t.Context(), pool, r.Workspace.ID.UUID(), func(tx pgx.Tx) error {
				return tx.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM apps.installation_requests
					WHERE id = $1 AND app_id = $2 AND requested_by = $3 AND status = 'pending')`, r.ID, app.ID,
					r.By.ID).Scan(&pending)
			})
			if err != nil || !pending {
				t.Errorf("%s asked for on %s: pending %v (%v)", app.Slug, r.Workspace.Slug, pending, err)
			}
		}
	}
	// Reporting has caught up with what was seeded: the demo's done jobs are counted, so its dashboards have numbers.
	var counted, applied int
	if err := database.InTenant(t.Context(), pool, seed.Demo.ID.UUID(), func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT
			(SELECT count(*) FROM reporting.visits WHERE status = 'completed' AND amount > 0),
			(SELECT count(*) FROM reporting.applications)`).Scan(&counted, &applied)
	}); err != nil || counted == 0 || applied == 0 {
		t.Errorf("reporting counts %d of the demo's done visits and %d applications (%v), want some", counted, applied,
			err)
	}
	// Each of Harbinger's own apps seed.Installs names is installed once on its workspace: the demo's Field service too.
	for _, in := range seed.Installs {
		var installed int
		err := database.InTenant(t.Context(), pool, in.Workspace.ID.UUID(), func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM apps.installations i JOIN apps.apps a ON a.id = i.app_id
				WHERE a.slug = $1 AND i.status = 'active'`, in.Slug).Scan(&installed)
		})
		if err != nil || installed != 1 {
			t.Errorf("%s on %s: %d installations (%v), want 1", in.Slug, in.Workspace.Slug, installed, err)
		}
	}
}

// SEED_WORKSPACE_OWNERS with an entry that isn't an address stops seeding and the release before either connects to
// anything, the error naming its position and never what it says.
func TestSeedRefusesABadOwner(t *testing.T) {
	t.Parallel()
	read := false
	env := map[string]string{"APP_ENV": "staging", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL":        "https://mcp.example.test",
		"SEED_WORKSPACE_OWNERS": "ada@example.test,not-an-address-at-all"}
	getenv := func(k string) string {
		if strings.HasPrefix(k, "DATABASE") {
			read = true
		}
		return env[k]
	}
	for name, err := range map[string]error{
		"seed":    runSeed(t.Context(), getenv, []string{"--missing"}),
		"release": release(t.Context(), getenv),
	} {
		if err == nil || !strings.Contains(err.Error(), "SEED_WORKSPACE_OWNERS's entry 2 ") ||
			strings.Contains(err.Error(), "not-an-address-at-all") || strings.Contains(err.Error(), "ada@") {
			t.Errorf("%s: %v, want the entry's position named, and no entry's value", name, err)
		}
	}
	if read {
		t.Error("read where the database is: want a refusal first")
	}
}

// Set in production, which is never seeded, SEED_WORKSPACE_OWNERS stops the API and the release from starting, the
// error never saying who it names.
func TestOwnersRefusedInProduction(t *testing.T) {
	t.Parallel()
	read := false
	env := map[string]string{"APP_ENV": "production", "PORT": "8080", "PUBLIC_URL": "https://api.example.test",
		"MCP_PUBLIC_URL": "https://mcp.example.test", "COMING_SOON": "true",
		"SEED_WORKSPACE_OWNERS": "ada@example.test"}
	getenv := func(k string) string {
		if strings.HasPrefix(k, "DATABASE") {
			read = true
		}
		return env[k]
	}
	for name, err := range map[string]error{
		"serve":   serve(t.Context(), getenv, nil, keepDefault),
		"release": release(t.Context(), getenv),
	} {
		if err == nil || !strings.Contains(err.Error(), "SEED_WORKSPACE_OWNERS is set in production") ||
			strings.Contains(err.Error(), "ada@") {
			t.Errorf("%s: %v, want refused, naming the setting and not its value", name, err)
		}
	}
	if read {
		t.Error("read where the database is: want a refusal first")
	}
}
