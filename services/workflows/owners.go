package workflows

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/securitylog"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

// pausedOwnerLeft is why a workflow is paused when its owner is no longer a member.
const pausedOwnerLeft = "owner_left"

// ownerLeft pauses every active workflow owned by the member e says is no longer one, in tx, e's workspace's, so
// none of them starts a run until an owner or admin turns it back on, owning it from then. Every member still sees
// them, paused, saying why. Each pause is in the security log, with no person acting. Any other event changes nothing.
func ownerLeft(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if e.Type != tenantsclient.WorkspaceMemberRemoved.Name {
		return nil
	}
	m, err := events.Decode(tenantsclient.WorkspaceMemberRemoved, e)
	if err != nil {
		return events.Permanent(err)
	}
	paused, err := store.New(tx).PauseOwnedBy(ctx, m.User.UUID())
	if err != nil {
		return err
	}
	for _, id := range paused {
		if err := securitylog.ForWorkspace(ctx, tx, e.Workspace, securitylog.Event{
			Action: securitylog.WorkflowPaused, Subjects: map[string]uuid.UUID{"workflow_id": id},
			Details: map[string]any{"reason": pausedOwnerLeft}}); err != nil {
			return err
		}
	}
	return nil
}
