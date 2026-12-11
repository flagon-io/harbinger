package reporting

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/recurrence"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	applicationrecordsclient "github.com/flagon-io/harbinger/services/applicationrecords/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/reporting/internal/store"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
)

// The read models are built here, one subscription to each producer, each starting from the oldest event its log
// still holds (events.FromStart), so a workspace's history as far back as the logs keep it is counted. Every handler
// writes under the event's subject and its version, keeping the newest: applied twice, or out of order, it changes
// nothing.

// EventFollower implements service.Consumer: a subscription to each source that's set.
func (s *Service) EventFollower() *events.Follower {
	if s.follower == nil {
		s.follower = events.NewFollower(s.pool, Name, s.subscriptions()...)
	}
	return s.follower
}

// following is the subscription to src, named for the log it follows (reporting.fieldservice): its cursor is a
// position in that log alone, so a log by another name (a test's) is followed from its own start.
func following(src events.Source) string { return Name + "." + src.Name() }

func (s *Service) subscriptions() []events.Subscription {
	var subs []events.Subscription
	if src := s.sources.Agreements; src != nil {
		subs = append(subs, events.Subscription{Name: following(src), Source: src, Start: events.FromStart,
			Types: []events.Declaration{agreementsclient.AgreementChanged.Declared(),
				agreementsclient.AgreementOccurrenceChanged.Declared()},
			Handle: applyAgreements})
	}
	if src := s.sources.FieldService; src != nil {
		subs = append(subs, events.Subscription{Name: following(src), Source: src, Start: events.FromStart,
			Types: []events.Declaration{fieldserviceclient.JobChanged.Declared()}, Handle: applyJob})
	}
	if src := s.sources.Routing; src != nil {
		subs = append(subs, events.Subscription{Name: following(src), Source: src, Start: events.FromStart,
			Types: []events.Declaration{routingclient.RoutePlanMade.Declared()}, Handle: applyPlan})
	}
	if src := s.sources.ApplicationRecords; src != nil {
		subs = append(subs, events.Subscription{Name: following(src), Source: src, Start: events.FromStart,
			Types:  []events.Declaration{applicationrecordsclient.ApplicationRecorded.Declared()},
			Handle: applyApplication})
	}
	return subs
}

// CatchUp brings the read models up to every source's head, for the seed: what it wrote through the producers is
// counted before it finishes.
func (s *Service) CatchUp(ctx context.Context) error { return s.EventFollower().CatchUp(ctx) }

// noWorkspace is an event that's no workspace's: nothing a report counts.
func noWorkspace(e events.Event) bool { return e.Workspace == uuid.Nil() }

func applyAgreements(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if noWorkspace(e) {
		return nil
	}
	switch e.Type {
	case agreementsclient.AgreementChanged.Name:
		return applyAgreement(ctx, tx, e)
	case agreementsclient.AgreementOccurrenceChanged.Name:
		return applyOccurrence(ctx, tx, e)
	}
	return nil
}

func applyAgreement(ctx context.Context, tx pgx.Tx, e events.Event) error {
	a, err := events.Decode(agreementsclient.AgreementChanged, e)
	if err != nil {
		return events.Permanent(err)
	}
	starts, err := time.Parse(time.DateOnly, a.StartsOn)
	if err != nil {
		return events.Permanent(fmt.Errorf("an agreement's start: %w", err))
	}
	p := store.PutAgreementParams{ID: a.ID.UUID(), Version: e.SubjectVersion, CustomerName: a.CustomerName,
		ServiceName: a.ServiceName, Status: a.Status, StatusReason: a.StatusReason, PriceAmount: a.PriceAmount,
		Currency: a.Currency, PricePer: a.PricePer, AnnualAmount: a.AnnualAmount, StartsOn: starts,
		CreatedAt: a.CreatedAt, DeletedAt: a.DeletedAt}
	if a.CustomerID != nil {
		p.CustomerID = new(a.CustomerID.UUID())
	}
	if a.EndsOn != nil {
		ends, err := time.Parse(time.DateOnly, *a.EndsOn)
		if err != nil {
			return events.Permanent(fmt.Errorf("an agreement's end: %w", err))
		}
		p.EndsOn = &ends
	}
	q := store.New(tx)
	if err := q.PutAgreement(ctx, p); err != nil {
		return err
	}
	// Its status as of this version, from when the change was made: what the agreement was on any day.
	return q.PutAgreementStatus(ctx, store.PutAgreementStatusParams{AgreementID: a.ID.UUID(),
		Version: e.SubjectVersion, Status: a.Status, Reason: a.StatusReason, At: a.UpdatedAt})
}

// occurrenceStatuses are an occurrence's statuses as a visit's: still to do until it's done, and missed counted
// with skipped, as not done.
var occurrenceStatuses = map[string]string{"upcoming": "scheduled", "open": "scheduled", "booked": "scheduled",
	"completed": "completed", "skipped": "skipped", "missed": "skipped", "cancelled": "cancelled"}

// onSite are a field visit's statuses while the work is under way.
var onSite = map[string]bool{"en_route": true, "on_site": true}

// applyOccurrence counts an agreement's occurrence as a visit: the service promised on its day, priced as the
// agreement prices it, done by the resource its job's visit is booked with. Its job isn't counted again (applyJob).
func applyOccurrence(ctx context.Context, tx pgx.Tx, e events.Event) error {
	o, err := events.Decode(agreementsclient.AgreementOccurrenceChanged, e)
	if err != nil {
		return events.Permanent(err)
	}
	status, ok := occurrenceStatuses[o.Status]
	if !ok {
		return events.Permanent(fmt.Errorf("an occurrence's status %q", o.Status))
	}
	if status == "scheduled" && o.VisitStatus != nil && onSite[*o.VisitStatus] {
		status = "in_progress"
	}
	// The day it counts on is its planned local day, in its own zone: a technician's day, never UTC's.
	loc, err := time.LoadLocation(o.Zone)
	if err != nil {
		return events.Permanent(fmt.Errorf("an occurrence's zone: %w", err))
	}
	local, err := recurrence.ParseLocal(o.ScheduledLocal, loc)
	if err != nil {
		return events.Permanent(fmt.Errorf("an occurrence's local start: %w", err))
	}
	p := store.PutVisitParams{Source: "agreement", ID: o.ID.UUID(), Version: e.SubjectVersion,
		AgreementID: new(o.AgreementID.UUID()), CustomerName: o.CustomerName, ServiceName: o.ServiceName,
		Status: status, StatusReason: o.StatusReason, ScheduledAt: new(o.ScheduledAt),
		BusinessOn: dateOf(local), CompletedAt: o.CompletedAt, Amount: o.PriceAmount, Currency: o.Currency,
		Deleted: o.DeletedAt != nil}
	if o.JobID != nil {
		p.JobID = new(o.JobID.UUID())
	}
	if o.CustomerID != nil {
		p.CustomerID = new(o.CustomerID.UUID())
	}
	if o.ResourceID != nil {
		p.TechnicianID, p.TechnicianKind = new(o.ResourceID.UUID()), new("resource")
	}
	return store.New(tx).PutVisit(ctx, p)
}

// jobStatuses are a job's statuses as a visit's: new and scheduled are both still to do.
var jobStatuses = map[string]string{"new": "scheduled", "scheduled": "scheduled", "in_progress": "in_progress",
	"done": "completed", "cancelled": "cancelled"}

func applyJob(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if noWorkspace(e) {
		return nil
	}
	j, err := events.Decode(fieldserviceclient.JobChanged, e)
	if err != nil {
		return events.Permanent(err)
	}
	if j.OccurrenceID != nil {
		return nil // an agreement's occurrence's job: the occurrence is the visit counted (applyOccurrence)
	}
	status, ok := jobStatuses[j.Status]
	if !ok {
		return events.Permanent(fmt.Errorf("a job's status %q", j.Status))
	}
	// A job carries no zone of its own yet: the day it counts on is the day it was done, or made, in UTC.
	on := j.CreatedAt
	if j.CompletedAt != nil && status == "completed" {
		on = *j.CompletedAt
	}
	p := store.PutVisitParams{Source: "job", ID: j.ID.UUID(), Version: e.SubjectVersion,
		CustomerID: new(j.CustomerID.UUID()), CustomerName: j.CustomerName, ServiceName: j.ServiceName,
		Status: status, BusinessOn: dateOf(on.UTC()), Amount: new(j.Amount), Currency: j.Currency,
		Deleted: j.DeletedAt != nil}
	if status == "completed" {
		p.CompletedAt = j.CompletedAt
	}
	if j.TechnicianID != nil {
		p.TechnicianID, p.TechnicianKind = new(j.TechnicianID.UUID()), new("resource")
	}
	return store.New(tx).PutVisit(ctx, p)
}

func applyPlan(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if noWorkspace(e) {
		return nil
	}
	pl, err := events.Decode(routingclient.RoutePlanMade, e)
	if err != nil {
		return events.Permanent(err)
	}
	day, err := time.Parse(time.DateOnly, pl.Day)
	if err != nil {
		return events.Permanent(fmt.Errorf("a plan's day: %w", err))
	}
	q := store.New(tx)
	// A plan is never changed: made once, its routes with it.
	if _, err := q.PutRoutePlan(ctx, store.PutRoutePlanParams{ID: pl.ID.UUID(), Day: day, Zone: pl.Zone,
		Applied: pl.Applied, CreatedAt: pl.CreatedAt}); err != nil {
		return err
	}
	for _, r := range pl.Routes {
		if err := q.PutPlanRoute(ctx, store.PutPlanRouteParams{PlanID: pl.ID.UUID(), ResourceID: r.ResourceID.UUID(),
			PlannedStops: int32(min(len(r.JobIDs), 1<<20)), TravelSeconds: r.TravelSeconds,
			DistanceMeters: int64(r.DistanceMeters), ServiceSeconds: r.ServiceSeconds}); err != nil {
			return err
		}
	}
	return nil
}

func applyApplication(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if noWorkspace(e) {
		return nil
	}
	a, err := events.Decode(applicationrecordsclient.ApplicationRecorded, e)
	if err != nil {
		return events.Permanent(err)
	}
	loc, err := time.LoadLocation(a.Zone)
	if err != nil {
		return events.Permanent(fmt.Errorf("a record's zone: %w", err))
	}
	p := store.PutApplicationParams{ID: a.ID.UUID(), ProductName: a.ProductName, AmountValue: a.AmountValue,
		AmountUnit: a.AmountUnit, AppliedAt: a.AppliedAt, BusinessOn: dateOf(a.AppliedAt.In(loc))}
	if a.CorrectsID != nil {
		p.CorrectsID = new(a.CorrectsID.UUID())
	}
	if a.ApplicatorID != nil {
		p.ApplicatorID = new(a.ApplicatorID.UUID())
	}
	if a.CustomerID != nil {
		p.CustomerID = new(a.CustomerID.UUID())
	}
	return store.New(tx).PutApplication(ctx, p)
}

// dateOf is t's calendar day where t is, as a date.
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
