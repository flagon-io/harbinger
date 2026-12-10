package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// LegalHoldsPath is the endpoint naming a workspace's legal holds in force, for another service's retention
// (internal/retention): LegalHoldsRequest in; LegalHolds out, 200. A workspace that's gone has none: the database
// refuses to delete one with a hold in force.
const LegalHoldsPath = "/legal-holds"

// LegalHoldsRequest names the workspace.
type LegalHoldsRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// LegalHold is one hold in force: what it keeps.
type LegalHold struct {
	ID typeid.LegalHoldID `json:"id"`
	// Kinds are the kinds of kept data it keeps; none is everything.
	Kinds []string `json:"kinds"`
}

// LegalHolds is a workspace's holds in force.
type LegalHolds struct {
	Holds []LegalHold `json:"holds"`
}

// Holds is the workspace's legal holds in force (retention.Holds): an error, never none, when tenants can't say, so
// retention removes nothing.
func (c *Client) Holds(ctx context.Context, workspace uuid.UUID) ([]retention.Hold, error) {
	var out LegalHolds
	status, err := c.rpc.Post(ctx, LegalHoldsPath, LegalHoldsRequest{Workspace: typeid.WorkspaceID(workspace)}, &out)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("tenants: finding a workspace's legal holds: %d", status)
	}
	holds := make([]retention.Hold, 0, len(out.Holds))
	for _, h := range out.Holds {
		holds = append(holds, retention.Hold{ID: h.ID.UUID(), Kinds: h.Kinds})
	}
	return holds, nil
}
