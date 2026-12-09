// Package scope is the catalog of what a credential may be allowed to do: each scope's name, what it allows, and
// which kinds of credential may hold one. A session holds every scope; a personal access token holds those its maker
// chose, from those a token may hold.
//
// A scope is added with the first operation that checks it, never ahead of one: a scope nothing checks would promise
// a limit the API doesn't keep. An operation names the scopes it needs in its Security (auth.User), and the API's
// house rules (cmd/harbinger) check every scope named there is here. GET /scopes serves the catalog.
//
// Names are `<resource>:<action>`, the resource as its collection is named in the API's paths (workspaces), and the
// action read or write; write doesn't imply read.
package scope

import (
	"slices"

	"github.com/flagon-io/harbinger/internal/credential"
)

// Scope is one thing a credential may be allowed to do.
type Scope struct {
	// Name is how the API, the document and a token name it.
	Name string
	// Description says what it allows, for a person choosing a token's scopes.
	Description string
	// Kinds are the kinds of credential that may hold it.
	Kinds []credential.Kind
}

// The scopes.
const (
	UserRead        = "user:read"
	UserWrite       = "user:write"
	WorkspacesRead  = "workspaces:read"
	WorkspacesWrite = "workspaces:write"
)

var either = []credential.Kind{credential.Session, credential.PersonalAccessToken}

var catalog = []Scope{
	{Name: UserRead, Description: "Read your own account: your name and your addresses.", Kinds: either},
	{Name: UserWrite, Description: "Change your own profile: your name and your avatar.", Kinds: either},
	{Name: WorkspacesRead, Description: "List the workspaces you belong to, and read each, with your role in it.",
		Kinds: either},
	{Name: WorkspacesWrite, Description: "Create workspaces, which you then own.", Kinds: either},
}

// All is every scope, by name.
func All() []Scope {
	all := slices.Clone(catalog)
	slices.SortFunc(all, func(a, b Scope) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return all
}

// Lookup returns the scope with this name, and false when there's none.
func Lookup(name string) (Scope, bool) {
	i := slices.IndexFunc(catalog, func(s Scope) bool { return s.Name == name })
	if i < 0 {
		return Scope{}, false
	}
	return catalog[i], true
}

// Holds reports whether a credential of kind may hold the scope with this name: false for a scope that isn't one.
func Holds(kind credential.Kind, name string) bool {
	s, ok := Lookup(name)
	return ok && slices.Contains(s.Kinds, kind)
}
