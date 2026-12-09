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
