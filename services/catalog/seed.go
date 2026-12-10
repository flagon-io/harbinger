package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/catalog/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's catalog (seed.DemoItems), priced in US dollars, at
// the seed's fixed IDs, which the jobs seeded after name. It writes in the workspace's tenant, its own table only.
func (s *Service) Seeder(ws seed.Workspace, items []seed.Item) seed.Seeder {
	return seeder{s: s, ws: ws, items: items}
}

type seeder struct {
	s     *Service
	ws    seed.Workspace
	items []seed.Item
}

// Seed implements seed.Seeder. seed.Missing makes each item that doesn't exist yet and leaves one that does as it is;
// seed.Reset puts each back as written, out of the trash.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, it := range sd.items {
			p := store.SeedItemParams{ID: it.ID.UUID(), Kind: it.Kind, Name: it.Name, Description: it.Description,
				UnitPriceAmount: it.Price, UnitPriceCurrency: "USD", Unit: it.Per, Reset: mode == seed.Reset}
			if it.Duration > 0 {
				p.Duration = &it.Duration
			}
			if _, err := q.SeedItem(ctx, p); err != nil {
				return fmt.Errorf("%s: %w", it.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's catalog: %w", sd.ws.Slug, err)
	}
	return nil
}
