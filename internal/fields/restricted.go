package fields

import (
	"context"
	"maps"
	"slices"

	"github.com/flagon-io/harbinger/internal/access"
)

// The field level (docs/engineering/permissions.md#the-field-level): a restricted field is read and changed only by
// whoever holds its own permissions (access.FieldPermission). Postgres can't enforce it, since every request is the
// same database role, so it's here, in the helpers every owner of records uses: Project for what a response shows,
// Visible for the object's definition and schema, the check Store.Write makes of what a write sets (Editable), and
// Readable for what a filter or a sort may name (internal/filter). Without an access in the context nothing
// restricted is read or changed: it fails closed.

// Readable reports whether a may read f of the object with this key: any field that isn't restricted, and a restricted
// one with its read permission.
func Readable(a access.Access, object string, f Field) bool {
	return !f.Restricted || a.Field(object, f.Key, access.Read, f.OwnersOnly)
}

// CanRead reports whether the request's access may read f of the object with this key (Readable).
func CanRead(ctx context.Context, object string, f Field) bool {
	if !f.Restricted {
		return true
	}
	a, ok := access.FromContext(ctx)
	return ok && Readable(a, object, f)
}

// CanEdit reports whether the request's access may change f of the object with this key: any field that isn't
// restricted, and a restricted one with its edit permission.
func CanEdit(ctx context.Context, object string, f Field) bool {
	if !f.Restricted {
		return true
	}
	a, ok := access.FromContext(ctx)
	return ok && a.Field(object, f.Key, access.Edit, f.OwnersOnly)
}

// Project is a record's values, by field key, as the request may see them: every field of obj, built-in or custom, it
// may not read left out, absent rather than null. The one helper every owner of records shows a record through. It
// returns a copy when it leaves something out, record itself otherwise.
func Project(ctx context.Context, obj Object, record Values) Values {
	var out Values
	for _, f := range slices.Concat(obj.Fields, obj.Custom) {
		if _, ok := record[f.Key]; !ok || CanRead(ctx, obj.Key, f) {
			continue
		}
		if out == nil {
			out = maps.Clone(record)
		}
		delete(out, f.Key)
	}
	if out == nil {
		return record
	}
	return out
}

// Visible is obj as the request may see it: its fields, built-in and custom, that it may not read left out, so its
// definition and its records' schema don't name them.
func Visible(ctx context.Context, obj Object) Object {
	keep := func(fs []Field) []Field {
		return slices.DeleteFunc(slices.Clone(fs), func(f Field) bool { return !CanRead(ctx, obj.Key, f) })
	}
	obj.Fields, obj.Custom = keep(obj.Fields), keep(obj.Custom)
	return obj
}

// Editable is nil when the request may change every field in, a write's values (at path) for the object with this key
// and defs; otherwise Problems, one at each field it may not: a field it may read but not change is restricted, and
// one it may not read isn't a field of the object, as Validate says of a key it doesn't know, so a write can't learn
// that it's there.
func Editable(ctx context.Context, object string, defs []Field, path string, in Values) error {
	var ps Problems
	for _, key := range sortedKeys(in) {
		i := slices.IndexFunc(defs, func(f Field) bool { return f.Key == key })
		if i < 0 || CanEdit(ctx, object, defs[i]) {
			continue
		}
		if CanRead(ctx, object, defs[i]) {
			ps.add(join(path, key), "is restricted: your role can't change it")
		} else {
			ps.add(join(path, key), "isn't a field of this object")
		}
	}
	if len(ps) > 0 {
		return ps
	}
	return nil
}
