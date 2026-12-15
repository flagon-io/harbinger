// Package migrate applies each service's migrations: what `harbinger migrate` runs, as Fly's release command,
// before a deploy's new code starts.
//
// Every service owns its migrations and its schema. Its migrations are goose SQL files embedded in its package, they
// create and change only its schema, and they're recorded in its own version table (<schema>.goose_db_version), so
// no service's history ever mixes with another's. A migration is named for the UTC time it was written
// (YYYYMMDDHHMMSS_name.sql, `make migration`), so two branches written side by side never take the same version; the
// first ones, numbered 00001 and up, keep their numbers, which every timestamp follows. They run as the owner role, which owns the schemas and tables; the
// API itself connects as the app role, which can only read and write rows, under row-level security.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	hdb "github.com/flagon-io/harbinger/internal/database"
)

// AppRole is the role the API connects as, given rights to each service's tables as they're created: rows only, never
// the tables themselves. Locally compose.yml creates it; on Fly it's the Managed Postgres Writer user of this name.
const AppRole = "harbinger_app"

// LockTimeout is how long a migration waits for a lock before failing: a migration stuck behind a long transaction
// would otherwise queue every query on that table behind itself. It fails fast instead, to be run again.
const LockTimeout = 5 * time.Second

// ConnectWaits are the pauses between attempts to connect, about 15 seconds in all: a release command that meets a
// moment's network trouble on its way to Postgres tries again rather than failing the deploy. Only connecting is
// tried again, before anything has run, and never an answer from Postgres itself, such as a wrong password.
var ConnectWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}

// connect connects with dial, trying again after each of waits while the failure is the connection's rather than
// Postgres's answer.
func connect(ctx context.Context, log *slog.Logger, cfg *pgx.ConnConfig,
	dial func(context.Context, *pgx.ConnConfig) (*pgx.Conn, error), waits []time.Duration,
) (*pgx.Conn, error) {
	for attempt := 0; ; attempt++ {
		conn, err := dial(ctx, cfg)
		if err == nil {
			return conn, nil
		}
		var answer *pgconn.PgError
		if errors.As(err, &answer) || attempt >= len(waits) || ctx.Err() != nil {
			return nil, err
		}
		log.WarnContext(ctx, "connecting to the database failed, trying again",
			"attempt", attempt+1, "wait", waits[attempt].String(), "error", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(waits[attempt]):
		}
	}
}

// Source is one service's migrations, or a platform component's in a service's schema.
type Source struct {
	Schema string // the service's schema, named after it
	FS     fs.FS  // its migrations, goose SQL files at the root
	// Component names a platform package's tables that each service keeps in its own schema (internal/jobs' queue),
	// empty for the service's own migrations. A component's migrations name their tables unqualified: they run with
	// the schema as the search path, and are recorded apart (<schema>.goose_<component>_version), so the same files
	// make the same tables in every schema that has them, each with its own history.
	Component string
}

// table is where the source's history is kept.
func (s Source) table() string {
	if s.Component == "" {
		return s.Schema + ".goose_db_version"
	}
	return s.Schema + ".goose_" + s.Component + "_version"
}

// Up applies every source's pending migrations, in order, as the owner role at ownerURL. It then refuses to report
// success while any tenant-owned table in those schemas lacks forced row-level security.
func Up(ctx context.Context, log *slog.Logger, ownerURL string, sources []Source) error {
	cfg, err := pgx.ParseConfig(ownerURL)
	if err != nil {
		return errors.New("the database owner URL doesn't parse")
	}
	cfg.RuntimeParams["lock_timeout"] = fmt.Sprint(LockTimeout.Milliseconds())
	// One migrate at a time, whoever runs it: two deploys' release commands, or test packages migrating side by side.
	// The lock is the session's, released when conn closes, however Up returns.
	conn, err := connect(ctx, log, cfg, pgx.ConnectConfig, ConnectWaits)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('harbinger migrate'))`); err != nil {
		return err
	}

	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()
	schemas := make([]string, 0, len(sources))
	for _, src := range sources {
		on := db
		if src.Component != "" {
			// A component's unqualified names are the schema's: its own connections, with the schema as their path.
			c := cfg.Copy()
			c.RuntimeParams["search_path"] = src.Schema
			on = stdlib.OpenDB(*c)
		}
		err := up(ctx, log, on, src)
		if on != db {
			_ = on.Close()
		}
		if err != nil {
			if src.Component != "" {
				return fmt.Errorf("%s's %s: %w", src.Schema, src.Component, err)
			}
			return fmt.Errorf("%s: %w", src.Schema, err)
		}
		if !slices.Contains(schemas, src.Schema) {
			schemas = append(schemas, src.Schema)
		}
	}

	open, err := hdb.UnprotectedTables(ctx, conn, schemas)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return fmt.Errorf("tenant-owned tables without forced row-level security and a policy: %s",
			strings.Join(open, ", "))
	}
	// A protected object's table reaches its records by reach, or it isn't protected.
	exposed, err := hdb.UnprotectedRecords(ctx, conn, schemas)
	if err != nil {
		return err
	}
	if len(exposed) > 0 {
		return fmt.Errorf("tables with the record level without its policies (protect_records): %s",
			strings.Join(exposed, ", "))
	}
	// Only the platform's tables may let a service's worker across workspaces (database.AsWorker), and only its own.
	misplaced, err := hdb.MisplacedWorkerPolicies(ctx, conn, schemas)
	if err != nil {
		return err
	}
	if len(misplaced) > 0 {
		return fmt.Errorf("policies naming app.worker outside the platform's tables (database.WorkerTables), or "+
			"another schema's worker: %s", strings.Join(misplaced, ", "))
	}
	return nil
}

func up(ctx context.Context, log *slog.Logger, db *sql.DB, src Source) error {
	// The schema, and the app role's rights in it: to use it, and to read and write the rows of every table the owner
	// creates there from now on.
	//
	// Where the role already has them, they're not granted: on Fly, the app role is a Managed Postgres Writer, whose
	// rights come from Postgres's predefined pg_read_all_data and pg_write_all_data (rows in every table, under
	// row-level security all the same), and which Managed Postgres doesn't let anyone else grant to.
	schema := pgx.Identifier{src.Schema}.Sanitize()
	role := pgx.Identifier{AppRole}.Sanitize()
	if _, err := db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+schema); err != nil {
		return err
	}
	var usage, rows bool
	err := db.QueryRowContext(ctx, `
		SELECT has_schema_privilege($1, $2, 'USAGE'),
		       pg_has_role($1, 'pg_read_all_data', 'MEMBER') AND pg_has_role($1, 'pg_write_all_data', 'MEMBER')`,
		AppRole, src.Schema).Scan(&usage, &rows)
	if err != nil {
		return fmt.Errorf("checking %s's rights: %w", AppRole, err)
	}
	var grants []string
	if !usage {
		grants = append(grants, "GRANT USAGE ON SCHEMA "+schema+" TO "+role)
	}
	if !rows {
		grants = append(grants, "ALTER DEFAULT PRIVILEGES IN SCHEMA "+schema+
			" GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO "+role)
	}
	for _, stmt := range grants {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("giving %s its rights in %s: %w", AppRole, src.Schema, err)
		}
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	// A migration's version is the UTC time it was written (YYYYMMDDHHMMSS), so one written earlier can land after a
	// later one is applied: it's applied all the same, rather than refused as missing. Each is written to run beside
	// the code before it either way (expand, then contract), so the order two branches land in doesn't matter.
	p, err := goose.NewProvider(goose.DialectPostgres, db, src.FS,
		goose.WithTableName(src.table()), goose.WithAllowOutofOrder(true),
		goose.WithSessionLocker(locker), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}
	results, err := p.Up(ctx)
	for _, r := range results {
		log.InfoContext(ctx, "migrated", "schema", src.Schema, "component", src.Component, "migration", r.Source.Path,
			"duration_ms", r.Duration.Milliseconds())
	}
	return err
}
