// Package database opens the API's connection to Postgres and runs work as a tenant.
//
// Tenant isolation is Postgres's job, not the code's: every tenant-owned table has row-level security enabled and
// forced, with a policy matching its tenant_id to the transaction's app.tenant_id. The API connects as an app role
// that is neither superuser nor BYPASSRLS, so a query that forgets its tenant errors, reading and writing nothing: it
// fails closed. InTenant is the only way work gets a tenant.
package database

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
)

// The API reaches Postgres through a connection pooler in transaction mode (PgBouncer, docs/engineering/deployment.md):
// each transaction, or each statement outside one, may run on a different server connection, shared with other
// clients. So nothing here relies on a session: settings a request needs are the transaction's (InTenant, AsUser),
// the timeouts are the role's (ensureRoleSettings), and no statement is prepared by name (ExecMode).

// ExecMode is how the API's queries are sent: each as an unnamed statement, its description (parameter and result
// types) cached on the client after the first time, so it takes one round trip, as pgx's default does. pgx's default
// prepares named statements on the server connection, which a pooler in transaction mode may not hand back for the
// next query ("prepared statement does not exist"). Unnamed statements need nothing from the pooler (PgBouncer's
// max_prepared_statements may be off), and Postgres still says each parameter's type, unlike sending every value as
// text (QueryExecModeExec). A cached description goes stale only if a column's type changes under it, which
// expand-then-contract migrations never do to running code; pgx drops it on the first error all the same.
const ExecMode = pgx.QueryExecModeCacheDescribe

// StatementTimeout bounds every query the API runs, so one tenant's slow query can't hold a connection everyone
// shares.
const StatementTimeout = 5 * time.Second

// IdleInTransactionTimeout ends a session whose transaction sits idle that long, so one that began and wandered off
// (a handler stuck on a slow call mid-transaction) can't hold its locks and block vacuum indefinitely. The API's
// transactions run their queries back to back: anything idle this long is stuck.
const IdleInTransactionTimeout = 15 * time.Second

// WarmConns is how many connections a serving pool (OpenWarm) keeps open however quiet it gets. Opening one costs a
// TLS handshake, SCRAM authentication and a new Postgres backend, on small shared CPUs at both ends: on staging it's
// what turned a 30ms request into a 190ms one. Three is what one page of www asks the API for at once (the user, their
// workspaces, and the page's own), each request holding one connection at a time. Holding a connection also keeps a
// Developer-plan Managed Postgres cluster awake: it pauses after 15 minutes with none, and the next connection waits
// 15 to 25 seconds for it to wake. Three of the plan's 20 connections, well within budget
// (docs/engineering/deployment.md).
const WarmConns = 3

// SpareConns is how many idle connections a serving pool tops itself up to at each health check, on top of WarmConns'
// floor: while the warm ones are busy, the next request still finds one open. The pool never passes its maximum.
const SpareConns = 1

// ConnLifetime is how long a connection lives before it's closed and replaced, so a server-side change (a failover, a
// new setting) reaches every connection within the hour. ConnLifetimeJitter spreads the closings over a further ten
// minutes, so the warm connections opened together at startup don't all close, and leave the pool cold, at once.
const (
	ConnLifetime       = time.Hour
	ConnLifetimeJitter = 10 * time.Minute
)

// HealthCheckPeriod is how often a pool closes connections past their lifetime and opens what's missing below
// WarmConns and SpareConns. A connection that breaks is replaced sooner: the pool checks half a second after.
const HealthCheckPeriod = 30 * time.Second

// CancelGrace is how long a query whose context ends has to stop, once Postgres is asked to cancel it, before its
// connection is dropped. pgx's default drops the connection at once, which leaves the query running on the server
// (holding its locks, up to StatementTimeout) and the pool a connection short: on staging, one caller's timeout became
// a burst of requests each waiting for a new connection. Cancelling keeps the connection; it's dropped only when the
// server doesn't answer the cancel in time.
const CancelGrace = 500 * time.Millisecond

// useJSONv2 has m read and write json and jsonb with encoding/json/v2, as the rest of the API does: a value passed
// for a jsonb column, or scanned from one, encodes the same as it would in a response.
func useJSONv2(m *pgtype.Map) {
	marshal := func(v any) ([]byte, error) { return json.Marshal(v) }
	unmarshal := func(data []byte, v any) error { return json.Unmarshal(data, v) }
	m.RegisterType(&pgtype.Type{Name: "json", OID: pgtype.JSONOID,
		Codec: &pgtype.JSONCodec{Marshal: marshal, Unmarshal: unmarshal}})
	m.RegisterType(&pgtype.Type{Name: "jsonb", OID: pgtype.JSONBOID,
		Codec: &pgtype.JSONBCodec{Marshal: marshal, Unmarshal: unmarshal}})
}

// Open connects to url as the app role and checks that it is one: a superuser or BYPASSRLS role would see every
// tenant's rows, so Open refuses it. Its pool keeps no connection open while idle: it's for a command that does its
// work and exits. A server uses OpenWarm.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return open(ctx, url, false)
}

// OpenWarm is Open for a server: its pool keeps WarmConns open while idle, opened in the background from the start,
// and SpareConns idle beside whatever is in use, so a request after a quiet spell never waits for a connection to open.
func OpenWarm(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return open(ctx, url, true)
}

func open(ctx context.Context, url string, warm bool) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx's message can quote the URL, password and all: say only that it didn't parse.
		return nil, errors.New("the database URL doesn't parse")
	}
	// Nothing but the user and database at startup: a pooler refuses a startup parameter it doesn't know (PgBouncer
	// says "unsupported startup parameter"), and one it passed on would set only the server connection it opened,
	// not the ones the pool shares later. The timeouts are the role's instead (ensureRoleSettings).
	cfg.ConnConfig.DefaultQueryExecMode = ExecMode
	cfg.ConnConfig.BuildContextWatcherHandler = func(conn *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: conn, DeadlineDelay: CancelGrace}
	}
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		useJSONv2(conn.TypeMap())
		return nil
	}
	cfg.MaxConnLifetime = ConnLifetime
	cfg.MaxConnLifetimeJitter = ConnLifetimeJitter
	cfg.HealthCheckPeriod = HealthCheckPeriod
	if warm {
		cfg.MinConns = min(WarmConns, cfg.MaxConns)
		cfg.MinIdleConns = min(SpareConns, cfg.MaxConns)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var super, bypass bool
	err = pool.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).
		Scan(&super, &bypass)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("checking the database role: %w", err)
	}
	if super || bypass {
		pool.Close()
		return nil, errors.New("the database role bypasses row-level security: connect as the app role")
	}
	changed, err := ensureRoleSettings(ctx, pool)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("setting the database role's timeouts: %w", err)
	}
	if changed {
		// The connections already open began before the role had them: open them again.
		pool.Reset()
	}
	return pool, nil
}

// roleSettings are the settings every session of the app role starts with, whichever server connection a pooler
// hands it: Postgres applies a role's defaults as each connection opens (ALTER ROLE ... SET). A role may set its own,
// so the app role needs no other's help, and they're in place before any of its connections is used.
func roleSettings() []string {
	return []string{
		fmt.Sprintf("statement_timeout=%d", StatementTimeout.Milliseconds()),
		fmt.Sprintf("idle_in_transaction_session_timeout=%d", IdleInTransactionTimeout.Milliseconds()),
	}
}

// ensureRoleSettings gives the connected role roleSettings, unless it has them already, and says whether it changed
// them. Every API Machine runs it as it starts, so an advisory lock (the transaction's, released with it) keeps two
// from changing the role at once.
func ensureRoleSettings(ctx context.Context, pool *pgxpool.Pool) (changed bool, err error) {
	want := roleSettings()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('harbinger role settings'))`); err != nil {
			return err
		}
		var has bool
		err := tx.QueryRow(ctx, `
			SELECT coalesce((SELECT setconfig FROM pg_db_role_setting s JOIN pg_roles r ON r.oid = s.setrole
			                 WHERE r.rolname = current_user AND s.setdatabase = 0), '{}') @> $1::text[]`,
			want).Scan(&has)
		if err != nil || has {
			return err
		}
		for _, setting := range want {
			name, value, _ := strings.Cut(setting, "=")
			// Both are ours, not input: a name and a number of milliseconds.
			if _, err := tx.Exec(ctx, "ALTER ROLE CURRENT_USER SET "+name+" = "+value); err != nil {
				return err
			}
		}
		changed = true
		return nil
	})
	return changed, err
}

// InTenant runs fn in a transaction acting for tenant: app.tenant_id is set for that transaction only (SET LOCAL,
// never SET, which would stay on the pooled connection for whoever uses it next). fn's error rolls it back; once it
// commits, the hooks fn added run (OnCommit).
//
// In the same statement it sets what the record level reads (access.SettingsFrom): the request's member, the teams
// whose records they reach, and per action the protected objects at each reach; or the system's, for work run
// access.AsSystem. Without either, app.reach is empty, and a table with the record level refuses the query.
func InTenant(ctx context.Context, db Beginner, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	if tenant == uuid.Nil() {
		return errors.New("no tenant")
	}
	s, _ := access.SettingsFrom(ctx)
	return inTx(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.member_id', $2, true),
			set_config('app.team_ids', $3, true), set_config('app.reach', $4, true)`,
			tenant.String(), s.Member, s.Teams, s.Reach)
		return err
	}, fn)
}

// AsUser runs fn in a transaction acting for user, across tenants: app.user_id is set for that transaction only. It's
// for what a person owns across workspaces, such as their own memberships, which a table's policy lets them see by
// user_id; it sets no tenant, so every tenant-owned row is still out of reach unless a policy names the user.
func AsUser(ctx context.Context, db Beginner, user uuid.UUID, fn func(pgx.Tx) error) error {
	if user == uuid.Nil() {
		return errors.New("no user")
	}
	return inTx(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, user.String())
		return err
	}, fn)
}

// Beginner starts transactions: a pool or one of its connections.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Querier runs queries: a pool, a connection or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// recordPolicies are the policies internal/recordaccess' protect_records makes on a table: one restrictive policy for
// each command.
var recordPolicies = []string{"record_read", "record_insert", "record_edit", "record_delete"}

// UnprotectedRecords names each protected object's table (access.ProtectedObjects) in schemas that lacks any of the
// record level's restrictive policies, or isn't there: harbinger migrate refuses to finish while there's one, as it
// does for a tenant-owned table without row-level security.
func UnprotectedRecords(ctx context.Context, q Querier, schemas []string) ([]string, error) {
	var out []string
	for _, p := range access.ProtectedObjects() {
		schema, table, _ := strings.Cut(p.Table, ".")
		if !slices.Contains(schemas, schema) {
			continue
		}
		rows, err := q.Query(ctx, `
			SELECT policyname FROM pg_policies
			WHERE schemaname = $1 AND tablename = $2 AND permissive = 'RESTRICTIVE' AND policyname = ANY ($3)`,
			schema, table, recordPolicies)
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		var missing []string
		for _, name := range recordPolicies {
			if !slices.Contains(found, name) {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			out = append(out, fmt.Sprintf("%s (%s): no %s", p.Table, p.Object, strings.Join(missing, ", ")))
		}
	}
	return out, nil
}

// UnprotectedTables lists the tables in schemas that have a tenant_id column but aren't isolated: row-level security
// not enabled, not forced, or no policy. Any one is a leak between tenants waiting to happen; migrate refuses to finish
// while there is one.
func UnprotectedTables(ctx context.Context, q Querier, schemas []string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT format('%I.%I', n.nspname, c.relname)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p')
		  AND n.nspname = ANY($1)
		  AND EXISTS (SELECT 1 FROM pg_attribute a
		              WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped)
		  AND NOT (c.relrowsecurity AND c.relforcerowsecurity
		           AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid))
		ORDER BY 1`, schemas)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// WorkerTables are the platform's tables a service keeps in its own schema whose policies may let the service's worker
// (AsWorker) across workspaces, by name, and the partitions of those that are partitioned: the outbox, the event
// outbox, the event log and the parked events. Each one's policy is the same template, named platform:
//
//	CREATE POLICY platform ON <schema>.<table>
//	  USING (CASE
//	    WHEN current_setting('app.worker', true) = '<schema>' THEN true
//	    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
//	    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
//	  END)
//	  WITH CHECK (<the same>);
//
// so the service's worker reads and writes every row, a transaction in a workspace only that workspace's, and one in
// none only the rows that belong to none. A component's migrations, which run in each schema that keeps them, make it
// with the schema's own name (current_schema(), as they run).
var WorkerTables = []string{"outbox", "event_outbox", "events", "event_dead_letters"}

// MisplacedWorkerPolicies lists the policies in schemas that name app.worker on a table that isn't one of
// WorkerTables (or a partition of one), or that let in another schema's worker than their own: either would open a
// table to a worker across workspaces that mustn't be. migrate refuses to finish while there is one.
func MisplacedWorkerPolicies(ctx context.Context, q Querier, schemas []string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT format('%I on %I.%I', p.polname, n.nspname, c.relname), n.nspname, c.relname,
		       coalesce(parent.relname, ''),
		       coalesce(pg_get_expr(p.polqual, p.polrelid), '') || ' ' ||
		       coalesce(pg_get_expr(p.polwithcheck, p.polrelid), '')
		FROM pg_policy p
		JOIN pg_class c ON c.oid = p.polrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_inherits i ON i.inhrelid = c.oid
		LEFT JOIN pg_class parent ON parent.oid = i.inhparent
		WHERE n.nspname = ANY($1)
		ORDER BY 1`, schemas)
	if err != nil {
		return nil, err
	}
	type policy struct{ name, schema, table, parent, expr string }
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (policy, error) {
		var p policy
		err := row.Scan(&p.name, &p.schema, &p.table, &p.parent, &p.expr)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range all {
		if !strings.Contains(p.expr, "app.worker") {
			continue
		}
		platform := slices.Contains(WorkerTables, p.table) || slices.Contains(WorkerTables, p.parent)
		// Whatever app.worker is compared to must be the table's own schema, and it must be compared to something.
		literals := workerLiteral.FindAllStringSubmatch(p.expr, -1)
		own := len(literals) > 0
		for _, m := range literals {
			own = own && m[1] == p.schema
		}
		if !platform || !own {
			out = append(out, p.name)
		}
	}
	return out, nil
}

// workerLiteral finds what app.worker is compared to, as Postgres prints a policy back.
var workerLiteral = regexp.MustCompile(`current_setting\('app\.worker'::text, true\) = '([^']*)'::text`)
