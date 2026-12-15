package filter

import (
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// This file is every object's list operation (docs/engineering/filters.md#lists-sorting-and-paging): one query model,
// a filter, a sort and a context, through three doors that reach one handler, GET with the query string's shorthand,
// QUERY with a body, and POST with X-HTTP-Method-Override: QUERY (httpapi.RegisterQuery); a QUERY kept as a stored
// query, so its pages are plain GETs; keyset paging over any sort; a count when asked; and a budget.

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations are the stored queries' table a service with an object's list keeps in its own schema: return them from
// Components, beside fields.Migrations, so they're made before its own migrations and go wherever its data goes.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "filter"}
}

// The limits on a list, beside a filter's own.
const (
	// MaxSorts is the most fields a sort names.
	MaxSorts = 5
	// MaxTotal is the most a count counts: past it, Total-Count is 10000+.
	MaxTotal = 10000
	// Budget is how long a page's query may take before it's refused as too broad, inside the app role's 5 seconds.
	Budget = 3 * time.Second
	// StoredFor is how long a stored query is kept after it's last used.
	StoredFor = 24 * time.Hour
	// maxBody is the most a QUERY's body may be: past it, 413. A filter within it but past MaxBytes is 422.
	maxBody = 2 * MaxBytes
)

// System are the fields every record has beside its object's own, which a list filters and sorts by wherever its
// table names their columns: when it was made, and when it last changed. A field of the object's own with one of
// their keys is the object's.
var System = []fields.Field{
	{Key: "created_at", Label: "Created", Type: fields.DateTime, Filterable: true},
	{Key: "updated_at", Label: "Updated", Type: fields.DateTime, Filterable: true},
}

// DefaultSort is a list's order unless its object declares another: newest first.
const DefaultSort = "-created_at"

// Definition is an object's definition in a workspace, as a list reads it: its built-in fields and the workspace's,
// and the prefix of each object's records' IDs, for a reference's value.
type Definition struct {
	Object fields.Object
	Prefix func(object string) string
}

// Listing is an object's list, as its owner gives it to List: its operation, where its records are, and how to show
// them. The owner writes its base query once, the table and its condition; the filter, sort and page are added to it.
type Listing[T any] struct {
	// Operation is the list's GET: its OperationID (list-notes), Path, Tags, Security, Extensions (its Permission)
	// and Summary ("List notes"); its Description is the owner's first paragraph, to which List adds the doors'.
	Operation huma.Operation
	// Definition is the object's definition in the request's workspace.
	Definition func(ctx context.Context) (Definition, error)
	// From is the owner's table, schema-qualified (example.notes), as a constant of its code; Where, when there is
	// one, its base condition on it, by Table's alias (t.deleted_at IS NULL).
	From  string
	Where string
	// Table is how its fields compile: the alias From is read as, its built-in fields' columns (created_at's and
	// updated_at's among them), the index table's schema, and the column of the records' custom values.
	Table fields.Table
	// Schema is the owner's schema, where its stored queries are (Migrations).
	Schema string
	// Sort is the order when a request names none: DefaultSort unless it says.
	Sort string
	// InTenant runs fn in the request's tenant's transaction (database.InTenant), refusing a request acting for none.
	InTenant func(ctx context.Context, fn func(pgx.Tx) error) error
	// Load is the records with ids as the API shows them, in any order, their dated values as of asOf (today when
	// ""); one gone since its ID was read is left out.
	Load func(ctx context.Context, tx pgx.Tx, d Definition, ids []uuid.UUID, asOf string) ([]T, error)
	// ID is a shown record's ID.
	ID func(T) uuid.UUID
	// Budget is how long a page's query may take: Budget when zero.
	Budget time.Duration
	// Related is where another object's records are, for a has or a path through a reference: its definition in
	// the request's workspace, and its table when it's this service's, or how to ask its owner when it's another's.
	// ErrUnreachable for an object the list can't reach; nil when it reaches none.
	Related func(ctx context.Context, object string) (Related, error)
	// Objects makes it a list of many objects, each request listing the one its path's {objectId} names (the
	// records service's, of a workspace's custom objects): the pattern of the objects it's the list of, a namespace's
	// every one (custom.*), as x-object names it for ListAs and the house rule. ObjectColumn is From's column naming
	// each record's object. A request's list is then its object's alone: Table's Object is the one the path names,
	// the base condition takes only its records, Definition reads it with RequestObject (a 404 from Definition is an
	// object it doesn't list), and its stored queries are its own. Table's Object is left empty.
	Objects      string
	ObjectColumn string
	// Params are the query parameters it takes besides the shorthand's fields, each documented by the list: q, free
	// text searched as the list says, kept apart from the filter as the playbook keeps search, or a narrowing the
	// filter language can't say (a job's technician, read from its visits). Every door takes them in its query
	// string, and a QUERY's stored query keeps them.
	Params []Param
}

// Param is a query parameter a list takes besides the shorthand's (Listing.Params), by every door. Where compiles its values
// to a condition on the owner's table, by Table's alias, from the owner's constants, every value through arg (which
// returns its placeholder) and never into the statement; its error, the request's (httpapi.Invalid at
// query.<name>), refuses the request. Its values are part of the result set's identity, as a filter is, so a page's
// cursor is good only with them.
type Param struct {
	// Name is its query parameter's, snake_case, none of the list's own (limit, sort and the rest) nor a field's key.
	Name string
	// Description and Example document it.
	Description string
	Example     string
	// Many: it may be repeated, or its values separated by commas; MaxValues the most it takes then (100 if zero).
	// Otherwise it's given once, its value whole, commas and all.
	Many      bool
	MaxValues int
	Where     func(values []string, arg func(any) string) (string, error)
}

type objectKey struct{}

// RequestObject is the object a list of many objects (Listing.Objects) is listing for the request in ctx, as its
// Definition reads it: "" for a list of one.
func RequestObject(ctx context.Context) string {
	o, _ := ctx.Value(objectKey{}).(string)
	return o
}

// lister is a Listing, registered.
type lister[T any] struct {
	Listing[T]
}

// errNoObject is a list of many objects asked for one that can't be an object's key.
var errNoObject = huma.Error404NotFound("There's no such object.")

// of is the list of object, for a list of many (Objects): its table's object, its base condition taking only that
// object's records, and ctx carrying it (RequestObject). The key is checked as an object's (fields.ValidObjectKey),
// lowercase letters, digits, underscores and one dot, so it's written into the base condition as a literal that can
// hold nothing else.
func (x *lister[T]) of(ctx context.Context, object string) (*lister[T], context.Context, error) {
	if !fields.ValidObjectKey(object) {
		return nil, ctx, errNoObject
	}
	y := *x
	y.Table.Object = object
	cond := pgx.Identifier{x.Table.Alias}.Sanitize() + "." + pgx.Identifier{x.ObjectColumn}.Sanitize() + " = '" +
		strings.ReplaceAll(object, "'", "''") + "'"
	if x.Where != "" {
		cond = "(" + x.Where + ") AND " + cond
	}
	y.Where = cond
	return &y, context.WithValue(ctx, objectKey{}, object), nil
}

// key is what the list's stored queries and their IDs are kept under: its operation's ID, and, for a list of many
// objects, the object's key after it, so one object's query is never another's.
func (x *lister[T]) key() string {
	if x.Objects != "" {
		return x.Operation.OperationID + " " + x.Table.Object
	}
	return x.Operation.OperationID
}

// readPermission is the permission reading the list's records: its operation's, or <object>:read when it names none.
func (x *lister[T]) readPermission() string {
	if p := httpapi.PermissionOf(&x.Operation); p != "" && p != httpapi.AnyMemberPermission {
		return p
	}
	return x.Table.Object + ":" + string(access.Read)
}

// ObjectsListInput is a list of many objects' GET: the object its path names, and ListInput.
type ObjectsListInput struct {
	ListInput
	Object string `path:"objectId" maxLength:"81" doc:"The object's key." example:"custom.project"`
}

// ObjectsQueryInput is a list of many objects' QUERY: the object its path names, and QueryInput.
type ObjectsQueryInput struct {
	QueryInput
	Object string `path:"objectId" maxLength:"81" doc:"The object's key." example:"custom.project"`
}

// List registers an object's list: its GET at the operation's path, taking the query string's shorthand or a stored
// query's ID (query_id); and its QUERY there (and the POST override, which the server turns into one), whose
// answer's Location is the GET of its stored query. Both are the same handler, with the operation's permission, and
// each says Accept-Query: application/json.
func List[T any](api huma.API, l Listing[T]) {
	switch {
	case l.Definition == nil || l.InTenant == nil || l.Load == nil || l.ID == nil:
		panic("filter: " + l.Operation.OperationID + " needs Definition, InTenant, Load and ID")
	case l.From == "" || l.Schema == "" || l.Table.Alias == "" || (l.Table.Object == "") == (l.Objects == ""):
		panic("filter: " + l.Operation.OperationID + " needs From, Schema, Table's Alias, and Table's Object or Objects")
	case l.Objects != "" && (l.ObjectColumn == "" || !strings.HasSuffix(l.Objects, ".*") ||
		!strings.Contains(l.Operation.Path, "{objectId}")):
		panic("filter: " + l.Operation.OperationID + " lists many objects: it needs ObjectColumn, Objects as " +
			"namespace.*, and {objectId} in its path")
	case !strings.HasPrefix(l.Operation.OperationID, "list-") || !strings.HasPrefix(l.Operation.Summary, "List "):
		panic("filter: " + l.Operation.OperationID + " is a list: its ID starts list- and its summary List")
	}
	if l.Sort == "" {
		l.Sort = DefaultSort
	}
	if l.Budget == 0 {
		l.Budget = Budget
	}
	x := &lister[T]{Listing: l}
	what := strings.TrimPrefix(l.Operation.Summary, "List ")
	name := strings.TrimPrefix(l.Operation.OperationID, "list-")

	get := l.Operation
	get.Method = http.MethodGet
	get.Extensions = httpapi.Object(cmp.Or(l.Objects, l.Table.Object), get.Extensions)
	get.Description = strings.TrimSpace(get.Description + "\n\n" + doors(what))
	get.Middlewares = append(slices.Clone(get.Middlewares), shorthandParams)
	for _, p := range l.Params {
		if slices.Contains(declared, p.Name) || p.Where == nil {
			panic("filter: " + l.Operation.OperationID + "'s parameter " + p.Name + " is the list's own, or has no Where")
		}
		get.Parameters = append(slices.Clone(get.Parameters), p.param())
	}
	if l.Objects == "" {
		huma.Register(api, get, x.list)
	} else {
		huma.Register(api, get, func(ctx context.Context, in *ObjectsListInput) (*output[T], error) {
			y, ctx, err := x.of(ctx, in.Object)
			if err != nil {
				return nil, err
			}
			return y.list(ctx, &in.ListInput)
		})
	}

	query := l.Operation
	query.Method = httpapi.QueryMethod
	query.OperationID = "query-" + name
	query.Summary = "Query " + what
	query.Description = "The " + what + " that match a filter, in the filter language " +
		"(docs: the filter language), sorted, a page at a time: the same list as `GET` on this path, for a filter " +
		"too structured or too long for the query string. Send it as `QUERY`, or, where `QUERY` can't be sent, as " +
		"`POST` with `X-HTTP-Method-Override: QUERY`, handled exactly the same, with no side effects. The answer's " +
		"`Location` is the query's stored URL, this path's `GET` with `query_id`, which runs it again until it's " +
		"gone 24 hours unused, and " +
		"`Link`'s next page points there, so the filter never lands in a URL. Responses are `Cache-Control: " +
		"private, no-store`."
	query.Extensions = maps.Clone(l.Operation.Extensions)
	query.MaxBodyBytes = maxBody
	query.Middlewares = append(slices.Clone(l.Operation.Middlewares), x.queryParams)
	for _, p := range l.Params {
		query.Parameters = append(slices.Clone(query.Parameters), p.param())
	}
	if l.Objects == "" {
		httpapi.RegisterQuery(api, query, x.query)
		return
	}
	httpapi.RegisterQuery(api, query, func(ctx context.Context, in *ObjectsQueryInput) (*output[T], error) {
		y, ctx, err := x.of(ctx, in.Object)
		if err != nil {
			return nil, err
		}
		return y.query(ctx, &in.QueryInput)
	})
}

// doors is what a list's GET adds to its description: the doors, the shorthand, the sort, paging and the count.
func doors(what string) string {
	return "Filter with the query string's shorthand, each condition a parameter named for a field: `field=a` " +
		"is equal to a, `field=a,b` any of them, `field_gte` and `field_lte` at least and at most, `field_after` and " +
		"`field_before` after and before (`created_after` for `created_at`). For anything more, send the filter " +
		"language by `QUERY` to this path. Only filterable fields can be filtered or sorted on, and a field the " +
		"caller can't read can't be either. `sort` is a comma-separated list of fields, `-` for descending, " +
		"empty values last either way, the ID breaking ties. `count=true` answers the total in `Total-Count`, " +
		"10000+ beyond 10,000. `query_id` runs a stored query instead, a `QUERY`'s `Location`, with current results " +
		"and no other filter or sort; it's kept 24 hours from its last use, then 404, and the `QUERY` is sent again. " +
		"A filter or sort that can't run is 422, each problem keyed by where it is; one too " +
		"broad to answer within its time is 422 too, naming the condition most likely at fault. The " + what +
		" are newest first unless `sort` says."
}

// param is p as the GET's OpenAPI documents it.
func (p Param) param() *huma.Param {
	schema := &huma.Schema{Type: huma.TypeString, MaxLength: new(maxParam)}
	out := &huma.Param{Name: p.Name, In: "query", Description: p.Description, Schema: schema, Example: p.Example}
	if p.Many {
		out.Explode = new(true)
		out.Schema = &huma.Schema{Type: huma.TypeArray, Items: schema, MaxItems: new(p.most())}
		out.Example = []any{p.Example}
	}
	return out
}

// maxParam is the longest one value of a Param may be.
const maxParam = 1000

func (p Param) most() int {
	if p.MaxValues > 0 {
		return p.MaxValues
	}
	return 100
}

// params takes the list's own parameters (Params) out of the shorthand's conditions: their values, by name, each
// checked against its Param's shape and compiled once, so a request they refuse never reaches the database.
func (x *lister[T]) params(conditions url.Values) (url.Values, error) {
	own := url.Values{}
	for _, p := range x.Params {
		values, ok := conditions[p.Name]
		if !ok {
			continue
		}
		delete(conditions, p.Name)
		at := "query." + p.Name
		if p.Many {
			var split []string
			for _, v := range values {
				split = append(split, strings.Split(v, ",")...)
			}
			values = split
			if len(values) > p.most() {
				return nil, httpapi.Invalid(at, "can take at most "+strconv.Itoa(p.most())+" values")
			}
		} else if len(values) > 1 {
			return nil, httpapi.Invalid(at, "can be given once")
		}
		for _, v := range values {
			if len(v) > maxParam {
				return nil, httpapi.Invalid(at, "can be at most "+strconv.Itoa(maxParam)+" characters")
			}
		}
		if _, err := p.Where(values, func(any) string { return "NULL" }); err != nil {
			return nil, err
		}
		own[p.Name] = values
	}
	return own, nil
}

// narrow is the conditions the request's own parameters compile to, ANDed, or TRUE: their values through arg.
func (x *lister[T]) narrow(own url.Values, arg func(any) string) string {
	conds := []string{"TRUE"}
	for _, p := range x.Params {
		if values, ok := own[p.Name]; ok {
			cond, _ := p.Where(values, arg) // checked when the request was read (params)
			conds = append(conds, "("+cond+")")
		}
	}
	return strings.Join(conds, " AND ")
}

// The query parameters a list's GET declares; any other is a condition of the shorthand.
var declared = []string{"limit", "cursor", "sort", "count", "time_zone", "as_of", "query_id"}

type shorthandKey struct{}

// shorthandParams takes the GET's conditions out of the query string before Huma reads it, which refuses a parameter
// it wasn't told of, and the workspace's fields can't be told of: the list reads them back (shorthand), and its own
// parameters from them (params).
func shorthandParams(ctx huma.Context, next func(huma.Context)) {
	r, _ := humago.Unwrap(ctx)
	q := r.URL.Query()
	conditions := url.Values{}
	for name, values := range q {
		if !slices.Contains(declared, name) {
			conditions[name] = values
			q.Del(name)
		}
	}
	r.URL.RawQuery = q.Encode()
	next(huma.WithContext(ctx, context.WithValue(ctx.Context(), shorthandKey{}, conditions)))
}

// queryParams takes a QUERY's own parameters (Params) out of its query string before Huma reads it, for the list to
// read (params), as shorthandParams does a GET's; any other stays, for Huma to refuse.
func (x *lister[T]) queryParams(ctx huma.Context, next func(huma.Context)) {
	r, _ := humago.Unwrap(ctx)
	q := r.URL.Query()
	own := url.Values{}
	for _, p := range x.Params {
		if values, ok := q[p.Name]; ok {
			own[p.Name] = values
			q.Del(p.Name)
		}
	}
	r.URL.RawQuery = q.Encode()
	next(huma.WithContext(ctx, context.WithValue(ctx.Context(), shorthandKey{}, own)))
}

// ListInput is a list's GET: the page, the sort, the context and the count. Its conditions are the query string's
// other parameters (shorthandParams).
type ListInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Sort     string               `query:"sort" maxLength:"500" doc:"The fields to sort by, comma-separated, each - for descending: empty values last, the ID breaking ties." example:"-created_at"`
	Count    bool                 `query:"count" doc:"Whether to answer the total in Total-Count, 10000+ beyond 10,000." example:"true"`
	TimeZone string               `query:"time_zone" maxLength:"64" doc:"The IANA time zone dates relative to today are read in: UTC unless given." example:"America/Chicago"`
	AsOf     string               `query:"as_of" format:"date" doc:"The day dated fields' values are read as of: today unless given." example:"2027-01-04"`
	QueryID  typeid.StoredQueryID `query:"query_id" doc:"A stored query to run again, from a QUERY's Location: with no other filter or sort."`
}

// QueryInput is a list's QUERY: the page and the count, and the query in its body.
type QueryInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Count bool `query:"count" doc:"Whether to answer the total in Total-Count, 10000+ beyond 10,000." example:"true"`
	Body  Query
}

// Query is a QUERY's body: a filter, a sort and the context they're read in. Each is part of the result set's
// identity: a page's cursor is good only with the query that gave it.
type Query struct {
	Filter   Filter `json:"filter,omitzero" doc:"The filter: a group (and, or, not) or a condition (field, op, value). Every record when left out."`
	Sort     string `json:"sort,omitzero" maxLength:"500" doc:"The fields to sort by, comma-separated, each - for descending: empty values last, the ID breaking ties. Newest first when left out." example:"-created_at"`
	TimeZone string `json:"time_zone,omitzero" maxLength:"64" doc:"The IANA time zone dates relative to today are read in: UTC when left out." example:"America/Chicago"`
	AsOf     string `json:"as_of,omitzero" format:"date" doc:"The day dated fields' values are read as of: today when left out." example:"2027-01-04"`
}

// Filter is a filter as a body carries it: a node in its JSON form, which Parse reads.
type Filter struct { //nolint:recvcheck // read through a pointer, as json does; written and described as a value
	Raw jsontext.Value
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom: the node as it was sent.
func (f *Filter) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	f.Raw = v.Clone()
	return err
}

// MarshalJSONTo implements json.MarshalerTo.
func (f Filter) MarshalJSONTo(enc *jsontext.Encoder) error {
	if len(f.Raw) == 0 {
		return enc.WriteToken(jsontext.Null)
	}
	return enc.WriteValue(f.Raw)
}

// IsZero reports whether no filter was sent.
func (f Filter) IsZero() bool { return len(f.Raw) == 0 }

// Schema implements huma.SchemaProvider.
func (Filter) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, AdditionalProperties: true,
		Description: "A node of the filter language: a group, {\"and\": [...]}, {\"or\": [...]} or {\"not\": node}, " +
			"or a condition, {\"field\", \"op\", \"value\"}, the operator one of the field type's (GET /field-types), " +
			"the value in the field's own form. At most 50 conditions, 5 groups deep, 500 values in a list.",
		Examples: []any{map[string]any{"and": []any{
			map[string]any{"field": "stage", "op": "in", "value": []any{"qualified", "proposal"}},
			map[string]any{"field": "created_at", "op": "in_last", "value": map[string]any{"count": 30, "unit": "day"}},
		}}}}
}

// output is every door's answer: a page of records, where the next is, the total when asked, and what a QUERY takes.
type output[T any] struct {
	Location     string `header:"Location" doc:"A QUERY's stored query: GET it to run the query again."`
	CacheControl string `header:"Cache-Control" doc:"private, no-store for a QUERY: nothing may keep it."`
	Link         string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	TotalCount   string `header:"Total-Count" doc:"How many records match, when count=true: 10000+ beyond 10,000."`
	AcceptQuery  string `header:"Accept-Query" doc:"The query formats a QUERY to the list takes: application/json."`
	Body         []T    `nullable:"false"`
}

// request is what a door asks of the list, the same whichever door it came by.
type request struct {
	// raw is the filter, as JSON; at turns a problem's path in it (or time_zone, as_of) into its location in the
	// request; sortAt is the sort's.
	raw            jsontext.Value
	at             func(path string) string
	sortAt         string
	sort, zone, on string
	page           httpapi.Page
	count          bool
	// own are the list's own parameters' values (Listing.Params), by name, whichever door they came by.
	own url.Values
	// before runs in the list's transaction, first: a QUERY's storing.
	before func(tx pgx.Tx) error
	// next is the link to the page after cursor.
	next func(cursor string) string
}

func (x *lister[T]) list(ctx context.Context, in *ListInput) (*output[T], error) {
	d, err := x.definition(ctx)
	if err != nil {
		return nil, err
	}
	conditions, _ := ctx.Value(shorthandKey{}).(url.Values)
	conditions = maps.Clone(conditions)
	own, err := x.params(conditions)
	if err != nil {
		return nil, err
	}
	if !in.QueryID.IsZero() {
		if len(own) > 0 {
			return nil, httpapi.Invalid("query.query_id",
				"A stored query carries its own filter and sort: send query_id with no other parameter.")
		}
		if len(conditions) > 0 || in.Sort != "" || in.TimeZone != "" || in.AsOf != "" {
			return nil, httpapi.Invalid("query.query_id",
				"A stored query carries its own filter and sort: send query_id with no other filter, sort, time_zone or as_of.")
		}
		return x.stored(ctx, d, in)
	}
	raw, names := shorthand(conditions, d.Object)
	rq := request{raw: raw, sortAt: "query.sort", sort: in.Sort, zone: in.TimeZone, on: in.AsOf, page: in.Page,
		count: in.Count, own: own}
	rq.at = func(path string) string {
		switch path {
		case "time_zone", "as_of":
			return "query." + path
		}
		token, _, _ := strings.Cut(strings.TrimPrefix(path, "and/"), "/")
		if i, err := strconv.Atoi(token); err == nil && i < len(names) {
			return "query." + names[i]
		}
		return "query"
	}
	rq.next = func(cursor string) string {
		q := httpapi.RequestQuery(ctx)
		q.Set("cursor", cursor)
		q.Set("limit", strconv.Itoa(in.Limit))
		return httpapi.PageLink(ctx, "", q)
	}
	return x.run(ctx, d, rq)
}

func (x *lister[T]) query(ctx context.Context, in *QueryInput) (*output[T], error) {
	d, err := x.definition(ctx)
	if err != nil {
		return nil, err
	}
	raw := in.Body.Filter.Raw
	if len(raw) == 0 || raw.Kind() == 'n' {
		raw = jsontext.Value(`{"and":[]}`)
	}
	given, _ := ctx.Value(shorthandKey{}).(url.Values)
	own, err := x.params(maps.Clone(given))
	if err != nil {
		return nil, err
	}
	rq := request{raw: raw, at: bodyAt, sortAt: "body.sort", sort: in.Body.Sort, zone: in.Body.TimeZone,
		on: in.Body.AsOf, page: in.Page, count: in.Count, own: own}
	id, canonical, err := x.identity(rq)
	if err != nil {
		return nil, err
	}
	stored := typeid.StoredQueryID(id)
	rq.before = func(tx pgx.Tx) error { return x.store(ctx, tx, id, canonical) }
	rq.next = func(cursor string) string {
		return httpapi.PageLink(ctx, "", x.pageQuery(stored, cursor, in.Page, in.Count))
	}
	out, err := x.run(ctx, d, rq)
	if err != nil {
		return nil, err
	}
	out.Location = httpapi.RequestPath(ctx) + "?" + url.Values{"query_id": {stored.String()}}.Encode()
	out.CacheControl = "private, no-store"
	return out, nil
}

// stored runs a stored query again: the list's GET with query_id.
func (x *lister[T]) stored(ctx context.Context, d Definition, in *ListInput) (*output[T], error) {
	var canonical string
	err := x.InTenant(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE `+pgx.Identifier{x.Schema, "stored_queries"}.Sanitize()+`
			SET used_at = now() WHERE id = $1 AND operation = $2 AND used_at > now() - $3::interval
			RETURNING query`, in.QueryID.UUID(), x.key(), storedFor).Scan(&canonical)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("There's no such query: it's gone unused for 24 hours, or never was. " +
			"Send the QUERY again.")
	}
	if err != nil {
		return nil, err
	}
	var q stored
	if err := json.Unmarshal([]byte(canonical), &q); err != nil {
		return nil, err
	}
	rq := request{raw: q.Filter, at: bodyAt, sortAt: "body.sort", sort: q.Sort, zone: q.TimeZone, on: q.AsOf,
		page: in.Page, count: in.Count, own: q.Params}
	rq.next = func(cursor string) string {
		return httpapi.PageLink(ctx, "", x.pageQuery(in.QueryID, cursor, in.Page, in.Count))
	}
	return x.run(ctx, d, rq)
}

// storedFor is StoredFor, as Postgres reads an interval.
var storedFor = strconv.Itoa(int(StoredFor/time.Second)) + " seconds"

// bodyAt is where a problem is in a QUERY's body: the filter's, by its JSON Pointer under filter.
func bodyAt(path string) string {
	switch path {
	case "time_zone", "as_of":
		return "body." + path
	case "":
		return "body.filter"
	}
	return "body.filter/" + path
}

// pageQuery is a stored query's next page's query string.
func (x *lister[T]) pageQuery(id typeid.StoredQueryID, cursor string, p httpapi.Page, count bool) url.Values {
	q := url.Values{"query_id": {id.String()}, "cursor": {cursor}, "limit": {strconv.Itoa(p.Limit)}}
	if count {
		q.Set("count", "true")
	}
	return q
}

func (x *lister[T]) definition(ctx context.Context) (Definition, error) {
	d, err := x.Definition(ctx)
	if err != nil {
		return d, err
	}
	return withSystem(d, x.Table), nil
}

// withSystem is d with the System fields its table t names the columns of.
func withSystem(d Definition, t fields.Table) Definition {
	for _, f := range System {
		if _, ok := t.Columns[f.Key]; !ok {
			continue
		}
		if _, ok := d.Object.Field(f.Key); !ok {
			d.Object.Fields = append(slices.Clone(d.Object.Fields), f)
		}
	}
	return d
}

// related is where the list's related conditions reach, for Check: nil when it reaches none.
func (x *lister[T]) related(ctx context.Context) func(object string) (Related, error) {
	if x.Related == nil {
		return nil
	}
	return func(object string) (Related, error) {
		r, err := x.Related(ctx, object)
		if err == nil && r.IDs == nil {
			r.Definition = withSystem(r.Definition, r.Table)
		}
		return r, err
	}
}

// stored is a stored query: the query normalized, with its defaults, as its ID is the hash of.
type stored struct {
	Filter   jsontext.Value `json:"filter"`
	Sort     string         `json:"sort"`
	TimeZone string         `json:"time_zone"`
	AsOf     string         `json:"as_of"`
	// Params are the list's own parameters (Listing.Params), part of its identity.
	Params url.Values `json:"params,omitzero"`
}

// normalized is rq's query with its defaults, in one form: the filter's members ordered, its whitespace gone, its
// numbers as they were written.
func (x *lister[T]) normalized(rq request) (stored, error) {
	q := stored{Filter: rq.raw.Clone(), Sort: rq.sort, TimeZone: rq.zone, AsOf: rq.on}
	if len(rq.own) > 0 {
		q.Params = rq.own
	}
	if q.Sort == "" {
		q.Sort = x.Sort
	}
	if q.TimeZone == "" {
		q.TimeZone = "UTC"
	}
	err := q.Filter.Canonicalize(jsontext.CanonicalizeRawInts(false), jsontext.CanonicalizeRawFloats(false))
	return q, err
}

// identity is the query's ID, a hash of the list's operation and the normalized query, and the normalized query: the
// same query to the same list is the same ID, a stored query's and a cursor's.
func (x *lister[T]) identity(rq request) (uuid.UUID, string, error) {
	q, err := x.normalized(rq)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	canonical, err := json.Marshal(q, json.Deterministic(true))
	if err != nil {
		return uuid.UUID{}, "", err
	}
	// Name-based, as a version 5 UUID is, by SHA-256 (RFC 9562's version 8, appendix B.2).
	sum := sha256.Sum256(append([]byte(x.key()+"\n"), canonical...))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = id[6]&0x0f | 0x80
	id[8] = id[8]&0x3f | 0x80
	return id, string(canonical), nil
}

// store keeps a QUERY's query, or marks it used, and clears a few gone unused for StoredFor.
func (x *lister[T]) store(ctx context.Context, tx pgx.Tx, id uuid.UUID, canonical string) error {
	table := pgx.Identifier{x.Schema, "stored_queries"}.Sanitize()
	if _, err := tx.Exec(ctx, `INSERT INTO `+table+` (id, operation, query) VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, id) DO UPDATE SET used_at = now()`, id, x.key(), canonical); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE (tenant_id, id) IN (SELECT tenant_id, id FROM `+table+`
		WHERE used_at < now() - $1::interval ORDER BY used_at LIMIT 10)`, storedFor)
	return err
}

// key is one field a list sorts by.
type key struct {
	field  fields.Field
	custom bool
	desc   bool
}

// sorts reads a sort against the object's definition and the caller's access: each a field a list may sort by
// (fields.Field.Sortable) that the caller may read, once, at most MaxSorts; and the ID's direction, the last
// tiebreak, the last field's unless the sort ends with id.
func sorts(def fields.Object, a access.Access, sort string) ([]key, bool, error) {
	var keys []key
	idDesc, seen := false, map[string]bool{}
	items := strings.Split(sort, ",")
	for i, item := range items {
		item = strings.TrimSpace(item)
		desc := strings.HasPrefix(item, "-")
		name := strings.TrimPrefix(item, "-")
		if name == "id" && i == len(items)-1 {
			return keys, desc, nil
		}
		f, ok := def.Field(name)
		switch {
		case name == "":
			return nil, false, errors.New("must name a field between each comma")
		case seen[name]:
			return nil, false, errors.New("names " + name + " twice")
		case strings.Contains(name, "@"):
			return nil, false, errors.New("can't sort by distance yet")
		case !ok || f.Archived:
			return nil, false, errors.New("names " + name + ", which isn't a field of this object")
		case !f.Sortable() || !readable(def, a, f):
			return nil, false, errors.New("can't sort by " + name + ": it isn't sortable")
		case len(keys) == MaxSorts:
			return nil, false, errors.New("can sort by at most " + strconv.Itoa(MaxSorts) + " fields")
		}
		seen[name] = true
		custom := !slices.ContainsFunc(def.Fields, func(g fields.Field) bool { return g.Key == f.Key })
		keys = append(keys, key{field: f, custom: custom, desc: desc})
		idDesc = desc
	}
	return keys, idDesc, nil
}

// cursor is where a page starts: after the row whose sort values, as text (nil for none), and ID it holds, in the
// result set its query names.
type cursor struct {
	Query  string    `json:"q"`
	Values []*string `json:"v"`
	ID     uuid.UUID `json:"i"`
}

// statement is a page's query: the IDs and sort values of the records the filter selects, in the sort's order, after
// the cursor's row, limit of them; and its arguments.
type statement struct {
	sql  string
	args []any
	// width is how many sort values a row has.
	width int
}

func (x *lister[T]) statement(c Checked, own url.Values, keys []key, idDesc bool, after *cursor, limit int) statement {
	var st statement
	arg := func(v any) string {
		st.args = append(st.args, v)
		return "$" + strconv.Itoa(len(st.args))
	}
	alias := pgx.Identifier{x.Table.Alias}.Sanitize()
	dir := func(desc bool) string {
		if desc {
			return " DESC"
		}
		return " ASC"
	}
	var joins, columns, order []string
	orders := make([]fields.Order, len(keys))
	for i, k := range keys {
		o := k.field.Order(x.Table, k.custom, "s"+strconv.Itoa(i), arg)
		orders[i] = o
		if o.Join != "" {
			joins = append(joins, o.Join)
		}
		order = append(order, "("+o.Exprs[0]+" IS NULL)")
		for _, e := range o.Exprs {
			columns = append(columns, "("+e+")::text")
			order = append(order, e+dir(k.desc))
		}
	}
	st.width = len(columns)
	order = append(order, alias+".id"+dir(idDesc))
	where, fargs := c.SQL(x.Table, len(st.args)+1)
	st.args = append(st.args, fargs...)
	conds := []string{"(" + x.base() + ")", where}
	if len(own) > 0 {
		conds = append(conds, x.narrow(own, arg))
	}
	if after != nil {
		beyond := func(desc bool) string {
			if desc {
				return " < "
			}
			return " > "
		}
		rest := alias + ".id" + beyond(idDesc) + arg(after.ID.String()) + "::text::uuid"
		at := st.width
		for i, k := range slices.Backward(keys) {
			o := orders[i]
			at -= len(o.Exprs)
			vals := after.Values[at : at+len(o.Exprs)]
			if vals[0] == nil {
				rest = "(" + o.Exprs[0] + " IS NULL AND " + rest + ")"
				continue
			}
			lex := rest
			for j, expr := range slices.Backward(o.Exprs) {
				val := arg(*vals[j]) + "::text::" + o.Types[j]
				lex = "(" + expr + beyond(k.desc) + val + " OR (" + expr + " = " + val + " AND " + lex + "))"
			}
			rest = "(" + o.Exprs[0] + " IS NULL OR " + lex + ")"
		}
		conds = append(conds, rest)
	}
	st.sql = "SELECT " + strings.Join(append([]string{alias + ".id"}, columns...), ", ") + " FROM " + x.From + " " +
		alias + " " + strings.Join(joins, " ") + " WHERE " + strings.Join(conds, " AND ") + " ORDER BY " +
		strings.Join(order, ", ") + " LIMIT " + arg(limit) + "::int"
	return st
}

// base is the owner's base condition, or TRUE.
func (x *lister[T]) base() string {
	if x.Where == "" {
		return "TRUE"
	}
	return x.Where
}

// row is a page's row: its ID and its sort values.
type row struct {
	id     uuid.UUID
	values []*string
}

// run answers a door's request: the filter checked against the object and the caller, the sort read, the cursor
// checked against the query, then the page's query, within the budget, in the tenant's transaction, and the records
// shown in its order.
func (x *lister[T]) run(ctx context.Context, d Definition, rq request) (*output[T], error) {
	n, err := Parse(rq.raw)
	if err != nil {
		return nil, invalid(err, rq.at)
	}
	a, _ := access.FromContext(ctx)
	zone := rq.zone
	if zone == "" {
		zone = "UTC"
	}
	c, err := Check(n, d.Object, a, Context{TimeZone: zone, AsOf: rq.on, Prefix: d.Prefix, Related: x.related(ctx)})
	if err != nil {
		return nil, invalid(err, rq.at)
	}
	if err := c.Resolve(ctx); err != nil {
		return nil, invalid(err, rq.at)
	}
	sort := rq.sort
	if sort == "" {
		sort = x.Sort
	}
	keys, idDesc, err := sorts(d.Object, a, sort)
	if err != nil {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
			&huma.ErrorDetail{Location: rq.sortAt, Message: err.Error()})
	}
	id, _, err := x.identity(rq)
	if err != nil {
		return nil, err
	}
	var after *cursor
	if rq.page.Cursor != "" {
		after = &cursor{}
		raw, err := base64.RawURLEncoding.DecodeString(rq.page.Cursor)
		if err == nil {
			err = json.Unmarshal(raw, after)
		}
		width := 0
		for _, k := range keys {
			width += len(k.field.Order(x.Table, k.custom, "s", func(any) string { return "" }).Exprs)
		}
		if err != nil || after.Query != id.String() || len(after.Values) != width {
			return nil, httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
				&huma.ErrorDetail{Location: "query.cursor", Message: "isn't one this list gave out for this " +
					"filter, sort, time_zone and as_of: follow the Link header of the page before, or start again"})
		}
	}
	limit := rq.page.Limit
	if limit == 0 {
		limit = httpapi.DefaultLimit
	}
	st := x.statement(c, rq.own, keys, idDesc, after, limit+1)
	var rows []row
	var total string
	var shown []T
	err = x.InTenant(ctx, func(tx pgx.Tx) error {
		if rq.before != nil {
			if err := rq.before(tx); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = "+strconv.FormatInt(x.Budget.Milliseconds(),
			10)); err != nil {
			return err
		}
		found, err := tx.Query(ctx, st.sql, st.args...)
		if err != nil {
			return err
		}
		rows, err = pgx.CollectRows(found, func(r pgx.CollectableRow) (row, error) {
			out := row{values: make([]*string, st.width)}
			dest := []any{&out.id}
			for i := range out.values {
				dest = append(dest, &out.values[i])
			}
			return out, r.Scan(dest...)
		})
		if err != nil {
			return err
		}
		if rq.count {
			where, args := c.SQL(x.Table, 1)
			mine := ""
			if len(rq.own) > 0 {
				mine = " AND " + x.narrow(rq.own, func(v any) string {
					args = append(args, v)
					return "$" + strconv.Itoa(len(args))
				})
			}
			alias := pgx.Identifier{x.Table.Alias}.Sanitize()
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM "+x.From+" "+alias+" WHERE ("+x.base()+
				") AND "+where+mine+" LIMIT "+strconv.Itoa(MaxTotal+1)+") c", args...).Scan(&n); err != nil {
				return err
			}
			total = strconv.Itoa(n)
			if n > MaxTotal {
				total = strconv.Itoa(MaxTotal) + "+"
			}
		}
		ids := make([]uuid.UUID, 0, min(len(rows), limit))
		for _, r := range rows[:min(len(rows), limit)] {
			ids = append(ids, r.id)
		}
		shown, err = x.Load(ctx, tx, d, ids, rq.on)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "57014" { // query_canceled: the budget
		return nil, tooBroad(c, rq.at, rq.sortAt, keys)
	}
	if err != nil {
		return nil, err
	}
	out := &output[T]{TotalCount: total, AcceptQuery: "application/json", Body: inOrder(shown, rows, limit, x.ID)}
	if len(rows) > limit {
		last := rows[limit-1]
		raw, err := json.Marshal(cursor{Query: id.String(), Values: last.values, ID: last.id})
		if err != nil {
			return nil, err
		}
		out.Link = rq.next(base64.RawURLEncoding.EncodeToString(raw))
	}
	return out, nil
}

// inOrder is shown, the records of the page's rows, in the rows' order: one gone since is left out.
func inOrder[T any](shown []T, rows []row, limit int, id func(T) uuid.UUID) []T {
	byID := make(map[uuid.UUID]T, len(shown))
	for _, s := range shown {
		byID[id(s)] = s
	}
	out := make([]T, 0, len(shown))
	for _, r := range rows[:min(len(rows), limit)] {
		if s, ok := byID[r.id]; ok {
			out = append(out, s)
		}
	}
	return out
}

// invalid is a filter's problems as a 422, each where at says it is in the request.
func invalid(err error, at func(string) string) error {
	ps, ok := errors.AsType[fields.Problems](err)
	if !ok {
		return err
	}
	details := make([]error, 0, len(ps))
	for _, p := range ps {
		details = append(details, &huma.ErrorDetail{Location: at(p.Path), Message: p.Message})
	}
	return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed", details...)
}

// tooBroad is a list past its budget: 422, never a 500, naming the condition most likely at fault, or the sort when
// there's no condition and it sorts by a custom field.
func tooBroad(c Checked, at func(string) string, sortAt string, keys []key) error {
	loc := at(c.suspect())
	if c.suspect() == "" && slices.ContainsFunc(keys, func(k key) bool { return k.custom }) {
		loc = sortAt
	}
	return httpapi.NewError(http.StatusUnprocessableEntity, "The filter is too broad to answer in time: narrow it, "+
		"or start it with an exact condition.", &huma.ErrorDetail{Location: loc,
		Message: "is most likely why it took too long"})
}

// shorthand reads the GET's conditions into a filter, and each condition's parameter, by its place in the filter's
// and, for its problems: field=a is eq, field=a,b in, field_gte and field_lte gte and lte, field_after and
// field_before gt and lt, on a field named so or, for a time, with _at or _on after the name (created_after is
// created_at's). A value is the field's own form where a query string can say it: a number's or a boolean's as
// written, anything else as text.
func shorthand(q url.Values, def fields.Object) (jsontext.Value, []string) {
	names := slices.Sorted(maps.Keys(q))
	var conds []any
	for _, name := range names {
		value := strings.Join(q[name], ",")
		field, op := name, fields.Eq
		if _, ok := def.Field(name); !ok {
			for suffix, o := range map[string]fields.Operator{"_gte": fields.Gte, "_lte": fields.Lte,
				"_after": fields.Gt, "_before": fields.Lt} {
				base, ok := strings.CutSuffix(name, suffix)
				if !ok {
					continue
				}
				for _, candidate := range []string{base, base + "_at", base + "_on"} {
					if _, ok := def.Field(candidate); ok {
						field, op = candidate, o
						break
					}
				}
			}
		}
		f, _ := def.Field(field)
		cond := map[string]any{"field": field, "op": op}
		if op == fields.Eq && strings.Contains(value, ",") {
			var list []any
			for v := range strings.SplitSeq(value, ",") {
				list = append(list, literal(f, v))
			}
			cond["op"], cond["value"] = fields.In, list
		} else {
			cond["value"] = literal(f, value)
		}
		conds = append(conds, cond)
	}
	if conds == nil {
		conds = []any{}
	}
	raw, _ := json.Marshal(map[string]any{"and": conds}, json.Deterministic(true))
	return raw, names
}

// literal is s, from a query string, in f's form where the query string can say it: a reference to one object's
// records by its record's ID alone (customer=customer_01...).
func literal(f fields.Field, s string) any {
	switch f.Type {
	case fields.Number, fields.Duration, fields.Boolean:
		if v := jsontext.Value(s); v.IsValid() && (v.Kind() == '0' || v.Kind() == 't' || v.Kind() == 'f') {
			return v
		}
	case fields.Reference:
		if len(f.Settings.Targets) == 1 {
			return map[string]any{"object": f.Settings.Targets[0], "id": s}
		}
	default:
	}
	return s
}
