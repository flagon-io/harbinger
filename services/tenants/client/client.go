// Package client is the tenants service's client, for the edge and other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// MembershipPath is the endpoint saying whether a person belongs to a workspace: MembershipRequest in; Membership
// out, 200, or 404 when there's no such workspace or they're not in it, one answer for both.
const MembershipPath = "/memberships"

// MembershipRequest names the person and the workspace.
type MembershipRequest struct {
	User      typeid.UserID      `json:"user_id"`
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Membership is the person's place in the workspace.
type Membership struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Role      string             `json:"role"`
	// SSORequired is the workspace requiring single sign-on of its members, and Slug its address.
	SSORequired bool   `json:"sso_required"`
	Slug        string `json:"slug"`
	// MaxTokenLifetimeDays is the workspace's maximum token lifetime, in days, 0 for none.
	MaxTokenLifetimeDays int `json:"max_token_lifetime_days,omitzero"`
	// Grants are what the workspace's own role grants, each permission's reach by its name: absent for a built-in
	// role (auth.Membership.Grants).
	Grants map[string]string `json:"grants,omitempty"`
	// TeamGrants are what their teams grant them, and Teams the teams whose records they reach at team level
	// (auth.Membership.TeamGrants and Teams).
	TeamGrants map[string]string `json:"team_grants,omitempty"`
	Teams      []typeid.TeamID   `json:"teams,omitempty"`
}

// RosterPath is the endpoint naming a workspace and its members, for a service to find what of theirs reaches it
// (apps: the grants to every workspace of a member's): RosterRequest in; Roster out, 200, or 404 when there's no such
// workspace.
const RosterPath = "/rosters"

// RosterRequest names the workspace.
type RosterRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Roster is a workspace's name and its members, by user ID, with Managers those of them who manage the apps reaching
// it, its owners and admins: who hears of what's installed on it.
type Roster struct {
	Name string `json:"name"`
	// Slug is its address, for links to its pages.
	Slug     string          `json:"slug"`
	Members  []typeid.UserID `json:"user_ids"`
	Managers []typeid.UserID `json:"manager_ids"`
	// Owners are its owners alone: those told what only owners decide (the ai service's retired models).
	Owners []typeid.UserID `json:"owner_ids"`
}

// UserWorkspacesPath is the endpoint listing the workspaces a person belongs to, by ID: UserWorkspacesRequest in;
// []uuid.UUID out, 200, none for someone in none.
const UserWorkspacesPath = "/user-workspaces"

// UserWorkspacesRequest names the person.
type UserWorkspacesRequest struct {
	User typeid.UserID `json:"user_id"`
}

// PlanPath is the endpoint moving a workspace's plan, or where it stands: PlanMove in; Plan out, 200; 404 when
// there's no such workspace; 409 when moving to Free and an owner has a Free workspace already (and OrPending isn't
// set).
const PlanPath = "/plans"

// PlanMove says where a workspace's plan goes.
type PlanMove struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	// Plan is free or pay_as_you_go; Status active or pending.
	Plan   string `json:"plan"`
	Status string `json:"status"`
	// OrPending moves it to Pay as you go pending, rather than refusing, when Free isn't open to an owner.
	OrPending bool `json:"or_pending"`
	// By is who asked: a person, or the zero UUID for the payment provider's word.
	By typeid.UserID `json:"by"`
}

// Plan is where a workspace's plan stands after a move.
type Plan struct {
	Plan   string `json:"plan"`
	Status string `json:"status"`
}

// AuthenticatePath is the endpoint proving a workspace access token (hbw_), for the edge: AuthenticateRequest in;
// Principal out, 200, or 401 for a token that proves no one: unknown, mistyped, expired or revoked.
const AuthenticatePath = "/authenticate"

// AuthenticateRequest is the token to prove.
type AuthenticateRequest struct {
	Token string `json:"token"`
}

// Principal is who a workspace access token acts as, on the wire: its workspace itself, with no user.
type Principal struct {
	Workspace    typeid.WorkspaceID            `json:"workspace_id"`
	CredentialID typeid.WorkspaceAccessTokenID `json:"credential_id"`
	Scopes       []string                      `json:"scopes"`
	// Role is the role whose permissions it acts with, at most.
	Role string `json:"role"`
	// CreatedAt and ExpiresAt are the token's making and expiry, zero for none; MaxTokenLifetimeDays is its
	// workspace's maximum token lifetime, 0 for none (auth.Principal).
	CreatedAt            time.Time `json:"created_at"`
	ExpiresAt            time.Time `json:"expires_at,omitzero"`
	MaxTokenLifetimeDays int       `json:"max_token_lifetime_days,omitzero"`
}

// AccessTokenNamesPath is the endpoint naming a workspace's access tokens, for the security log, which names who
// acted: AccessTokenNamesRequest in; AccessTokenNames out, 200. An ID that isn't one of the workspace's is left out.
const AccessTokenNamesPath = "/access-token-names"

// AccessTokenNamesRequest names the workspace and its tokens' IDs.
type AccessTokenNamesRequest struct {
	Workspace typeid.WorkspaceID              `json:"workspace_id"`
	IDs       []typeid.WorkspaceAccessTokenID `json:"ids"`
}

// AccessTokenNames is each token's name, by its ID.
type AccessTokenNames struct {
	Names map[typeid.WorkspaceAccessTokenID]string `json:"names"`
}

// WorkspaceNamesPath is the endpoint naming workspaces by ID, for apps, which shows who owns an app where it's
// installed, and exports, which names the workspace an archive is of and links to it: WorkspaceNamesRequest in;
// WorkspaceNames out, 200. An ID that isn't a workspace's is left out.
const WorkspaceNamesPath = "/workspace-names"

// WorkspaceNamesRequest names the workspaces by ID: at most 100.
type WorkspaceNamesRequest struct {
	IDs []typeid.WorkspaceID `json:"ids"`
}

// WorkspaceNames is each workspace's name, by its ID, and its slug, its address for links to its pages.
type WorkspaceNames struct {
	Names map[typeid.WorkspaceID]string `json:"names"`
	Slugs map[typeid.WorkspaceID]string `json:"slugs"`
}

// ErrFreeTaken is a move to Free refused: an owner has a Free workspace already.
var ErrFreeTaken = errors.New("tenants: an owner has a Free workspace already")

// The endpoints about one person across their workspaces, for identity when they delete their account or export it.
const (
	// ClosurePlansPath is what deleting a person's account would do to each workspace they're in: Person in;
	// ClosurePlan out, 200. Nothing changes.
	ClosurePlansPath = "/closure-plans"
	// ClosuresPath takes a person out of every workspace, as ClosurePlan says, deleting those they're the only member
	// of, and deletes the invitations to their account: Person in; 204, or 409 when a workspace stops it, before
	// anything changes. Safe to repeat: what's done stays done, and the rest is done again.
	ClosuresPath = "/closures"
	// PersonExportsPath is what tenants holds of a person: Person in; PersonExport out, 200.
	PersonExportsPath = "/person-exports"
)

// Person names a person.
type Person struct {
	User typeid.UserID `json:"user_id"`
}

// What deleting a person's account does to a workspace they're in.
const (
	// OutcomeBlocks: they're its only owner, and it has other members. It stops the deletion until they hand it on
	// or delete it.
	OutcomeBlocks = "blocks"
	// OutcomeHeld: they're its only member, and it has a legal hold in force, which keeps it. It stops the deletion
	// until the hold is released.
	OutcomeHeld = "held"
	// OutcomeDeleted: they're its only member. It's deleted with the account.
	OutcomeDeleted = "deleted"
	// OutcomeLeft: someone else stays to own it. They leave it.
	OutcomeLeft = "left"
)

// WorkspaceOutcome is one of a person's workspaces, and what deleting their account does to it.
type WorkspaceOutcome struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Slug      string             `json:"slug"`
	Name      string             `json:"name"`
	Role      string             `json:"role"`
	Members   int64              `json:"members"`
	Outcome   string             `json:"outcome"`
}

// ClosurePlan is what deleting a person's account does to each of their workspaces.
type ClosurePlan struct {
	Workspaces []WorkspaceOutcome `json:"workspaces"`
}

// Blocked reports whether a workspace stops the deletion.
func (p ClosurePlan) Blocked() bool {
	for _, w := range p.Workspaces {
		if w.Outcome == OutcomeBlocks || w.Outcome == OutcomeHeld {
			return true
		}
	}
	return false
}

// ExportedMembership is a workspace a person belongs to, for their export.
type ExportedMembership struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Slug      string             `json:"slug"`
	Name      string             `json:"name"`
	Role      string             `json:"role"`
	JoinedAt  time.Time          `json:"joined_at"`
}

// ExportedInvitation is an invitation waiting for a person, for their export.
type ExportedInvitation struct {
	ID            typeid.InvitationID `json:"id"`
	Workspace     typeid.WorkspaceID  `json:"workspace_id"`
	WorkspaceName string              `json:"workspace_name"`
	Role          string              `json:"role"`
	Email         *string             `json:"email"`
	InvitedBy     typeid.UserID       `json:"invited_by"`
	CreatedAt     time.Time           `json:"created_at"`
	ExpiresAt     time.Time           `json:"expires_at"`
}

// PersonExport is what tenants holds of a person: their memberships, and the invitations waiting for them.
type PersonExport struct {
	Memberships []ExportedMembership `json:"memberships"`
	Invitations []ExportedInvitation `json:"invitations"`
}

// ErrClosureBlocked is a deletion a workspace stops: the plan says which.
var ErrClosureBlocked = errors.New("tenants: a workspace stops the account's deletion")

// Client calls the tenants service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// TENANTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Membership implements auth.Workspaces.
func (c *Client) Membership(ctx context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	var m Membership
	status, err := c.rpc.Post(ctx, MembershipPath, MembershipRequest{User: typeid.UserID(user), Workspace: typeid.WorkspaceID(workspace)}, &m)
	switch {
	case err != nil:
		return auth.Membership{}, err
	case status == http.StatusNotFound:
		return auth.Membership{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return auth.Membership{}, fmt.Errorf("tenants: membership: %d", status)
	}
	out := auth.Membership{Workspace: m.Workspace.UUID(), Role: auth.Role(m.Role), SSORequired: m.SSORequired,
		Slug: m.Slug, MaxTokenLifetime: Days(m.MaxTokenLifetimeDays), Grants: m.Grants, TeamGrants: m.TeamGrants}
	for _, t := range m.Teams {
		out.Teams = append(out.Teams, t.UUID())
	}
	return out, nil
}

// Roster returns a workspace's name and its members, or auth.ErrNoWorkspace when there's no such workspace.
func (c *Client) Roster(ctx context.Context, workspace uuid.UUID) (Roster, error) {
	var r Roster
	status, err := c.rpc.Post(ctx, RosterPath, RosterRequest{Workspace: typeid.WorkspaceID(workspace)}, &r)
	switch {
	case err != nil:
		return Roster{}, err
	case status == http.StatusNotFound:
		return Roster{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return Roster{}, fmt.Errorf("tenants: roster: %d", status)
	}
	return r, nil
}

// UserWorkspaces returns the workspaces a person belongs to, by ID.
func (c *Client) UserWorkspaces(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	var ids []typeid.WorkspaceID
	status, err := c.rpc.Post(ctx, UserWorkspacesPath, UserWorkspacesRequest{User: typeid.UserID(user)}, &ids)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("tenants: user workspaces: %d", status)
	}
	return typeid.UUIDs(ids), nil
}

// SignUpChecksPath is the endpoint saying whether an account may be made for an address, for identity before it makes one:
// SignUpRequest in; SignUp out, 200. Always, but where the install runs a single workspace and has it: there, only
// for an address with an invitation that still works.
const SignUpChecksPath = "/sign-up-checks"

// SignUpRequest names the address an account would be made for.
type SignUpRequest struct {
	Email string `json:"email"`
}

// SignUp says whether an account may be made for the address.
type SignUp struct {
	Open bool `json:"open"`
}

// SignUpOpen says whether an account may be made for the address.
func (c *Client) SignUpOpen(ctx context.Context, email string) (bool, error) {
	var out SignUp
	status, err := c.rpc.Post(ctx, SignUpChecksPath, SignUpRequest{Email: email}, &out)
	switch {
	case err != nil:
		return false, err
	case status != http.StatusOK:
		return false, fmt.Errorf("tenants: sign-ups: %d", status)
	}
	return out.Open, nil
}

// Authenticate implements auth.Credentials for workspace access tokens (hbw_): the principal is the workspace itself,
// with no user.
func (c *Client) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	var p Principal
	status, err := c.rpc.Post(ctx, AuthenticatePath, AuthenticateRequest{Token: secret}, &p)
	switch {
	case err != nil:
		return auth.Principal{}, err
	case status == http.StatusUnauthorized:
		return auth.Principal{}, auth.ErrNoCredential
	case status != http.StatusOK:
		return auth.Principal{}, fmt.Errorf("tenants: authenticating: %d", status)
	}
	return auth.Principal{Kind: credential.WorkspaceAccessToken, CredentialID: p.CredentialID.UUID(), Scopes: p.Scopes,
		Workspace: p.Workspace.UUID(), Role: auth.Role(p.Role), CredentialCreatedAt: p.CreatedAt,
		CredentialExpiresAt: p.ExpiresAt, MaxTokenLifetime: Days(p.MaxTokenLifetimeDays)}, nil
}

// Days is a maximum token lifetime of this many days, as auth holds it: 0 for none.
func Days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// AccessTokenNames is the names of the workspace's access tokens with these IDs, by ID.
func (c *Client) AccessTokenNames(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (
	map[uuid.UUID]string, error) {
	var out AccessTokenNames
	status, err := c.rpc.Post(ctx, AccessTokenNamesPath, AccessTokenNamesRequest{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.WorkspaceAccessTokenID](ids)}, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("tenants: access token names: %d", status)
	}
	names := make(map[uuid.UUID]string, len(out.Names))
	for id, name := range out.Names {
		names[id.UUID()] = name
	}
	return names, nil
}

// WorkspaceNames is the names of the workspaces with these IDs, by ID, at most 100: one that isn't there is left
// out.
func (c *Client) WorkspaceNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	names := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	var out WorkspaceNames
	status, err := c.rpc.Post(ctx, WorkspaceNamesPath, WorkspaceNamesRequest{IDs: typeid.IDs[typeid.WorkspaceID](ids)},
		&out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("tenants: workspace names: %d", status)
	}
	for id, name := range out.Names {
		names[id.UUID()] = name
	}
	return names, nil
}

// WorkspaceName returns the workspace's name and its slug, or auth.ErrNoWorkspace when there's no such workspace: for
// what a service tells people about it, linking to its pages.
func (c *Client) WorkspaceName(ctx context.Context, workspace uuid.UUID) (name, slug string, err error) {
	var out WorkspaceNames
	status, err := c.rpc.Post(ctx, WorkspaceNamesPath,
		WorkspaceNamesRequest{IDs: []typeid.WorkspaceID{typeid.WorkspaceID(workspace)}}, &out)
	switch {
	case err != nil:
		return "", "", err
	case status != http.StatusOK:
		return "", "", fmt.Errorf("tenants: workspace names: %d", status)
	}
	id := typeid.WorkspaceID(workspace)
	name, ok := out.Names[id]
	if !ok {
		return "", "", auth.ErrNoWorkspace
	}
	return name, out.Slugs[id], nil
}

// MovePlan moves a workspace's plan.
func (c *Client) MovePlan(ctx context.Context, m PlanMove) (Plan, error) {
	var p Plan
	status, err := c.rpc.Post(ctx, PlanPath, m, &p)
	switch {
	case err != nil:
		return Plan{}, err
	case status == http.StatusConflict:
		return Plan{}, ErrFreeTaken
	case status == http.StatusNotFound:
		return Plan{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return Plan{}, fmt.Errorf("tenants: plan: %d", status)
	}
	return p, nil
}

// ClosurePlan says what deleting user's account would do to each of their workspaces.
func (c *Client) ClosurePlan(ctx context.Context, user uuid.UUID) (ClosurePlan, error) {
	var p ClosurePlan
	status, err := c.rpc.Post(ctx, ClosurePlansPath, Person{User: typeid.UserID(user)}, &p)
	switch {
	case err != nil:
		return ClosurePlan{}, err
	case status != http.StatusOK:
		return ClosurePlan{}, fmt.Errorf("tenants: closure plan: %d", status)
	}
	return p, nil
}

// Close takes user out of every workspace, as their plan says: ErrClosureBlocked, before anything changes, when a
// workspace stops it (ClosurePlan says which).
func (c *Client) Close(ctx context.Context, user uuid.UUID) error {
	status, err := c.rpc.Post(ctx, ClosuresPath, Person{User: typeid.UserID(user)}, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusConflict:
		return ErrClosureBlocked
	case status != http.StatusNoContent:
		return fmt.Errorf("tenants: closing: %d", status)
	}
	return nil
}

// Export is what tenants holds of user.
func (c *Client) Export(ctx context.Context, user uuid.UUID) (PersonExport, error) {
	var e PersonExport
	status, err := c.rpc.Post(ctx, PersonExportsPath, Person{User: typeid.UserID(user)}, &e)
	switch {
	case err != nil:
		return PersonExport{}, err
	case status != http.StatusOK:
		return PersonExport{}, fmt.Errorf("tenants: export: %d", status)
	}
	return e, nil
}
