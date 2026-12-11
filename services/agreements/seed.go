package agreements

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's service agreements (seed.DemoAgreements, as today
// makes them), at the seed's fixed IDs, as the API makes them: the customer, place and service checked and copied
// through Customers' and the Catalog's clients, the occurrences made out to the horizon, and those inside the job
// horizon sent to Field service as jobs. One that isn't active is then paused or cancelled as the API does it, with
// its reason in its history. Customers and the Catalog are seeded before it.
func (s *Service) Seeder(ws seed.Workspace, agreements func() []seed.Agreement) seed.Seeder {
	return seeder{s: s, ws: ws, agreements: agreements}
}

type seeder struct {
	s          *Service
	ws         seed.Workspace
	agreements func() []seed.Agreement
}

// Seed implements seed.Seeder. seed.Missing makes each agreement that doesn't exist yet and leaves one that does as it
// is; seed.Reset also brings a deleted one back and puts each back to the status the seed gives it. An agreement's
// dates are where the seeding that made it put them: they never move.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	ctx = tenancy.WithTenant(ctx, sd.ws.ID.UUID())
	for _, a := range sd.agreements() {
		if err := sd.seed(ctx, mode, a); err != nil {
			return fmt.Errorf("seeding %s's agreements: %s: %w", sd.ws.Slug, a.ID, err)
		}
	}
	return nil
}

func (sd seeder) seed(ctx context.Context, mode seed.Mode, a seed.Agreement) error {
	id := a.ID.UUID()
	var have *store.AgreementsAgreement
	err := sd.s.run(ctx, func(q *store.Queries) error {
		row, err := q.GetAgreement(ctx, id)
		if err == nil {
			have = &row
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	switch {
	case have == nil:
		in := createAgreementInput{Body: createAgreementBody{ID: &a.ID, Customer: CustomerInput{ID: a.Customer.ID},
			PlaceID: a.Customer.Place.ID, Service: ServiceInput{ID: a.Service.ID},
			Recurrence: recurrence.Rule{Rule: a.Rule, Starts: a.Starts, Zone: seed.DemoZone},
			Price:      Price{Amount: a.Price, Currency: "USD", Per: a.Per}, Notes: a.Notes}}
		if a.ArrivalWindow > 0 {
			in.Body.ArrivalWindowSeconds = &a.ArrivalWindow
		}
		if _, err := sd.s.createAgreement(ctx, &in); err != nil || a.Status == statusActive {
			return err
		}
	case mode != seed.Reset:
		return nil // there already, and seed.Missing leaves it be
	case have.DeletedAt != nil:
		if err := sd.s.run(ctx, func(q *store.Queries) error {
			_, err := q.RestoreSeededAgreement(ctx, id)
			return err
		}); err != nil {
			return err
		}
	}
	return sd.status(ctx, id, a)
}

// status moves the agreement to the status the seed gives it, as a status change does, unless it's there already:
// its occurrences to come cancelled with their jobs for a pause or a cancellation, brought back for an active one.
func (sd seeder) status(ctx context.Context, id uuid.UUID, a seed.Agreement) error {
	var until *time.Time
	if a.PausedUntil != "" {
		t, err := time.Parse(dateLayout, a.PausedUntil)
		if err != nil {
			return err
		}
		until = &t
	}
	var reason *string
	if a.Reason != "" {
		reason = &a.Reason
	}
	changed := false
	err := sd.s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.LockAgreement(ctx, id)
		if err != nil {
			return err
		}
		same := func(x, y *string) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
		sameDay := func(x, y *time.Time) bool { return x == nil && y == nil || x != nil && y != nil && x.Equal(*y) }
		if cur.Status == a.Status && (a.Status == statusActive || same(cur.StatusReason, reason) &&
			sameDay(cur.PausedUntil, until)) {
			if a.Status != statusActive {
				return nil
			}
			// Active as it should be, its occurrences made: a deleted one brought back has its own again.
			_, err := sd.s.makeOccurrences(ctx, q, cur)
			changed = true
			if err != nil {
				return err
			}
			return queueSync(ctx, tx, cur.TenantID, cur.ID)
		}
		changed = true
		kind := map[string]string{statusActive: "resumed", statusPaused: "paused", statusCancelled: "cancelled"}[a.Status]
		if cur, err = sd.s.setStatus(ctx, q, cur, a.Status, reason, until, kind, nil); err != nil {
			return err
		}
		if a.Status == statusActive {
			if _, err := q.RestoreOccurrences(ctx, store.RestoreOccurrencesParams{AgreementID: id,
				FromAt: sd.s.now()}); err != nil {
				return err
			}
			if _, err := sd.s.makeOccurrences(ctx, q, cur); err != nil {
				return err
			}
		} else if _, err := q.CancelFutureOccurrences(ctx, store.CancelFutureOccurrencesParams{AgreementID: id,
			FromAt: sd.s.now()}); err != nil {
			return err
		}
		return queueSync(ctx, tx, cur.TenantID, cur.ID)
	})
	if err != nil || !changed {
		return err
	}
	return sd.s.SyncJobs(ctx, id)
}
