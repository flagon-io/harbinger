package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// SetupPath is the endpoint saying what a member has set up in a workspace, for the assistant (services/ai):
// SetupRequest in; Setup out, 200, or 404 when there's no such workspace or the person isn't in it, one answer for
// both. The workspace's own setup is in it only for its owners and admins, so a member's assistant never sees it.
const SetupPath = "/setups"

// SetupRequest names the person and the workspace.
type SetupRequest struct {
	User      typeid.UserID      `json:"user_id"`
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Setup is the person's place in the workspace, and, for its owners and admins, what the workspace has set up.
type Setup struct {
	Role      string          `json:"role"`
	Name      string          `json:"workspace_name"`
	Workspace *WorkspaceSetup `json:"workspace,omitzero"`
}

// WorkspaceSetup is what a workspace has set up: its plan, its people, its domains and its single sign-on.
type WorkspaceSetup struct {
	Plan            string `json:"plan"`
	Members         int64  `json:"members"`
	OpenInvitations int64  `json:"open_invitations"`
	Domains         int64  `json:"domains"`
	VerifiedDomains int64  `json:"verified_domains"`
	SSOConfigured   bool   `json:"sso_configured"`
	SSORequired     bool   `json:"sso_required"`
}

// Setup returns what the person has set up in the workspace, or auth.ErrNoWorkspace when there's no such workspace
// or they're not in it.
func (c *Client) Setup(ctx context.Context, user, workspace uuid.UUID) (Setup, error) {
	var s Setup
	status, err := c.rpc.Post(ctx, SetupPath, SetupRequest{User: typeid.UserID(user),
		Workspace: typeid.WorkspaceID(workspace)}, &s)
	switch {
	case err != nil:
		return Setup{}, err
	case status == http.StatusNotFound:
		return Setup{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return Setup{}, fmt.Errorf("tenants: setup: %d", status)
	}
	return s, nil
}
