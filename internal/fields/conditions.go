package fields

import (
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

// This file is how each type's filter operators behave (docs/engineering/filters.md#operators-by-field-type): the
// value each takes, normalized by the type as a write would be, how each compiles to SQL, against an app's typed
// column or the index table, and how each matches a value in memory. internal/filter knows no type: it binds a
// condition's field and hands the rest to Field.Condition.

// Asking is who's asking, and where and when: what a condition's value resolves against. A member field's is_me is
// User; a team field's is_mine is Teams, theirs and those below them, as access compiles them; a date relative to
// today is today in Zone, at Now.
type Asking struct {
	// User is the person asking, the zero UUID for a principal with none (a workspace's token).
	User  uuid.UUID
	Teams []uuid.UUID
	Now   time.Time
	Zone  *time.Location
	// Prefix names each object's records' ID prefix, for a reference's value: rec for every object when nil.
	Prefix func(object string) string
}

// Units are what in_last and in_next count in.
var Units = []string{"day", "week", "month", "quarter", "year"}

// The limits on a condition's value, beside the filter's own.
const (
	// MaxRelativeCount is the most units in_last and in_next reach.
	MaxRelativeCount = 1000
	// MaxRelativeDays is how far {"today": n} reaches either way: 100 years.
	MaxRelativeDays = 36500
)

// Condition is one condition on a field, checked against its type: its operator, and its value normalized and
// resolved, ready to compile to SQL (SQL) or to match a value in memory (Match), which agree.
type Condition struct {
	field Field
	op    Operator
	// values are what eq, in, a comparison or between compares with (one, the set, one, and two), and the set is_me,
	// is_mine and category_in resolve to.
	values []part
	// keys are has_any's, has_all's and has_none's options, and currency_in's currencies.
	keys []string
	// pattern is contains', starts_with's or ends_with's text, as given.
	pattern string
	// from and to are the days in_last and in_next cover: from inclusive, to exclusive.
	from, to time.Time
}

// negations are the operators that are another's opposite, empty values included: "not Closed" includes "no stage
// yet", as people mean it.
var negations = map[Operator]Operator{Neq: Eq, NotIn: In, HasNone: HasAny, IsNotEmpty: IsEmpty}

// noValue are the operators that take no value: whoever's asking, or emptiness.
var noValue = []Operator{IsEmpty, IsNotEmpty, IsMe, IsMine}

// Condition checks a condition on f: op must be one of its type's operators, and value (absent for an operator that
// takes none) what op takes, in the field's own JSON form, validated and normalized as a write would be. What's
// wrong is Problems, each at op, value, or a path below value (value.1.amount).
//
// A filter compares, so a value needn't be one a write would take today: bounds aren't checked, and an archived
// option or stage is a value records may still hold. Only a type the index table holds compiles here: the others'
// operators (long_text's contains, a point's within_distance) are search's projection's to run.
func (f Field) Condition(op Operator, value jsontext.Value, who Asking) (Condition, error) {
	c := Condition{field: f, op: op}
	if !slices.Contains(Operators(f.Type), op) {
		names := make([]string, 0, len(Operators(f.Type)))
		for _, o := range Operators(f.Type) {
			names = append(names, string(o))
		}
		return c, Problems{{Path: "op", Message: fmt.Sprintf("must be one of a %s field's operators: %s", f.Type,
			strings.Join(names, ", "))}}
	}
	if info, _ := Info(f.Type); !info.Filterable {
		// Its operators run where its values are indexed, search's projection, which compiles them itself.
		return c, Problems{{Path: "op", Message: fmt.Sprintf("can't filter a %s field in a list: search does", f.Type)}}
	}
	given := len(value) > 0 && value.Kind() != 'n'
	switch {
	case slices.Contains(noValue, op) && len(value) > 0:
		return c, Problems{{Path: "value", Message: "must be left out: " + string(op) + " takes none"}}
	case !slices.Contains(noValue, op) && !given:
		return c, Problems{{Path: "value", Message: "is required: use is_empty for no value"}}
	}
	loose := f.loosened()
	var err *errAt
	switch op {
	case Eq, Neq, Lt, Lte, Gt, Gte:
		var p part
		p, err = loose.operand(value, who)
		c.values = []part{p}
	case In, NotIn:
		c.values, err = loose.operands(value, who, 0)
	case Between:
		c.values, err = loose.operands(value, who, 2)
		if err == nil {
			if n, ok := compare(f.Type, c.values[0], c.values[1]); !ok {
				err = fail("1", "must be in the same %s as the first", sameWhat(f.Type))
			} else if n > 0 {
				err = fail("1", "must be no less than the first")
			}
		}
	case Contains, StartsWith, EndsWith:
		c.pattern, err = patternOf(value)
	case InLast, InNext:
		c.from, c.to, err = relative(f.Type, op, value, who)
	case CurrencyIn:
		c.keys, err = currenciesOf(f, value)
	case CategoryIn:
		c.values, err = categoriesOf(f, value)
	case HasAny, HasAll, HasNone:
		c.keys, err = optionsOf(f, value)
	case IsMe:
		if who.User == uuid.Nil() {
			return c, Problems{{Path: "op", Message: "needs a person asking: a workspace's token has none"}}
		}
		c.values = []part{{text: who.User.String()}}
	case IsMine:
		for _, t := range who.Teams {
			c.values = append(c.values, part{text: t.String()})
		}
	default: // is_empty and is_not_empty take nothing
	}
	if err != nil {
		return c, Problems{{Path: strings.TrimSuffix(join("value", err.path), "."), Message: err.msg}}
	}
	return c, nil
}

// loosened is f as a filter's values are read against it: no bounds, and every option and stage live.
func (f Field) loosened() Field {
	f.Settings.Min, f.Settings.Max = "", ""
	f.Settings.Options = slices.Clone(f.Settings.Options)
	for i := range f.Settings.Options {
		f.Settings.Options[i].Archived = false
	}
	f.Settings.Stages = slices.Clone(f.Settings.Stages)
	for i := range f.Settings.Stages {
		f.Settings.Stages[i].Archived = false
	}
	return f
}

func sameWhat(t Type) string {
	switch t {
	case Money:
		return "currency"
	case Rate:
		return "currency and unit"
	case Quantity:
		return "unit's dimension"
	default:
	}
	return "type"
}

// part is a value of a field, taken apart for comparing: a stored value's, or a condition's.
type part struct {
	// text is a text-like value as stored, a boolean's "true" or "false", and a reference's object/id.
	text string
	// id is a reference's record's ID.
	id string
	// num is a number's value, and money's, a rate's or a quantity's amount.
	num *big.Rat
	// at is a date's midnight in UTC, or a date and time's instant.
	at time.Time
	// label is money's currency, a rate's currency and unit ("USD hour"), or a quantity's unit, as the index table's
	// text_value holds them.
	label string
	// keys are a multi-select's options.
	keys []string
}

// operand reads raw as a value of f (loosened) to compare with, or, for a date or a date and time, {"today": n}.
func (f Field) operand(raw jsontext.Value, who Asking) (part, *errAt) {
	if (f.Type == Date || f.Type == DateTime) && raw.Kind() == '{' {
		var in struct {
			Today *int `json:"today"`
		}
		if json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil || in.Today == nil ||
			*in.Today < -MaxRelativeDays || *in.Today > MaxRelativeDays {
			return part{}, fail("", `must be a date, or {"today": n}, n days from today, at most %d either way`,
				MaxRelativeDays)
		}
		day := today(who).AddDate(0, 0, *in.Today)
		if f.Type == Date {
			return part{at: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)}, nil
		}
		return part{at: day}, nil
	}
	v, _, err := normalize(f, raw, Env{Prefix: who.Prefix})
	if err != nil {
		return part{}, err
	}
	if v == nil {
		return part{}, fail("", "must have a value: use is_empty for none")
	}
	stored, e := json.Marshal(v, json.Deterministic(true))
	if e != nil {
		return part{}, fail("", "can't be read")
	}
	p, _ := decompose(f.Type, stored)
	return p, nil
}

// operands reads a list of values: n of them, or, when n is 0, at least one.
func (f Field) operands(raw jsontext.Value, who Asking, n int) ([]part, *errAt) {
	var list []jsontext.Value
	if raw.Kind() != '[' || json.Unmarshal(raw, &list) != nil {
		if n == 2 {
			return nil, fail("", "must be [from, to]")
		}
		return nil, fail("", "must be a list of values")
	}
	switch {
	case n == 0 && len(list) == 0:
		return nil, fail("", "must have at least one value")
	case n > 0 && len(list) != n:
		return nil, fail("", "must be [from, to]")
	}
	out := make([]part, 0, len(list))
	for i, raw := range list {
		p, err := f.operand(raw, who)
		if err != nil {
			return nil, fail(strings.TrimSuffix(join(strconv.Itoa(i), err.path), "."), "%s", err.msg)
		}
		out = append(out, p)
	}
	return out, nil
}

// today is the day it is where who is: its midnight there.
func today(who Asking) time.Time {
	zone := who.Zone
	if zone == nil {
		zone = time.UTC
	}
	now := who.Now
	if now.IsZero() {
		now = time.Now()
	}
	y, m, d := now.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, zone)
}

// relative is the days in_last and in_next cover, from inclusive to exclusive: in_last from count units before today
// through today, in_next from today through count units after it, each whole day in who's zone. A date's are midnights
// in UTC, as dates are stored; a date and time's the instants those days start where who is.
func relative(t Type, op Operator, raw jsontext.Value, who Asking) (from, to time.Time, err *errAt) {
	var in struct {
		Count *int   `json:"count"`
		Unit  string `json:"unit"`
	}
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil || in.Count == nil {
		return from, to, fail("", `must be {"count": n, "unit": …}`)
	}
	if *in.Count < 1 || *in.Count > MaxRelativeCount {
		return from, to, fail("count", "must be from 1 to %d", MaxRelativeCount)
	}
	if !slices.Contains(Units, in.Unit) {
		return from, to, fail("unit", "must be one of %s", strings.Join(Units, ", "))
	}
	n := *in.Count
	shift := func(d time.Time, n int) time.Time {
		switch in.Unit {
		case "week":
			return d.AddDate(0, 0, 7*n)
		case "month":
			return d.AddDate(0, n, 0)
		case "quarter":
			return d.AddDate(0, 3*n, 0)
		case "year":
			return d.AddDate(n, 0, 0)
		}
		return d.AddDate(0, 0, n)
	}
	day := today(who)
	if op == InLast {
		from, to = shift(day, -n), day.AddDate(0, 0, 1)
	} else {
		from, to = day, shift(day, n).AddDate(0, 0, 1)
	}
	if t == Date {
		utc := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC) }
		from, to = utc(from), utc(to)
	}
	return from, to, nil
}

func stringList(raw jsontext.Value, what string) ([]string, *errAt) {
	var list []string
	if raw.Kind() != '[' || json.Unmarshal(raw, &list) != nil {
		return nil, fail("", "must be a list of %s", what)
	}
	if len(list) == 0 {
		return nil, fail("", "must have at least one value")
	}
	return list, nil
}

func patternOf(raw jsontext.Value) (string, *errAt) {
	s, err := str(raw)
	if err != nil {
		return "", err
	}
	s = norm.NFC.String(strings.TrimSpace(s))
	if s == "" {
		return "", fail("", "must have some text")
	}
	return s, nil
}

func currenciesOf(f Field, raw jsontext.Value) ([]string, *errAt) {
	list, err := stringList(raw, "currencies")
	if err != nil {
		return nil, err
	}
	for i, c := range list {
		allowed := (f.Settings.Currency == "" || c == f.Settings.Currency) &&
			(len(f.Settings.Currencies) == 0 || slices.Contains(f.Settings.Currencies, c))
		if _, ok := currencyScale(c); !ok || !allowed {
			return nil, fail(strconv.Itoa(i), "must be a currency the field allows")
		}
	}
	return dedupe(list), nil
}

func categoriesOf(f Field, raw jsontext.Value) ([]part, *errAt) {
	list, err := stringList(raw, "categories")
	if err != nil {
		return nil, err
	}
	for i, c := range list {
		if !slices.Contains(Categories, c) {
			return nil, fail(strconv.Itoa(i), "must be one of %s", strings.Join(Categories, ", "))
		}
	}
	var out []part
	for _, st := range f.Settings.Stages {
		if slices.Contains(list, st.Category) {
			out = append(out, part{text: st.Key})
		}
	}
	return out, nil
}

func optionsOf(f Field, raw jsontext.Value) ([]string, *errAt) {
	list, err := stringList(raw, "its options' keys")
	if err != nil {
		return nil, err
	}
	for i, k := range list {
		if !slices.ContainsFunc(f.Settings.Options, func(o Option) bool { return o.Key == k }) {
			return nil, fail(strconv.Itoa(i), "must be one of its options' keys")
		}
	}
	return dedupe(list), nil
}

func dedupe(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

// decompose takes a stored value of a field of t apart, and reports whether there was one.
func decompose(t Type, stored jsontext.Value) (part, bool) {
	var p part
	if len(stored) == 0 || stored.Kind() == 'n' {
		return p, false
	}
	var s string
	switch t {
	case Number, Duration:
		r, ok := new(big.Rat).SetString(string(stored))
		p.num = r
		return p, ok
	case Decimal, Percentage:
		_ = json.Unmarshal(stored, &s)
		r, ok := new(big.Rat).SetString(s)
		p.num = r
		return p, ok
	case Boolean:
		p.text = string(stored)
		return p, true
	case Date, DateTime:
		_ = json.Unmarshal(stored, &s)
		layout := time.RFC3339Nano
		if t == Date {
			layout = time.DateOnly
		}
		at, err := time.Parse(layout, s)
		p.at = at.UTC()
		return p, err == nil
	case Money, Rate:
		var m storedMoney
		_ = json.Unmarshal(stored, &m)
		r, ok := new(big.Rat).SetString(m.Amount)
		p.num, p.label = r, strings.TrimSpace(m.Currency+" "+m.Per)
		return p, ok
	case Quantity:
		var q storedQuantity
		_ = json.Unmarshal(stored, &q)
		r, ok := new(big.Rat).SetString(q.Value)
		p.num, p.label = r, q.Unit
		return p, ok
	case Reference:
		var r storedRef
		_ = json.Unmarshal(stored, &r)
		p.text, p.id = r.Object+"/"+r.ID, r.ID
		return p, r.ID != ""
	case MultiSelect:
		_ = json.Unmarshal(stored, &p.keys)
		return p, len(p.keys) > 0
	default: // text, long_text, rich_text, email, phone, url, select, status, member, team: a string
	}
	_ = json.Unmarshal(stored, &s)
	p.text = s
	return p, s != ""
}

// base is a quantity's value in its dimension's base unit, and the dimension.
func base(p part) (*big.Rat, string) {
	u, ok := units[p.label]
	if !ok || p.num == nil {
		return nil, ""
	}
	factor, _ := new(big.Rat).SetString(u.Factor)
	return new(big.Rat).Mul(p.num, factor), u.Dimension
}

// compare orders a and b, values of a field of t, and reports whether they can be ordered at all: money only within
// a currency, a rate within a currency and unit, a quantity within a dimension.
func compare(t Type, a, b part) (int, bool) {
	switch t {
	case Number, Decimal, Percentage, Duration:
		return a.num.Cmp(b.num), true
	case Date, DateTime:
		return a.at.Compare(b.at), true
	case Money, Rate:
		if a.label != b.label {
			return 0, false
		}
		return a.num.Cmp(b.num), true
	case Quantity:
		x, dx := base(a)
		y, dy := base(b)
		if x == nil || y == nil || dx != dy {
			return 0, false
		}
		return x.Cmp(y), true
	default:
	}
	return 0, false
}

// same reports whether a and b, values of a field of t, are equal.
func same(t Type, a, b part) bool {
	if n, ok := compare(t, a, b); ok {
		return n == 0
	}
	switch t {
	case Money, Rate, Quantity:
		return false // in another currency, unit or dimension
	default:
	}
	return a.text == b.text
}

// positive is the condition c negates, and whether it negates one: neq's eq, not_in's in.
func (c Condition) positive() (Condition, bool) {
	op, ok := negations[c.op]
	if !ok {
		return c, false
	}
	c.op = op
	return c, true
}

// Match reports whether stored, a value of the condition's field in its stored form (nil or null for none), meets the
// condition, as its SQL does.
func (c Condition) Match(stored jsontext.Value) bool {
	if pos, neg := c.positive(); neg {
		return !pos.Match(stored)
	}
	p, ok := decompose(c.field.Type, stored)
	if c.op == IsEmpty {
		return !ok
	}
	if !ok {
		return false
	}
	t := c.field.Type
	switch c.op {
	case Eq, In, IsMe, IsMine, CategoryIn:
		return slices.ContainsFunc(c.values, func(o part) bool { return same(t, p, o) })
	case Lt, Lte, Gt, Gte:
		n, ok := compare(t, p, c.values[0])
		return ok && holds(c.op, n)
	case Between:
		lo, ok1 := compare(t, p, c.values[0])
		hi, ok2 := compare(t, p, c.values[1])
		return ok1 && ok2 && lo >= 0 && hi <= 0
	case Contains, StartsWith, EndsWith:
		text, pattern := strings.ToLower(p.text), strings.ToLower(c.pattern)
		switch c.op {
		case StartsWith:
			return strings.HasPrefix(text, pattern)
		case EndsWith:
			return strings.HasSuffix(text, pattern)
		default:
		}
		return strings.Contains(text, pattern)
	case InLast, InNext:
		return !p.at.Before(c.from) && p.at.Before(c.to)
	case CurrencyIn:
		return slices.Contains(c.keys, p.label)
	case HasAny:
		return slices.ContainsFunc(p.keys, func(k string) bool { return slices.Contains(c.keys, k) })
	case HasAll:
		return !slices.ContainsFunc(c.keys, func(k string) bool { return !slices.Contains(p.keys, k) })
	default:
	}
	return false
}

func holds(op Operator, n int) bool {
	switch op {
	case Lt:
		return n < 0
	case Lte:
		return n <= 0
	case Gt:
		return n > 0
	default:
	}
	return n >= 0
}

// Table is where a list reads an object's records, for compiling a filter: the owner's table, by its alias in the
// owner's query, which has an id and a tenant_id column; each built-in field's typed column; the schema whose
// field_values (Migrations) holds the custom fields' filterable values; and the jsonb column holding each record's
// custom values whole.
type Table struct {
	// Alias is the table's alias in the owner's query: t, for FROM example.notes t.
	Alias string
	// Object is the object's key, as the index table's rows name it.
	Object string
	// Columns are the built-in fields' columns, by field key.
	Columns map[string]Column
	// Index is the schema of the index table: the owner's own.
	Index string
	// Values is the table's jsonb column of the record's custom values in their stored forms (custom_fields), which
	// a custom text's contains, starts_with and ends_with read: the index table keeps a text's first 200 characters,
	// and a pattern must reach the whole of it.
	Values string
}

// Column is a built-in field's typed column on the owner's table: text for text, email, phone, url, select and
// status; bigint for number and duration; numeric for decimal and percentage, and money's, a quantity's and a rate's
// amount; boolean, date and timestamptz for their types; uuid for a member, a team or a reference (its record's ID);
// and text[] for a multi-select. A type with parts names their columns too, set whenever the amount is.
type Column struct {
	Name string
	// Currency is money's and a rate's currency's column.
	Currency string
	// Unit is a quantity's unit's column, and a rate's unit's (what it's per).
	Unit string
}

// place is where a condition's SQL reads the field's value: a built-in column's expressions, or an index table row's.
type place struct {
	index bool
	// value is the value's own expression: its text, its number or its time.
	value string
	// label is money's, a rate's or a quantity's currency or unit, as the index table's text_value holds them.
	label string
	// present is true where the value has one: a column not null.
	present string
}

// SQL compiles the condition to a boolean expression that's never null, adding its values as parameters through arg
// (which returns each one's placeholder): against the field's column in t when it's a built-in field, or, when custom,
// against its rows in t's index table, by the object's and the field's keys, also parameters; a custom text's
// pattern (contains, starts_with, ends_with) against its whole value in t's Values, by the field's key. Nothing given
// in a condition ever becomes part of the statement but through arg.
func (c Condition) SQL(t Table, custom bool, arg func(any) string) string {
	if pos, neg := c.positive(); neg {
		return "NOT " + pos.SQL(t, custom, arg)
	}
	alias := pgx.Identifier{t.Alias}.Sanitize()
	if custom && (c.op == Contains || c.op == StartsWith || c.op == EndsWith) {
		if t.Values == "" {
			panic("fields: " + t.Object + "'s table names no column of its custom values")
		}
		whole := "(" + alias + "." + pgx.Identifier{t.Values}.Sanitize() + " ->> " + arg(c.field.Key) + ")"
		return "(" + whole + " IS NOT NULL AND " + c.pred(place{value: whole}, arg) + ")"
	}
	if custom {
		rows := "SELECT 1 FROM " + pgx.Identifier{t.Index, "field_values"}.Sanitize() + " v WHERE v.tenant_id = " +
			alias + ".tenant_id AND v.object = " + arg(t.Object) + " AND v.field = " + arg(c.field.Key) +
			" AND v.record_id = " + alias + ".id"
		switch c.op {
		case IsEmpty:
			return "NOT EXISTS (" + rows + ")"
		case HasAll:
			return "(SELECT count(DISTINCT v.text_value) FROM " + strings.TrimPrefix(rows, "SELECT 1 FROM ") +
				" AND v.text_value = ANY(" + arg(c.keys) + "::text[])) = " + arg(strconv.Itoa(len(c.keys))) + "::text::int"
		default:
		}
		p := place{index: true, value: "v.text_value", label: "v.text_value"}
		switch c.field.Type {
		case Number, Decimal, Percentage, Duration, Money, Rate, Quantity:
			p.value = "v.number_value"
		case Date, DateTime:
			p.value = "v.time_value"
		default:
		}
		return "EXISTS (" + rows + " AND " + c.pred(p, arg) + ")"
	}
	col, ok := t.Columns[c.field.Key]
	if !ok || col.Name == "" {
		panic("fields: " + t.Object + "'s table names no column for its field " + c.field.Key)
	}
	name := alias + "." + pgx.Identifier{col.Name}.Sanitize()
	p := place{value: name, present: name + " IS NOT NULL"}
	also := func(column string) string {
		if column == "" {
			panic("fields: " + t.Object + "'s table names no column for a part of its field " + c.field.Key)
		}
		s := alias + "." + pgx.Identifier{column}.Sanitize()
		p.present += " AND " + s + " IS NOT NULL"
		return s
	}
	switch c.field.Type {
	case Money:
		p.label = also(col.Currency)
	case Quantity:
		p.label = also(col.Unit)
	case Rate:
		currency, unit := also(col.Currency), also(col.Unit)
		p.label = "(" + currency + " || ' ' || " + unit + ")"
	default:
	}
	if c.op == IsEmpty {
		if c.field.Type == MultiSelect {
			return "(" + name + " IS NULL OR cardinality(" + name + ") = 0)"
		}
		return "(" + name + " IS NULL)"
	}
	return "(" + p.present + " AND " + c.pred(p, arg) + ")"
}

// sqlType is the type of the field's values in SQL, where it's read.
func (c Condition) sqlType(p place) string {
	switch c.field.Type {
	case Number, Duration:
		if !p.index {
			return "bigint"
		}
		return "numeric"
	case Decimal, Percentage, Money, Rate, Quantity:
		return "numeric"
	case Date:
		if !p.index {
			return "date"
		}
		return "timestamptz"
	case DateTime:
		return "timestamptz"
	case Boolean:
		if !p.index {
			return "boolean"
		}
		return "text"
	case Member, Team, Reference:
		if !p.index {
			return "uuid"
		}
		return "text"
	default:
	}
	return "text"
}

// literal is a value as its parameter's text, for sqlType's cast.
func (c Condition) literal(p place, v part) string {
	switch c.field.Type {
	case Number, Duration, Decimal, Percentage, Money, Rate:
		return decimalString(v.num)
	case Date:
		if !p.index {
			return v.at.Format(time.DateOnly)
		}
		return v.at.Format(time.RFC3339Nano)
	case DateTime:
		return v.at.UTC().Format(time.RFC3339Nano)
	case Reference:
		if !p.index {
			return v.id
		}
	default:
	}
	return v.text
}

// decimalString writes r, a decimal, exactly.
func decimalString(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	s := strings.TrimRight(r.FloatString(40), "0")
	return strings.TrimSuffix(s, ".")
}

var symbols = map[Operator]string{Eq: "=", Lt: "<", Lte: "<=", Gt: ">", Gte: ">="}

// pred is the condition, not negated, on a value that's there, read at p.
func (c Condition) pred(p place, arg func(any) string) string {
	typ := c.sqlType(p)
	switch c.op {
	case Eq, In, IsMe, IsMine, CategoryIn:
		switch c.field.Type {
		case Money, Rate, Quantity:
			ors := make([]string, 0, len(c.values))
			for _, v := range c.values {
				ors = append(ors, c.cmp(p, Eq, v, arg))
			}
			return "(" + strings.Join(ors, " OR ") + ")"
		case Text, Email, Phone, URL, Select, Status, Member, Team, Reference:
			if p.index {
				// A text's whole value, by its hash: text_value keeps only the first 200 characters.
				hashes := make([][]byte, 0, len(c.values))
				for _, v := range c.values {
					h := sha256.Sum256([]byte(v.text))
					hashes = append(hashes, h[:])
				}
				return "v.value_hash = ANY(" + arg(hashes) + "::bytea[])"
			}
		default:
		}
		list := make([]string, 0, len(c.values))
		for _, v := range c.values {
			list = append(list, c.literal(p, v))
		}
		return p.value + " = ANY(" + arg(list) + "::text[]::" + typ + "[])"
	case Lt, Lte, Gt, Gte:
		return c.cmp(p, c.op, c.values[0], arg)
	case Between:
		return "(" + c.cmp(p, Gte, c.values[0], arg) + " AND " + c.cmp(p, Lte, c.values[1], arg) + ")"
	case Contains, StartsWith, EndsWith:
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(c.pattern)
		switch c.op {
		case StartsWith:
			escaped += "%"
		case EndsWith:
			escaped = "%" + escaped
		default:
			escaped = "%" + escaped + "%"
		}
		return p.value + " ILIKE " + arg(escaped)
	case InLast, InNext:
		lo, hi := part{at: c.from}, part{at: c.to}
		return "(" + p.value + " >= " + arg(c.literal(p, lo)) + "::text::" + typ + " AND " + p.value + " < " +
			arg(c.literal(p, hi)) + "::text::" + typ + ")"
	case CurrencyIn:
		return p.label + " = ANY(" + arg(c.keys) + "::text[])"
	case HasAny, HasAll:
		if p.index {
			return "v.text_value = ANY(" + arg(c.keys) + "::text[])" // has_all counts them (SQL)
		}
		if c.op == HasAll {
			return p.value + " @> " + arg(c.keys) + "::text[]"
		}
		return p.value + " && " + arg(c.keys) + "::text[]"
	default:
	}
	return "false"
}

// cmp is the value at p compared with v by op: within v's currency, unit or dimension for a type with them.
func (c Condition) cmp(p place, op Operator, v part, arg func(any) string) string {
	sym := symbols[op]
	switch c.field.Type {
	case Money, Rate:
		return "(" + p.label + " = " + arg(v.label) + " AND " + p.value + " " + sym + " " +
			arg(decimalString(v.num)) + "::text::numeric)"
	case Quantity:
		// Every unit of v's dimension, each by its factor to the dimension's base unit: exact, in numeric.
		b, dim := base(v)
		var names, factors []string
		for _, name := range slices.Sorted(maps.Keys(units)) {
			if units[name].Dimension == dim {
				names, factors = append(names, name), append(factors, units[name].Factor)
			}
		}
		u := arg(names) + "::text[]"
		return "(" + p.label + " = ANY(" + u + ") AND " + p.value + " * (" + arg(factors) +
			"::text[]::numeric[])[array_position(" + u + ", " + p.label + ")] " + sym + " " + arg(decimalString(b)) +
			"::text::numeric)"
	default:
	}
	typ := c.sqlType(p)
	return p.value + " " + sym + " " + arg(c.literal(p, v)) + "::text::" + typ
}
