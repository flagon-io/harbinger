package access_test

import (
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/scope"
)

// An app declares permissions under its own key alone, never one the catalog has, bounded by a workspace scope an
// installation may hold, and on no object.
func TestCheckAppPermission(t *testing.T) {
	t.Parallel()
	ok := access.Permission{Name: "field-scheduler.visit:plan", Description: "Plan visits.", Scope: scope.MembersWrite,
		Action: access.Custom, Admins: access.All}
	if err := access.CheckAppPermission("field-scheduler", ok); err != nil {
		t.Fatalf("a good one: %v", err)
	}
	bare := ok
	bare.Name = "field-scheduler:plan"
	if err := access.CheckAppPermission("field-scheduler", bare); err != nil {
		t.Fatalf("<app>:<action>: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*access.Permission)
		want string
	}{
		{"another app's key", func(p *access.Permission) { p.Name = "routing.visit:plan" }, "own key"},
		{"a key that only starts the same", func(p *access.Permission) { p.Name = "field-schedulers.visit:plan" },
			"own key"},
		{"a malformed name", func(p *access.Permission) { p.Name = "field-scheduler.visit" }, "<resource>:<action>"},
		{"the catalog's", func(p *access.Permission) { p.Name = "testreg.thing:read" }, "own key"},
		{"no description", func(p *access.Permission) { p.Description = "" }, "description"},
		{"no scope", func(p *access.Permission) { p.Scope = "" }, "scope"},
		{"an object", func(p *access.Permission) { p.Object = "field-scheduler.visit" }, "no object"},
		{"a partial reach", func(p *access.Permission) { p.Members = access.Own }, "all or not at all"},
	} {
		p := ok
		tc.edit(&p)
		if err := access.CheckAppPermission("field-scheduler", p); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
	// One an app could declare under its key, but the catalog has already.
	if err := access.CheckAppPermission("testreg", access.Permission{Name: "testreg.thing:read", Description: "x",
		Scope: scope.MembersRead, Action: access.Custom}); err == nil || !strings.Contains(err.Error(), "declared already") {
		t.Errorf("the catalog's, under the app's key: %v", err)
	}
}

// An installation holds what its scopes cover, at all, never what only an owner holds, nor a restricted field; and its
// app's own permissions it's handed.
func TestInstallation(t *testing.T) {
	t.Parallel()
	read := access.Installation([]string{scope.TeamsRead}, nil)
	if read.Reach("testreg.thing:read") != access.All || read.Holds("testrole.bill:create") {
		t.Errorf("teams:read: %v, want testreg.thing:read at all alone", read.Grants)
	}
	write := access.Installation([]string{scope.TeamsWrite}, []string{"field-scheduler.visit:plan"})
	for name, want := range map[string]access.Reach{"testrole.bill:create": access.All,
		"testrole.bill:approve": access.All, "testrole:administer": access.None, "testcheck:do": access.None,
		"testreg.thing:read": access.None, "field-scheduler.visit:plan": access.All} {
		if got := write.Reach(name); got != want {
			t.Errorf("teams:write, %s: %v, want %v", name, got, want)
		}
	}
	if write.Fields != access.NoFields || write.Field("crm.deal", "cost", access.Read, false) {
		t.Error("an installation holds a restricted field: nothing grants it one")
	}
	if none := access.Installation(nil, nil); len(none.Grants) != 0 {
		t.Errorf("no scopes: %v, want nothing", none.Grants)
	}
	held := access.Held([]access.Permission{
		{Name: "a.x:do", Scope: scope.TeamsRead}, {Name: "a.y:do", Scope: scope.TeamsWrite},
	}, []string{scope.TeamsWrite})
	if len(held) != 1 || held[0] != "a.y:do" {
		t.Errorf("held: %v, want a.y:do alone", held)
	}
}

// A workspace's installed apps' permissions are granted, and held by the built-in roles as each declares, beside the
// catalog's; without them, a grant of one is no grant.
func TestAppPermissionsCompile(t *testing.T) {
	t.Parallel()
	apps := []access.Permission{
		{Name: "field-scheduler.visit:plan", Description: "Plan.", Scope: scope.MembersWrite, Action: access.Custom,
			Admins: access.All},
		{Name: "field-scheduler.visit:see", Description: "See.", Scope: scope.MembersRead, Action: access.Custom,
			Admins: access.All, Members: access.All},
	}
	grants := map[string]string{"field-scheduler.visit:plan": "all", "testreg.thing:read": "team"}
	if _, err := access.CheckGrants(grants); err == nil {
		t.Error("an app's permission granted where it isn't installed: no error")
	}
	if _, err := access.CheckGrants(grants, apps...); err != nil {
		t.Errorf("an installed app's permission: %v", err)
	}
	if _, err := access.CheckGrants(map[string]string{"field-scheduler.visit:plan": "own"}, apps...); err == nil {
		t.Error("an app's permission at own: no error, want all alone")
	}
	m := auth.Membership{Role: "dispatcher", Grants: grants}
	if a := access.Compile(m); a.Holds("field-scheduler.visit:plan") || a.Reach("testreg.thing:read") != access.Team {
		t.Errorf("without the app: %v", a.Grants)
	}
	if a := access.Compile(m, apps...); a.Reach("field-scheduler.visit:plan") != access.All {
		t.Errorf("with the app: %v", a.Grants)
	}
	owner := access.Compile(auth.Membership{Role: auth.RoleOwner}, apps...)
	admin := access.Compile(auth.Membership{Role: auth.RoleAdmin}, apps...)
	member := access.Compile(auth.Membership{Role: auth.RoleMember}, apps...)
	switch {
	case !owner.Holds("field-scheduler.visit:plan") || !owner.Holds("field-scheduler.visit:see"):
		t.Errorf("an owner: %v, want every app's permission", owner.Grants)
	case !admin.Holds("field-scheduler.visit:plan") || !admin.Holds("field-scheduler.visit:see"):
		t.Errorf("an admin: %v", admin.Grants)
	case member.Holds("field-scheduler.visit:plan") || !member.Holds("field-scheduler.visit:see"):
		t.Errorf("a member: %v, want visit:see alone of the app's", member.Grants)
	}
}
