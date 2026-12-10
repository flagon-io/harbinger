package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// WorkspaceGone is a deleted workspace, as its event carries it.
type WorkspaceGone struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	// Reason is why: deleted by an owner, or with its only member's account.
	Reason string `json:"reason"`
}

// Why a workspace was deleted (WorkspaceGone.Reason).
const (
	DeletedByOwner       = "deleted"        // an owner deleted it
	DeletedAccountClosed = "account_closed" // its only member deleted their account
)

// WorkspaceDeleted is a workspace deleted: every service holding its data follows it and purges it
// (internal/purge), then confirms (ConfirmPurge).
var WorkspaceDeleted = events.Type[WorkspaceGone]{Name: "workspace.deleted", Version: 1, Subject: "workspace",
	Visibility: events.Internal,
	Description: "A workspace was deleted, by an owner or with its only member's account. Every service holding " +
		"its data purges it."}

// WorkspacePurgesPath is where a service confirms it has purged a deleted workspace.
const WorkspacePurgesPath = "/workspace-purges"

// WorkspacePurge is a service's confirmation.
type WorkspacePurge struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Service   string             `json:"service"`
}

// ConfirmPurge tells tenants service has purged the deleted workspace: internal/purge's Confirm. Confirming twice
// changes nothing.
func (c *Client) ConfirmPurge(ctx context.Context, workspace uuid.UUID, service string) error {
	status, err := c.rpc.Post(ctx, WorkspacePurgesPath, WorkspacePurge{Workspace: typeid.WorkspaceID(workspace),
		Service: service}, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("tenants: confirming a purge: %d", status)
	}
	return nil
}
