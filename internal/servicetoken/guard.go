package servicetoken

import (
	"context"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/tenancy"
)

// Of is what ctx's request has proved, as the edge left it in its context: what a call made for it asserts.
func Of(ctx context.Context) Assertion {
	var a Assertion
	a.Principal, _ = auth.PrincipalFrom(ctx)
	a.Membership, _ = auth.MembershipFrom(ctx)
	a.ClientIP, _ = auth.ClientIPFrom(ctx)
	return a
}

// Token signs a token for a call to the service named audience, asserting what ctx's request has proved (Of).
func (s *Signer) Token(ctx context.Context, audience string) (string, error) {
	return s.Sign(audience, Of(ctx))
}

type assertedKey struct{}

// Context returns ctx as the edge would have left it for a: its principal, its membership and the tenant that makes,
// and its client's address, each where a handler reads it (internal/auth, internal/tenancy). It's marked as asserted
// (Asserted), so the edge in a service's process knows the request was proved already, and by whom.
func (a Assertion) Context(ctx context.Context) context.Context {
	if a.Principal.Kind != "" {
		ctx = auth.WithPrincipal(ctx, a.Principal)
	}
	if a.Membership.Workspace != uuid.Nil() {
		ctx = tenancy.WithTenant(auth.WithMembership(ctx, a.Membership), a.Membership.Workspace)
	}
	if a.ClientIP.IsValid() {
		ctx = auth.WithClientIP(ctx, a.ClientIP)
	}
	return context.WithValue(ctx, assertedKey{}, a)
}

// Asserted returns the assertion a verified token made for ctx's request, and false for one that came with none.
// Only Guard sets it, after verifying the token: nothing a caller sends can.
func Asserted(ctx context.Context) (Assertion, bool) {
	a, ok := ctx.Value(assertedKey{}).(Assertion)
	return a, ok
}

// Guard serves next only to a request carrying a valid token for one of audiences (Header), in a context holding what
// it asserts (Assertion.Context), and the API's request ID (requestid.Header) when it carries one, so the service's
// log lines carry the same request_id as the API's. Anything else is 403, before next runs: never 401, which an
// endpoint answers about a credential it was asked to prove, so a caller without a token can't take it for an answer.
// The token is removed from the request either way, so nothing after reads it.
func Guard(v *Verifier, next http.Handler, audiences ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens := r.Header.Values(Header)
		r.Header.Del(Header)
		if len(tokens) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		a, err := v.Verify(tokens[0], audiences...)
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		ctx := a.Context(r.Context())
		if id := r.Header.Get(requestid.Header); requestid.Valid(id) {
			ctx = requestid.With(ctx, id)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Memberships answers the edge's question about a workspace (auth.Workspaces) in a service's process, from the
// verified assertion alone: the membership the API found for this request, if it's this user's in this workspace, and
// no other. It never asks tenants: the API did, for this request. A workflow acting asks after its owner: the answer
// is the membership the API gave the workflow, its role already no more than its owner's.
type Memberships struct{}

// Membership implements auth.Workspaces.
func (Memberships) Membership(ctx context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	a, ok := Asserted(ctx)
	if !ok || user == uuid.Nil() || a.Membership.Workspace != workspace || a.Membership.Role == "" {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	p := a.Principal
	if p.User != user && (!p.AsWorkflow() || p.Workflow.Owner != user) {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return a.Membership, nil
}
