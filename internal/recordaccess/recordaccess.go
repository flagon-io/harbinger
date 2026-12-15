// Package recordaccess is the record level in each service's schema (docs/engineering/permissions.md#the-record-level):
// the tables, functions and procedure its migrations make there (Migrations), and the share operations each protected
// object gets (Shares). harbinger migrate checks every protected table has its policies (database.UnprotectedRecords).
//
// What a transaction reaches is set by database.InTenant from the request's access (access.Settings); the policies
// protect_records writes compare each row's owner_id and team_id with it. A query never names the member or their
// teams, and a handler never filters by them: Postgres does, whatever the query says.
package recordaccess

import (
	"embed"
	"io/fs"

	"github.com/flagon-io/harbinger/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations is the record level's tables and functions, made in schema, a service's, before the service's own, so its
// migrations can call protect_records on a table once it exists: CALL <schema>.protect_records('<schema>.<table>',
// '<object>').
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "record_access"}
}
