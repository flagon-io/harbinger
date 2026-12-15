// Package filter is the one filter language (docs/engineering/filters.md): a JSON tree of groups and conditions that
// everything selecting records speaks, read (Parse), bound to an object's definition and the caller's access (Check),
// then compiled to SQL for a list (Checked.SQL) or matched against a document in memory (Checked.Match), which agree.
//
// It knows no field type. The operators a field takes, the value each takes, and how each compiles and matches are
// its type's, in internal/fields; this package reads the tree, checks its limits, binds each condition to its field
// and the caller, and joins what the types compile.
package filter

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/fields"
)

// The limits on a filter, each past which it's refused.
const (
	MaxConditions = 50
	MaxDepth      = 5
	MaxValues     = 500
	MaxText       = 1000
	MaxBytes      = 64 << 10
	// MaxRelated is the most related-record (has) and reference-path (customer.tier) conditions in one filter.
	MaxRelated = 3
)

// Node is a filter: a group, And, Or or Not; a condition on a field, Field, Op and Value, the field one of the
// object's own or a path through one of its references to the record it points at (customer.tier); or a condition on
// related records, Has. Parse makes sure it's exactly one of them. An empty And is the filter that matches everything.
type Node struct {
	And   []Node          `json:"and,omitzero"`
	Or    []Node          `json:"or,omitzero"`
	Not   *Node           `json:"not,omitzero"`
	Field string          `json:"field,omitzero"`
	Op    fields.Operator `json:"op,omitzero"`
	Value jsontext.Value  `json:"value,omitzero"`
	Has   *Has            `json:"has,omitzero"`
}

// Has matches a record that records of another object reference through their field Via, at least one of them, or
// Count's at least, matching Where (every one of them when it's nil): "has an unpaid invoice". It reaches one hop:
// Where names the related object's own fields, never another Has or a path.
type Has struct {
	Object string `json:"object"`
	Via    string `json:"via"`
	Where  *Node  `json:"where,omitzero"`
	Count  *Count `json:"count,omitzero"`
}

// Count is how many related records a Has asks for: at least Gte.
type Count struct {
	Gte int `json:"gte"`
}

// All is the filter that matches everything: {"and": []}.
func All() Node { return Node{And: []Node{}} }

// Parse reads a node's shape: its groups and conditions, and the limits on them. Nothing about any object yet: Check
// binds it to one. What's wrong is fields.Problems, every one, each at its JSON Pointer below the node (and/2/value).
func Parse(raw jsontext.Value) (Node, error) {
	var ps fields.Problems
	if len(raw) > MaxBytes {
		return Node{}, fields.Problems{{Message: fmt.Sprintf("must be at most %d KB", MaxBytes>>10)}}
	}
	p := parser{ps: &ps}
	n := p.node(raw, "", 0)
	if p.conditions > MaxConditions {
		ps = append(ps, fields.Problem{Message: fmt.Sprintf("must have at most %d conditions", MaxConditions)})
	}
	if p.related > MaxRelated {
		ps = append(ps, fields.Problem{Message: fmt.Sprintf("must have at most %d related-record or reference-path "+
			"conditions", MaxRelated)})
	}
	if len(ps) > 0 {
		return Node{}, ps
	}
	return n, nil
}

type parser struct {
	ps         *fields.Problems
	conditions int
	// related counts has and paths; inHas is reading a has's where, which reaches no further.
	related int
	inHas   bool
}

func (p *parser) add(path, format string, args ...any) {
	*p.ps = append(*p.ps, fields.Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

// node reads raw at path, depth groups deep.
func (p *parser) node(raw jsontext.Value, path string, depth int) Node {
	var members map[string]jsontext.Value
	if raw.Kind() != '{' || json.Unmarshal(raw, &members) != nil {
		p.add(path, "must be a group (and, or, not) or a condition (field, op, value)")
		return Node{}
	}
	var group, condition []string
	for _, key := range slices.Sorted(maps.Keys(members)) {
		switch key {
		case "and", "or", "not", "has":
			group = append(group, key)
		case "field", "op", "value":
			condition = append(condition, key)
		case "did":
			p.add(pointer(path, key), "is reserved for conditions on tracked events")
		default:
			p.add(pointer(path, key), "isn't part of a filter: a group is and, or or not; a condition field, op "+
				"and value")
		}
	}
	switch {
	case len(group)+len(condition) == 0:
		if len(members) == 0 {
			p.add(path, "must be a group (and, or, not) or a condition (field, op, value)")
		}
		return Node{}
	case len(group) > 0 && len(condition) > 0, len(group) > 1:
		p.add(path, "must be one group (and, or, not) or one condition (field, op, value, or has), not both")
		return Node{}
	case len(group) == 1 && group[0] == "has":
		return p.has(members["has"], pointer(path, "has"), depth+1)
	case len(group) == 1:
		return p.group(group[0], members[group[0]], path, depth+1)
	}
	return p.condition(members, path)
}

func (p *parser) group(key string, raw jsontext.Value, path string, depth int) Node {
	at := pointer(path, key)
	if depth > MaxDepth {
		p.add(at, "nests too deep: at most %d groups", MaxDepth)
		return Node{}
	}
	if key == "not" {
		n := p.node(raw, at, depth)
		return Node{Not: &n}
	}
	var list []jsontext.Value
	if raw.Kind() != '[' || json.Unmarshal(raw, &list) != nil {
		p.add(at, "must be a list of nodes")
		return Node{}
	}
	if len(list) == 0 && (key != "and" || path != "") { // only the whole filter may be {"and": []}
		p.add(at, "must have at least one node")
		return Node{}
	}
	nodes := make([]Node, 0, len(list))
	for i, item := range list {
		nodes = append(nodes, p.node(item, pointer(at, strconv.Itoa(i)), depth))
	}
	if key == "and" {
		return Node{And: nodes}
	}
	return Node{Or: nodes}
}

func (p *parser) condition(members map[string]jsontext.Value, path string) Node {
	p.conditions++
	var n Node
	if json.Unmarshal(members["field"], &n.Field) != nil || n.Field == "" {
		p.add(pointer(path, "field"), "is required: a field's key")
	}
	var op string
	if json.Unmarshal(members["op"], &op) != nil || op == "" {
		p.add(pointer(path, "op"), "is required: one of the field type's operators")
	}
	n.Op = fields.Operator(op)
	if strings.Contains(n.Field, ".") {
		if p.inHas {
			p.add(pointer(path, "field"), "reaches one hop: a related record's condition names its own fields")
		}
		p.related++
	}
	if v, ok := members["value"]; ok {
		n.Value = v.Clone()
		p.limits(v, pointer(path, "value"), true)
	}
	return n
}

// has reads a related records' condition at path, depth groups deep: its object, its via, its where (every related
// record when it's left out) and its count.
func (p *parser) has(raw jsontext.Value, path string, depth int) Node {
	p.conditions++
	p.related++
	if p.inHas {
		p.add(path, "reaches one hop: a related record's condition can't hold another")
		return Node{}
	}
	var in struct {
		Object string         `json:"object"`
		Via    string         `json:"via"`
		Where  jsontext.Value `json:"where"`
		Count  jsontext.Value `json:"count"`
	}
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil {
		p.add(path, `must be {"object", "via", "where"}, with "count" for at least so many`)
		return Node{}
	}
	h := &Has{Object: in.Object, Via: in.Via}
	if !fields.ValidObjectKey(in.Object) {
		p.add(pointer(path, "object"), "is required: the related object's key")
	}
	if !fields.ValidName(in.Via) {
		p.add(pointer(path, "via"), "is required: the related object's reference field to this one")
	}
	if len(in.Where) > 0 {
		if depth > MaxDepth {
			p.add(pointer(path, "where"), "nests too deep: at most %d groups", MaxDepth)
			return Node{}
		}
		p.inHas = true
		w := p.node(in.Where, pointer(path, "where"), depth)
		p.inHas = false
		h.Where = &w
	}
	if len(in.Count) > 0 {
		var c struct {
			Gte *int `json:"gte"`
		}
		if json.Unmarshal(in.Count, &c, json.RejectUnknownMembers(true)) != nil || c.Gte == nil || *c.Gte < 1 ||
			*c.Gte > MaxRelatedIDs {
			p.add(pointer(path, "count"), `must be {"gte": n}, n from 1 to %d`, MaxRelatedIDs)
		} else {
			h.Count = &Count{Gte: *c.Gte}
		}
	}
	return Node{Has: h}
}

// limits checks a value's lists and texts against the limits: top says it's the value itself, whose list may hold
// MaxValues.
func (p *parser) limits(raw jsontext.Value, path string, top bool) {
	switch raw.Kind() {
	case '"':
		var s string
		if json.Unmarshal(raw, &s) == nil && utf8.RuneCountInString(s) > MaxText {
			p.add(path, "must be at most %d characters", MaxText)
		}
	case '[':
		var list []jsontext.Value
		_ = json.Unmarshal(raw, &list)
		if top && len(list) > MaxValues {
			p.add(path, "must have at most %d values", MaxValues)
			return
		}
		for i, item := range list {
			p.limits(item, pointer(path, strconv.Itoa(i)), false)
		}
	case '{':
		var members map[string]jsontext.Value
		_ = json.Unmarshal(raw, &members)
		for k, v := range members {
			p.limits(v, pointer(path, k), false)
		}
	default:
	}
}

// pointer is path with one more JSON Pointer token, escaped.
func pointer(path, token string) string {
	token = strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
	if path == "" {
		return token
	}
	return path + "/" + token
}

// Context is what a filter is evaluated in, beside its node: a request's or a view's time_zone (an IANA name) and
// as_of (a date; today when empty). Now is the time it's evaluated at, now when zero; Prefix names each object's
// records' ID prefix, for a reference's value, rec for every object when nil. Related says where another object's
// records are, for a has or a path through a reference: nil where nothing else can be read, as in Match's places,
// which refuse both.
type Context struct {
	TimeZone string                               `json:"time_zone"`
	AsOf     string                               `json:"as_of,omitzero"`
	Now      time.Time                            `json:"-"`
	Prefix   func(object string) string           `json:"-"`
	Related  func(object string) (Related, error) `json:"-"`
}

// Document is what Match reads: a record's values by field key, each in its stored form.
type Document map[string]jsontext.Value

// Checked is a filter bound to an object's definition and a caller's access: every field one they may filter on,
// every value its type's, whoever's asking and today resolved. It compiles to SQL and matches in memory, the same.
type Checked struct {
	root checked
}

type checked struct {
	and, or []checked
	not     *checked
	// rel is a has, or a condition on a path through a reference.
	rel *relation
	// group: and, or, not, or "" for a condition.
	group  string
	field  string
	custom bool
	cond   fields.Condition
	// op and path are a condition's operator, and where it is in the node, as a JSON Pointer.
	op   fields.Operator
	path string
}

// Check binds a node to an object's definition and the caller's access: each field exists, is filterable, and may be
// read by the caller; each operator is its type's; each value is valid, normalized by the type; is_me, is_mine and
// {"today": n} are resolved for this caller in ctx. What's wrong is fields.Problems, every one, each at its JSON
// Pointer below the node, ctx's at time_zone or as_of.
//
// A field the caller may not read can't be filtered on, as though it weren't filterable, so its value can't be learned
// one condition at a time.
func Check(n Node, def fields.Object, a access.Access, ctx Context) (Checked, error) {
	var ps fields.Problems
	zone, err := time.LoadLocation(ctx.TimeZone)
	if err != nil || ctx.TimeZone == "" || ctx.TimeZone == "Local" {
		ps = append(ps, fields.Problem{Path: "time_zone", Message: "must be an IANA time zone, such as America/Chicago"})
		zone = time.UTC
	}
	if ctx.AsOf != "" {
		if _, err := time.Parse(time.DateOnly, ctx.AsOf); err != nil {
			ps = append(ps, fields.Problem{Path: "as_of", Message: "must be a date, such as 2027-01-04"})
		}
	}
	var hard error
	b := binder{def: def, access: a, ps: &ps, who: fields.Asking{User: a.User, Teams: a.Teams, Now: ctx.Now,
		Zone: zone, Prefix: ctx.Prefix}, related: ctx.Related, ctx: ctx, err: &hard, relations: new(int)}
	root := b.bind(n, "")
	if hard != nil {
		return Checked{}, hard
	}
	if len(ps) > 0 {
		return Checked{}, ps
	}
	return Checked{root: root}, nil
}

type binder struct {
	def    fields.Object
	access access.Access
	who    fields.Asking
	ps     *fields.Problems
	// related is where other objects' records are: nil where none may be read, and in a related condition's own,
	// which reaches no further. ctx is the filter's; err is a failure to learn where one is, not a problem with it.
	related func(object string) (Related, error)
	ctx     Context
	err     *error
	// relations counts the related conditions bound, naming each one's alias.
	relations *int
}

func (b binder) add(path, msg string) {
	*b.ps = append(*b.ps, fields.Problem{Path: path, Message: msg})
}

func (b binder) bind(n Node, path string) checked {
	switch {
	case n.Not != nil:
		inner := b.bind(*n.Not, pointer(path, "not"))
		return checked{group: "not", not: &inner}
	case n.And != nil, n.Or == nil && n.Has == nil && n.Field == "" && n.Op == "" && n.Value == nil: // the zero Node is All
		return checked{group: "and", and: b.list(n.And, pointer(path, "and"))}
	case n.Or != nil:
		return checked{group: "or", or: b.list(n.Or, pointer(path, "or"))}
	case n.Has != nil:
		return checked{rel: b.has(*n.Has, pointer(path, "has")), path: pointer(path, "has")}
	case strings.Contains(n.Field, "."):
		return checked{rel: b.path(n, path), path: path, field: n.Field, op: n.Op}
	}
	c := checked{field: n.Field, op: n.Op, path: path}
	f, ok := b.def.Field(n.Field)
	switch {
	case !ok || f.Archived:
		b.add(pointer(path, "field"), "isn't a field of this object")
		return c
	case !f.Filterable || !readable(b.def, b.access, f):
		b.add(pointer(path, "field"), "can't be filtered on: it isn't filterable")
		return c
	}
	c.custom = !slices.ContainsFunc(b.def.Fields, func(g fields.Field) bool { return g.Key == f.Key })
	cond, err := f.Condition(n.Op, n.Value, b.who)
	if err != nil {
		for _, p := range err.(fields.Problems) { //nolint:errorlint,forcetypeassert // Condition gives Problems
			at := path
			for token := range strings.SplitSeq(p.Path, ".") {
				at = pointer(at, token)
			}
			b.add(at, p.Message)
		}
		return c
	}
	c.cond = cond
	return c
}

// readable reports whether a holds what reading f of def takes: a restricted field's own permission.
func readable(def fields.Object, a access.Access, f fields.Field) bool {
	return !f.Restricted || a.Holds(def.Key+"."+f.Key+":read")
}

func (b binder) list(nodes []Node, path string) []checked {
	out := make([]checked, 0, len(nodes))
	for i, n := range nodes {
		out = append(out, b.bind(n, pointer(path, strconv.Itoa(i))))
	}
	return out
}

// SQL compiles a checked filter for the owner's table t to a boolean expression for its WHERE clause, its arguments
// numbered from next ($next, $next+1, …). Every value is a parameter, and every identifier is t's, which the owner
// registered, or the index table's: nothing a caller wrote becomes part of the statement. It only narrows: ANDed into
// a query run in the owner's database.InTenant, under the tenant's and the record level's policies, it can't reach a
// row the query couldn't without it.
func (c Checked) SQL(t fields.Table, next int) (where string, args []any) {
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(next+len(args)-1)
	}
	return c.root.sql(t, arg), args
}

func (c checked) sql(t fields.Table, arg func(any) string) string {
	join := func(nodes []checked, op, empty string) string {
		if len(nodes) == 0 {
			return empty
		}
		parts := make([]string, 0, len(nodes))
		for _, n := range nodes {
			parts = append(parts, n.sql(t, arg))
		}
		return "(" + strings.Join(parts, " "+op+" ") + ")"
	}
	switch c.group {
	case "and":
		return join(c.and, "AND", "TRUE")
	case "or":
		return join(c.or, "OR", "FALSE")
	case "not":
		return "(NOT " + c.not.sql(t, arg) + ")"
	}
	if c.rel != nil {
		return c.rel.sql(t, arg)
	}
	return c.cond.SQL(t, c.custom, arg)
}

// Match reports whether d, a record's stored values, meets the filter, as its SQL would select the record's row. A
// has or a path through a reference needs a read, which a document can't answer: Check refuses both where its
// Context has no Related, as Match's places don't, and one that's there anyway matches nothing.
func (c Checked) Match(d Document) bool { return c.root.match(d) }

func (c checked) match(d Document) bool {
	switch c.group {
	case "and":
		return !slices.ContainsFunc(c.and, func(n checked) bool { return !n.match(d) })
	case "or":
		return slices.ContainsFunc(c.or, func(n checked) bool { return n.match(d) })
	case "not":
		return !c.not.match(d)
	}
	if c.rel != nil {
		return false
	}
	return c.cond.Match(d[c.field])
}

// suspect is the condition most likely at fault when the filter takes too long, as a JSON Pointer in the node ("" for
// the whole of it): a related condition first, which reads another table, then a pattern, which no index serves, then
// a negation, which matches most rows, then the first condition.
func (c Checked) suspect() string {
	if rels := c.relations(); len(rels) > 0 {
		return rels[0].path
	}
	var all []checked
	var walk func(n checked)
	walk = func(n checked) {
		switch n.group {
		case "and", "or":
			for _, m := range slices.Concat(n.and, n.or) {
				walk(m)
			}
		case "not":
			walk(*n.not)
		default:
			all = append(all, n)
		}
	}
	walk(c.root)
	for _, ops := range [][]fields.Operator{{fields.Contains, fields.EndsWith, fields.StartsWith},
		{fields.Neq, fields.NotIn, fields.HasNone, fields.IsEmpty, fields.IsNotEmpty}} {
		if i := slices.IndexFunc(all, func(n checked) bool { return slices.Contains(ops, n.op) }); i >= 0 {
			return all[i].path
		}
	}
	if len(all) > 0 {
		return all[0].path
	}
	return ""
}
