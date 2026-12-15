package fields

import (
	"fmt"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Conform reports everything wrong with objs, the objects one owner defines, as the registry takes them: a coded app's
// catalog (its client package's objects), a configured app's manifest, or a workspace's custom object with its fields.
// Every owner's objects pass the same checks, the core's own apps' included: there's no other way in.
//
// An object conforms when:
//
//   - its key is <owner>.<name>, its owner isn't a reserved namespace unless it's the workspace's (custom), and no two
//     of objs share a key;
//   - its records' prefix is one internal/typeid gives out, given to it alone, or rec for an object whose records the
//     records service keeps (the workspace's, and a configured app's);
//   - its labels, description, numbering and display field are good (Object.Check), and its display field names a
//     live field of a type that can name a record, never a restricted one;
//   - each field is definable and good (Field.Check), its key unique on the object, and an app's own keys never
//     contain two underscores, which keep apart the fields an app adds to another's object;
//   - a reference's targets are objects of objs, or of known (the objects that exist beside them).
//
// owner is the app's key, or Workspace for a workspace's custom objects (namespace custom); known says whether an
// object outside objs exists, for references.
func Conform(owner string, objs []Object, known func(key string) bool) error {
	var ps Problems
	namespace := owner
	if owner == Workspace {
		namespace = CustomNamespace
	} else if !ValidName(owner) || slices.Contains(Reserved, owner) {
		ps.add("owner", "must be an app's key, never a reserved namespace (%s)", strings.Join(Reserved, ", "))
	}
	keys := map[string]bool{}
	prefixes := map[string]string{}
	for _, o := range objs {
		keys[o.Key] = true
	}
	for i, o := range objs {
		at := fmt.Sprintf("objects.%d", i)
		if Namespace(o.Key) != namespace {
			ps.add(at+".key", "must be in its owner's namespace: %s.<name>", namespace)
		}
		if o.Owner != owner {
			ps.add(at+".owner", "must be %s", owner)
		}
		if slices.ContainsFunc(objs[:i], func(p Object) bool { return p.Key == o.Key }) {
			ps.add(at+".key", "is another object's: each object's key is its own")
		}
		conformPrefix(&ps, at, owner, o, prefixes)
		live := func(key string) bool {
			f, ok := o.Field(key)
			return ok && !f.Archived
		}
		if err := o.Check(live); err != nil {
			ps = append(ps, err.(Problems).Under(at)...) //nolint:errorlint,forcetypeassert // Check gives Problems
		}
		if o.DisplayField == "" {
			ps.add(at+".display_field", "is required: a record is named by one of its fields")
		} else if f, ok := o.Field(o.DisplayField); ok && !names(f.Type) {
			ps.add(at+".display_field", "must be a field that can name a record: text, long text, email, phone, "+
				"number, select or status")
		} else if ok && f.Restricted {
			ps.add(at+".display_field", "can't be a restricted field: a record's name is shown wherever it's "+
				"referred to, to whoever can see the reference")
		}
		seen := map[string]bool{}
		for j, f := range slices.Concat(o.Fields, o.Custom) {
			fat := fmt.Sprintf("%s.fields.%d", at, j)
			if j >= len(o.Fields) {
				fat = fmt.Sprintf("%s.custom.%d", at, j-len(o.Fields))
			}
			if seen[f.Key] {
				ps.add(fat+".key", "is another field's on this object")
			}
			seen[f.Key] = true
			if j < len(o.Fields) && strings.Contains(f.Key, "__") {
				ps.add(fat+".key", "can't contain two underscores: they mark a field an app adds to another's object")
			}
			if j >= len(o.Fields) {
				if err := f.Check(); err != nil {
					ps = append(ps, err.(Problems).Under(fat)...) //nolint:errorlint,forcetypeassert // as above
				}
			}
			for _, target := range f.Settings.Targets {
				if !keys[target] && (known == nil || !known(target)) {
					ps.add(fat+".settings.targets", "must name objects that exist: %s doesn't", target)
				}
			}
		}
	}
	if len(ps) > 0 {
		return ps
	}
	return nil
}

// conformPrefix checks o's records' prefix: rec for the workspace's objects, otherwise one typeid gives out, never
// shared between two of an owner's objects, and never one of the platform's own resources' (a workspace, a user).
func conformPrefix(ps *Problems, at, owner string, o Object, seen map[string]string) {
	switch {
	case owner == Workspace:
		if o.Prefix != Records {
			ps.add(at+".prefix", "must be %s: a workspace's records are the records service's", Records)
		}
		return
	case o.Prefix == Records:
		return // a configured app's objects, kept by the records service
	case !slices.ContainsFunc(typeid.Types, func(t typeid.Type) bool { return t.Prefix == o.Prefix }):
		ps.add(at+".prefix", "must be a prefix internal/typeid gives out (prefixes.go)")
	case slices.Contains(platformPrefixes, o.Prefix):
		ps.add(at+".prefix", "is the platform's own: an object's records need a prefix of their own")
	}
	if other, ok := seen[o.Prefix]; ok {
		ps.add(at+".prefix", "is %s's too: each object's records have a prefix of their own", other)
	}
	seen[o.Prefix] = o.Key
}

// platformPrefixes are the prefixes of what the platform keeps, never an app's records'.
var platformPrefixes = []string{"user", "workspace", "team", "cfgrev", "event", "app", "install"}

// names reports whether a field of t can name a record: its display field.
func names(t Type) bool {
	return slices.Contains([]Type{Text, LongText, Email, Phone, Number, Select, Status}, t)
}
