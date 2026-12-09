package tenants

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/securitylog"
)

// record writes e to the workspace's security log (docs/engineering/workspaces.md#the-security-log), and to each of
// people's own, in tx: the change's own transaction, so the change and its entries are written together, or none of
// them. It comes last in the transaction, since each entry sets the transaction's person or tenant. An entry holds who
// acted and the IDs of what they acted on: never an address or a name.
func record(ctx context.Context, tx pgx.Tx, workspace uuid.UUID, e securitylog.Event, people ...uuid.UUID) error {
	for _, p := range people {
		if err := securitylog.ForUser(ctx, tx, p, e); err != nil {
			return err
		}
	}
	return securitylog.ForWorkspace(ctx, tx, workspace, e)
}
