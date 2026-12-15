package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/metering"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/sudogate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Edge resolves who each request is from, and where it acts, before any operation runs.
//
//   - Who: the credential in `Authorization: Bearer <secret>`, which Credentials proves: a session's token, which www
//     holds for the browser, which never sees it, a personal access token, for a script, an app's OAuth access
//     token, or a workspace's own access token, which proves no person, only the workspace itself. A token (credential.Bearers) that proves no one is 401 on any operation: a script sending one has a bug
//     to hear about, never a quiet answer as nobody. So is an OAuth access token issued for another resource (the MCP
//     server's, at the REST API), with error="invalid_token": a token is accepted only where it was meant for. A dead session's token is a caller who hasn't signed in, not an error, so a browser with a stale
//     cookie can still sign in again; and either is 401 to an operation that declares it needs a caller. When
//     Credentials can't tell (its database or its process is down), 503 with Retry-After: never 401, which would tell
//     the client to drop it.
//
//   - What: an operation's Security (auth.User, auth.SessionOnly) says which kinds of credential it takes, and the
//     scopes a token needs: an OAuth access token's are those it was issued with that its grant still allows. A credential of another kind, or a token without them, is 403 before it runs, with
//     WWW-Authenticate saying why (error="insufficient_scope", and the scopes it lacks). A workspace access token is
//     taken only where the Security says so (auth.Workspace): every operation acting on or as a person refuses it.
//
//   - Where: an operation under a workspace has {workspaceId} in its path, the workspace's ID. The caller names it,
//     and their membership, which Workspaces looks up, decides whether they may act there: the request's tenant is the
//     membership's workspace, never a value the caller supplied. A workspace they don't belong to is 404, as if it
//     didn't exist, and so is an ID that isn't one: anything but a UUID in its canonical form. An OAuth access token
//     must reach the workspace as well (auth.Principal.InWorkspace): one its grant doesn't reach is the same 404. The
//     grant only narrows: it never makes a workspace the tenant without the membership. A principal with no user, a
//     workspace acting as itself (auth.Principal.AsWorkspace), reaches its own workspace alone, its credential's
//     issuer having found it there: any other is the same 404, and there it acts with its principal's role. When
//     Workspaces can't tell, 503 with Retry-After, never a guess either way.
//
//   - Single sign-on: a workspace that requires it (auth.Membership.SSORequired) counts a person's membership only for a
//     session signed in through its single sign-on within auth.SSOWindow, or by an owner's recovery code within
//     auth.RecoveryWindow (auth.Principal.SignedInThrough); a token of theirs only while they have such a session
//     (SignOns). Anything else is 403 there, naming where to sign in: they know the workspace exists, as its member.
//     Their other workspaces are as they were. A workspace's own access token has no person to ask about.
//
//   - Token lifetime: a workspace with a maximum token lifetime (auth.Membership.MaxTokenLifetime, or a workspace
//     access token's own auth.Principal.MaxTokenLifetime) refuses a token made to work longer than it, or forever
//     (auth.Principal.WithinLifetime): 403 there, naming the policy. Elsewhere the token works as it did. A session
//     isn't a token, and is never held to it.
//
//   - Operators: an operator operation (auth.Operator, under /operator/) takes an operator session alone, of an
//     operator with one of its roles; any other credential is 401, as to someone without the console's, and an
//     operator without the roles 403. An operator session is refused by every other operation (403 where it needs a
//     caller; no one where it doesn't). Every operator operation, and signing in to the console, is behind the console's
//     gate (Gate): outside it, 403 before anything else, and 503 while it can't tell. Every operator action, anything
//     but a read, takes the operator's confirmation of exactly this request (Confirmations, auth.ConfirmationHeader):
//     without one that's good, 401 asking for it. An operator acts in a workspace by an operation naming it: the edge
//     makes it the tenant by their roles, never a membership, and the service's queries run in it as a member's do.
//
//   - Apps: an operation that's part of one of Harbinger's own apps (httpapi.App) answers only in a workspace that has
//     it on, foundation apps always (Apps): anywhere else 404, as for a workspace the caller can't reach, and 503 while
//     it can't tell. Installing the app switches its operations on; removing it switches them off.
//
//   - How much: every operation counts against Limits, the general rate limit, per user, whichever their credential
//     (so making tokens buys no more), per workspace for a workspace's own tokens, all of them together, else per
//     client network, and every answer says where the caller stands (RateLimit-Policy, RateLimit). Past it, 429 with
//     Retry-After, before the operation runs. And each request acting in a workspace by a token or an app, never a
//     browser's session, counts once against the workspace's requests meter (Usage), recorded to billing's ledger in
//     batches.
//
//   - Tool calls: the MCP server's tools/call is served through here too (dispatch), with no token: its principal,
//     proved at /mcp, comes in a context key only the dispatcher sets, so no header can forge one. It reaches only
//     an operation that's a tool (httpapi.Tool), or the one calling the tools apps add (httpapi.AppTools), anything
//     else being 404, and isn't counted again: the MCP request that carried it was. From there it's checked like any
//     request. A workflow's action (Handler.AsWorkflow) comes the same way, its principal the workflow's
//     (auth.Principal.AsWorkflow): it reaches what a workspace's own token may, with its scopes, and acts with its
//     role no more than its owner's in the workspace when it acts, asked of Workspaces each time (asWorkflow); with
//     its owner gone, 403. Its calls aren't counted as requests: its runs are what's metered.
//
//   - Where it runs: an operation of a service in another process (Remotes) is checked here like any other, then
//     forwarded to that process (forward.go), with a service token asserting what was proved. The process verifies it
//     and runs the operation behind this same edge (NewService), which takes the request as proved: its principal and
//     membership are the token's (servicetoken.Memberships), and it's neither authenticated nor counted again.
//
// With none set (the OpenAPI document, tests of the platform alone), no request has a user, and none is counted.
type Edge struct {
	Credentials auth.Credentials
	Workspaces  auth.Workspaces
	// SignOns says whether a person has signed in through a workspace's single sign-on lately: what lets their tokens
	// into a workspace requiring it. Nil: none do.
	SignOns auth.SignOns
	Limits  *ratelimit.Limiter
	// Usage counts each request acting in a workspace, by a token or an app, against its requests meter (meter). Nil:
	// none is counted.
	Usage *metering.Tally
	// Gate is the operators' console's gate, which every operator operation and the console's sign-in are behind. Nil:
	// they're all refused.
	Gate *sudogate.Gate
	// Confirmations checks an operator's confirmation of an action. Nil: every operator action is refused.
	Confirmations auth.Confirmations
	// Apps says whether a workspace has an app on, for an app's operations (httpapi.App). Nil: no app's operation
	// answers anywhere.
	Apps auth.Apps
	// Reach says what's on in the workspaces an MCP token reaches, for tools/list: Harbinger's own apps, and the
	// tools installed apps add. Nil: the MCP server lists the core's tools alone.
	Reach mcp.Reach
	// Remotes are the services that run in another process, by name: their operations are registered here, so the
	// document is whole, and forwarded there.
	Remotes map[string]Remote

	// The metadata (RFC 9728) a refusal's challenge names, the REST API's and the MCP server's: set by New.
	apiMetadata, mcpMetadata string
}

// WorkspaceParam is the path parameter naming the workspace an operation acts in, by its ID:
// /workspaces/{workspaceId}/... . An operation's input embeds httpapi.InWorkspace, which declares it.
const WorkspaceParam = httpapi.WorkspaceParam

func (e Edge) middleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(hctx huma.Context, next func(huma.Context)) {
		ctx := hctx.Context()
		p, dispatched := ctx.Value(dispatchedKey{}).(auth.Principal)
		// Proved by the API already, in a service's process: its service token says who, and where (Guard).
		_, asserted := servicetoken.Asserted(ctx)
		// A dispatched request is an MCP tool call, for a tool, by a token issued for the MCP server; or the
		// assistant's action (Act), for an operation it may call, by the session of the person asking it.
		// The tools installed apps add are called through one operation of the core's (httpapi.IsAppTools).
		tool := (httpapi.IsTool(hctx.Operation()) || httpapi.IsAppTools(hctx.Operation())) &&
			p.Resource == auth.ResourceMCP && p.Via == ""
		action := httpapi.ForAssistant(hctx.Operation()) && p.Via == auth.ViaAssistant &&
			p.Kind == credential.Session
		// Or a workflow's action (AsWorkflow), for any operation a workspace's own token may call, which permit
		// checks by its Security as for the token.
		flow := p.AsWorkflow() && p.Via == "" && p.Resource == ""
		// Or a saved view's records (ListAs), for an object's list alone, as whoever asked for the view's.
		listed, _ := ctx.Value(listingKey{}).(bool)
		list := listed && listsObject(api, hctx.Operation())
		switch {
		case dispatched && !tool && !action && !flow && !list:
			_ = huma.WriteErr(api, hctx, http.StatusNotFound, "There's no such tool.")
			return
		case dispatched: // its principal proved already (at /mcp, or the assistant's own request), and counted there
			ctx = auth.WithPrincipal(ctx, p)
		}
		if secret, ok := bearer(hctx.Header("Authorization")); ok && e.Credentials != nil && !dispatched && !asserted {
			p, err := e.Credentials.Authenticate(ctx, secret)
			switch {
			case err == nil && p.Kind == credential.OAuthAccessToken && p.Resource != resourceOf(hctx):
				rejectToken(ctx)
				_ = huma.WriteErr(api, hctx, http.StatusUnauthorized,
					"This token was issued for another resource: ask for one with this one's resource.")
				return
			case err == nil && p.Kind == credential.OperatorSession &&
				!auth.Required(hctx.Operation().Security).Takes(credential.OperatorSession):
				// An operator session is the console's alone: anywhere else, it proves no one.
				if auth.Required(hctx.Operation().Security).Declared() {
					_ = huma.WriteErr(api, hctx, http.StatusForbidden,
						"An operator session works only in the operators' console.")
					return
				}
			case err == nil:
				ctx = auth.WithPrincipal(ctx, p)
			case errors.Is(err, auth.ErrNoCredential) && bearerToken(secret):
				rejectToken(ctx)
				_ = huma.WriteErr(api, hctx, http.StatusUnauthorized,
					"This token doesn't work: it's mistyped, expired or revoked.")
				return
			case errors.Is(err, auth.ErrNoCredential):
				rejectToken(ctx) // a 401 says so: error="invalid_token"
			default:
				hctx.SetHeader("Retry-After", "1")
				_ = huma.WriteErr(api, hctx, http.StatusServiceUnavailable, "authenticating", err)
				return
			}
		}
		if e.Limits != nil && !dispatched && !asserted {
			r := e.Limits.Take(ctx, ratelimit.Caller(ctx))
			for name, value := range e.Limits.Headers(r) {
				hctx.SetHeader(name, value)
			}
			if !r.Allowed {
				_ = huma.WriteErr(api, hctx, http.StatusTooManyRequests,
					"Too many requests. Try again in a moment: Retry-After says when.")
				return
			}
		}
		// A refusal names its resource's metadata: a tool call's is the MCP server's, whatever operation it reaches.
		resourceMetadata := e.apiMetadata
		if dispatched {
			resourceMetadata = e.mcpMetadata
		}
		if httpapi.Gated(hctx.Operation()) && !asserted {
			if status, msg := e.gate(ctx, hctx); status != 0 {
				_ = huma.WriteErr(api, hctx, status, msg)
				return
			}
		}
		if status, msg := permit(ctx, hctx, resourceMetadata); status != 0 {
			_ = huma.WriteErr(api, hctx, status, msg)
			return
		}
		if httpapi.NeedsConfirmation(hctx.Operation()) && !asserted {
			if status, msg := e.confirmed(ctx, hctx); status != 0 {
				if status == http.StatusUnauthorized {
					hctx.SetHeader("WWW-Authenticate", httpapi.OperatorConfirmationChallenge)
				}
				_ = huma.WriteErr(api, hctx, status, msg)
				return
			}
		}
		if inWorkspace(hctx.Operation()) {
			var status int
			var msg string
			ctx, status, msg = e.inWorkspaceAs(ctx, hctx.Param(WorkspaceParam))
			if status != 0 {
				if msg == "" {
					msg = map[int]string{
						http.StatusUnauthorized:       "Sign in to continue.",
						http.StatusNotFound:           "There's no such workspace.",
						http.StatusServiceUnavailable: "Workspaces can't be reached right now. Try again in a moment.",
					}[status]
				}
				if status == http.StatusServiceUnavailable {
					hctx.SetHeader("Retry-After", "1")
				}
				if status == http.StatusUnprocessableEntity {
					var id typeid.WorkspaceID
					_ = huma.WriteErr(api, hctx, status, "validation failed", &huma.ErrorDetail{
						Location: "path." + WorkspaceParam, Message: id.UnmarshalText(nil).Error()})
					return
				}
				_ = huma.WriteErr(api, hctx, status, msg)
				return
			}
			if app := httpapi.AppOf(hctx.Operation()); app != "" && !asserted {
				if status, msg := e.appOn(ctx, app); status != 0 {
					if status == http.StatusServiceUnavailable {
						hctx.SetHeader("Retry-After", "1")
					}
					_ = huma.WriteErr(api, hctx, status, msg)
					return
				}
			}
			if ctx, status, msg = withAccess(ctx, hctx.Operation()); status != 0 {
				_ = huma.WriteErr(api, hctx, status, msg)
				return
			}
			e.meter(ctx, asserted || listed) // a view's list is the request that asked for it, counted already
		}
		next(huma.WithContext(hctx, ctx))
	}
}

// withAccess returns ctx carrying what the request's membership may do (access.FromContext), and refuses an operation
// whose permission it doesn't hold: 403 naming the permission, since the caller knows the workspace exists. A
// membership's access is its role's and its teams' (access.Compile): a built-in role's, or the published grants of the
// workspace's own role, widened by what the member's teams grant, all of which the membership carries. It's compiled afresh each request from the membership the edge just read, so
// a role's change, or a role's new version published, takes effect on the member's next request. An operator is no member: permit let them
// by their roles, and they carry no access. An installed app's access is its scopes' permissions and its app's own
// (access.Installation).
func withAccess(ctx context.Context, op *huma.Operation) (context.Context, int, string) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return ctx, 0, ""
	}
	a := access.Compile(m)
	p, ok := auth.PrincipalFrom(ctx)
	installation := ok && p.AsInstallation()
	if installation {
		a = access.Installation(p.Scopes, p.Permissions) // its app's own permissions too, which no membership carries
	} else if ok && !p.AsWorkspace() {
		a.User = p.User
	}
	ctx = access.WithAccess(ctx, a)
	switch name := httpapi.PermissionOf(op); {
	case name == "" || name == httpapi.AnyMemberPermission || a.Holds(name):
		return ctx, 0, ""
	case installation:
		return ctx, http.StatusForbidden, "This needs the " + name + " permission, which this installation's " +
			"token doesn't hold: its scopes don't cover it."
	default:
		return ctx, http.StatusForbidden, access.Refusal(name)
	}
}

// appOn checks the request's workspace has app on, returning the status and message refusing it, or 0: 404 without
// it, as for a workspace the caller can't reach, and 503 while Apps can't tell.
func (e Edge) appOn(ctx context.Context, app string) (int, string) {
	t, ok := tenancy.FromContext(ctx)
	if !ok || e.Apps == nil {
		return http.StatusNotFound, "There's no such app in this workspace."
	}
	on, err := e.Apps.Installed(ctx, t, app)
	switch {
	case err != nil:
		return http.StatusServiceUnavailable, "Apps can't be reached right now. Try again in a moment."
	case !on:
		return http.StatusNotFound, "There's no such app in this workspace: an owner or admin adds it from the Marketplace."
	}
	return 0, ""
}

// meter counts a request acting in a workspace against its requests meter: one by a token or an app, the REST API's
// or an MCP tool call's. The app's own requests, a person's session in a browser, aren't API usage, and aren't
// counted; nor is a request a service's process takes from the API, which counted it already (asserted).
func (e Edge) meter(ctx context.Context, asserted bool) {
	if e.Usage == nil || asserted {
		return
	}
	p, ok := auth.PrincipalFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	// A workflow's calls aren't requests: its runs are what's metered (docs/engineering/workflows.md#metering).
	if !ok || !inWorkspace || p.Kind == credential.Session || p.AsWorkflow() {
		return
	}
	e.Usage.Add(m.Workspace, RequestsMeter, 1)
}

// RequestsMeter is the catalog's meter the edge counts requests against (internal/entitlements).
const RequestsMeter = "requests"

// bearerToken reports whether secret has a token's prefix (credential.Bearers), whatever follows it.
func bearerToken(secret string) bool {
	for prefix := range credential.Bearers {
		if strings.HasPrefix(secret, prefix) {
			return true
		}
	}
	return false
}

// resourceOf is the resource a request with a bearer token belongs to, which an OAuth access token must have been
// issued for: the REST API's, always. The MCP server's tool calls are its own, and carry no token: the dispatcher
// hands the edge their principal (dispatch).
func resourceOf(huma.Context) auth.Resource { return auth.ResourceAPI }

type rejectedTokenKey struct{}

// rejectToken records that the request's token isn't a live session's, for its 401's challenge (statusRecorder).
func rejectToken(ctx context.Context) {
	if rejected, ok := ctx.Value(rejectedTokenKey{}).(*bool); ok {
		*rejected = true
	}
}

// inWorkspace reports whether op acts in a workspace: {workspaceId} is in its path.
func inWorkspace(op *huma.Operation) bool { return strings.Contains(op.Path, "{"+WorkspaceParam+"}") }

// requireSecurity refuses an operation under a workspace that doesn't declare it needs a caller (auth.User,
// auth.Workspace or auth.SessionOnly): only a member, or the workspace itself, acts in a workspace, so the document
// must say so, or the API doesn't start. So does one taking a workspace access token outside a workspace: with no user,
// it has nowhere else to act.
func requireSecurity(_ *huma.OpenAPI, op *huma.Operation) {
	req := auth.Required(op.Security)
	if inWorkspace(op) && !req.Declared() {
		panic("server: operation " + op.OperationID + " acts in a workspace: it needs Security: auth.User(...)")
	}
	operator := strings.HasPrefix(op.Path, httpapi.OperatorPath)
	if operator && (len(req.Kinds) != 1 || !req.Takes(credential.OperatorSession)) {
		panic("server: operation " + op.OperationID + " is under " + httpapi.OperatorPath + ": it needs Security: " +
			"auth.Operator(...), and nothing else")
	}
	if req.Takes(credential.OperatorSession) && !operator && !strings.HasPrefix(op.Path, httpapi.OperatorSessionsPath) {
		panic("server: operation " + op.OperationID + " takes an operator session outside " + httpapi.OperatorPath +
			": put it there")
	}
	if httpapi.AppOf(op) != "" && !inWorkspace(op) {
		panic("server: operation " + op.OperationID + " is part of an app: it needs {workspaceId} in its path, " +
			"since an app is on in a workspace")
	}
	if !inWorkspace(op) && req.Takes(credential.WorkspaceAccessToken) {
		panic("server: operation " + op.OperationID + " takes a workspace access token outside a workspace: it " +
			"needs {workspaceId} in its path, or Security: auth.User(...)")
	}
	requirePermission(op, req, operator)
}

// requirePermission refuses an operation under a workspace that doesn't name the permission it needs
// (httpapi.Permission) or say any member may call it (httpapi.AnyMember), or names a permission nobody declared
// (internal/access), or one whose scope its tokens don't need: the permission and the scope can't disagree. An
// operation outside a workspace, or an operator's, names none.
func requirePermission(op *huma.Operation, req auth.Requirement, operator bool) {
	name := httpapi.PermissionOf(op)
	if !inWorkspace(op) || operator {
		if name != "" {
			panic("server: operation " + op.OperationID + " names a permission outside a workspace: only a " +
				"member's operation needs one")
		}
		return
	}
	switch name {
	case "":
		panic("server: operation " + op.OperationID + " acts in a workspace: it needs Extensions: " +
			"httpapi.Permission(...), or httpapi.AnyMember() when every member may call it")
	case httpapi.AnyMemberPermission:
		return
	}
	p, ok := access.Lookup(name)
	if !ok {
		panic("server: operation " + op.OperationID + " needs " + name + ", which no service declares " +
			"(its client package's permissions)")
	}
	if scopes := req.Scopes[credential.PersonalAccessToken]; len(scopes) > 0 && !slices.Contains(scopes, p.Scope) {
		panic("server: operation " + op.OperationID + " needs " + name + ", whose scope is " + p.Scope +
			", but its tokens need " + strings.Join(scopes, ", ") + ": the permission and the scope disagree")
	}
}

// permit checks the request's principal against what its operation's Security declares, and returns the status and
// message refusing it, or 0: 401 proving no one, 403 by a kind of credential the operation doesn't take, or by a
// token without the scopes it needs, each 403 with its challenge (httpapi.ScopeChallenge).
func permit(ctx context.Context, hctx huma.Context, resourceMetadata string) (int, string) {
	req := auth.Required(hctx.Operation().Security)
	if !req.Declared() {
		return 0, ""
	}
	p, ok := auth.PrincipalFrom(ctx)
	if req.Takes(credential.OperatorSession) {
		switch {
		case !ok || p.Kind != credential.OperatorSession:
			return http.StatusUnauthorized, "Sign in to the operators' console to continue."
		case len(req.Missing(p)) > 0:
			return http.StatusForbidden, "Your operator roles don't include this: it's for " +
				strings.Join(req.Missing(p), " or ") + "."
		}
		return 0, ""
	}
	if !ok {
		return http.StatusUnauthorized, "Sign in to continue."
	}
	if !req.Takes(p.Kind) && p.AsWorkspace() && len(req.Kinds) > 1 {
		hctx.SetHeader("WWW-Authenticate", httpapi.ScopeChallenge(resourceMetadata,
			"This acts as a person: a workspace's or an installed app's token can't do it."))
		return http.StatusForbidden, "Only a person can do this, not a workspace access token or an installation token."
	}
	if !req.Takes(p.Kind) {
		hctx.SetHeader("WWW-Authenticate",
			httpapi.ScopeChallenge(resourceMetadata, "This takes a signed-in session: a token can't do it."))
		return http.StatusForbidden, "Only a signed-in session can do this, not a token."
	}
	if missing := req.Missing(p); len(missing) > 0 {
		hctx.SetHeader("WWW-Authenticate",
			httpapi.ScopeChallenge(resourceMetadata, "This token lacks the scopes this needs.", missing...))
		return http.StatusForbidden, "This token doesn't have the scopes this needs: " +
			strings.Join(missing, ", ") + "."
	}
	return 0, ""
}

// inWorkspaceAs returns ctx acting in the workspace with this ID as the signed-in user's member, or the status
// refusing it, and its message where it isn't the status's own. An ID that isn't a workspace's (package typeid) is
// 422, as Huma answers for any other parameter of the wrong type, with the database never asked; and a workspace has
// the one address, never a second spelling of it. A workspace that doesn't exist, or the principal's credential doesn't
// reach, is 404, the membership never asked for the second: the two are one answer.
//
// A principal with no user (auth.Principal.AsWorkspace) has no membership to ask for: its credential's issuer found it
// in its one workspace, which InWorkspace reaches alone, and it acts there with its own role, at most.
func (e Edge) inWorkspaceAs(ctx context.Context, workspace string) (context.Context, int, string) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || e.Workspaces == nil {
		return ctx, http.StatusUnauthorized, ""
	}
	ws, err := typeid.Parse[typeid.WorkspaceID](workspace)
	if err != nil {
		return ctx, http.StatusUnprocessableEntity, ""
	}
	id := ws.UUID()
	if !p.InWorkspace(id) {
		return ctx, http.StatusNotFound, ""
	}
	if p.AsWorkflow() {
		return e.asWorkflow(ctx, p, id)
	}
	if p.AsInstallation() {
		// An installed app acts with what its scopes cover (access.Installation), carried as its membership's grants,
		// so a service compiling the membership (access.Compile) holds the same set, its app's own aside.
		return tenancy.WithTenant(auth.WithMembership(ctx, auth.Membership{Workspace: id,
			Grants: access.Installation(p.Scopes, p.Permissions).Map()}), id), 0, ""
	}
	if p.AsWorkspace() {
		if !p.WithinLifetime(p.MaxTokenLifetime) {
			return ctx, http.StatusForbidden, pastLifetime(p.MaxTokenLifetime)
		}
		return tenancy.WithTenant(auth.WithMembership(ctx, auth.Membership{Workspace: id, Role: p.Role,
			MaxTokenLifetime: p.MaxTokenLifetime}), id), 0, ""
	}
	if p.Kind == credential.OperatorSession {
		// An operator is no member: permit let them by their roles, and the workspace is the tenant for the
		// operation's queries alone. One that doesn't exist is the operation's 404.
		return tenancy.WithTenant(ctx, id), 0, ""
	}
	if p.User == uuid.Nil() { // no one InWorkspace should have let by: fail closed
		return ctx, http.StatusNotFound, ""
	}
	m, err := e.Workspaces.Membership(ctx, p.User, id)
	if errors.Is(err, auth.ErrNoWorkspace) {
		return ctx, http.StatusNotFound, ""
	}
	if err != nil {
		return ctx, http.StatusServiceUnavailable, ""
	}
	if !p.WithinLifetime(m.MaxTokenLifetime) {
		return ctx, http.StatusForbidden, pastLifetime(m.MaxTokenLifetime)
	}
	if m.SSORequired {
		signedIn, err := e.signedInThrough(ctx, p, m.Workspace)
		if err != nil {
			return ctx, http.StatusServiceUnavailable, ""
		}
		if !signedIn {
			return ctx, http.StatusForbidden, "This workspace requires single sign-on: sign in through it, at /sso/" +
				m.Slug + ", to reach it."
		}
	}
	return tenancy.WithTenant(auth.WithMembership(ctx, m), m.Workspace), 0, ""
}

// asWorkflow returns ctx acting in the workspace with this ID as a workflow, p (auth.Principal.AsWorkflow), or the
// status refusing it: it acts with its own role, at most its owner's in the workspace now, so a workflow never does
// what its owner can't, and one whose owner has left does nothing until someone takes it over. Asked on every call, as
// a person's membership is: a role changed while a run waits holds for its next action.
func (e Edge) asWorkflow(ctx context.Context, p auth.Principal, id uuid.UUID) (context.Context, int, string) {
	owner, err := e.Workspaces.Membership(ctx, p.Workflow.Owner, id)
	if errors.Is(err, auth.ErrNoWorkspace) {
		return ctx, http.StatusForbidden, "This workflow's owner isn't a member of the workspace any more, so it " +
			"can't act: an owner or admin takes it over by saving it."
	}
	if err != nil {
		return ctx, http.StatusServiceUnavailable, ""
	}
	if owner.Grants != nil || owner.TeamGrants != nil {
		// An owner with the workspace's own role, or whose teams grant them more: the workflow holds what its role and
		// they both hold, and reaches their teams' records.
		within := access.Within(access.Builtin(p.Role), access.Compile(owner)).Map()
		return tenancy.WithTenant(auth.WithMembership(ctx, auth.Membership{Workspace: id, Role: owner.Role,
			Grants: within, Teams: owner.Teams}), id), 0, ""
	}
	role := auth.Lower(p.Role, owner.Role)
	if role == "" {
		return ctx, http.StatusForbidden, "This workflow has no role to act with."
	}
	return tenancy.WithTenant(auth.WithMembership(ctx, auth.Membership{Workspace: id, Role: role}), id), 0, ""
}

// pastLifetime is the refusal of a token that doesn't keep to its workspace's maximum token lifetime of limit: the
// policy named, and what to do. The token keeps working everywhere else it reaches.
func pastLifetime(limit time.Duration) string {
	days := auth.LifetimeDays(limit)
	unit := "days"
	if days == 1 {
		unit = "day"
	}
	return fmt.Sprintf("This workspace's policy allows only tokens that expire within %d %s of being made, and "+
		"this one doesn't: it can't reach this workspace. Use a token that keeps to the policy.", days, unit)
}

// signedInThrough reports whether p satisfies a workspace's requirement of single sign-on: a session by how it signed
// in, and a person's token by whether they have such a session (SignOns), within auth.SSOWindow.
func (e Edge) signedInThrough(ctx context.Context, p auth.Principal, workspace uuid.UUID) (bool, error) {
	now := time.Now()
	if p.Kind == credential.Session {
		return p.SignedInThrough(workspace, now), nil
	}
	if e.SignOns == nil {
		return false, nil
	}
	return e.SignOns.SignedInThrough(ctx, p.User, workspace, now.Add(-auth.SSOWindow))
}

// gate refuses a request outside the operators' console's gate: 403, or 503 while it can't tell.
func (e Edge) gate(ctx context.Context, hctx huma.Context) (int, string) {
	if e.Gate == nil {
		return http.StatusForbidden, "The operators' console isn't reachable from here."
	}
	err := e.Gate.Admit(ctx, headerOf(hctx))
	switch {
	case errors.Is(err, sudogate.ErrUnavailable):
		hctx.SetHeader("Retry-After", "5")
		return http.StatusServiceUnavailable, "The console's gate can't check this right now. Try again in a moment."
	case err != nil:
		return http.StatusForbidden, "The operators' console isn't reachable from here."
	}
	return 0, ""
}

// confirmed refuses an operator's action without their confirmation of exactly this request: 401, or 503 while it
// can't be told. The body is read here, for its digest, and handed on to the operation as it came.
func (e Edge) confirmed(ctx context.Context, hctx huma.Context) (int, string) {
	p, _ := auth.PrincipalFrom(ctx)
	r, _ := humago.Unwrap(hctx)
	body, err := io.ReadAll(io.LimitReader(r.Body, maxConfirmedBody+1))
	if err != nil || len(body) > maxConfirmedBody {
		return http.StatusRequestEntityTooLarge, "This action's body is too large."
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	header := hctx.Header(auth.ConfirmationHeader)
	digest, err := auth.ConfirmationDigest(hctx.Method(), hctx.URL().Path, body)
	if err != nil {
		return http.StatusBadRequest, "This action's body isn't JSON."
	}
	if header == "" || e.Confirmations == nil {
		return http.StatusUnauthorized, "Confirm this with your key."
	}
	err = e.Confirmations.Confirm(ctx, p, header, digest)
	switch {
	case errors.Is(err, auth.ErrUnconfirmed):
		return http.StatusUnauthorized, "Confirm this with your key: that confirmation isn't good for it."
	case err != nil:
		hctx.SetHeader("Retry-After", "1")
		return http.StatusServiceUnavailable, "Confirmations can't be checked right now. Try again in a moment."
	}
	return 0, ""
}

// maxConfirmedBody is the most an operator action's body may be: its digest is taken whole.
const maxConfirmedBody = 64 << 10

// headerOf is the request's headers.
func headerOf(hctx huma.Context) http.Header {
	h := http.Header{}
	hctx.EachHeader(func(name, value string) { h.Add(name, value) })
	return h
}

// bearer returns the token in an Authorization header's Bearer scheme.
func bearer(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}
