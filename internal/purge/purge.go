// Package purge empties a deleted workspace out of every service: each service follows tenants' workspace.deleted, in
// its own schema, and a job there deletes the workspace's rows from every tenant-owned table of the schema, a page at a
// time, then tells tenants it's done (docs/engineering/events.md#what-changes-where).
//
// The platform runs it for every service with a schema, as it runs migrations: what's purged is found from the
// schema itself (every table with a tenant_id), so a service's new table is purged without anyone remembering to,
// and a test of the whole platform proves no table keeps a deleted workspace's rows. The log of events is left to its
// retention, and the security log, the platform's own, outlives the workspace.
package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
)

const (
	// Kind is the purge's job, in each service's queue.
	Kind = "platform.purge_workspace"
	// Page is how many rows of a table one transaction deletes.
	Page = 1000
	// subscription is each service's subscription to workspace.deleted.
	subscription = "platform.workspace_purges"
)

// kept are the tables with a tenant_id the purge leaves: the log of events, emptied by its retention, and its
// partitions.
var kept = []string{"events"}

// Confirm tells tenants a service has purged a deleted workspace: tenantsclient's ConfirmPurge, by the service's name.
type Confirm func(ctx context.Context, workspace uuid.UUID, service string) error

// Purger purges deleted workspaces from one service's schema.
type Purger struct {
	pool    *pgxpool.Pool
	schema  string
	source  events.Source
	deleted events.Declaration
	confirm Confirm
	queue   *jobs.Queue
	log     *slog.Logger
	page    int
	pacer   *jobs.Pacer
}

// New returns the purger of schema, a service's, through pool: following source (tenants' log) for deleted (its
// workspace.deleted), and confirming each purge.
func New(pool *pgxpool.Pool, schema string, source events.Source, deleted events.Declaration, confirm Confirm) *Purger {
	return &Purger{pool: pool, schema: schema, source: source, deleted: deleted, confirm: confirm,
		queue: jobs.NewQueue(schema), log: slog.Default(), page: Page, pacer: jobs.NewPacer(pool)}
}

// WithPage returns the purger deleting n rows a transaction: for tests.
func (p *Purger) WithPage(n int) *Purger {
	p.page = n
	return p
}

// WithPacer returns the purger waiting on pacer before each job (nil: never): for tests, whose one shared pool is
// always busy enough that background work would wait.
func (p *Purger) WithPacer(pacer *jobs.Pacer) *Purger {
	p.pacer = pacer
	return p
}

// Components are the platform tables the purge needs in a service's schema beside those it already has: its job
// queue, and a follower's cursors. has are the service's own components.
func Components(schema string, has []migrate.Source) []migrate.Source {
	var out []migrate.Source
	for _, c := range []migrate.Source{jobs.Migrations(schema), events.FollowerMigrations(schema)} {
		if !slices.ContainsFunc(has, func(h migrate.Source) bool { return h.Component == c.Component }) {
			out = append(out, c)
		}
	}
	return out
}

// Run follows workspace.deleted and runs the purges it enqueues, until ctx ends.
func (p *Purger) Run(ctx context.Context) error {
	f := events.NewFollower(p.pool, p.schema, p.Subscription())
	r := jobs.NewRunner(p.queue, p.pool, p.pacer, p.log)
	r.Register(p.Kind())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = f.Run(ctx)
	}()
	err := r.Run(ctx)
	<-done
	return err
}

// Subscription is the service's subscription to workspace.deleted: each enqueues the workspace's purge, once.
func (p *Purger) Subscription() events.Subscription {
	return events.Subscription{Name: subscription, Source: p.source, Types: []events.Declaration{p.deleted},
		Handle: func(ctx context.Context, tx pgx.Tx, e events.Event) error {
			if e.Workspace == uuid.Nil() {
				return events.Permanent(errors.New("purge: a workspace's deletion with no workspace"))
			}
			_, err := p.queue.Enqueue(ctx, tx, Kind, job{Workspace: e.Workspace}, jobs.Key(e.Workspace.String()))
			return err
		}}
}

type job struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// Kind is the purge's job: the workspace's rows deleted, then confirmed.
func (p *Purger) Kind() jobs.Kind {
	return jobs.Kind{Name: Kind, Lease: time.Minute, Backoff: 10 * time.Second, MaxBackoff: 10 * time.Minute,
		Handler: func(ctx context.Context, j jobs.Job) error {
			var in job
			if err := j.Decode(&in); err != nil || in.Workspace == uuid.Nil() {
				return jobs.ErrStop // not a payload this kind ever wrote
			}
			if err := p.Purge(ctx, in.Workspace); err != nil {
				return err
			}
			return p.confirm(ctx, in.Workspace, p.schema)
		}}
}

// Purge deletes every row of workspace from the schema's tenant-owned tables, a page at a time, each page its own
// transaction in the workspace, so its tables' own policies decide what it may delete, paced to the database. A table
// whose rows another's still reference is tried again after that one: it ends when a round deletes nothing, or fails
// when what's left can't be deleted.
func (p *Purger) Purge(ctx context.Context, workspace uuid.UUID) error {
	tables, err := p.Tables(ctx)
	if err != nil {
		return err
	}
	for {
		deleted, blocked := int64(0), map[string]error{}
		for _, table := range tables {
			for {
				n, err := p.page1(ctx, workspace, table)
				if err != nil {
					blocked[table] = err
					break
				}
				deleted += n
				if n < int64(p.page) {
					break
				}
				if err := jobs.Pace(ctx); err != nil {
					return err
				}
			}
		}
		switch {
		case len(blocked) == 0 && deleted == 0:
			return nil
		case len(blocked) > 0 && deleted == 0:
			var errs []error
			for table, err := range blocked {
				errs = append(errs, fmt.Errorf("purge: %s.%s: %w", p.schema, table, err))
			}
			return errors.Join(errs...)
		}
	}
}

// page1 deletes a page of workspace's rows from table.
func (p *Purger) page1(ctx context.Context, workspace uuid.UUID, table string) (int64, error) {
	name := pgx.Identifier{p.schema, table}.Sanitize()
	var n int64
	// A deleted workspace's rows are every one's, past the record level: the system purges them, not a person.
	err := database.InTenant(access.AsSystem(ctx), p.pool, workspace, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM `+name+` WHERE ctid = ANY(ARRAY(
			SELECT ctid FROM `+name+` WHERE tenant_id = $1 LIMIT $2))`, workspace, p.page)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// Tables are the schema's tenant-owned tables: every one with a tenant_id, a partitioned one as itself, but the log.
func (p *Purger) Tables(ctx context.Context) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT c.relname FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		ORDER BY c.relname`, p.schema)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(n string) bool { return slices.Contains(kept, n) }), nil
}
