package automation

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
)

// ApplyEvent applies an event as the service's subscription does, in tx: for tests, which apply events they make.
func (s *Service) ApplyEvent(ctx context.Context, tx pgx.Tx, e events.Event) error {
	return s.applyEvent(ctx, tx, e)
}
