package fields

import (
	"context"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"testing"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
)

// The projection leaves out what the caller may not read, absent rather than null, from a record and from its
// object; a write setting what they may not change is a problem at that field; and without an access in the context
// nothing restricted is read or changed.
func TestRestrictedFieldsAreProjected(t *testing.T) {
	t.Parallel()
	obj := Object{Key: "custom.project", Fields: []Field{{Key: "name", Type: Text}},
		Custom: []Field{{Key: "margin", Type: Decimal, Restricted: true},
			{Key: "pay", Type: Number, Restricted: true, OwnersOnly: true}, {Key: "size", Type: Number}}}
	record := Values{"name": jsontext.Value(`"A"`), "margin": jsontext.Value(`"0.4"`), "pay": jsontext.Value(`1`),
		"size": jsontext.Value(`3`)}
	ctx := func(role auth.Role) context.Context { return access.WithAccess(t.Context(), access.Builtin(role)) }
	for _, c := range []struct {
		name string
		ctx  context.Context
		want []string
	}{
		{"owner", ctx(auth.RoleOwner), []string{"margin", "name", "pay", "size"}},
		{"admin", ctx(auth.RoleAdmin), []string{"margin", "name", "size"}},
		{"member", ctx(auth.RoleMember), []string{"name", "size"}},
		{"no access", t.Context(), []string{"name", "size"}},
	} {
		got := Project(c.ctx, obj, record)
		if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, c.want) {
			t.Errorf("%s's record: %v, want %v", c.name, keys, c.want)
		}
		v := Visible(c.ctx, obj)
		var keys []string
		for _, f := range slices.Concat(v.Fields, v.Custom) {
			keys = append(keys, f.Key)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, c.want) {
			t.Errorf("%s's object: %v, want %v", c.name, keys, c.want)
		}
	}
	if len(record) != 4 || len(obj.Custom) != 3 {
		t.Error("the projection changed what it was given")
	}

	in := Values{"margin": jsontext.Value(`"1"`), "size": jsontext.Value(`2`)}
	if err := Editable(ctx(auth.RoleAdmin), obj.Key, obj.Custom, "fields", in); err != nil {
		t.Errorf("an admin's write: %v", err)
	}
	for name, c := range map[string]context.Context{"member": ctx(auth.RoleMember), "no access": t.Context()} {
		err := Editable(c, obj.Key, obj.Custom, "fields", in)
		if ps, ok := err.(Problems); !ok || len(ps) != 1 || ps[0].Path != "fields.margin" { //nolint:errorlint // Problems
			t.Errorf("%s's write: %v", name, err)
		}
	}
	readOnly := access.WithAccess(t.Context(), access.Access{Grants: map[string]access.Reach{
		"custom.project.margin:read": access.All}})
	err := Editable(readOnly, obj.Key, obj.Custom, "fields", in)
	if ps, ok := err.(Problems); !ok || ps[0].Message != "is restricted: your role can't change it" { //nolint:errorlint // Problems
		t.Errorf("a write with read alone: %v", err)
	}
}
