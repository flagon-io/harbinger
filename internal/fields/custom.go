package fields

import (
	"context"
	"encoding/json/v2"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// Write is how every owner of records keeps a record's values, the records service and every app with custom fields
// alike: it validates in (the request's, at path) against defs, and, in tx, the record's transaction with its row
// locked, writes the index table's rows of the values it changes and the periods of its dated fields (an update from
// asOf, or from the beginning on a create). It returns the values to keep on the row (in jsonb), before with in's
// changes merged; dated fields are never among them.
//
// before is the row's stored values, nil on a create. A unique value another record holds, like every other problem,
// is Problems, each at its path: the transaction can do nothing more, so return it. So is a restricted field the
// request's access may not change (Editable): left out, it's left as it was.
func (s Store) Write(ctx context.Context, tx pgx.Tx, env Env, object string, record uuid.UUID, defs []Field,
	path string, in, before Values, asOf string, by *uuid.UUID) (Values, error) {
	if err := Editable(ctx, object, defs, path, in); err != nil {
		return nil, err
	}
	create := before == nil
	current := maps.Clone(before)
	if current == nil {
		current = Values{}
	}
	if !create {
		dated, err := s.AsOf(ctx, tx, object, []uuid.UUID{record}, asOf, nil)
		if err != nil {
			return nil, err
		}
		maps.Copy(current, dated[record])
	}
	values, err := Validate(ctx, env, defs, path, in, current, create)
	if err != nil {
		return nil, err
	}
	changes, dated := Values{}, map[string]Value{}
	for key, v := range values {
		f := find(defs, key)
		switch {
		case f.EffectiveDated && v.Kind() == 'n':
			dated[key] = nil
		case f.EffectiveDated:
			dated[key] = Value(v)
		default:
			changes[key] = v
		}
	}
	row, err := Merge(before, changes)
	if err != nil {
		return nil, Problems{{Path: path, Message: err.Error()}}
	}
	keys := slices.Sorted(maps.Keys(changes))
	if err := s.Index(ctx, tx, path, object, record, defs, row, keys); err != nil {
		return nil, err
	}
	from := asOf
	if create {
		from = "" // a create's first value holds from the beginning
	}
	for _, key := range slices.Sorted(maps.Keys(dated)) {
		if create && dated[key] == nil {
			continue
		}
		if err := s.Change(ctx, tx, object, record, key, Change{Kind: Update, From: from, Value: dated[key]},
			by); err != nil {
			return nil, err
		}
	}
	return row, nil
}

// Value is a stored value, nil for none.
type Value = []byte

// Read is records' values on the wire: each row's stored values (rows, by record) with its dated fields' values on
// asOf as believed at knownAt (nil: now), every one in its type's wire form; an archived field's too. A field with no
// value is left out.
func (s Store) Read(ctx context.Context, tx pgx.Tx, object string, defs []Field, rows map[uuid.UUID]Values,
	asOf string, knownAt *time.Time, prefix func(object string) string) (map[uuid.UUID]Values, error) {
	ids := slices.Collect(maps.Keys(rows))
	var dated map[uuid.UUID]Values
	if slices.ContainsFunc(defs, func(f Field) bool { return f.EffectiveDated }) {
		var err error
		if dated, err = s.AsOf(ctx, tx, object, ids, asOf, knownAt); err != nil {
			return nil, err
		}
	}
	out := make(map[uuid.UUID]Values, len(rows))
	for id, stored := range rows {
		vs := Values{}
		for _, f := range defs {
			v, ok := stored[f.Key]
			if f.EffectiveDated {
				v, ok = dated[id][f.Key]
			}
			if ok && len(v) > 0 && v.Kind() != 'n' {
				vs[f.Key] = Wire(f, v, prefix)
			}
		}
		out[id] = vs
	}
	return out, nil
}

// Stored is a row's jsonb as Values: none for an empty or missing one.
func Stored(raw []byte) (Values, error) {
	out := Values{}
	if len(raw) == 0 {
		return out, nil
	}
	err := json.Unmarshal(raw, &out)
	return out, err
}
