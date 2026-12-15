package access_test

import (
	"testing"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
)

// A restricted field's permissions are known by their shape, not declared: an owner holds every one, an admin every
// one not kept for owners, a member none, and a workspace's own role what it grants by name, at all.
func TestFieldLevel(t *testing.T) {
	t.Parallel()
	const read, edit = "custom.project.margin:read", "custom.project.margin:edit"
	if access.FieldPermission("custom.project", "margin", access.Read) != read || !access.IsFieldPermission(edit) ||
		access.IsFieldPermission("custom.project:read") || access.IsFieldPermission("custom.project.margin:export") {
		t.Fatal("a field's permission's shape")
	}
	owner, admin, member := access.Builtin(auth.RoleOwner), access.Builtin(auth.RoleAdmin),
		access.Builtin(auth.RoleMember)
	clerk := access.Compile(auth.Membership{Role: "clerk", Grants: map[string]string{read: "all",
		"custom.project.cost:read": "own"}})
	for _, c := range []struct {
		name       string
		a          access.Access
		action     access.Action
		ownersOnly bool
		want       bool
	}{
		{"owner", owner, access.Read, true, true},
		{"owner", owner, access.Edit, false, true},
		{"admin", admin, access.Read, false, true},
		{"admin, kept for owners", admin, access.Read, true, false},
		{"member", member, access.Read, false, false},
		{"clerk, granted read", clerk, access.Read, true, true},
		{"clerk, not granted edit", clerk, access.Edit, false, false},
		{"owner, an action that isn't read or edit", owner, access.Export, false, false},
		{"nobody", access.Access{}, access.Read, false, false},
	} {
		if got := c.a.Field("custom.project", "margin", c.action, c.ownersOnly); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if clerk.Field("custom.project", "cost", access.Read, false) {
		t.Error("a field's permission granted at a reach other than all is no grant")
	}

	// Granted as any permission is, at all.
	if _, err := access.CheckGrants(map[string]string{read: "all"}); err != nil {
		t.Errorf("granting a field's read: %v", err)
	}
	if _, err := access.CheckGrants(map[string]string{read: "team"}); err == nil {
		t.Error("a field's read at team was granted")
	}

	// Nobody grants a field they don't hold: an owner holds them all; an admin only those granted by name, since the
	// field may be kept for owners. A role holding every field is wider than one that doesn't.
	granted := access.Compile(auth.Membership{Role: "x", Grants: map[string]string{read: "all"}})
	if name, beyond := granted.Beyond(owner); beyond {
		t.Errorf("beyond an owner: %s", name)
	}
	if name, beyond := granted.Beyond(admin); !beyond || name != read {
		t.Errorf("beyond an admin: %s %v", name, beyond)
	}
	if name, beyond := admin.Beyond(member); !beyond || name == "" {
		t.Error("an admin's fields aren't beyond a member's")
	}

	// Acting within another's access holds a field both hold.
	if w := access.Within(granted, owner); !w.Field("custom.project", "margin", access.Read, true) {
		t.Error("within an owner, a field granted by name")
	}
	if w := access.Within(owner, granted); !w.Field("custom.project", "margin", access.Read, true) ||
		w.Field("custom.project", "other", access.Read, false) {
		t.Error("an owner within a role granting one field")
	}
	if w := access.Within(granted, member); w.Field("custom.project", "margin", access.Read, false) {
		t.Error("within a member, a field")
	}
}
