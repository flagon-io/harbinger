package fieldservice

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's jobs (seed.DemoJobs, as today makes them): for the
// seeded customers at their places, priced from the seeded catalog, with the seeded technicians and visits, at the
// seed's fixed IDs. It copies what a job keeps (the customer's name, the address, each line's item and price) from
// the seed itself, which Customers and the Catalog are seeded from, and writes in the workspace's tenant, its own
// tables only.
func (s *Service) Seeder(ws seed.Workspace, resources []seed.Resource, jobs func() []seed.Job) seed.Seeder {
	return seeder{s: s, ws: ws, resources: resources, jobs: jobs}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	resources []seed.Resource
	jobs      func() []seed.Job
}

// Seed implements seed.Seeder. seed.Missing makes each job that doesn't exist yet and leaves one that does as it is;
// seed.Reset puts each back as written, its lines and status included, out of the trash.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	reset := mode == seed.Reset
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, j := range sd.jobs() {
			p := j.Customer.Place
			address, err := json.Marshal(JobAddress{Country: p.Country, Lines: p.Lines, Locality: p.Locality,
				Region: p.Region, PostalCode: p.PostalCode}, json.Deterministic(true))
			if err != nil {
				return err
			}
			params := store.SeedJobParams{ID: j.ID.UUID(), Summary: j.Summary, Notes: j.Notes, Status: j.Status,
				CustomerID: j.Customer.ID.UUID(), CustomerName: j.Customer.Name, PlaceID: p.ID.UUID(),
				PlaceLabel: "Home", Address: address, Reset: reset}
			if j.Technician >= 0 {
				resource, booking := sd.resources[j.Technician].ID.UUID(), j.Visit.UUID()
				params.ResourceID, params.BookingID = &resource, &booking
			}
			n, err := q.SeedJob(ctx, params)
			if err != nil {
				return fmt.Errorf("%s: %w", j.ID, err)
			}
			if n == 0 {
				continue // there already, and seed.Missing leaves it be
			}
			if err := q.ClearLines(ctx, j.ID.UUID()); err != nil {
				return err
			}
			for _, l := range j.Lines {
				line := store.AddLineParams{JobID: j.ID.UUID(), ItemID: l.Item.ID.UUID(), Name: l.Item.Name,
					Kind: l.Item.Kind, Quantity: l.Quantity, Unit: l.Item.Per, UnitPriceAmount: l.Item.Price,
					UnitPriceCurrency: "USD", TaxBehavior: "exclusive", TaxCode: "general"}
				id := l.ID.UUID()
				line.ID = &id
				if l.Item.Duration > 0 {
					line.Duration = &l.Item.Duration
				}
				if _, err := q.AddLine(ctx, line); err != nil {
					return fmt.Errorf("%s: %w", l.ID, err)
				}
			}
			if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: j.ID.UUID(), ToStatus: j.Status}); err != nil {
				return err
			}
			if j.Technician < 0 {
				continue
			}
			// Its visit, under its booking's UUID, at the booking's time.
			start := localtime.Time{Local: j.Start, Zone: seed.DemoZone}
			wall, err := start.Wall()
			if err != nil {
				return fmt.Errorf("%s: %w", j.ID, err)
			}
			at, _ := start.Instant()
			status := VisitScheduled
			switch j.Status {
			case StatusInProgress:
				status = VisitOnSite
			case StatusDone:
				status = VisitCompleted
			}
			if _, err := q.SeedVisit(ctx, store.SeedVisitParams{ID: j.Visit.UUID(), JobID: j.ID.UUID(),
				Status: status, StartLocal: &wall, Zone: new(seed.DemoZone), StartsAt: &at,
				DurationSeconds: new(int32(j.Duration)), //nolint:gosec // a demo job's length, in seconds
				ResourceID:      params.ResourceID, BookingID: params.BookingID, Reset: reset}); err != nil {
				return fmt.Errorf("%s's visit: %w", j.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's jobs: %w", sd.ws.Slug, err)
	}
	return nil
}
