// Package access is who may do what in a workspace (docs/engineering/permissions.md): the permissions each service
// declares, in one catalog, and the set a membership compiles to, which code asks with Can.
//
// A permission is "<resource>:<action>", the same shape as a scope, so a role, a token, a consent screen and a log
// line read one vocabulary. Each service declares its own in its client package, beside its events, and the
// composition registers every hosted service's at start: Register refuses a malformed name, one declared twice, or a
// scope that isn't in the catalog (internal/scope); Check, once everything is registered, a conflict naming a
// permission nobody declared.
//
// Grants only add: a member holds what their role grants, at the widest reach any grant gives. Nothing denies.
package access

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sync"

	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Reach is how much of an object's records a permission covers: none, the holder's own, their teams', or all. A
// permission without an object is held at All or not at all.
type Reach int

// The reaches, narrowest first, so the wider of two is the greater.
const (
	None Reach = iota
	Own
	Team
	All
)

// String is the reach as the API writes it.
func (r Reach) String() string {
	switch r {
	case Own:
		return "own"
	case Team:
		return "team"
	case All:
		return "all"
	case None:
	}
	return "none"
}

// Action is what a permission does to its object: one of the standard actions every object gets, or an app's own.
type Action string

// The standard actions. An app's own actions (approving a discount) are Custom.
const (
	Read   Action = "read"
	Create Action = "create"
	Edit   Action = "edit"
	Delete Action = "delete"
	Export Action = "export"
	Assign Action = "assign"
	Share  Action = "share"
	Custom Action = "custom"
)

// Permission is something a member may do in a workspace, as its service declares it.
type Permission struct {
	// Name is "<resource>:<action>": "crm.deal:approve-discount", "members:manage".
	Name string
	// Description is for a person choosing a role's permissions.
	Description string
	// Scope is the scope a token needs for it (internal/scope): a scope covers permissions, never the reverse.
	Scope string
	// Object is the object it acts on, when it's an object's ("crm.deal"); empty otherwise.
	Object string
	// Action is what it does.
	Action Action
	// Members is what the built-in member role holds; Admins what the built-in admin role holds. Owners hold
	// everything, at All.
	Members Reach
	Admins  Reach
	// Conflicts are permissions it shouldn't be held with, for segregation of duties: today a warning.
	Conflicts []string
}

// name is a permission's name: a resource (dotted words) and an action (a kebab-case word).
var name = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9_-]*)*:[a-z][a-z0-9-]*$`)

var (
	mu      sync.RWMutex
	catalog = map[string]Permission{}
)

// Register adds permissions to the catalog, at start. It panics, so the process doesn't start, on a malformed name,
// a name declared twice, a scope that isn't the catalog's, or a reach an unscoped permission can't have.
func Register(ps ...Permission) {
	mu.Lock()
	defer mu.Unlock()
	for _, p := range ps {
		if err := valid(p); err != nil {
			panic("access: " + err.Error())
		}
		if _, dup := catalog[p.Name]; dup {
			panic("access: " + p.Name + " is declared twice")
		}
		catalog[p.Name] = p
	}
}

func valid(p Permission) error {
	switch {
	case !name.MatchString(p.Name):
		return fmt.Errorf("%q isn't <resource>:<action>", p.Name)
	case p.Description == "":
		return fmt.Errorf("%s needs a description", p.Name)
	case p.Action == "":
		return fmt.Errorf("%s needs an action", p.Name)
	}
	if _, ok := scope.Lookup(p.Scope); !ok {
		return fmt.Errorf("%s's scope %q isn't in the catalog (internal/scope)", p.Name, p.Scope)
	}
	for _, r := range []Reach{p.Members, p.Admins} {
		if r < None || r > All {
			return fmt.Errorf("%s has a reach that isn't one", p.Name)
		}
		if p.Object == "" && r != None && r != All {
			return fmt.Errorf("%s acts on no object: it's held at all or not at all", p.Name)
		}
	}
	return nil
}

// Check reports a conflict naming a permission nobody declared: call it once everything is registered.
func Check() error {
	mu.RLock()
	defer mu.RUnlock()
	for _, p := range sortedLocked() {
		for _, c := range p.Conflicts {
			if _, ok := catalog[c]; !ok {
				return fmt.Errorf("access: %s conflicts with %s, which isn't declared", p.Name, c)
			}
		}
	}
	return nil
}

// Lookup is the permission named, if it's declared.
func Lookup(n string) (Permission, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := catalog[n]
	return p, ok
}

// Declared is every permission declared, by name.
func Declared() []Permission {
	mu.RLock()
	defer mu.RUnlock()
	return sortedLocked()
}

func sortedLocked() []Permission {
	out := make([]Permission, 0, len(catalog))
	for _, n := range slices.Sorted(maps.Keys(catalog)) {
		out = append(out, catalog[n])
	}
	return out
}

// Access is what a membership may do: every permission held, at the widest reach any grant gives it.
type Access struct {
	// User is the member, or the zero UUID for a principal with no person (a workspace's token).
	User uuid.UUID
	// Teams are the teams whose records they reach at team level.
	Teams []uuid.UUID
	// Grants is every permission held, by name, at its reach. One that isn't here isn't held. A restricted field's
	// permissions (FieldPermission) are here when they're granted by name, always at All.
	Grants map[string]Reach
	// Fields is the restricted fields held beyond those granted by name: a built-in role's (Field).
	Fields FieldLevel
}

// Reach is how much of p's object the access covers: None when p isn't held.
func (a Access) Reach(p string) Reach { return a.Grants[p] }

// Holds reports whether the access holds p at any reach.
func (a Access) Holds(p string) bool { return a.Grants[p] > None }

// Conflicts are the pairs of conflicting permissions the access holds, each once, by name.
func (a Access) Conflicts() [][2]string {
	var out [][2]string
	for _, p := range Declared() {
		if !a.Holds(p.Name) {
			continue
		}
		for _, c := range p.Conflicts {
			pair := [2]string{min(p.Name, c), max(p.Name, c)}
			if a.Holds(c) && !slices.Contains(out, pair) {
				out = append(out, pair)
			}
		}
	}
	return out
}

// Builtin is what a built-in role holds: an owner every permission at All, and every restricted field; an admin and a
// member each permission's Admins and Members reach, and an admin every restricted field not kept for owners. A role
// that isn't built in holds nothing. apps are the permissions the workspace's installed apps declare (AppPermissions),
// held as the catalog's are.
func Builtin(role auth.Role, apps ...Permission) Access {
	a := Access{Grants: map[string]Reach{}}
	switch role {
	case auth.RoleOwner:
		a.Fields = AllFields
	case auth.RoleAdmin:
		a.Fields = AdminFields
	case auth.RoleMember:
	}
	for _, p := range append(Declared(), apps...) {
		r := None
		switch role {
		case auth.RoleOwner:
			r = All
		case auth.RoleAdmin:
			r = p.Admins
		case auth.RoleMember:
			r = p.Members
		}
		if r > None {
			a.Grants[p.Name] = r
		}
	}
	return a
}

// ParseReach is the reach the API writes as s, and false for one that isn't.
func ParseReach(s string) (Reach, bool) {
	for _, r := range []Reach{None, Own, Team, All} {
		if r.String() == s {
			return r, true
		}
	}
	return None, false
}

// Compile is what a membership may do: its role's grants, a workspace's own role's or a built-in role's (Builtin),
// widened by what its teams grant, each permission at the widest reach any of them gives. A workspace's own role holds
// restricted fields only by name (NoFields). A grant of a permission nobody declares, other than a restricted field's
// at all, or at a reach that isn't one, is no grant: what a role or a team grants is checked as it's given
// (CheckGrants), and a permission an app took away, or an app uninstalled, is simply gone. apps are the permissions the
// workspace's installed apps declare (AppPermissions): without them, a grant of one is no grant, so a caller that
// doesn't ask for them compiles less, never more.
func Compile(m auth.Membership, apps ...Permission) Access {
	a := Access{Grants: map[string]Reach{}, Teams: m.Teams}
	if m.Grants == nil {
		b := Builtin(m.Role, apps...)
		a.Grants, a.Fields = b.Grants, b.Fields
	} else {
		widen(a, m.Grants, apps)
	}
	widen(a, m.TeamGrants, apps)
	return a
}

// widen raises a's grants to those given, each permission to the wider of the two reaches.
func widen(a Access, grants map[string]string, apps []Permission) {
	for name, reach := range grants {
		r, ok := ParseReach(reach)
		if _, declared := lookupWith(name, apps); (declared || fieldGrant(name, r)) && ok && r > a.Grants[name] {
			a.Grants[name] = r
		}
	}
}

// lookupWith is the permission named, declared by a service or among apps.
func lookupWith(name string, apps []Permission) (Permission, bool) {
	if p, ok := Lookup(name); ok {
		return p, ok
	}
	i := slices.IndexFunc(apps, func(p Permission) bool { return p.Name == name })
	if i < 0 {
		return Permission{}, false
	}
	return apps[i], true
}

// Map is a's grants as a membership carries them (auth.Membership.Grants): each permission's reach by its name.
func (a Access) Map() map[string]string {
	out := make(map[string]string, len(a.Grants))
	for name, r := range a.Grants {
		if r > None {
			out[name] = r.String()
		}
	}
	return out
}

// Within is the access holding what both a and b hold, each at the narrower of their reaches: what someone acting
// for another, with a reach of their own, may do (a workflow, for its owner). A restricted field granted by name to
// one is held when the other is granted it too, or holds every restricted field; an admin's level, which depends on
// the field's definition, holds none here.
func Within(a, b Access) Access {
	out := Access{User: a.User, Teams: a.Teams, Grants: map[string]Reach{}, Fields: fieldsHeld(a.Fields, b.Fields)}
	for name, r := range a.Grants {
		if IsFieldPermission(name) {
			if b.holdsField(name) {
				out.Grants[name] = r
			}
			continue
		}
		if r = min(r, b.Grants[name]); r > None {
			out.Grants[name] = r
		}
	}
	for name, r := range b.Grants {
		if IsFieldPermission(name) && a.Fields == AllFields {
			out.Grants[name] = r
		}
	}
	return out
}

// Beyond is the first permission, by name, that a holds wider than by does, and false when it holds none: nobody grants
// what they don't hold, so a role published or given by by must have none. A restricted field granted by name is held
// by by when it's granted it too or holds every restricted field; and a's level of restricted fields wider than by's
// is named "restricted fields".
func (a Access) Beyond(by Access) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(a.Grants)) {
		if IsFieldPermission(name) {
			if a.Grants[name] > None && !by.holdsField(name) {
				return name, true
			}
			continue
		}
		if a.Grants[name] > by.Grants[name] {
			return name, true
		}
	}
	if a.Fields > by.Fields {
		return fieldsLevelName, true
	}
	return "", false
}

// CheckGrants refuses grants a role can't hold, each by its permission's name: one nobody declares, a reach that isn't
// one, or a reach other than all for a permission without an object or for a restricted field's (FieldPermission).
// apps are the permissions the workspace's installed apps declare (AppPermissions), which may be granted there too.
func CheckGrants(grants map[string]string, apps ...Permission) (Access, error) {
	a := Access{Grants: map[string]Reach{}}
	for _, name := range slices.Sorted(maps.Keys(grants)) {
		p, ok := lookupWith(name, apps)
		if !ok && IsFieldPermission(name) {
			if r, _ := ParseReach(grants[name]); r != All {
				return Access{}, fmt.Errorf("%s: a restricted field's permission, so its reach is all", name)
			}
			a.Grants[name] = All
			continue
		}
		if !ok {
			return Access{}, fmt.Errorf("%s: no service, nor any app installed on the workspace, declares it", name)
		}
		r, ok := ParseReach(grants[name])
		switch {
		case !ok || r == None:
			return Access{}, fmt.Errorf("%s: its reach is own, team or all", name)
		case p.Object == "" && r != All:
			return Access{}, fmt.Errorf("%s: acts on no records, so its reach is all", name)
		}
		a.Grants[name] = r
	}
	return a, nil
}

type accessKey struct{}

// WithAccess carries a in ctx: the edge puts the request's there, once it knows the membership.
func WithAccess(ctx context.Context, a Access) context.Context {
	return context.WithValue(ctx, accessKey{}, a)
}

// FromContext is the access ctx carries, if any.
func FromContext(ctx context.Context) (Access, bool) {
	a, ok := ctx.Value(accessKey{}).(Access)
	return a, ok
}

// Can reports whether the request's access holds p. With no access in ctx it's false: it fails closed.
func Can(ctx context.Context, p string) bool {
	a, ok := FromContext(ctx)
	return ok && a.Holds(p)
}

// Require is nil when the request's access holds p, and otherwise the 403 refusing it (Refusal): for a handler whose
// one operation does what two permissions name, asking for the second as the edge asked for the first.
func Require(ctx context.Context, p string) error {
	if Can(ctx, p) {
		return nil
	}
	return huma.Error403Forbidden(Refusal(p))
}

// Refusal is what a 403 for lacking p says: which permission, and who can change that. The member knows the
// workspace exists, so it's 403, never 404.
func Refusal(p string) string {
	return "This needs the " + p + " permission, which your role in this workspace doesn't have: an owner or " +
		"admin can change your role."
}
