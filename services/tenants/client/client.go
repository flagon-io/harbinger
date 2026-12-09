// Package client is the tenants service's client, for the edge and other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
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
