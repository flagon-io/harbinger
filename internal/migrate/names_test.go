package migrate_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// numbered is the last numbered migration of each folder that has them. Every migration since is named for the UTC
// time it was written (`make migration`), so two branches written side by side never take the same version. These
// numbers are applied in staging and production, so they stay; nothing new joins them.
var numbered = map[string]int64{
	"internal/events/migrations":      1,
	"internal/export/migrations":      1,
	"internal/jobs/migrations":        1,
	"internal/outbox/migrations":      1,
	"internal/ratelimit/migrations":   1,
	"internal/securitylog/migrations": 4,
	"services/ai/migrations":          3,
	"services/apps/migrations":        13,
	"services/billing/migrations":     3,
	"services/contacts/migrations":    2,
	"services/customers/migrations":   2,
	"services/example/migrations":     3,
	"services/exports/migrations":     2,
	"services/identity/migrations":    12,
	"services/sales/migrations":       2,
	"services/tenants/migrations":     20,
	"services/webhooks/migrations":    6,
}

// migrationName is a goose SQL migration's: its version, then its name.
var migrationName = regexp.MustCompile(`^(\d+)_[a-z0-9_]+\.sql$`)

// Every migration in the repository, the services' and the platform's: each new one is named
// YYYYMMDDHHMMSS_name.sql, the UTC time it was written, never the next number; and no folder has two of one version,
// which goose refuses at deploy.
func TestMigrationNames(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	var dirs []string
	for _, pattern := range []string{"services/*/migrations", "internal/*/migrations"} {
		found, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, found...)
	}
	if len(dirs) == 0 {
		t.Fatal("no migrations found")
	}
	for _, dir := range dirs {
		rel, _ := filepath.Rel(root, dir)
		rel = filepath.ToSlash(rel)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[int64]string{}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
				continue
			}
			if problem := checkMigrationName(rel, e.Name(), time.Now()); problem != "" {
				t.Errorf("%s/%s: %s", rel, e.Name(), problem)
				continue
			}
			version, _ := strconv.ParseInt(migrationName.FindStringSubmatch(e.Name())[1], 10, 64)
			if other, ok := seen[version]; ok {
				t.Errorf("%s: %s and %s have the same version: rename the newer with `make migration`", rel, other,
					e.Name())
			}
			seen[version] = e.Name()
		}
	}
}

// checkMigrationName says what's wrong with the migration file name in dir, or "" when nothing is.
func checkMigrationName(dir, name string, now time.Time) string {
	m := migrationName.FindStringSubmatch(name)
	if m == nil {
		return "name it YYYYMMDDHHMMSS_name.sql, in lowercase letters, digits and underscores (`make migration`)"
	}
	if len(m[1]) == len("20060102150405") {
		at, err := time.Parse("20060102150405", m[1])
		switch {
		case err != nil:
			return "its version isn't a time (YYYYMMDDHHMMSS, UTC)"
		case at.After(now.UTC().Add(24 * time.Hour)):
			return "its version is a time still to come: use the UTC time it was written (`make migration`)"
		}
		return ""
	}
	version, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || version > numbered[dir] {
		return "a new migration is named for the UTC time it was written, never the next number: " +
			"YYYYMMDDHHMMSS_name.sql (`make migration`)"
	}
	return ""
}

func TestCheckMigrationName(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		dir, name string
		ok        bool
	}{
		{"services/tenants/migrations", "00001_workspaces.sql", true},
		{"services/tenants/migrations", "00020_team_versions.sql", true},
		{"services/tenants/migrations", "00021_next.sql", false},
		{"services/newservice/migrations", "00001_first.sql", false},
		{"services/newservice/migrations", "20261210115900_first.sql", true},
		{"services/tenants/migrations", "20261210115900_things.sql", true},
		{"services/tenants/migrations", "20261340115900_things.sql", false}, // no 13th month
		{"services/tenants/migrations", "20261212000000_things.sql", false}, // two days ahead
		{"services/tenants/migrations", "20261210115900_Things.sql", false},
		{"services/tenants/migrations", "things.sql", false},
	}
	for _, c := range cases {
		if got := checkMigrationName(c.dir, c.name, now); (got == "") != c.ok {
			t.Errorf("%s/%s: %q, want ok: %v", c.dir, c.name, got, c.ok)
		}
	}
}
