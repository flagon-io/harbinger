package migrate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// No migration grants, revokes or changes a role. On Fly the app role is a Managed Postgres Writer, which Managed
// Postgres lets no one grant to or change, so such a migration passes here and fails the deploy's release command.
// Up gives the app role what it needs where it lacks it; anything more goes through a function its owner runs
// (SECURITY DEFINER), as internal/events' empty_event_partition does.
func TestMigrationsLeaveRolesAlone(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	var files []string
	for _, pattern := range []string{"services/*/migrations/*.sql", "internal/*/migrations/*.sql"} {
		found, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, file := range files {
		b, err := os.ReadFile(file) //nolint:gosec // a migration of this repository, found by the glob above
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, file)
		for i, line := range strings.Split(string(b), "\n") {
			if code, _, _ := strings.Cut(line, "--"); rolesStatement.MatchString(code) {
				t.Errorf("%s:%d changes a role's privileges, which Managed Postgres refuses: %s",
					filepath.ToSlash(rel), i+1, strings.TrimSpace(line))
			}
		}
	}
}

// rolesStatement is a statement granting or revoking privileges, or making or changing a role.
var rolesStatement = regexp.MustCompile(`(?i)\b(GRANT|REVOKE|(CREATE|ALTER|DROP)\s+(ROLE|USER)|ALTER\s+DEFAULT\s+PRIVILEGES)\b`)

func TestRolesStatement(t *testing.T) {
	t.Parallel()
	for stmt, want := range map[string]bool{
		"GRANT TRUNCATE ON events_00 TO harbinger_app":                      true,
		"EXECUTE format('GRANT TRUNCATE ON %I.%I TO harbinger_app', s, p);": true,
		"alter role harbinger_app set search_path = x":                      true,
		"ALTER DEFAULT PRIVILEGES IN SCHEMA s GRANT SELECT ON TABLES TO r":  true,
		"REVOKE ALL ON t FROM PUBLIC":                                       true,
		"CREATE TABLE grants (id uuid PRIMARY KEY)":                         false,
		"ALTER TABLE t ENABLE ROW LEVEL SECURITY":                           false,
	} {
		if got := rolesStatement.MatchString(stmt); got != want {
			t.Errorf("%q: %v, want %v", stmt, got, want)
		}
	}
}
