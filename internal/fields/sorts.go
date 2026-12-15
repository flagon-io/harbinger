package fields

import (
	"github.com/jackc/pgx/v5"
)

// This file is how each type sorts in a list (docs/engineering/filters.md#lists-sorting-and-paging): the expressions
// a list orders its records by, against an app's typed column or the index table's row, and the SQL type each is
// read back as, for a cursor that carries the last row's values. internal/filter orders and pages by them; it knows
// no type.

// Sortable reports whether a list may sort by f: its type sorts, and it's filterable, so an index serves it (an app's
// own, or the index table's). A type the index table can't hold (a point, sorted by distance) isn't filterable, so
// isn't sortable in a list either.
func (f Field) Sortable() bool {
	info, _ := Info(f.Type)
	return info.Sortable && info.Filterable && f.Filterable && !f.Archived
}

// Order is how a list orders its records by a field: the expressions it sorts by, in turn, each with the SQL type a
// cursor's value of it is read back as; the first is null exactly when the record has no value. A custom field's
// expressions read its row of the index table, which Join joins.
type Order struct {
	Join  string
	Exprs []string
	Types []string
}

// Order is how a list orders by f, a field that's Sortable: against its column in t when it's a built-in field, or,
// when custom, against its row in t's index table, joined as alias, by the object's and the field's keys, parameters
// through arg. A select or a status sorts by its options' or stages' order, not their keys'; money and a rate by
// currency (and unit), then amount; a quantity by unit, then value; a text in the index table by its first 200
// characters, which is all the table keeps, the ID breaking ties beyond them.
func (f Field) Order(t Table, custom bool, alias string, arg func(any) string) Order {
	var o Order
	add := func(expr, typ string) {
		o.Exprs, o.Types = append(o.Exprs, expr), append(o.Types, typ)
	}
	position := func(expr string) {
		var keys []string
		for _, opt := range f.Settings.Options {
			keys = append(keys, opt.Key)
		}
		for _, st := range f.Settings.Stages {
			keys = append(keys, st.Key)
		}
		add("array_position("+arg(keys)+"::text[], "+expr+")", "integer")
	}
	table := pgx.Identifier{t.Alias}.Sanitize()
	if custom {
		as := pgx.Identifier{alias}.Sanitize()
		o.Join = "LEFT JOIN " + pgx.Identifier{t.Index, "field_values"}.Sanitize() + " " + as + " ON " + as +
			".tenant_id = " + table + ".tenant_id AND " + as + ".object = " + arg(t.Object) + " AND " + as +
			".field = " + arg(f.Key) + " AND " + as + ".record_id = " + table + ".id"
		switch f.Type {
		case Number, Decimal, Percentage, Duration:
			add(as+".number_value", "numeric")
		case Money, Rate, Quantity:
			add(as+".text_value", "text") // the currency (and unit), or the unit
			add(as+".number_value", "numeric")
		case Date, DateTime:
			add(as+".time_value", "timestamptz")
		case Select, Status:
			position(as + ".text_value")
		default:
			add(as+".text_value", "text")
		}
		return o
	}
	col, ok := t.Columns[f.Key]
	if !ok || col.Name == "" {
		panic("fields: " + t.Object + "'s table names no column for its field " + f.Key)
	}
	column := func(name string) string {
		if name == "" {
			panic("fields: " + t.Object + "'s table names no column for a part of its field " + f.Key)
		}
		return table + "." + pgx.Identifier{name}.Sanitize()
	}
	value := column(col.Name)
	switch f.Type {
	case Money:
		add(column(col.Currency), "text")
		add(value, "numeric")
	case Rate:
		add(column(col.Currency), "text")
		add(column(col.Unit), "text")
		add(value, "numeric")
	case Quantity:
		add(column(col.Unit), "text")
		add(value, "numeric")
	case Select, Status:
		position(value)
	default:
		add(value, Condition{field: f}.sqlType(place{}))
	}
	// The first expression is null exactly when there's no value: a part is set whenever the amount is.
	if len(o.Exprs) > 1 {
		o.Exprs[0] = "CASE WHEN " + value + " IS NULL THEN NULL ELSE " + o.Exprs[0] + " END"
	}
	return o
}
