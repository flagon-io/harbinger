package auth

import (
	"slices"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The OpenAPI document's security schemes, one for each kind of credential, by the kind's name. An operation's
// Security lists the schemes it takes, each with the scopes a credential of that kind needs.
const (
	SessionScheme = string(credential.Session)
	TokenScheme   = string(credential.PersonalAccessToken)
	OAuthScheme   = string(credential.OAuthAccessToken)
	// WorkspaceTokenScheme is a workspace access token's: the workspace itself, with no person behind it.
	WorkspaceTokenScheme = string(credential.WorkspaceAccessToken)
)

// User is the Security of an operation a signed-in person may call by a session, or by a personal access token or an
// app's OAuth access token holding every one of scopes: what a person's own token may do, an app they authorized may
// do as them. A session holds every scope. Declaring it is what enforces it: the edge answers 401 to a request
// proving no one, and 403 to a token without the scopes, before the operation runs. A scope that isn't in the catalog
// (internal/scope), or that a token can't hold, stops the API from starting.
func User(scopes ...string) []map[string][]string {
	if len(scopes) == 0 {
		panic("auth: User needs the scopes a token must hold: a token with none can do nothing")
	}
	for _, name := range scopes {
		if !scope.Holds(credential.PersonalAccessToken, name) || !scope.Holds(credential.OAuthAccessToken, name) {
			panic("auth: " + name + " isn't a scope a personal access token and an OAuth access token can hold " +
				"(internal/scope)")
		}
	}
	return []map[string][]string{{SessionScheme: {}}, {TokenScheme: slices.Clone(scopes)},
		{OAuthScheme: slices.Clone(scopes)}}
}

// Workspace is the Security of an operation in a workspace that a person may call as User says, or the workspace
// itself may, by its own access token holding every one of scopes: what makes sense with no person behind it. An
// operation that acts on or as a person (anything about "me", or naming who did it) declares User instead, and a
// workspace access token is 403 there. Every scope must be one a workspace access token can hold (internal/scope), and
// the operation must be under a workspace ({workspaceId} in its path, which the edge checks), or the API doesn't start.
func Workspace(scopes ...string) []map[string][]string {
	security := User(scopes...)
	for _, name := range scopes {
		if !scope.Holds(credential.WorkspaceAccessToken, name) {
			panic("auth: " + name + " isn't a scope a workspace access token can hold (internal/scope)")
		}
	}
	return append(security, map[string][]string{WorkspaceTokenScheme: slices.Clone(scopes)})
}

// SessionOnly is the Security of an operation only a signed-in person's session may call: managing the account
// itself (its sessions, its tokens), which no token may do, whatever its scopes. A token is 403.
func SessionOnly() []map[string][]string { return []map[string][]string{{SessionScheme: {}}} }

// Requirement is what an operation's Security asks of its caller.
type Requirement struct {
	// Kinds are the kinds of credential it takes; none for an operation anyone may call.
	Kinds []credential.Kind
	// Scopes are those a token needs, by kind.
	Scopes map[credential.Kind][]string
}

// Required reads an operation's Security.
func Required(security []map[string][]string) Requirement {
	r := Requirement{Scopes: map[credential.Kind][]string{}}
	for _, alternative := range security {
		for name, scopes := range alternative {
			kind := credential.Kind(name)
			if !slices.Contains(r.Kinds, kind) {
				r.Kinds = append(r.Kinds, kind)
			}
			r.Scopes[kind] = append(r.Scopes[kind], scopes...)
		}
	}
	return r
}

// Declared reports whether the operation needs a caller at all.
func (r Requirement) Declared() bool { return len(r.Kinds) > 0 }

// Takes reports whether the operation takes a credential of kind.
func (r Requirement) Takes(kind credential.Kind) bool { return slices.Contains(r.Kinds, kind) }

// Missing is the scopes p needs here and doesn't hold, by name.
func (r Requirement) Missing(p Principal) []string {
	var missing []string
	for _, name := range r.Scopes[p.Kind] {
		if !p.Has(name) && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	return missing
}
