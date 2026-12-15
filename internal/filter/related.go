package filter

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/rpc"
)

// This file is the conditions that reach another record (docs/engineering/filters.md#compiling-to-sql): a has, which
// matches a record other records reference, and a path through a reference (customer.tier), which matches a record by
// the one it points at. Each reaches one hop. Within a service, each compiles to an EXISTS over the related table, in
// the same transaction, so the related table's own policies, the tenant's and the record level's, apply to it as to
// the list's. In another service, whose tables the owner can't read, the related object's owner is asked, through its
// client and as the caller, for the IDs that answer it (Resolve), at most MaxRelatedIDs, and the list filters by them.

// MaxRelatedIDs is the most IDs another service's answer to a related condition may hold: past it, the condition is
// refused, as too broad to carry across.
const MaxRelatedIDs = 10000

// ErrUnreachable is a Related saying a list can't reach an object: no such object, or none whose owner it can ask.
var ErrUnreachable = errors.New("filter: an object this list can't reach")

// Related is where another object's records are, for a has or a path through a reference: its definition in the
// workspace, and either its table in the list's own service (From, Where and Table, as a Listing names its own) or,
// in another service, IDs, which asks its owner through its client. Permission is the one reading its records:
// <object>:read when "" (a workspace's custom objects' records share records.record:read).
type Related struct {
	Definition Definition
	From       string
	Where      string
	Table      fields.Table
	IDs        IDs
	Permission string
}

// IDs asks another service, as the caller in ctx, for the IDs that answer a related condition (IDsQuery).
type IDs func(ctx context.Context, q IDsQuery) ([]uuid.UUID, error)

// IDsQuery is what a list asks the owner of another service's object, for a related condition: the IDs of Object's
// records matching Filter (a node, in its JSON form), or, with Via, the IDs of Target's records that at least Count of
// those reference through Via. TimeZone and AsOf are the list's context. An answer holds at most MaxRelatedIDs+1, so
// the list knows when there are too many.
type IDsQuery struct {
	Object   string         `json:"object"`
	Filter   jsontext.Value `json:"filter"`
	Via      string         `json:"via,omitzero"`
	Target   string         `json:"target,omitzero"`
	Count    int            `json:"count,omitzero"`
	TimeZone string         `json:"time_zone,omitzero"`
	AsOf     string         `json:"as_of,omitzero"`
}

// relation is a related condition, bound: a has, or a condition on a path through a reference.
type relation struct {
	has bool
	// object is the related object's key, r where its records are, and alias what the related table is called in
	// the compiled condition.
	object string
	r      Related
	alias  string
	// via is a has's reference field on the related object to this one, or a path's on this object to the related
	// one; custom says it's a custom field, kept in the index table.
	via    fields.Field
	custom bool
	// self is this object's key; where the condition on the related records, bound to their object; count how many a
	// has asks for.
	self  string
	where checked
	count int
	// raw is the condition as the related object's owner is asked it, path where it is in the filter (where a
	// problem with what's asked goes, beneath at), and zone and asOf the filter's context.
	raw              jsontext.Value
	path, at         string
	zone, asOf       string
	ids              []string
	resolved, remote bool
	// negated is a path's neq or not_in, bound as its eq or in and compiled as its negation: as people mean it, a
	// record with no related record, or one out of reach, isn't "equal" to anything, so it matches.
	negated bool
}

// relate is where object's records are, and whether the caller may reach them, a problem at path when not.
func (b binder) relate(object, path string) (Related, bool) {
	r, err := b.related(object)
	switch {
	case errors.Is(err, ErrUnreachable):
		b.add(path, "isn't an object this list can reach")
		return r, false
	case err != nil:
		*b.err = err
		return r, false
	case r.IDs == nil && r.From == "":
		b.add(path, "isn't an object this list can reach")
		return r, false
	case !b.access.Holds(cmp.Or(r.Permission, object+":"+string(access.Read))):
		// As a field the caller can't read can't be filtered on: what they can't see can't be asked about.
		b.add(path, "can't be reached: reading its records takes "+cmp.Or(r.Permission, object+":read"))
		return r, false
	}
	return r, true
}

// sub is a binder for a related object's condition: its definition, reaching no further.
func (b binder) sub(r Related) binder {
	s := b
	s.def, s.related = r.Definition.Object, nil
	if r.Definition.Prefix != nil {
		s.who.Prefix = r.Definition.Prefix
	}
	return s
}

func (b binder) newRelation(r Related, object string) *relation {
	*b.relations++
	zone := b.ctx.TimeZone
	return &relation{object: object, r: r, alias: "r" + strconv.Itoa(*b.relations), self: b.def.Key, count: 1,
		zone: zone, asOf: b.ctx.AsOf, remote: r.IDs != nil}
}

// has binds a has at path: its object one the caller may read, its via a filterable reference of that object's to
// this one that they may read, and its where a filter on that object.
func (b binder) has(h Has, path string) *relation {
	if b.related == nil {
		b.add(path, "can't be used here: related records' conditions need a read, which only a list makes")
		return nil
	}
	r, ok := b.relate(h.Object, pointer(path, "object"))
	if !ok {
		return nil
	}
	rel := b.newRelation(r, h.Object)
	rel.has, rel.path, rel.at = true, path, pointer(path, "where")
	def := r.Definition.Object
	via, found := def.Field(h.Via)
	switch {
	case !found || via.Archived:
		b.add(pointer(path, "via"), "isn't a field of "+h.Object)
		return nil
	case via.Type != fields.Reference || !slices.Contains(via.Settings.Targets, b.def.Key):
		b.add(pointer(path, "via"), "must be a reference field of "+h.Object+"'s to this object")
		return nil
	case !via.Filterable || !readable(def, b.access, via):
		b.add(pointer(path, "via"), "can't be filtered on: it isn't filterable")
		return nil
	}
	rel.via, rel.custom = via, !slices.ContainsFunc(def.Fields, func(g fields.Field) bool { return g.Key == via.Key })
	where := All()
	if h.Where != nil {
		where = *h.Where
	}
	rel.where = b.sub(r).bind(where, rel.at)
	if h.Count != nil {
		rel.count = h.Count.Gte
	}
	rel.raw, _ = json.Marshal(where, json.Deterministic(true))
	return rel
}

// path binds a condition on a path through a reference, at path: its first part a filterable reference of this
// object's, to one object, that the caller may read; its second a condition on that object's field.
func (b binder) path(n Node, path string) *relation {
	at := pointer(path, "field")
	name, rest, _ := strings.Cut(n.Field, ".")
	if b.related == nil {
		b.add(at, "can't reach through a reference here: name one of this object's own fields")
		return nil
	}
	if strings.Contains(rest, ".") {
		b.add(at, "reaches one hop: a reference, then one of its record's fields")
		return nil
	}
	f, ok := b.def.Field(name)
	switch {
	case !ok || f.Archived:
		b.add(at, "isn't a field of this object")
		return nil
	case f.Type != fields.Reference:
		b.add(at, "can't reach through "+name+": it isn't a reference")
		return nil
	case !f.Filterable || !readable(b.def, b.access, f):
		b.add(at, "can't be filtered on: it isn't filterable")
		return nil
	case len(f.Settings.Targets) != 1:
		b.add(at, "can't reach through "+name+": it points at more than one object")
		return nil
	}
	target := f.Settings.Targets[0]
	r, ok := b.relate(target, at)
	if !ok {
		return nil
	}
	rel := b.newRelation(r, target)
	rel.path, rel.at = path, path
	rel.via, rel.custom = f, !slices.ContainsFunc(b.def.Fields, func(g fields.Field) bool { return g.Key == f.Key })
	cond := Node{Field: rest, Op: n.Op, Value: n.Value}
	switch n.Op {
	case fields.Neq:
		cond.Op, rel.negated = fields.Eq, true
	case fields.NotIn:
		cond.Op, rel.negated = fields.In, true
	default:
		// Every other operator reads as it's written.
	}
	rel.where = b.sub(r).bind(cond, path)
	rel.raw, _ = json.Marshal(cond, json.Deterministic(true))
	return rel
}

// sql compiles the relation for the list's table t: an EXISTS over the related table within the service, or, once
// Resolve has asked another service, a match against the IDs it answered; a negated path, its negation, where no
// related record (a null reference) counts as not matching.
func (r *relation) sql(t fields.Table, arg func(any) string) string {
	if r.negated {
		return "(NOT COALESCE(" + r.positive(t, arg) + ", false))"
	}
	return r.positive(t, arg)
}

// positive is the relation as it reads, a negated path's as its eq or in.
func (r *relation) positive(t fields.Table, arg func(any) string) string {
	alias := pgx.Identifier{t.Alias}.Sanitize()
	if r.remote {
		if !r.resolved {
			panic("filter: " + r.object + "'s condition compiled before Resolve asked its owner")
		}
		if r.has {
			return "(" + alias + ".id = ANY(" + arg(r.ids) + "::text[]::uuid[]))"
		}
		if !r.custom {
			return "(" + alias + "." + column(t, r.via.Key) + " = ANY(" + arg(r.ids) + "::text[]::uuid[]))"
		}
		labels := make([]string, 0, len(r.ids))
		for _, id := range r.ids {
			labels = append(labels, r.object+"/"+id)
		}
		return "EXISTS (" + r.mine(t, arg) + " AND l.text_value = ANY(" + arg(labels) + "::text[]))"
	}
	rt := r.r.Table
	rt.Alias = r.alias
	ra := pgx.Identifier{r.alias}.Sanitize()
	base := r.r.Where
	if base == "" {
		base = "TRUE"
	}
	// The related table under its own base condition, written with its own alias, renamed so it never meets the
	// list's.
	from := "(SELECT * FROM " + r.r.From + " " + pgx.Identifier{r.r.Table.Alias}.Sanitize() + " WHERE " + base +
		") " + ra
	var link string
	switch {
	case r.has && !r.custom:
		link = ra + "." + column(rt, r.via.Key) + " = " + alias + ".id"
	case r.has:
		link = "EXISTS (SELECT 1 FROM " + pgx.Identifier{rt.Index, "field_values"}.Sanitize() + " l WHERE " +
			"l.tenant_id = " + ra + ".tenant_id AND l.object = " + arg(rt.Object) + " AND l.field = " +
			arg(r.via.Key) + " AND l.record_id = " + ra + ".id AND l.text_value = " + arg(r.self+"/") + "::text || " +
			alias + ".id::text)"
	case !r.custom:
		link = ra + ".id = " + alias + "." + column(t, r.via.Key)
	default:
		link = "EXISTS (" + r.mine(t, arg) + " AND l.text_value = " + arg(r.object+"/") + "::text || " + ra + ".id::text)"
	}
	body := " FROM " + from + " WHERE " + link + " AND " + r.where.sql(rt, arg)
	if r.count > 1 {
		return "((SELECT count(*)" + body + ") >= " + arg(strconv.Itoa(r.count)) + "::text::int)"
	}
	return "EXISTS (SELECT 1" + body + ")"
}

// mine is the index table's rows of the list's record's reference field, a path's via, as l.
func (r *relation) mine(t fields.Table, arg func(any) string) string {
	alias := pgx.Identifier{t.Alias}.Sanitize()
	return "SELECT 1 FROM " + pgx.Identifier{t.Index, "field_values"}.Sanitize() + " l WHERE l.tenant_id = " + alias +
		".tenant_id AND l.object = " + arg(t.Object) + " AND l.field = " + arg(r.via.Key) + " AND l.record_id = " +
		alias + ".id"
}

// column is a built-in field's column on t, as an identifier.
func column(t fields.Table, key string) string {
	col, ok := t.Columns[key]
	if !ok || col.Name == "" {
		panic("filter: " + t.Object + "'s table names no column for its field " + key)
	}
	return pgx.Identifier{col.Name}.Sanitize()
}

// Resolve asks the owner of each other service's object the filter reaches, through its client and as the caller in
// ctx, for the IDs that answer its condition there, so SQL can compile it. A condition another service refuses is a
// problem where it is in the filter; one that answers more than MaxRelatedIDs is refused as too broad. Within a
// service there's nothing to ask: its conditions compile to SQL as they are.
func (c Checked) Resolve(ctx context.Context) error {
	var ps fields.Problems
	for _, r := range c.relations() {
		if !r.remote {
			continue
		}
		q := IDsQuery{Object: r.object, Filter: r.raw, TimeZone: r.zone, AsOf: r.asOf}
		if r.has {
			q.Via, q.Target, q.Count = r.via.Key, r.self, r.count
		}
		ids, err := r.r.IDs(ctx, q)
		if theirs, ok := errors.AsType[fields.Problems](err); ok {
			for _, p := range theirs {
				at := r.at
				if p.Path != "" {
					at = strings.TrimPrefix(at+"/"+p.Path, "/")
				}
				ps = append(ps, fields.Problem{Path: at, Message: p.Message})
			}
			continue
		}
		if err != nil {
			return err
		}
		if len(ids) > MaxRelatedIDs {
			ps = append(ps, fields.Problem{Path: r.path, Message: fmt.Sprintf("matches more than %d of %s's records: "+
				"narrow it, or use a segment", MaxRelatedIDs, r.object)})
			continue
		}
		r.ids = make([]string, 0, len(ids))
		for _, id := range ids {
			r.ids = append(r.ids, id.String())
		}
		r.resolved = true
	}
	if len(ps) > 0 {
		return ps
	}
	return nil
}

// relations are the filter's related conditions.
func (c Checked) relations() []*relation {
	var out []*relation
	var walk func(n checked)
	walk = func(n checked) {
		for _, m := range slices.Concat(n.and, n.or) {
			walk(m)
		}
		if n.not != nil {
			walk(*n.not)
		}
		if n.rel != nil {
			out = append(out, n.rel)
		}
	}
	walk(c.root)
	return out
}

// Answer answers another service's list asking about this one's object (IDsQuery), as the caller in ctx: the access
// their membership compiles to, the read permission held, the filter checked against the object as this list checks
// its own, and the query run in the tenant's transaction, so the tenant's and the record level's policies apply to it
// as to the list. Its own filter reaches no further. What's wrong with the query is fields.Problems, at its JSON
// Pointer in the filter, via, or none for the whole.
func (l Listing[T]) Answer(ctx context.Context, q IDsQuery) ([]uuid.UUID, error) {
	x := &lister[T]{Listing: l}
	if x.Budget == 0 {
		x.Budget = Budget
	}
	notListed := fields.Problems{{Message: "isn't an object this service lists"}}
	if l.Objects != "" {
		y, of, err := x.of(ctx, q.Object)
		if err != nil {
			return nil, notListed
		}
		x, ctx = y, of
	}
	ctx = withAccess(ctx)
	a, _ := access.FromContext(ctx)
	object := x.Table.Object
	switch {
	case q.Object != object:
		return nil, notListed
	case !a.Holds(x.readPermission()):
		return nil, fields.Problems{{Message: "can't be reached: reading its records takes " + x.readPermission()}}
	}
	d, err := x.definition(ctx)
	if status, ok := errors.AsType[huma.StatusError](err); ok && status.GetStatus() == http.StatusNotFound {
		return nil, notListed
	}
	if err != nil {
		return nil, err
	}
	raw := q.Filter
	if len(raw) == 0 || raw.Kind() == 'n' {
		raw = jsontext.Value(`{"and":[]}`)
	}
	n, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	zone := q.TimeZone
	if zone == "" {
		zone = "UTC"
	}
	c, err := Check(n, d.Object, a, Context{TimeZone: zone, AsOf: q.AsOf, Prefix: d.Prefix})
	if err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	alias := pgx.Identifier{x.Table.Alias}.Sanitize()
	sel, join := alias+".id", ""
	if q.Via != "" {
		f, ok := d.Object.Field(q.Via)
		switch {
		case !ok || f.Archived || f.Type != fields.Reference || !slices.Contains(f.Settings.Targets, q.Target):
			return nil, fields.Problems{{Path: "via", Message: "must be a reference field of " + object + "'s to " +
				q.Target}}
		case !f.Filterable || !readable(d.Object, a, f):
			return nil, fields.Problems{{Path: "via", Message: "can't be filtered on: it isn't filterable"}}
		}
		if slices.ContainsFunc(d.Object.Fields, func(g fields.Field) bool { return g.Key == f.Key }) {
			sel = alias + "." + column(x.Table, f.Key)
		} else {
			sel = "split_part(l.text_value, '/', 2)::uuid"
			join = " JOIN " + pgx.Identifier{x.Table.Index, "field_values"}.Sanitize() + " l ON l.tenant_id = " +
				alias + ".tenant_id AND l.object = " + arg(object) + " AND l.field = " + arg(f.Key) +
				" AND l.record_id = " + alias + ".id AND starts_with(l.text_value, " + arg(q.Target+"/") + ")"
		}
	}
	where, fargs := c.SQL(x.Table, len(args)+1)
	args = append(args, fargs...)
	stmt := "SELECT " + sel + "::text FROM " + x.From + " " + alias + join + " WHERE (" + x.base() + ") AND " + where +
		" AND " + sel + " IS NOT NULL GROUP BY 1 HAVING count(*) >= " + arg(strconv.Itoa(max(q.Count, 1))) +
		"::text::int LIMIT " + strconv.Itoa(MaxRelatedIDs+1)
	var ids []uuid.UUID
	err = x.InTenant(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = "+strconv.FormatInt(x.Budget.Milliseconds(),
			10)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, stmt, args...)
		if err != nil {
			return err
		}
		texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		ids = make([]uuid.UUID, 0, len(texts))
		for _, s := range texts {
			id, err := uuid.Parse(s)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "57014" { // the budget
		return nil, fields.Problems{{Path: c.suspect(), Message: "is too broad to answer in time: narrow it"}}
	}
	return ids, err
}

// withAccess is ctx carrying the access its membership compiles to, as the edge compiles a request's, when it carries
// none: a call from another service brings the caller's membership in its service token, never their access.
func withAccess(ctx context.Context) context.Context {
	if _, ok := access.FromContext(ctx); ok {
		return ctx
	}
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return ctx
	}
	a := access.Compile(m)
	if p, ok := auth.PrincipalFrom(ctx); ok && !p.AsWorkspace() {
		a.User = p.User
	}
	return access.WithAccess(ctx, a)
}

// IDsPath is the internal endpoint a service with lists answers other services' related conditions at (ServeIDs):
// IDsQuery in; idsAnswer out, 200.
const IDsPath = "/filter-ids"

// idsAnswer is an IDsQuery's answer: the IDs, or what's wrong with the query. A query that can't run is an answer,
// not a failure, so it's 200 either way, and a retry never asks again what's sure to fail the same.
type idsAnswer struct {
	IDs      []uuid.UUID `json:"ids"`
	Problems []problem   `json:"problems,omitzero"`
}

type problem struct {
	Path    string `json:"path,omitzero"`
	Message string `json:"message"`
}

// ServeIDs serves IDsPath on a service's internal handler, for its objects' lists, by object key (each its
// Listing's Answer), or, for a list of many objects, by its pattern (custom.*), behind the service token whose assertion is the caller another service's list acts for.
func ServeIDs(answers map[string]IDs) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q IDsQuery
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxBody), &q); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		answer, ok := answers[q.Object]
		if !ok {
			// A list of many objects answers for its pattern's (custom.*).
			answer, ok = answers[fields.Namespace(q.Object)+".*"]
		}
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ids, err := answer(r.Context(), q)
		out := idsAnswer{IDs: ids}
		if ps, ok := errors.AsType[fields.Problems](err); ok {
			out.IDs = []uuid.UUID{}
			for _, p := range ps {
				out.Problems = append(out.Problems, problem{Path: p.Path, Message: p.Message})
			}
		} else if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, out)
	})
}

// RemoteIDs is IDs through c, the client of the service owning the object, at its IDsPath: what a service's client
// package hands a list for its objects.
func RemoteIDs(c *rpc.Client) IDs {
	return func(ctx context.Context, q IDsQuery) ([]uuid.UUID, error) {
		var out idsAnswer
		status, err := c.Post(ctx, IDsPath, q, &out)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("filter: %s's IDs: %d", q.Object, status)
		case len(out.Problems) > 0:
			ps := make(fields.Problems, 0, len(out.Problems))
			for _, p := range out.Problems {
				ps = append(ps, fields.Problem{Path: p.Path, Message: p.Message})
			}
			return nil, ps
		}
		return out.IDs, nil
	}
}
