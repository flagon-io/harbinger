// Package client is the billing service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ForgottenWorkspacesPath says a workspace is being deleted: ForgottenWorkspace in; 204, once its customer at the
// payment provider is deleted with every payment method it has, and its account with it. Saying it twice, or of a
// workspace with no account, changes nothing more.
const ForgottenWorkspacesPath = "/forgotten-workspaces"

// ForgottenWorkspace names the workspace being deleted.
type ForgottenWorkspace struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Client calls the billing service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// BILLING_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Forget says workspace is being deleted, so nothing of it is billed again.
func (c *Client) Forget(ctx context.Context, workspace uuid.UUID) error {
	status, err := c.rpc.Post(ctx, ForgottenWorkspacesPath, ForgottenWorkspace{Workspace: typeid.WorkspaceID(workspace)}, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("billing: forgetting a workspace: %d", status)
	}
	return nil
}
