package customers

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/customers/internal/store"
)

// kindOf is the kind of contact holding c, which a customer records too: an organization for a business, a person
// otherwise.
func kindOf(c seed.Customer) string {
	if c.Organization {
		return contactsclient.KindOrganization
	}
	return contactsclient.KindPerson
}

// Seeder returns the seed.Seeder that makes a seeded workspace's customers, each held by the contact Contacts seeds
// for it (seed.Customer.ContactID), a person or an organization as it is, billed in US dollars, with its one place,
// a person's Home or a business's Office (seed.Customer.Labels), at its address and point. Their IDs are the seed's, fixed: the apps that serve these customers name them. It writes in
// the workspace's tenant, its own tables only, after Contacts has seeded the holders.
func (s *Service) Seeder(ws seed.Workspace, customers []seed.Customer) seed.Seeder {
	return seeder{s: s, ws: ws, customers: customers}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	customers []seed.Customer
}

// Seed implements seed.Seeder. seed.Missing makes each customer and place that doesn't exist yet, and leaves one that
// does as it is; seed.Reset puts each back as written, out of the trash.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	reset := mode == seed.Reset
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, c := range sd.customers {
			if _, err := q.SeedCustomer(ctx, store.SeedCustomerParams{ID: c.ID.UUID(), ContactID: c.ContactID().UUID(),
				Kind: kindOf(c), Name: c.Name, Currency: new("USD"), CreateDigest: seed.Digest(c.ID),
				Reset: reset}); err != nil {
				return fmt.Errorf("%s: %w", c.ID, err)
			}
			p := c.Place
			_, _, label := c.Labels()
			if _, err := q.SeedPlace(ctx, store.SeedPlaceParams{ID: p.ID.UUID(), CustomerID: c.ID.UUID(),
				Label: label, Country: p.Country, Lines: p.Lines, Locality: &p.Locality, Region: &p.Region,
				PostalCode: &p.PostalCode, Longitude: new(sixDecimals(p.Point.Longitude)), Latitude: new(sixDecimals(p.Point.Latitude)),
				CreateDigest: seed.Digest(p.ID), Reset: reset}); err != nil {
				return fmt.Errorf("%s: %w", p.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's customers: %w", sd.ws.Slug, err)
	}
	return nil
}
