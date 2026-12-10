package webhooks

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
)

// RunDue runs, one after another, the service's due jobs in the workspaces WithWorkspaces names, up to limit of each
// kind, as its runner does, and says how many ran: for tests, which share one database, so a runner of their own would
// take other tests' jobs.
func (s *Service) RunDue(ctx context.Context, limit int) (int, error) {
	return s.runner(nil).RunDue(ctx, limit)
}

// DeliverEvent applies an event as the service's subscription does, in tx: for tests, which apply events they make.
func (s *Service) DeliverEvent(ctx context.Context, tx pgx.Tx, e events.Event) error {
	return s.deliverEvent(ctx, tx, e)
}
