package access_test

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The catalog is the process's: the tests' permissions are declared once, before any runs.
func TestMain(m *testing.M) {
	access.Register(access.Permission{Name: "testreg.thing:read", Description: "Read things.", Scope: scope.TeamsRead,
		Object: "testreg.thing", Action: access.Read, Members: access.All, Admins: access.All})
	access.Register(
		access.Permission{Name: "testrole.bill:create", Description: "Make bills.", Scope: scope.TeamsWrite,
			Object: "testrole.bill", Action: access.Create, Members: access.Own, Admins: access.All,
			Conflicts: []string{"testrole.bill:approve"}},
		access.Permission{Name: "testrole.bill:approve", Description: "Approve bills.", Scope: scope.TeamsWrite,
			Object: "testrole.bill", Action: access.Custom, Members: access.None, Admins: access.All},
		access.Permission{Name: "testrole:administer", Description: "Administer.", Scope: scope.TeamsWrite,
			Action: access.Custom, Members: access.None, Admins: access.None},
	)
	access.Register(access.Permission{Name: "testcheck:do", Description: "Do.", Scope: scope.TeamsWrite,
		Action: access.Custom, Conflicts: []string{"testcheck:undeclared"}})
	m.Run()
}

func panics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("didn't panic, want %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panicked %v, want %q", r, want)
		}
	}()
	f()
}

// Register refuses what would let a role, a token and a log line disagree: a malformed name, one declared twice, a
// scope outside the catalog, and a partial reach on a permission with no object.
func TestRegisterRefuses(t *testing.T) {
	t.Parallel()
	ok, _ := access.Lookup("testreg.thing:read")
	if p, found := access.Lookup("testreg.thing:read"); !found || p.Scope != scope.TeamsRead {
		t.Fatalf("lookup: %+v %v", p, found)
	}
	panics(t, "declared twice", func() { access.Register(ok) })
	bad := func(edit func(*access.Permission)) access.Permission {
		p := ok
		p.Name = "testreg.other:read"
		edit(&p)
		return p
	}
	panics(t, "isn't <resource>:<action>", func() { access.Register(bad(func(p *access.Permission) { p.Name = "Things" })) })
	panics(t, "description", func() { access.Register(bad(func(p *access.Permission) { p.Description = "" })) })
	panics(t, "isn't in the catalog", func() { access.Register(bad(func(p *access.Permission) { p.Scope = "nope:read" })) })
	panics(t, "all or not at all", func() {
		access.Register(bad(func(p *access.Permission) { p.Object, p.Members = "", access.Own }))
	})
	if _, found := access.Lookup("testreg.other:read"); found {
		t.Error("a refused permission was kept")
	}
}

// Each built-in role holds its declared reach; owners hold everything; grants only add, so a conflict is a pair held
// together, and code with no access in its context can do nothing.
func TestBuiltinRolesAndCan(t *testing.T) {
	t.Parallel()
	owner, admin, member := access.Builtin(auth.RoleOwner), access.Builtin(auth.RoleAdmin), access.Builtin(auth.RoleMember)
	for _, c := range []struct {
		a    access.Access
		p    string
		want access.Reach
	}{
		{owner, "testrole:administer", access.All}, {admin, "testrole:administer", access.None},
		{admin, "testrole.bill:approve", access.All}, {member, "testrole.bill:approve", access.None},
		{member, "testrole.bill:create", access.Own}, {access.Builtin("guest"), "testrole.bill:create", access.None},
	} {
		if got := c.a.Reach(c.p); got != c.want {
			t.Errorf("%s: %s, want %s", c.p, got, c.want)
		}
	}
	pair := [2]string{"testrole.bill:approve", "testrole.bill:create"}
	has := func(a access.Access) bool { return slices.Contains(a.Conflicts(), pair) }
	if !has(admin) || has(member) {
		t.Errorf("conflicts: admin %v, member %v", admin.Conflicts(), member.Conflicts())
	}

	ctx := context.Background()
	if access.Can(ctx, "testrole.bill:create") {
		t.Error("no access in the context, and yet it can")
	}
	if ctx := access.WithAccess(ctx, member); !access.Can(ctx, "testrole.bill:create") ||
		access.Can(ctx, "testrole.bill:approve") {
		t.Error("a member's access, asked")
	}
	ctx = access.WithAccess(ctx, member)
	if err := access.Require(ctx, "testrole.bill:create"); err != nil {
		t.Errorf("requiring what a member holds: %v", err)
	}
	var se huma.StatusError
	if err := access.Require(ctx, "testrole.bill:approve"); !errors.As(err, &se) ||
		se.GetStatus() != http.StatusForbidden || !strings.Contains(err.Error(), "testrole.bill:approve") {
		t.Errorf("requiring what a member doesn't hold: %v, want 403 naming it", err)
	}
}

// A member holds what their role grants widened by what their teams grant, each permission at the wider reach: a
// team never narrows a role, and a grant nobody declares is no grant.
func TestCompileWidensByTeams(t *testing.T) {
	t.Parallel()
	team := uuid.NewV7()
	for name, c := range map[string]struct {
		m    auth.Membership
		want map[string]access.Reach
	}{
		"a built-in role, widened": {auth.Membership{Role: auth.RoleMember, Teams: []uuid.UUID{team},
			TeamGrants: map[string]string{"testrole.bill:create": "team", "testrole.bill:approve": "own"}},
			map[string]access.Reach{"testrole.bill:create": access.Team, "testrole.bill:approve": access.Own,
				"testreg.thing:read": access.All}},
		"never narrowed": {auth.Membership{Role: auth.RoleAdmin,
			TeamGrants: map[string]string{"testrole.bill:create": "own"}},
			map[string]access.Reach{"testrole.bill:create": access.All, "testrole.bill:approve": access.All,
				"testreg.thing:read": access.All}},
		"a workspace's own role, widened": {auth.Membership{Role: "clerk",
			Grants:     map[string]string{"testreg.thing:read": "own"},
			TeamGrants: map[string]string{"testreg.thing:read": "all", "testnobody:do": "all"}},
			map[string]access.Reach{"testreg.thing:read": access.All}},
	} {
		a := access.Compile(c.m)
		if !maps.Equal(a.Grants, c.want) {
			t.Errorf("%s: %v, want %v", name, a.Grants, c.want)
		}
		if !slices.Equal(a.Teams, c.m.Teams) {
			t.Errorf("%s: teams %v, want %v", name, a.Teams, c.m.Teams)
		}
	}
}

// A conflict naming a permission nobody declared is found once everything is registered.
func TestCheckFindsAnUnknownConflict(t *testing.T) {
	t.Parallel()
	if err := access.Check(); err == nil || !strings.Contains(err.Error(), "testcheck:undeclared") {
		t.Errorf("check: %v", err)
	}
}
