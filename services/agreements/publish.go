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
// writes in a workspace records, before it commits, an event for each agreement and each visit it wrote, carrying
// the record as it now stands. Found by the rows' changed_xact, which every write sets, so no write path can forget
// one: they all run in inWorkspace.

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
	visits, err := q.VisitsWrittenHere(ctx)
	if err != nil {
		return err
	}
	for _, v := range visits {
		data := visitEvent(v.AgreementsVisit, v.AgreementCustomerID, v.SkipReason)
		if _, err := agreementsclient.AgreementVisitChanged.Record(ctx, tx, s.events, typeid.VisitID(v.AgreementsVisit.ID),
			data); err != nil {
			return err
		}
	}
	return nil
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

func visitEvent(v store.AgreementsVisit, customer *uuid.UUID, skip string) agreementsclient.Visit {
	out := agreementsclient.Visit{ID: typeid.VisitID(v.ID), AgreementID: typeid.AgreementID(v.AgreementID),
		Kind: v.Kind, ServiceName: v.ServiceName, CustomerName: v.CustomerName, Status: v.Status,
		ScheduledLocal: v.ScheduledLocal.Format(recurrence.LocalLayout), Zone: v.Zone,
		ScheduledAt: v.ScheduledAt.UTC(), DurationSeconds: v.DurationSeconds, RoutePosition: v.RoutePosition,
		PriceAmount: v.PriceAmount, Currency: v.Currency, StartedAt: utc(v.StartedAt),
		CompletedAt: utc(v.CompletedAt), DeletedAt: utc(v.DeletedAt)}
	if customer != nil {
		c := typeid.CustomerID(*customer)
		out.CustomerID = &c
	}
	if v.TechnicianID != nil {
		t := typeid.UserID(*v.TechnicianID)
		out.TechnicianID = &t
	}
	if v.JobID != nil {
		j := typeid.JobID(*v.JobID)
		out.JobID = &j
	}
	if v.Status == "skipped" && skip != "" {
		out.StatusReason = &skip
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
