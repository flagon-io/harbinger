package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/contacts/internal/store"
)

// kindOf is the kind of contact holding c: an organization for a business, a person otherwise.
func kindOf(c seed.Customer) string {
	if c.Organization {
		return contactsclient.KindOrganization
	}
	return contactsclient.KindPerson
}

// Seeder returns the seed.Seeder that makes the contacts holding a seeded workspace's customers: one each, a person or
// an organization as the customer is (seed.Customer.Organization), with the customer's name, email and phone. It writes in the workspace's tenant, its own tables
// only; Customers seeds the customers after, naming these contacts by their fixed IDs (seed.Customer.ContactID).
func (s *Service) Seeder(ws seed.Workspace, customers []seed.Customer) seed.Seeder {
	return seeder{s: s, ws: ws, customers: customers}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	customers []seed.Customer
}

// Seed implements seed.Seeder. seed.Missing makes each contact that doesn't exist yet, and leaves one that does as it
// is; seed.Reset puts each back as written, out of the trash, its emails and phones the seed's again.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, c := range sd.customers {
			id := c.ContactID()
			emailLabel, phoneLabel, _ := c.Labels()
			n, err := q.SeedContact(ctx, store.SeedContactParams{ID: id.UUID(), Kind: kindOf(c), Name: c.Name,
				CreateDigest: seed.Digest(id), Reset: mode == seed.Reset})
			if err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
			if n == 0 {
				continue
			}
			if err := q.ClearEmails(ctx, id.UUID()); err != nil {
				return err
			}
			if err := q.ClearPhones(ctx, id.UUID()); err != nil {
				return err
			}
			if err := q.AddEmail(ctx, store.AddEmailParams{ContactID: id.UUID(), Address: c.Email,
				Label: new(emailLabel)}); err != nil {
				return err
			}
			if err := q.AddPhone(ctx, store.AddPhoneParams{ContactID: id.UUID(), Number: c.E164(),
				Label: new(phoneLabel)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's contacts: %w", sd.ws.Slug, err)
	}
	return nil
}
