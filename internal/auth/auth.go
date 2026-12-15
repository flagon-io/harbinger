// Package auth is who a request comes from and where it acts: the principal its credential proves (a user, by a
// session, a personal access token or an app's OAuth access token; or a workspace itself, by its own access token,
// with no user at all; each with what it may do, and where), and, for a route under a workspace, the caller's
// membership there, which makes the workspace the request's tenant. The edge
// (internal/server) resolves both once, from the caller's credential and the path, and puts them in the request's
// context; services read them here and from package tenancy, nowhere else.
//
// What an operation needs of its caller is declared in its Security (User, SessionOnly, security.go), and the edge
// enforces exactly what's declared.
//
// The platform never imports a service: identity answers for credentials and tenants for memberships, each through
// the interface here, wired together in cmd/harbinger.
package auth

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

// Credentials proves who holds a credential: a session's token, a personal access token, an OAuth access token or a
// workspace access token. identity implements it for the first two, apps for the third, tenants for the fourth.
type Credentials interface {
	// Authenticate returns the principal the secret proves, or ErrNoCredential when it proves no one. Any other
	// error is a failure to tell, never an answer.
	Authenticate(ctx context.Context, secret string) (Principal, error)
}

// Principal is who a request acts for, and by which credential: a person (User), or, with no user, a workspace itself
// (Workspace), by its own access token. A principal with no user never does what only a person may: an operation takes
// it only where its Security says so (Workspace, security.go), and UserFrom answers false for it.
type Principal struct {
	// User is the person: zero for a principal acting as a workspace.
	User uuid.UUID
	// Kind is the kind of credential they sent.
	Kind credential.Kind
	// CredentialID is that credential's ID: the session's, or the token's.
	CredentialID uuid.UUID
	// Scopes are a token's: what its maker allowed it, or, for an OAuth access token, what it was issued with that
	// its grant still allows. A session holds every scope, whatever this says.
	Scopes []string
	// CredentialCreatedAt and CredentialExpiresAt are when a token was made and when it stops working, zero for one
	// that never expires: what a workspace's maximum token lifetime is checked against (WithinLifetime). For an OAuth
	// access token, which works an hour and is refreshed, made is when its line of tokens started (the code exchange
	// that began its family, when the person last authorized the app), so the line's age is what's held to the cap.
	// Both zero for a session.
	CredentialCreatedAt, CredentialExpiresAt time.Time
	// SignedInAt is when a session started: when its holder last proved who they are, by password or code. Zero for
	// a token. Sensitive operations ask that it be recent (httpapi.RecentSignIn).
	SignedInAt time.Time
	// SignInMethod is how a session started (identity's sessions.method: "password", "email_code", "sso" or
	// "recovery_code"), for what depends on how someone proved who they are; empty for a token.
	SignInMethod string
	// SignInWorkspace is the workspace whose single sign-on a session signed in through (SignInSSO), or whose
	// recovery code it used (SignInRecoveryCode): what a workspace requiring single sign-on asks of a session
	// (SignedInThrough). Zero for any other.
	SignInWorkspace uuid.UUID
	// Via is what the person acted through when it wasn't the API directly: ViaAssistant for an action the assistant
	// took for them, on their confirmation. Empty for any other. It never adds to what they may do: the request is
	// theirs, by their own credential, and the security log says how it came.
	Via Via

	// What follows is an OAuth access token's alone, zero for any other kind, but App, which an installation token
	// has too.

	// App is the app the token was issued to, and Authorization the person's grant to it.
	App, Authorization uuid.UUID
	// Resource is the one resource the token was issued for: the REST API or the MCP server.
	Resource Resource
	// AllWorkspaces is a grant to every workspace the person belongs to, now or later; otherwise Workspaces are those
	// it reaches. Either only narrows: a workspace the person doesn't belong to is never reached.
	AllWorkspaces bool
	Workspaces    []uuid.UUID

	// What follows is a principal's with no user alone: a workspace access token's, an installation token's
	// (Installation), or a workflow's (Workflow), zero for any other kind.

	// Workspace is the one workspace it acts in, as that workspace itself, not as any person.
	Workspace uuid.UUID
	// Role is the role whose permissions it acts with there, at most: what an operation's own checks of a member's
	// role ask of it (a workspace access token acts with an admin's, never an owner's). With none, it reaches nothing.
	// An installation token has none: what it may do is its scopes' permissions (Installation).
	Role Role
	// Installation is the installation an installation token acts as, its app's (App): the app itself, in its one
	// Workspace, with no person and no role. What it may do there is the permissions its scopes cover, and Permissions,
	// its app's own that its scopes cover, each at all (docs/engineering/permissions.md#tokens-apps-and-agents).
	Installation uuid.UUID
	Permissions  []string
	// MaxTokenLifetime is its workspace's maximum token lifetime, zero for none, as its issuer (tenants, which keeps
	// the setting) read it with the token: what the edge holds it to, as a person's membership carries it for theirs.
	MaxTokenLifetime time.Duration
	// Workflow is the workflow a principal with no user is, when a workflow's run is acting (AsWorkflow): its kind is
	// a workspace access token's, so it calls what one may, and the API's dispatcher alone sets it, never a credential
	// or a header. Zero for any other.
	Workflow WorkflowActor

	// What follows is an operator session's alone, zero for any other kind.

	// OperatorRoles are the roles the operator has on this install (docs/engineering/operators.md#roles): what the
	// operator operations they may call are, never anything in a workspace.
	OperatorRoles []OperatorRole
}

// OperatorRole is what an install's operator may do: each a set of operator operations, which declare the roles that
// may call them (Operator, security.go).
type OperatorRole string

// The operator roles. An admin may call every operator operation.
const (
	OperatorSupport OperatorRole = "support"
	OperatorBilling OperatorRole = "billing"
	OperatorAdmin   OperatorRole = "admin"
)

// OperatorRoles is every operator role, in the order the docs list them.
var OperatorRoles = []OperatorRole{OperatorSupport, OperatorBilling, OperatorAdmin}

// Operates reports whether the principal is an operator who may call an operation open to roles: by an operator
// session, as an admin or with any one of them. With no roles named, any operator may.
func (p Principal) Operates(roles ...OperatorRole) bool {
	if p.Kind != credential.OperatorSession || p.User == uuid.Nil() || len(p.OperatorRoles) == 0 {
		return false
	}
	if len(roles) == 0 || slices.Contains(p.OperatorRoles, OperatorAdmin) {
		return true
	}
	for _, r := range roles {
		if slices.Contains(p.OperatorRoles, r) {
			return true
		}
	}
	return false
}

// Resource is what an OAuth access token was issued for (RFC 8707): it's accepted there and nowhere else.
type Resource string

// The resources.
const (
	// ResourceAPI is the REST API: every operation but the MCP server's.
	ResourceAPI Resource = "api"
	// ResourceMCP is the MCP server, and the operations its tools dispatch to, only as tools.
	ResourceMCP Resource = "mcp"
)

// Via is what a person acted through (Principal.Via).
type Via string

// ViaAssistant is an action the assistant took for the person: a read it made, or a change they confirmed.
const ViaAssistant Via = "assistant"

// InWorkspace reports whether the principal's credential reaches the workspace with this ID: a session's or a personal
// access token's reaches every workspace (their membership alone decides), an OAuth access token's those its grant
// does, and a workspace access token's its own workspace alone. Any other kind reaches none, so a kind added without
// saying how it reaches a workspace fails closed. It never makes anyone a member: for a person, the edge asks for the
// membership too.
func (p Principal) InWorkspace(id uuid.UUID) bool {
	ids, all := p.Reach()
	return all || slices.Contains(ids, id)
}

// Reach is the workspaces the principal's credential reaches, as InWorkspace answers: all of them (true), or only
// those listed, never nil then, so a list across workspaces can filter by it (GET /workspaces).
func (p Principal) Reach() ([]uuid.UUID, bool) {
	switch p.Kind {
	case credential.Session, credential.PersonalAccessToken:
		return nil, true
	case credential.OAuthAccessToken:
		if p.AllWorkspaces {
			return nil, true
		}
		return append([]uuid.UUID{}, p.Workspaces...), false
	case credential.WorkspaceAccessToken, credential.InstallationToken:
		if p.AsWorkspace() {
			return []uuid.UUID{p.Workspace}, false
		}
	case credential.OperatorSession:
		// An operator reaches a workspace through an operator operation alone, which names it: the edge makes it the
		// tenant by their roles, never a membership (internal/server's edge).
		if len(p.OperatorRoles) > 0 {
			return nil, true
		}
	}
	return []uuid.UUID{}, false
}

// AsWorkspace reports whether the principal acts in its one workspace with no user: a workspace access token's, as the
// workspace itself, with a role to act with; or an installation token's (AsInstallation), as its app. Any other kind,
// or one missing what it needs, is no such principal.
func (p Principal) AsWorkspace() bool {
	if p.User != uuid.Nil() || p.Workspace == uuid.Nil() {
		return false
	}
	if p.Kind == credential.WorkspaceAccessToken {
		return p.Role != ""
	}
	return p.AsInstallation()
}

// AsInstallation reports whether the principal is an installed app acting as itself, by its installation token: in
// its one workspace, as its installation and its app, with no user and no role. Any other kind, or one missing any of
// them, is no such principal.
func (p Principal) AsInstallation() bool {
	return p.Kind == credential.InstallationToken && p.User == uuid.Nil() && p.Workspace != uuid.Nil() &&
		p.Installation != uuid.Nil() && p.App != uuid.Nil() && p.Role == ""
}

// WorkflowActor is a workflow acting in its workspace (services/workflows): a principal of its own, with a member who
// owns it, never that member. The edge holds what it does to its owner's role in the workspace when it acts, and what
// it changes records the workflow, its owner and its run as who did it.
type WorkflowActor struct {
	// ID is the workflow, Owner the member who owns it, and Run the run acting.
	ID, Owner, Run uuid.UUID
	// Chain is the workflows whose runs led here, oldest first, ending with this one: what the events its changes
	// record carry, so a workflow never starts again on its own changes, and a chain of them stops at a depth.
	Chain []uuid.UUID
}

// AsWorkflow reports whether the principal is a workflow acting: a principal with no user (AsWorkspace), with a
// workflow, its owner and its run. It calls the operations a workspace's own token may (Workspace), with the scopes it
// carries, and a role no more than its owner's.
func (p Principal) AsWorkflow() bool {
	return p.AsWorkspace() && p.Workflow.ID != uuid.Nil() && p.Workflow.Owner != uuid.Nil() &&
		p.Workflow.Run != uuid.Nil()
}

// Lower is the lesser of two roles: the most a principal acting for someone may do, as theirs. A role that isn't one
// is less than any.
func Lower(a, b Role) Role {
	rank := map[Role]int{RoleMember: 1, RoleAdmin: 2, RoleOwner: 3}
	low := a
	if rank[b] < rank[a] {
		low = b
	}
	if rank[low] == 0 {
		return ""
	}
	return low
}

// Has reports whether the principal holds the scope with this name.
func (p Principal) Has(name string) bool {
	if !scope.Holds(p.Kind, name) {
		return false
	}
	return p.Kind == credential.Session || slices.Contains(p.Scopes, name)
}

// The ways a session signs in that single sign-on asks about (docs/engineering/single-sign-on.md#requiring-it), and
// how long each satisfies a workspace that requires it.
const (
	// SignInSSO is a session signed in through a workspace's single sign-on: it satisfies that workspace's
	// requirement for SSOWindow.
	SignInSSO = "sso"
	// SignInRecoveryCode is a session an owner started with one of their recovery codes for a workspace: it satisfies
	// that workspace's requirement for RecoveryWindow, enough to fix or turn off its connection.
	SignInRecoveryCode = "recovery_code"
	SSOWindow          = 24 * time.Hour
	RecoveryWindow     = time.Hour
)

// SignedInThrough reports whether the principal's session satisfies a workspace's requirement of single sign-on at
// now: it signed in through that workspace's single sign-on within SSOWindow, or by one of its recovery codes within
// RecoveryWindow. A token never does by itself: its person's sessions decide (SignOns).
func (p Principal) SignedInThrough(workspace uuid.UUID, now time.Time) bool {
	if p.Kind != credential.Session || workspace == uuid.Nil() || p.SignInWorkspace != workspace {
		return false
	}
	switch p.SignInMethod {
	case SignInSSO:
		return now.Sub(p.SignedInAt) < SSOWindow
	case SignInRecoveryCode:
		return now.Sub(p.SignedInAt) < RecoveryWindow
	}
	return false
}

// WithinLifetime reports whether the principal's credential keeps to a workspace's maximum token lifetime of limit
// (docs/engineering/workspaces.md#maximum-token-lifetime): made to stop working at most limit after it was made. Zero
// limit is no policy, and a session is never held to one: it isn't a token. A token that never expires never keeps to
// one.
func (p Principal) WithinLifetime(limit time.Duration) bool {
	if limit <= 0 || p.Kind == credential.Session {
		return true
	}
	if p.CredentialCreatedAt.IsZero() || p.CredentialExpiresAt.IsZero() {
		return false
	}
	return !p.CredentialExpiresAt.After(p.CredentialCreatedAt.Add(limit))
}

// LifetimeDays is a maximum token lifetime as people set it, in whole days: 0 for none.
func LifetimeDays(limit time.Duration) int { return int(limit / (24 * time.Hour)) }

// SignOns says whether a person has a live session signed in through a workspace's single sign-on since a time: what
// lets their tokens into a workspace that requires it. identity implements it.
type SignOns interface {
	SignedInThrough(ctx context.Context, user, workspace uuid.UUID, since time.Time) (bool, error)
}

// Workspaces says whether a user belongs to a workspace. tenants implements it.
type Workspaces interface {
	// Membership returns user's membership of the workspace with this ID, or ErrNoWorkspace when there's no
	// such workspace or user isn't a member: the two are one answer, so a caller can't learn which workspaces exist.
	Membership(ctx context.Context, user, workspace uuid.UUID) (Membership, error)
}

// Apps says whether a workspace has an app on: a foundation app, which every workspace has, or an installed one.
// An app's operations ask it before they answer (httpapi.App); apps' client implements it.
type Apps interface {
	Installed(ctx context.Context, workspace uuid.UUID, app string) (bool, error)
}

// Membership is a user's place in a workspace.
type Membership struct {
	// Workspace is the workspace's ID, which is its tenant's: the rows it owns carry it as tenant_id.
	Workspace uuid.UUID
	Role      Role
	// SSORequired is the workspace requiring single sign-on of its members, and Slug its address, where its sign-in
	// link is (/sso/<slug>): the edge lets the membership count only for a principal that signed in through it.
	SSORequired bool
	Slug        string
	// MaxTokenLifetime is the workspace's maximum token lifetime, zero for none: the edge lets the membership count
	// for a token only while it keeps to it (Principal.WithinLifetime).
	MaxTokenLifetime time.Duration
	// Grants are what a workspace's own role grants, each permission's reach by its name ("crm.deal:read": "team"),
	// as tenants read them from the role's published version; nil for a built-in role, whose grants are the
	// catalog's (internal/access).
	Grants map[string]string
	// TeamGrants are what the teams they're in grant them, and the teams above those, each permission's reach by its
	// name, at the widest any of them gives; nil when none grants anything.
	TeamGrants map[string]string
	// Teams are the teams whose records they reach at team level: those they're in, and the teams below those.
	Teams []uuid.UUID
}

// IsZero reports whether m is no membership at all: outside a workspace.
func (m Membership) IsZero() bool {
	return m.Workspace == uuid.Nil() && m.Role == "" && !m.SSORequired && m.Slug == "" && m.MaxTokenLifetime == 0 &&
		m.Grants == nil && m.TeamGrants == nil && m.Teams == nil
}

// Role is what a member may do in a workspace: a built-in role, or the key of one the workspace made.
type Role string

// The built-in roles, from most to least.
const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

var (
	// ErrNoCredential is a secret that proves no one: unknown, malformed, expired, revoked or signed out.
	ErrNoCredential = errors.New("no such credential")
	// ErrNoWorkspace is a workspace the user can't act in.
	ErrNoWorkspace = errors.New("no such workspace")
)

type (
	clientIPKey   struct{}
	principalKey  struct{}
	membershipKey struct{}
)

// WithClientIP returns ctx from a client at addr: the address the edge found the request came from (internal/server's
// clientIP), or the zero Addr when it couldn't tell.
func WithClientIP(ctx context.Context, addr netip.Addr) context.Context {
	return context.WithValue(ctx, clientIPKey{}, addr)
}

// ClientIPFrom returns the client's address, and false when the edge couldn't tell. It's personal data: count by it
// (ClientNetwork), never log it, and keep it only as a record's evidence (an acceptance, a consent, an audit event), for
// as long as that record is kept.
func ClientIPFrom(ctx context.Context) (netip.Addr, bool) {
	addr, _ := ctx.Value(clientIPKey{}).(netip.Addr)
	return addr, addr.IsValid()
}

// ClientNetwork is the network a client address stands for, as anything counting by client counts it: an IPv4
// address alone (a /32), and an IPv6 address by its /64, the smallest network one subscriber is normally given (RFC
// 6177), so one host can't take a fresh allowance for each of the 2^64 addresses it may use. Every client the edge
// couldn't place is one: "unknown", so going without an address buys nothing.
func ClientNetwork(addr netip.Addr) string {
	if !addr.IsValid() {
		return "unknown"
	}
	addr = addr.Unmap().WithZone("")
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	return netip.PrefixFrom(addr, bits).Masked().String()
}

// WithPrincipal returns ctx acting for p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns who ctx acts for, a person or a workspace itself (Principal.AsWorkspace), and false when the
// request proved no one.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok && (p.User != uuid.Nil() || p.AsWorkspace())
}

// WithUser returns ctx acting for user by a session: for tests of what only needs to know who.
func WithUser(ctx context.Context, user uuid.UUID) context.Context {
	return WithPrincipal(ctx, Principal{User: user, Kind: credential.Session})
}

// UserFrom returns the user ctx acts for, by whichever credential, and false when the request proved no one, or only a
// workspace acting as itself (Principal.AsWorkspace): there's no person to answer with.
func UserFrom(ctx context.Context) (uuid.UUID, bool) {
	p, ok := PrincipalFrom(ctx)
	return p.User, ok && p.User != uuid.Nil()
}

// WithMembership returns ctx acting in the membership's workspace.
func WithMembership(ctx context.Context, m Membership) context.Context {
	return context.WithValue(ctx, membershipKey{}, m)
}

// MembershipFrom returns the membership ctx acts under, and false outside a workspace.
func MembershipFrom(ctx context.Context) (Membership, bool) {
	m, ok := ctx.Value(membershipKey{}).(Membership)
	return m, ok
}
