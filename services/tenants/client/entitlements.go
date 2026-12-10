package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EntitlementsPath is the endpoint saying what a workspace's entitlements give another service, decided where they
// always are (internal/entitlements.For), so no service ever checks which plan a workspace is on:
// EntitlementsRequest in; Entitlements out, 200, or 404 when there's no such workspace.
const EntitlementsPath = "/entitlements"

// EntitlementsRequest names the workspace.
type EntitlementsRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Entitlements are the parts of a workspace's entitlements other services read.
type Entitlements struct {
	// AIDefaultModelRole is the model role its metered AI work runs on until its owners choose another.
	AIDefaultModelRole string `json:"ai_default_model_role"`
}

// Entitlements returns the workspace's entitlements, or auth.ErrNoWorkspace when there's no such workspace.
func (c *Client) Entitlements(ctx context.Context, workspace uuid.UUID) (Entitlements, error) {
	var e Entitlements
	status, err := c.rpc.Post(ctx, EntitlementsPath, EntitlementsRequest{Workspace: typeid.WorkspaceID(workspace)}, &e)
	switch {
	case err != nil:
		return Entitlements{}, err
	case status == http.StatusNotFound:
		return Entitlements{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return Entitlements{}, fmt.Errorf("tenants: entitlements: %d", status)
	}
	return e, nil
}
