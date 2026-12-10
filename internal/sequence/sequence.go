// Package sequence takes records' numbers (PRJ-2027-00042, docs/engineering/objects-and-fields.md#numbering): a
// counter per series, kept in each service's own schema as a platform component, so a number is taken in the same
// database, and when it must be gapless, in the same transaction, as its record.
//
// A gapless series takes its number in the record's own transaction (Next on the record's tx): the counter's row
// lock is held until it commits, so a rollback gives the number back with everything else, and every insert of the
// series waits on the one before. Any other takes it in a short transaction of its own before the record's
// (Next on a transaction of its own), so inserts never wait on each other, and a rolled-back record leaves a gap. No
// Postgres sequence per workspace: that would be a table made at runtime, which the app role can't make.
//
// The format of a number, and the series it's counted in, are internal/fields' (FormatNumber, NumberSeries).
package sequence

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations are the counters' table, in schema: a service that numbers records returns them from Components.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "sequence"}
}

// Counters are a service's counters, in its schema.
type Counters struct{ table string }

// New is the counters in schema, whose migrations included Migrations(schema).
func New(schema string) Counters {
	return Counters{table: pgx.Identifier{schema}.Sanitize() + ".sequences"}
}

// Next takes series' next number, from 1, in tx's tenant. The counter's row stays locked until tx ends.
func (c Counters) Next(ctx context.Context, tx pgx.Tx, series string) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, `INSERT INTO `+c.table+` AS s (key, next) VALUES ($1, 2)
		ON CONFLICT (tenant_id, key) DO UPDATE SET next = s.next + 1
		RETURNING next - 1`, series).Scan(&n)
	return n, err
}
