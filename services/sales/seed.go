package sales

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/sales/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's pipeline, with Sales' default stages, and its deals
// across them (seed.DemoDeals), owned by owner, each with its customer and that customer's holder on it. The
// customers and contacts are Customers' and Contacts', which seed them first; Sales names them only by the seed's
// fixed IDs. It writes in the workspace's tenant, its own tables only.
func (s *Service) Seeder(ws seed.Workspace, p seed.Pipeline, deals []seed.Deal, owner typeid.UserID) seed.Seeder {
	return seeder{s: s, ws: ws, pipeline: p, deals: deals, owner: owner}
}

type seeder struct {
	s        *Service
	ws       seed.Workspace
	pipeline seed.Pipeline
	deals    []seed.Deal
	owner    typeid.UserID
}

// Seed implements seed.Seeder. seed.Missing makes the pipeline and each deal that doesn't exist yet, and leaves one
// that does as it is; seed.Reset puts each back as written, out of the trash, its expected close counted from today
// again.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	reset := mode == seed.Reset
	stages, err := json.Marshal(DefaultStages)
	if err != nil {
		return err
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	err = database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.SeedPipeline(ctx, store.SeedPipelineParams{ID: sd.pipeline.ID.UUID(), Name: sd.pipeline.Name,
			Stages: stages, CreateDigest: seed.Digest(sd.pipeline.ID), Reset: reset}); err != nil {
			return fmt.Errorf("%s: %w", sd.pipeline.ID, err)
		}
		for _, d := range sd.deals {
			p := store.SeedDealParams{ID: d.ID.UUID(), Name: d.Name, PipelineID: sd.pipeline.ID.UUID(), Stage: d.Stage,
				CustomerID: new(d.Customer.ID.UUID()), OwnerID: new(sd.owner.UUID()), CreateDigest: seed.Digest(d.ID),
				Reset: reset}
			if d.Value > 0 {
				p.ValueAmount, p.ValueCurrency = &d.Value, new("USD")
			}
			if d.ClosesIn > 0 {
				p.ExpectedCloseOn = pgtype.Date{Time: today.AddDate(0, 0, d.ClosesIn), Valid: true}
			}
			if d.Notes != "" {
				p.Description = &d.Notes
			}
			n, err := q.SeedDeal(ctx, p)
			if err != nil {
				return fmt.Errorf("%s: %w", d.ID, err)
			}
			if n == 0 {
				continue
			}
			if err := q.ClearDealContacts(ctx, d.ID.UUID()); err != nil {
				return err
			}
			if err := q.AddDealContact(ctx, store.AddDealContactParams{DealID: d.ID.UUID(),
				ContactID: d.Customer.ContactID().UUID()}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's deals: %w", sd.ws.Slug, err)
	}
	return nil
}
