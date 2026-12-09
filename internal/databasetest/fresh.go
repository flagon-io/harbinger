package databasetest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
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
	clients, pooled, err := pooler(ctx, name)
	if err != nil {
		return err
	}
	var connected int
	err = conn.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND NOT pid = ANY($2)`,
		name, pooled).Scan(&connected)
	if err != nil {
		return err
	}
	if clients > 0 || connected > 0 {
		return fmt.Errorf("%s: %w", name, ErrInUse)
	}
	// Nobody is connected through the pooler: the server connections it keeps open there are idle, and go.
	if _, err := conn.Exec(ctx, `SELECT pg_terminate_backend(pid, 5000) FROM pg_stat_activity
		WHERE datname = $1 AND pid = ANY($2)`, name, pooled); err != nil {
		return err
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

// pooler asks the connection pooler the app's URL goes through (compose.yml's PgBouncer), on its own console, how
// many clients are connected to the database name, and which Postgres backends it keeps open there for them. Postgres
// alone can't tell: the pooler's server connections stay open, idle, after its clients leave, and stay idle between a
// connected client's transactions. Straight to Postgres, which has no database called pgbouncer, there's no pooler:
// no clients and no backends of its own.
func pooler(ctx context.Context, name string) (clients int, backends []int32, err error) {
	cfg, err := pgx.ParseConfig(OnDatabase(AppURL(), "pgbouncer"))
	if err != nil {
		return 0, nil, errors.New("the app's database URL doesn't parse")
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol // all its console speaks
	console, err := pgx.ConnectConfig(ctx, cfg)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "3D000" { // invalid_catalog_name
		return 0, []int32{}, nil
	}
	if err != nil {
		return 0, nil, fmt.Errorf("the pooler's console: %w", err)
	}
	defer func() { _ = console.Close(ctx) }()
	backends = []int32{}
	for _, show := range []string{"CLIENTS", "SERVERS"} {
		rows, err := console.Query(ctx, "SHOW "+show)
		if err != nil {
			return 0, nil, fmt.Errorf("the pooler's SHOW %s: %w", show, err)
		}
		fields := rows.FieldDescriptions()
		for rows.Next() {
			values, err := rows.Values()
			if err != nil {
				rows.Close()
				return 0, nil, err
			}
			row := map[string]string{}
			for i, f := range fields {
				row[f.Name] = fmt.Sprint(values[i])
			}
			if row["database"] != name {
				continue
			}
			if show == "CLIENTS" {
				clients++
			} else if pid, err := strconv.ParseInt(row["remote_pid"], 10, 32); err == nil {
				backends = append(backends, int32(pid))
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, nil, err
		}
	}
	return clients, backends, nil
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
