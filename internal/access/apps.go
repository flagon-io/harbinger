package access

import (
	"fmt"
	"slices"
	"strings"
)

// An installable app declares permissions of its own in its manifest (docs/engineering/permissions.md#declaring-permissions):
// its own actions, which a workspace's roles and teams grant its members wherever the app is installed, and which its
// installation holds. They aren't the catalog's, which the services declare as the process starts: they come and go
// with an app's versions and installations, so whoever needs them asks for the workspace's (AppPermissions, in the
// apps service's client) and hands them to Compile, Builtin and CheckGrants beside the catalog. Without them, a grant
// of one is no grant: it fails closed.

// CheckAppPermission refuses a permission app (its key, the app's slug) can't declare: a malformed name, one outside
// its own namespace (<app>:<action> or <app>.<resource>:<action>), one the catalog declares already, no scope, or an
// object, which an app's own permission doesn't act on (it's held at all or not at all, so its reaches are all or
// none). Its scope must be one of its installation's, which its manifest checks, as it checks those are workspace
// scopes.
func CheckAppPermission(app string, p Permission) error {
	resource, _, _ := strings.Cut(p.Name, ":")
	switch {
	case !name.MatchString(p.Name):
		return fmt.Errorf("%q isn't <resource>:<action>", p.Name)
	case resource != app && !strings.HasPrefix(resource, app+"."):
		return fmt.Errorf("%s isn't under the app's own key: name it %s:<action> or %s.<resource>:<action>", p.Name,
			app, app)
	case p.Description == "":
		return fmt.Errorf("%s needs a description", p.Name)
	case p.Object != "":
		return fmt.Errorf("%s acts on no object: an app's own permission is held at all or not at all", p.Name)
	}
	if _, ok := Lookup(p.Name); ok {
		return fmt.Errorf("%s is declared already: it's the platform's", p.Name)
	}
	if p.Scope == "" {
		return fmt.Errorf("%s needs the scope a token needs for it", p.Name)
	}
	for _, r := range []Reach{p.Members, p.Admins} {
		if r != None && r != All {
			return fmt.Errorf("%s acts on no object: it's held at all or not at all", p.Name)
		}
	}
	return nil
}

// Installation is what an installed app may do in its workspace, by its installation token holding scopes: every
// permission of the catalog whose scope the token holds, and own, its app's own permissions it holds (Held), each at
// All, since it has no person or team to narrow it to (docs/engineering/permissions.md#tokens-apps-and-agents). A scope
// covers permissions, never the reverse, so a token minted with fewer scopes than its installation's holds less.
//
// It never holds what the built-in admin role doesn't (an owner's alone: owners:manage, the workspace's address and
// domains, its exports): an owner or an admin installs an app, and nobody grants above themselves, so an app is never
// more than an admin, as a workspace's own token isn't. It holds no restricted field: a field's permission is granted
// to people by name, and nothing grants one to an installation, so the projection drops every restricted field for it
// (NoFields).
func Installation(scopes, own []string) Access {
	a := Access{Grants: map[string]Reach{}}
	for _, p := range Declared() {
		if slices.Contains(scopes, p.Scope) && p.Admins > None {
			a.Grants[p.Name] = All
		}
	}
	for _, name := range own {
		a.Grants[name] = All
	}
	return a
}

// Held is the names of the permissions among ps whose scope is one of scopes, sorted: an app's own permissions its
// installation token holds.
func Held(ps []Permission, scopes []string) []string {
	names := []string{}
	for _, p := range ps {
		if slices.Contains(scopes, p.Scope) && !slices.Contains(names, p.Name) {
			names = append(names, p.Name)
		}
	}
	slices.Sort(names)
	return names
}
