package databasetest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrInUse is Fresh's refusal while something is connected to the database: another run using it.
var ErrInUse = errors.New("the database is in use")

var databaseName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Fresh drops the database name, if it's there, and creates it again, empty, as compose/postgres/init.sql makes
// harbinger_test: owned by the owner role, the app role able to connect, nobody else. A run that needs the whole
// database to itself, such as the accessibility checks (web/a11y), whose seeded people are signed out by any other
// seeding, starts from one. It connects as the superuser (SuperuserURL), and refuses, with ErrInUse, while anything is
// connected to name, rather than pull it from under whoever is.
func Fresh(ctx context.Context, name string) error {
	if !databaseName.MatchString(name) {
		return fmt.Errorf("%q isn't a database name: lowercase letters, digits and underscores", name)
	}
	owner, app := role(OwnerURL()), role(AppURL())
	if owner == "" || app == "" {
		return errors.New("the owner's and the app's database URLs must each name a user")
	}
	conn, err := pgx.Connect(ctx, SuperuserURL())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	var connected int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = $1`, name).Scan(&connected); err != nil {
		return err
	}
	if connected > 0 {
		return fmt.Errorf("%s: %w", name, ErrInUse)
	}
	db := pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+db); err != nil {
		// Someone connected between the count and the drop, which then refuses (object_in_use): in use all the same.
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "55006" {
			return fmt.Errorf("%s: %w", name, ErrInUse)
		}
		return err
	}
	for _, stmt := range []string{
		"CREATE DATABASE " + db + " OWNER " + pgx.Identifier{owner}.Sanitize(),
		"REVOKE ALL ON DATABASE " + db + " FROM PUBLIC",
		"GRANT CONNECT ON DATABASE " + db + " TO " + pgx.Identifier{app}.Sanitize(),
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	// Nothing lives in public: each service has its own schema.
	inside, err := pgx.Connect(ctx, OnDatabase(SuperuserURL(), name))
	if err != nil {
		return err
	}
	defer func() { _ = inside.Close(ctx) }()
	_, err = inside.Exec(ctx, "REVOKE ALL ON SCHEMA public FROM PUBLIC")
	return err
}

// OnDatabase is the URL u, on the database name instead of its own.
func OnDatabase(u, name string) string {
	parsed, err := url.Parse(u)
	if err != nil {
		return u
	}
	parsed.Path = "/" + name
	return parsed.String()
}

// DatabaseName is the test database's name, as the app's URL gives it.
func DatabaseName() string {
	parsed, err := url.Parse(AppURL())
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(parsed.Path, "/")
}

// role is the user a database URL connects as, or "" when it names none.
func role(u string) string {
	parsed, err := url.Parse(u)
	if err != nil || parsed.User == nil {
		return ""
	}
	return parsed.User.Username()
}
