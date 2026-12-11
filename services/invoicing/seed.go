package invoicing

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's tax rate (seed.DemoTaxRate) and invoices
// (seed.DemoInvoices, as today makes them), at the seed's fixed IDs, as the API makes them: each customer and item
// read through Customers' and the Catalog's clients, a job's lines through Field service's, taxed at the place's rate,
// issued on its day (numbered and due on the workspace's terms), and its payment recorded and applied. Customers, the
// Catalog and Field service's jobs are seeded before it.
func (s *Service) Seeder(ws seed.Workspace, rate seed.TaxRate, invoices func() []seed.Invoice) seed.Seeder {
	return seeder{s: s, ws: ws, rate: rate, invoices: invoices}
}

type seeder struct {
	s        *Service
	ws       seed.Workspace
	rate     seed.TaxRate
	invoices func() []seed.Invoice
}

// Seed implements seed.Seeder, the same in either mode: an invoice is a record of money owed, numbered in a series
// with no gaps, and a payment a record of money received, so neither is ever rewritten. It makes the rate if the
// workspace has none for the place, and each invoice and payment that doesn't exist yet, finishing one an earlier
// seeding left part made; one that exists, as the seed left it or as someone changed it since, is left as it is.
func (sd seeder) Seed(ctx context.Context, _ seed.Mode, _ []seed.Account) error {
	ctx = tenancy.WithTenant(ctx, sd.ws.ID.UUID())
	err := sd.s.run(ctx, func(q *store.Queries) error {
		if _, err := settings(ctx, q); err != nil {
			return err
		}
		_, err := q.CreateTaxRate(ctx, store.CreateTaxRateParams{ID: sd.rate.ID.UUID(), Country: sd.rate.Country,
			Region: sd.rate.Region, Percent: sd.rate.Percent, Label: sd.rate.Label})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // there already, or another rate for the place is
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("seeding %s's tax rate: %w", sd.ws.Slug, err)
	}
	for _, inv := range sd.invoices() {
		if err := sd.invoice(ctx, inv); err != nil {
			return fmt.Errorf("seeding %s's invoices: %s: %w", sd.ws.Slug, inv.ID, err)
		}
	}
	return nil
}

func (sd seeder) invoice(ctx context.Context, inv seed.Invoice) error {
	id := inv.ID.UUID()
	cur, err := sd.load(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		a := draftArgs{id: id, customer: inv.Customer.ID.UUID(), place: new(inv.Customer.Place.ID.UUID()),
			currency: "USD", memo: inv.Memo, sourceKind: "manual"}
		for _, l := range inv.Lines {
			a.lines = append(a.lines, lineIn{Item: &l.Item.ID,
				Quantity: &money.Quantity{Value: l.Quantity, Unit: l.Item.Per}})
		}
		if inv.Job != nil {
			found, err := sd.s.jobs.Jobs(ctx, []typeid.JobID{inv.Job.ID})
			if err != nil {
				return err
			}
			j, ok := found[inv.Job.ID]
			if !ok || j.Status != "done" {
				return fmt.Errorf("%s isn't a done job of the workspace's", inv.Job.ID)
			}
			a.sourceKind, a.sourceKey, a.prepriced = "job", j.ID.String(), jobLines(j.Lines)
		}
		if _, _, err := sd.s.makeDraft(ctx, a); err != nil {
			return err
		}
		cur, err = sd.load(ctx, id)
	}
	if err != nil || cur.row.DeletedAt != nil {
		return err // a draft deleted since stays deleted
	}
	if cur.row.Status == StatusDraft {
		y, m, d := inv.IssuedOn.Date()
		if err := sd.s.issue(ctx, cur, time.Date(y, m, d, 0, 0, 0, 0, time.UTC)); err != nil {
			return err
		}
	}
	p := inv.Paid
	if p == nil {
		return nil
	}
	return sd.s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetPayment(ctx, p.ID.UUID()); err == nil {
			return nil // recorded already
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		r, err := q.GetInvoice(ctx, id)
		if err != nil || r.Status != StatusOpen {
			return err // paid, voided or written off since: nothing more to apply
		}
		amount := p.Amount
		if amount == 0 || amount > balanceOf(r) {
			amount = balanceOf(r)
		}
		if amount == 0 {
			return nil
		}
		y, m, d := p.ReceivedOn.Date()
		return sd.s.apply(ctx, tx, id, applied{id: p.ID.UUID(), amount: amount, method: p.Method,
			reference: p.Reference, receivedOn: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)})
	})
}

// load is the invoice as it is, deleted drafts aside: pgx.ErrNoRows when there's none.
func (sd seeder) load(ctx context.Context, id uuid.UUID) (view, error) {
	var v view
	err := sd.s.run(ctx, func(q *store.Queries) error {
		r, err := q.AnyInvoice(ctx, id)
		if err != nil {
			return err
		}
		vs, err := load(ctx, q, []store.InvoicingInvoice{r})
		if err == nil {
			v = vs[0]
		}
		return err
	})
	return v, err
}
