package records

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// A custom object's list (docs/engineering/filters.md#lists-sorting-and-paging), through internal/filter as every
// object's is: one list for every object whose records this service keeps, each request listing the one its path
// names. Its records' custom values filter and sort through the index table, by the object's key; created_at and
// updated_at by their columns. A filter reaches another custom object's records through a reference, within this
// table, in the same transaction; and other services' lists reach custom objects' records through the client's IDs,
// answered here as their caller (Internal).

// recordsFrom is where a list reads records: one table for every object, each row naming its object.
const recordsFrom = "records.records"

// recordsTable is how a record's fields compile: every field of a custom object is the workspace's, in the index
// table and the record's fields column; its object, each request's.
var recordsTable = fields.Table{Alias: "t", Index: Name, Values: "fields",
	Columns: map[string]fields.Column{"created_at": {Name: "created_at"}, "updated_at": {Name: "updated_at"}}}

// listed is the base condition on a list's records: out of the trash.
const listed = "t.deleted_at IS NULL"

// records is the custom objects' list: what filter.List registers, and what answers other services' lists about
// their records.
func (s *Service) records() filter.Listing[Record] {
	return filter.Listing[Record]{
		Operation: huma.Operation{
			OperationID: "list-object-records", Path: recordsPath, Tags: []string{"Records"},
			Security:   auth.Workspace(scope.RecordsRead),
			Extensions: httpapi.Permission(recordsclient.ReadRecords, httpapi.Tool()),
			Summary:    "List records",
			Description: "A custom object's records out of the trash, their dated fields as of `as_of` (today unless " +
				"it says), a page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, " +
				"the next page's URL in `Link` (rel=\"next\"). A field the caller can't read isn't shown.",
		},
		Definition:   s.definition,
		From:         recordsFrom,
		Where:        listed,
		Table:        recordsTable,
		Schema:       Name,
		InTenant:     s.inRequestTenant,
		Load:         s.load,
		ID:           func(r Record) uuid.UUID { return r.ID.UUID() },
		Related:      s.related,
		Objects:      fields.CustomNamespace + ".*",
		ObjectColumn: "object",
	}
}

// definition is the request's object's definitions in its workspace: 404 for one whose records aren't kept here.
func (s *Service) definition(ctx context.Context) (filter.Definition, error) {
	t, err := tenant(ctx)
	if err != nil {
		return filter.Definition{}, err
	}
	sc, err := s.schema(ctx, t, filter.RequestObject(ctx))
	return filter.Definition{Object: sc.Object, Prefix: sc.Prefix}, err
}

// inRequestTenant runs fn in the request's workspace's transaction.
func (s *Service) inRequestTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, err := tenant(ctx)
	if err != nil {
		return err
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// load is a page of a list's records, by ID, as the API shows them, their dated fields as of asOf (today when "").
func (s *Service) load(ctx context.Context, tx pgx.Tx, d filter.Definition, ids []uuid.UUID, asOf string) ([]Record,
	error) {
	rows, err := store.New(tx).RecordsByID(ctx, store.RecordsByIDParams{Object: d.Object.Key, Ids: ids})
	if err != nil {
		return nil, err
	}
	if asOf == "" {
		asOf = s.now().UTC().Format(time.DateOnly)
	}
	return s.showOf(ctx, tx, d.Object, d.Prefix, rows, asOf, nil)
}

// related is where a record's filter finds another object's records: another custom object's are in this table,
// read in the list's own transaction under the same base condition; any other object's can't be reached from here.
func (s *Service) related(ctx context.Context, object string) (filter.Related, error) {
	t, err := tenant(ctx)
	if err != nil {
		return filter.Related{}, err
	}
	if !fields.ValidObjectKey(object) {
		return filter.Related{}, filter.ErrUnreachable
	}
	sc, err := s.schema(ctx, t, object)
	if errors.Is(err, errNoObject) {
		return filter.Related{}, filter.ErrUnreachable
	}
	if err != nil {
		return filter.Related{}, err
	}
	table := recordsTable
	table.Object = object
	// The key is an object's (ValidObjectKey): lowercase letters, digits, underscores and a dot, nothing a literal
	// can't hold.
	where := listed + " AND t.object = '" + strings.ReplaceAll(object, "'", "''") + "'"
	return filter.Related{Definition: filter.Definition{Object: sc.Object, Prefix: sc.Prefix}, From: recordsFrom,
		Where: where, Table: table, Permission: recordsclient.ReadRecords}, nil
}
