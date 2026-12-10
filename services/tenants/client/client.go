// Package client is the tenants service's client, for the edge and other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/rpc"
)

// MembershipPath is the endpoint saying whether a person belongs to a workspace: MembershipRequest in; Membership
// out, 200, or 404 when there's no such workspace or they're not in it, one answer for both.
const MembershipPath = "/memberships"

// MembershipRequest names the person and the workspace.
type MembershipRequest struct {
	User      uuid.UUID `json:"user_id"`
	Workspace uuid.UUID `json:"workspace_id"`
}

// Membership is the person's place in the workspace.
type Membership struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Role      string    `json:"role"`
}

// RosterPath is the endpoint naming a workspace and its members, for a service to find what of theirs reaches it
// (apps: the grants to every workspace of a member's): RosterRequest in; Roster out, 200, or 404 when there's no such
// workspace.
const RosterPath = "/rosters"

// RosterRequest names the workspace.
type RosterRequest struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// Roster is a workspace's name and its members, by user ID.
type Roster struct {
	Name    string      `json:"name"`
	Members []uuid.UUID `json:"user_ids"`
}

// UserWorkspacesPath is the endpoint listing the workspaces a person belongs to, by ID: UserWorkspacesRequest in;
// []uuid.UUID out, 200, none for someone in none.
const UserWorkspacesPath = "/user-workspaces"

// UserWorkspacesRequest names the person.
type UserWorkspacesRequest struct {
	User uuid.UUID `json:"user_id"`
}

// PlanPath is the endpoint moving a workspace's plan, or where it stands: PlanMove in; Plan out, 200; 404 when
// there's no such workspace; 409 when moving to Free and an owner has a Free workspace already (and OrPending isn't
// set).
const PlanPath = "/plans"

// PlanMove says where a workspace's plan goes.
type PlanMove struct {
	Workspace uuid.UUID `json:"workspace_id"`
	// Plan is free or pay_as_you_go; Status active or pending.
	Plan   string `json:"plan"`
	Status string `json:"status"`
	// OrPending moves it to Pay as you go pending, rather than refusing, when Free isn't open to an owner.
	OrPending bool `json:"or_pending"`
	// By is who asked: a person, or the zero UUID for the payment provider's word.
	By uuid.UUID `json:"by"`
}

// Plan is where a workspace's plan stands after a move.
type Plan struct {
	Plan   string `json:"plan"`
	Status string `json:"status"`
}

// ErrFreeTaken is a move to Free refused: an owner has a Free workspace already.
var ErrFreeTaken = errors.New("tenants: an owner has a Free workspace already")

// Client calls the tenants service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// TENANTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Membership implements auth.Workspaces.
func (c *Client) Membership(ctx context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	var m Membership
	status, err := c.rpc.Post(ctx, MembershipPath, MembershipRequest{User: user, Workspace: workspace}, &m)
	switch {
	case err != nil:
		return auth.Membership{}, err
	case status == http.StatusNotFound:
		return auth.Membership{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return auth.Membership{}, fmt.Errorf("tenants: membership: %d", status)
	}
	return auth.Membership{Workspace: m.Workspace, Role: auth.Role(m.Role)}, nil
}

// Roster returns a workspace's name and its members, or auth.ErrNoWorkspace when there's no such workspace.
func (c *Client) Roster(ctx context.Context, workspace uuid.UUID) (Roster, error) {
	var r Roster
	status, err := c.rpc.Post(ctx, RosterPath, RosterRequest{Workspace: workspace}, &r)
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
	var ids []uuid.UUID
	status, err := c.rpc.Post(ctx, UserWorkspacesPath, UserWorkspacesRequest{User: user}, &ids)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("tenants: user workspaces: %d", status)
	}
	return ids, nil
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
