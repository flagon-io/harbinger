package agreements

import (
	"context"
	"encoding/json/v2"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Agreements tells others what changed through its events (docs/engineering/events.md): every transaction that
// writes in a workspace records, before it commits, an event for each agreement and each occurrence it wrote,
// carrying the record as it now stands. Found by the rows' changed_xact, which every write sets, so no write path can
// forget one: they all run in inWorkspace, but the follower, which records what each event wrote by its ID
// (publishOccurrences), as its transaction holds many events.

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return agreementsclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// inWorkspace runs fn in the workspace's transaction and records the events of what it wrote, in it.
func (s *Service) inWorkspace(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	return database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return s.publish(ctx, tx)
	})
}

// publish records an event for each agreement and visit tx wrote.
func (s *Service) publish(ctx context.Context, tx pgx.Tx) error {
	q := store.New(tx)
	written, err := q.AgreementsWrittenHere(ctx)
	if err != nil {
		return err
	}
	for _, a := range written {
		data := agreementEvent(a)
		if _, err := agreementsclient.AgreementChanged.Record(ctx, tx, s.events, typeid.AgreementID(a.ID),
			data); err != nil {
			return err
		}
	}
	occurrences, err := q.OccurrencesWrittenHere(ctx)
	if err != nil {
		return err
	}
	for _, o := range occurrences {
		if err := s.recordOccurrence(ctx, tx, o.AgreementsVisit, o.AgreementCustomerID); err != nil {
			return err
		}
	}
	return nil
}

// publishOccurrences records an event for each of these occurrences, as they now stand.
func (s *Service) publishOccurrences(ctx context.Context, tx pgx.Tx, ids ...uuid.UUID) error {
	rows, err := store.New(tx).OccurrencesByID(ctx, ids)
	if err != nil {
		return err
	}
	for _, o := range rows {
		if err := s.recordOccurrence(ctx, tx, o.AgreementsVisit, o.AgreementCustomerID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) recordOccurrence(ctx context.Context, tx pgx.Tx, v store.AgreementsVisit, customer *uuid.UUID) error {
	data := occurrenceEvent(v, customer)
	_, err := agreementsclient.AgreementOccurrenceChanged.Record(ctx, tx, s.events, data.ID, data)
	return err
}

func agreementEvent(a store.AgreementsAgreement) agreementsclient.Agreement {
	out := agreementsclient.Agreement{ID: typeid.AgreementID(a.ID), CustomerName: a.CustomerName,
		ServiceName: a.ServiceName, Status: a.Status, StatusReason: a.StatusReason, PriceAmount: a.PriceAmount,
		Currency: a.Currency, PricePer: a.PricePer, AnnualAmount: annualAmount(a),
		StartsOn: a.StartsOn.Format(time.DateOnly), Zone: a.Zone, CreatedAt: a.CreatedAt.UTC(),
		UpdatedAt: a.UpdatedAt.UTC(), DeletedAt: utc(a.DeletedAt)}
	if a.CustomerID != nil {
		c := typeid.CustomerID(*a.CustomerID)
		out.CustomerID = &c
	}
	if a.EndsOn != nil {
		ends := a.EndsOn.Format(time.DateOnly)
		out.EndsOn = &ends
	}
	return out
}

// annualAmount is a year of a at its price, from its start: a period's price times the periods in a year, or a
// visit's times the visits its recurrence makes in the year from its start (its first visit's own price in place of
// one, when it has one). Zero when the rule can't be read, which a stored agreement's always can.
func annualAmount(a store.AgreementsAgreement) int64 {
	switch a.PricePer {
	case "P1M":
		return a.PriceAmount * 12
	case "P3M":
		return a.PriceAmount * 4
	case "P6M":
		return a.PriceAmount * 2
	case "P1Y":
		return a.PriceAmount
	}
	var rule recurrence.Rule
	if err := json.Unmarshal(a.Recurrence, &rule); err != nil {
		return 0
	}
	loc, err := time.LoadLocation(a.Zone)
	if err != nil {
		return 0
	}
	from := time.Date(a.StartsOn.Year(), a.StartsOn.Month(), a.StartsOn.Day(), 0, 0, 0, 0, loc)
	occurrences, err := rule.Between(from, from.AddDate(1, 0, 0))
	if err != nil {
		return 0
	}
	total := int64(len(occurrences)) * a.PriceAmount
	if a.InitialAmount != nil && a.InitialLocal != nil {
		total += *a.InitialAmount
	}
	return total
}

func occurrenceEvent(v store.AgreementsVisit, customer *uuid.UUID) agreementsclient.Occurrence {
	out := agreementsclient.Occurrence{ID: typeid.OccurrenceID(v.ID), AgreementID: typeid.AgreementID(v.AgreementID),
		Kind: v.Kind, ServiceName: v.ServiceName, CustomerName: v.CustomerName, Status: v.Status,
		StatusReason: v.StatusReason, ScheduledLocal: v.ScheduledLocal.Format(recurrence.LocalLayout), Zone: v.Zone,
		ScheduledAt: v.ScheduledAt.UTC(), DurationSeconds: v.DurationSeconds, VisitStatus: v.VisitStatus,
		PriceAmount: v.PriceAmount, Currency: v.Currency, CompletedAt: utc(v.CompletedAt), DeletedAt: utc(v.DeletedAt)}
	if customer != nil {
		c := typeid.CustomerID(*customer)
		out.CustomerID = &c
	}
	if v.JobID != nil {
		j := typeid.JobID(*v.JobID)
		out.JobID = &j
	}
	if v.FieldVisitID != nil {
		fv := typeid.VisitID(*v.FieldVisitID)
		out.VisitID = &fv
	}
	if v.ResourceID != nil {
		r := typeid.ResourceID(*v.ResourceID)
		out.ResourceID = &r
	}
	return out
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
