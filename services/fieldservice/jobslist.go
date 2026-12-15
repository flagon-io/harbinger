package fieldservice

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
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

// The jobs' list (docs/engineering/filters.md#lists-sorting-and-paging), through internal/filter as every object's
// is: the filter language by QUERY, the query string's shorthand by GET, and the POST override, one handler, with
// stored queries, any sort of a job's filterable fields (its summary, status, customer, priority, when it was made and
// last changed, and the workspace's filterable fields), keyset pages, a count and a budget. A filter reaches other
// jobs through a reference within this table, and a job's customer's fields (customer.<field>) through the Customers
// app's client, once it answers other services' lists; and other services' lists reach jobs through this service's
// client (Internal). What a job's fields can't say, the list keeps as its own parameters (jobParams).

// jobsFrom is where the list reads jobs, and listed its base condition: out of the trash.
const (
	jobsFrom = "fieldservice.work_jobs"
	listed   = "t.deleted_at IS NULL"
)

// jobsTable is how a job's fields compile: its built-in fields' columns, and its custom values in the index table
// and its custom_fields column.
var jobsTable = fields.Table{Alias: "t", Object: fieldserviceclient.JobObject.Key, Index: Name, Values: "custom_fields",
	Columns: map[string]fields.Column{"summary": {Name: "summary"}, "status": {Name: "status"},
		"customer": {Name: "customer_id"}, "priority": {Name: "priority"}, "created_at": {Name: "created_at"},
		"updated_at": {Name: "updated_at"}}}

// maxParamIDs is the most IDs one of the list's own parameters takes.
const maxParamIDs = 100

// jobParams are what the jobs' list keeps beside its filter, for what a job's fields can't say: its technician (on a
// visit, in Scheduling), the agreement whose occurrence made it, the jobs named, and words in it.
var jobParams = []filter.Param{
	{Name: "technician", Example: "resource_01kc54x3swfmn9p7jcbnq7z2mv",
		Description: "Only the jobs with a visit, not cancelled, that's one of these technicians': resource_ " +
			"TypeIDs, comma-separated.",
		Where: func(v string, arg func(any) string) (string, error) {
			ids, err := idsOf("resource", v)
			return "EXISTS (SELECT 1 FROM fieldservice.visits v WHERE v.tenant_id = t.tenant_id AND v.job_id = t.id " +
				"AND v.resource_id = ANY(" + arg(ids) + "::uuid[]) AND v.status <> 'cancelled')", err
		}},
	{Name: "agreement_id", Example: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
		Description: "Only the jobs these agreements' occurrences made: agreement_ TypeIDs, comma-separated.",
		Where: func(v string, arg func(any) string) (string, error) {
			ids, err := idsOf("agreement", v)
			return "t.agreement_id = ANY(" + arg(ids) + "::uuid[])", err
		}},
	{Name: "id", Example: "job_01kc54x3swfmn9p7jcbnq7z2mv",
		Description: "Only these jobs: job_ TypeIDs, comma-separated, at most 100.",
		Where: func(v string, arg func(any) string) (string, error) {
			ids, err := idsOf("job", v)
			return "t.id = ANY(" + arg(ids) + "::uuid[])", err
		}},
	{Name: "q", Example: "tune-up",
		Description: "Only the jobs whose summary or customer's name has this in it, case aside: at most 200 " +
			"characters.",
		Where: func(v string, arg func(any) string) (string, error) {
			v = strings.TrimSpace(v)
			if v == "" || len([]rune(v)) > 200 {
				return "", errors.New("must be 1 to 200 characters")
			}
			p := arg(strings.ToLower(v)) + "::text"
			return "(strpos(lower(t.summary), " + p + ") > 0 OR strpos(lower(t.customer_name), " + p + ") > 0)", nil
		}},
}

// idsOf reads comma-separated TypeIDs, each starting prefix_, at most maxParamIDs.
func idsOf(prefix, v string) ([]uuid.UUID, error) {
	parts := strings.Split(v, ",")
	if len(parts) > maxParamIDs {
		return nil, errors.New("may name at most 100")
	}
	out := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		id, err := typeid.Decode(prefix, strings.TrimSpace(p))
		if err != nil {
			return nil, errors.New("must be " + prefix + "_ TypeIDs, comma-separated")
		}
		out = append(out, id)
	}
	return out, nil
}

// jobsList is the jobs' list: what filter.List registers, and what answers other services' lists about jobs.
func (s *Service) jobsList() filter.Listing[Job] {
	return filter.Listing[Job]{
		Operation: huma.Operation{
			OperationID: "list-jobs", Path: jobs, Tags: tags, Security: auth.Workspace(scope.JobsRead),
			Extensions: httpapi.Permission("fieldservice.job:read",
				httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
			Summary: "List jobs",
			Description: "The workspace's jobs, a page at a time, each with its lines, technician, visits and the " +
				"workspace's fields' values: `limit` of them (25 unless it says, 100 at most), and, when there are " +
				"more, the next page's URL in `Link` (rel=\"next\"). Its fields filter and sort it: `summary`, " +
				"`status`, `customer` (a customer_ TypeID; `customer.<field>` reaches the customer's own), " +
				"`priority`, `created_at`, `updated_at`, and the workspace's filterable fields. Beside them, " +
				"`technician` keeps those with a visit, not cancelled, that's one of these resources', " +
				"`agreement_id` those an agreement's occurrences made, `id` the jobs named, and `q` those whose " +
				"summary or customer's name has it, case aside. A technician's day (what's on Sam's route today) " +
				"is their visits that day: `GET /visits`. Reads only; changes nothing.",
		},
		Definition: s.definition,
		From:       jobsFrom,
		Where:      listed,
		Table:      jobsTable,
		Schema:     Name,
		InTenant:   s.listTx,
		Load:       s.loadPage,
		ID:         func(j Job) uuid.UUID { return j.ID.UUID() },
		Related:    s.related,
		Params:     jobParams,
	}
}

// listTx runs fn in the request's workspace's transaction, reading only: a list records no events.
func (s *Service) listTx(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// schema is object's definitions in the request's workspace: the job's own, with no objects service
// (WithObjects), and no other.
func (s *Service) schema(ctx context.Context, object string) (objectsclient.Schema, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return objectsclient.Schema{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	if s.objects != nil {
		return s.objects.Schema(ctx, t, object)
	}
	if object != fieldserviceclient.JobObject.Key {
		return objectsclient.Schema{}, objectsclient.ErrNoObject
	}
	return objectsclient.Schema{Object: fieldserviceclient.JobObject,
		Prefixes: map[string]string{customersclient.CustomerObject.Key: customersclient.CustomerObject.Prefix}}, nil
}

// definition is the job's definitions in the request's workspace, for its list.
func (s *Service) definition(ctx context.Context) (filter.Definition, error) {
	sc, err := s.schema(ctx, fieldserviceclient.JobObject.Key)
	return filter.Definition{Object: sc.Object, Prefix: sc.Prefix}, err
}

// related is where a job's filter finds another object's records: jobs are this table's, read in the list's own
// transaction; a customer the Customers app's, asked through its client as the caller, once it answers (IDs).
func (s *Service) related(ctx context.Context, object string) (filter.Related, error) {
	var ids filter.IDs
	switch object {
	case fieldserviceclient.JobObject.Key:
	case customersclient.CustomerObject.Key:
		c, ok := s.customers.(customerIDs)
		if !ok {
			return filter.Related{}, filter.ErrUnreachable
		}
		ids = c.IDs
	default:
		return filter.Related{}, filter.ErrUnreachable
	}
	sc, err := s.schema(ctx, object)
	switch {
	case errors.Is(err, objectsclient.ErrNoObject):
		return filter.Related{}, filter.ErrUnreachable
	case err != nil:
		return filter.Related{}, err
	}
	d := filter.Definition{Object: sc.Object, Prefix: sc.Prefix}
	if ids != nil {
		return filter.Related{Definition: d, IDs: ids}, nil
	}
	return filter.Related{Definition: d, From: jobsFrom, Where: listed, Table: jobsTable}, nil
}

// loadPage is a page of the list's jobs, by ID, as the API shows them, their dated custom values as of asOf.
func (s *Service) loadPage(ctx context.Context, tx pgx.Tx, d filter.Definition, ids []uuid.UUID, asOf string) ([]Job,
	error) {
	q := store.New(tx)
	rows, err := q.ListedJobs(ctx, ids)
	if err != nil {
		return nil, err
	}
	views, err := assemble(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	return s.presentAs(ctx, tx, views, asOf, &d)
}

// customOf is the jobs' custom values on the wire, by job, as of asOf (today when ""), each without the restricted
// fields the caller may not read: read in tx, or in a transaction of their own when it's nil, against def, or the
// workspace's definitions when it's nil. None with no objects service (WithObjects).
func (s *Service) customOf(ctx context.Context, tx pgx.Tx, views []view, asOf string, def *filter.Definition) (
	map[uuid.UUID]fields.Values, error) {
	out := map[uuid.UUID]fields.Values{}
	if s.objects == nil || len(views) == 0 {
		return out, nil
	}
	if def == nil {
		d, err := s.definition(ctx)
		if err != nil {
			return nil, err
		}
		def = &d
	}
	if len(def.Object.Custom) == 0 {
		return out, nil
	}
	rows := make(map[uuid.UUID]fields.Values, len(views))
	for _, v := range views {
		stored, err := fields.Stored(v.row.CustomFields)
		if err != nil {
			return nil, err
		}
		rows[v.row.ID] = stored
	}
	if asOf == "" {
		asOf = time.Now().UTC().Format(time.DateOnly)
	}
	var wire map[uuid.UUID]fields.Values
	read := func(tx pgx.Tx) (err error) {
		wire, err = s.values.Read(ctx, tx, fieldserviceclient.JobObject.Key, def.Object.Custom, rows, asOf, nil,
			def.Prefix)
		return err
	}
	var err error
	if tx != nil {
		err = read(tx)
	} else {
		err = s.listTx(ctx, read)
	}
	if err != nil {
		return nil, err
	}
	for id, values := range wire {
		if shown := fields.Project(ctx, def.Object, values); shown != nil {
			out[id] = shown
		}
	}
	return out, nil
}
