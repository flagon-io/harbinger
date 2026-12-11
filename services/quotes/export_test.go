package quotes

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// QueueKeep queues keeping an accepted quote's documents again, due now, beside any keep already waiting: for tests,
// as a retry would run it.
func (s *Service) QueueKeep(ctx context.Context, ws, quote uuid.UUID) error {
	return database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		v, err := load(ctx, store.New(tx), quote)
		if err != nil {
			return err
		}
		_, err = queue.Enqueue(ctx, tx, keepKind, keepPayload{Workspace: ws, Quote: quote,
			Acceptance: v.acceptance.ID, Presented: uuid.NewV7(), Signed: uuid.NewV7()},
			jobs.Key(uuid.NewV7().String()))
		return err
	})
}
