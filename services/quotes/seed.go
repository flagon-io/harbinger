package quotes

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/seed"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// seedSignature is the signature a seeded acceptance carries: a blank PNG, as a data URL.
const seedSignature = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="

// Seeder returns the seed.Seeder that makes a seeded workspace's quotes (seed.DemoQuotes, as today makes them): for
// the seeded customers at their homes, priced from the seeded catalog, at the seed's fixed IDs. A sent or accepted one
// is numbered as sending numbers it, and an accepted one makes its agreements through Agreements' client, as
// accepting does, with its consent, and keeping its documents queued. It writes in the workspace's tenant, its own
// tables only.
func (s *Service) Seeder(ws seed.Workspace, quotes func() []seed.Quote) seed.Seeder {
	return seeder{s: s, ws: ws, quotes: quotes}
}

type seeder struct {
	s      *Service
	ws     seed.Workspace
	quotes func() []seed.Quote
}

// Seed implements seed.Seeder. seed.Missing makes each quote that doesn't exist yet and leaves one that does as it is;
// seed.Reset puts each back as written, keeping the number it had.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	loc, err := time.LoadLocation(seed.DemoZone)
	if err != nil {
		return err
	}
	var accepted []uuid.UUID
	err = database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, quote := range sd.quotes() {
			id := quote.ID.UUID()
			number, err := q.SeededQuote(ctx, id)
			switch {
			case err == nil && mode != seed.Reset:
				continue // there already, and seed.Missing leaves it be
			case err == nil:
				if err := q.PurgeSeededQuote(ctx, id); err != nil {
					return err
				}
			case errors.Is(err, pgx.ErrNoRows):
			default:
				return err
			}
			made, err := sd.seedQuote(ctx, tx, q, quote, number, loc)
			if err != nil {
				return fmt.Errorf("%s: %w", quote.ID, err)
			}
			if made {
				accepted = append(accepted, id)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's quotes: %w", sd.ws.Slug, err)
	}
	for _, id := range accepted {
		// An agreement seeded before, on another day's dates, is the same agreement: it stays as it is.
		err := sd.s.fulfil(ctx, sd.ws.ID.UUID(), id)
		if errors.Is(err, agreementsclient.ErrTaken) {
			err = sd.s.setFulfilment(ctx, sd.ws.ID.UUID(), id, FulfilmentDone, "")
		}
		if err != nil {
			return fmt.Errorf("seeding %s's quotes: %s: %w", sd.ws.Slug, id, err)
		}
	}
	return nil
}

// seedQuote writes one quote as the seed has it, and reports whether it's accepted, its agreements still to make.
func (sd seeder) seedQuote(ctx context.Context, tx pgx.Tx, q *store.Queries, quote seed.Quote, number *string,
	loc *time.Location) (bool, error) {
	c, p := quote.Customer, quote.Customer.Place
	address, err := json.Marshal(Address{Country: p.Country, Lines: p.Lines, Locality: p.Locality, Region: p.Region,
		PostalCode: p.PostalCode}, json.Deterministic(true))
	if err != nil {
		return false, err
	}
	id, customer, place := quote.ID.UUID(), c.ID.UUID(), p.ID.UUID()
	y, m, d := quote.ExpiresOn.Date()
	if _, err := q.InsertQuote(ctx, store.InsertQuoteParams{ID: &id, Revision: 1, Title: quote.Title,
		CustomerID: &customer, CustomerName: c.Name, PlaceID: &place, PlaceLabel: "Home", Address: address,
		Longitude: &p.Point.Longitude, Latitude: &p.Point.Latitude, Zone: seed.DemoZone, Currency: "USD",
		ExpiresOn: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), ExpiresAt: time.Date(y, m, d+1, 0, 0, 0, 0, loc),
		Message: quote.Message}); err != nil {
		return false, err
	}
	for i, l := range quote.Lines {
		price := l.Price
		if price == "" {
			price = l.Item.Price
		}
		row := store.InsertLineParams{ID: l.ID.UUID(), QuoteID: id, Position: int32(i), ItemID: l.Item.ID.UUID(),
			Name: l.Item.Name, Kind: l.Item.Kind, Billing: OneTime, Quantity: l.Quantity, Unit: l.Item.Per,
			UnitPriceAmount: price, Currency: "USD", TaxBehavior: "exclusive", TaxCode: "general"}
		if l.Item.Duration > 0 {
			row.Duration = &l.Item.Duration
		}
		if l.EveryMonths > 0 {
			rule, err := json.Marshal(recurrence.Rule{Rule: fmt.Sprintf("FREQ=MONTHLY;INTERVAL=%d", l.EveryMonths),
				Starts: l.Starts.Format(recurrence.LocalLayout), Zone: seed.DemoZone, Exclusions: []string{},
				Additions: []string{}}, json.Deterministic(true))
			if err != nil {
				return false, err
			}
			per := "visit"
			row.Billing, row.Recurrence, row.Per = Recurring, rule, &per
			if !l.Initial.IsZero() {
				w := l.Initial
				wall := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), 0, 0, time.UTC)
				row.InitialLocal, row.InitialAmount = &wall, &l.InitialPrice
			}
		}
		if err := q.InsertLine(ctx, row); err != nil {
			return false, err
		}
	}
	if quote.Status == StatusDraft {
		return false, nil
	}
	if number == nil {
		n, err := sd.s.counters.Next(ctx, tx, numberSeries)
		if err != nil {
			return false, err
		}
		formatted := fields.FormatNumber(NumberFormat, n, time.Now())
		number = &formatted
	}
	// A link no one holds: sending it again makes one to hand over.
	link := sha256.Sum256([]byte(id.String()))
	if _, err := q.MarkSent(ctx, store.MarkSentParams{Number: number, LinkHash: link[:], SellerName: sd.ws.Name,
		ID: id}); err != nil {
		return false, err
	}
	if quote.Status != StatusAccepted {
		return false, nil
	}
	v, err := load(ctx, q, id)
	if err != nil {
		return false, err
	}
	doc, err := toDocument(v)
	if err != nil {
		return false, err
	}
	sum, err := doc.digest()
	if err != nil {
		return false, err
	}
	given, err := q.InsertConsent(ctx, store.InsertConsentParams{QuoteID: id, CustomerID: v.row.CustomerID,
		ContactID: v.row.ContactID, Version: doc.Consent.Version, Text: doc.Consent.Text, Channel: ConsentChannel,
		UserAgent: "Seed"})
	if err != nil {
		return false, err
	}
	acceptance, err := q.InsertAcceptance(ctx, store.InsertAcceptanceParams{QuoteID: id, SignedName: c.Name,
		Signature: seedSignature, ConsentVersion: ConsentVersion, DocumentSha256: sum, UserAgent: "Seed",
		ConsentID: &given.ID})
	if err != nil {
		return false, err
	}
	// Its documents are kept as an acceptance's are, by the job, once the install renders and keeps documents.
	if err := sd.s.queueKeep(ctx, tx, sd.ws.ID.UUID(), acceptance); err != nil {
		return false, err
	}
	for _, l := range quote.Lines {
		if l.EveryMonths == 0 {
			continue
		}
		agreement := l.Agreement.UUID()
		if err := q.SetLineAgreement(ctx, store.SetLineAgreementParams{AgreementID: &agreement,
			ID: l.ID.UUID()}); err != nil {
			return false, err
		}
	}
	pending := FulfilmentPending
	if _, err := q.Decide(ctx, store.DecideParams{Status: StatusAccepted, Fulfilment: &pending, ID: id}); err != nil {
		return false, err
	}
	return true, nil
}
