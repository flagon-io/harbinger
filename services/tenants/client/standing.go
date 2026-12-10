package client

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// StandingsPath is the endpoint saying where a workspace stands for billing: its plan, any operator's grant, and how
// much of each limit it uses where that's counted. StandingRequest in; Standing out, 200, or 404 when there's no
// such workspace. Answered the same whether or not the installation bills: the plan is what's stored, which applies
// once it does.
const StandingsPath = "/standings"

// StandingRequest names the workspace.
type StandingRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// Standing is where a workspace stands for billing.
type Standing struct {
	// Plan is free or pay_as_you_go; Status active or pending.
	Plan   string `json:"plan"`
	Status string `json:"status"`
	// Complimentary is its standing complimentary grant, pay_as_you_go or unlimited; empty for none. A grant past
	// its end isn't standing, though its lapse hasn't run.
	Complimentary string `json:"complimentary"`
	// ComplimentaryReason is why it was granted, in the operator's words: for operators, never the workspace's
	// owners. Empty for none.
	ComplimentaryReason string `json:"complimentary_reason"`
	// ComplimentaryEndsAt is when it lapses, nil for no end, or none.
	ComplimentaryEndsAt *time.Time `json:"complimentary_ends_at"`
	// Used is how much of each limit it uses, by the catalog's limit ID, where that's counted: members, its members
	// and its open invitations, as the members limit's check counts them.
	Used map[string]int64 `json:"used"`
}

// Standing returns where a workspace stands for billing, or auth.ErrNoWorkspace when there's no such workspace.
func (c *Client) Standing(ctx context.Context, workspace uuid.UUID) (Standing, error) {
	var s Standing
	status, err := c.rpc.Post(ctx, StandingsPath, StandingRequest{Workspace: typeid.WorkspaceID(workspace)}, &s)
	switch {
	case err != nil:
		return Standing{}, err
	case status == http.StatusNotFound:
		return Standing{}, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return Standing{}, fmt.Errorf("tenants: standing: %d", status)
	}
	return s, nil
}
