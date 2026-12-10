package webhooks

import "context"

// RunDue runs, one after another, the service's due jobs in the workspaces WithWorkspaces names, up to limit of each
// kind, as its runner does, and says how many ran: for tests, which share one database, so a runner of their own would
// take other tests' jobs.
func (s *Service) RunDue(ctx context.Context, limit int) (int, error) {
	return s.runner(nil).RunDue(ctx, limit)
}
