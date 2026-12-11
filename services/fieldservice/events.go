package fieldservice

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// The events the field service records (fieldserviceclient.EventTypes), each in the transaction of the change it
// describes: a visit given a technician, and each of the three ways a visit ends. Agreements follows them, to keep
// the state of the occurrence a job does; seeding writes its rows directly and records none.

// setVisit writes a visit as p leaves it, in tx, and records what changed of it: given a technician, or ended. It
// answers the visit as written.
func (s *Service) setVisit(ctx context.Context, tx pgx.Tx, job store.FieldserviceJob, before store.FieldserviceVisit,
	p store.UpdateVisitParams) (store.FieldserviceVisit, error) {
	after, err := store.New(tx).UpdateVisit(ctx, p)
	if err != nil {
		return after, err
	}
	return after, s.visitChanged(ctx, tx, job, &before, after)
}

// visitChanged records the event a visit's change is, if it's one: before is nil for a visit just made.
func (s *Service) visitChanged(ctx context.Context, tx pgx.Tx, job store.FieldserviceJob,
	before *store.FieldserviceVisit, after store.FieldserviceVisit) error {
	var t *events.Type[fieldserviceclient.Visit]
	ended := before != nil && before.Status == after.Status
	switch {
	case after.Status == VisitCompleted && !ended:
		t = &fieldserviceclient.VisitCompleted
	case after.Status == VisitNotCompleted && !ended:
		t = &fieldserviceclient.VisitNotCompleted
	case after.Status == VisitCancelled && !ended:
		t = &fieldserviceclient.VisitCancelled
	case open(after.Status) && after.ResourceID != nil &&
		(before == nil || before.ResourceID == nil || *before.ResourceID != *after.ResourceID):
		t = &fieldserviceclient.VisitAssigned
	default:
		return nil
	}
	data := fieldserviceclient.Visit{Visit: typeid.VisitID(after.ID), Job: typeid.JobID(job.ID),
		Status: after.Status, StatusReason: after.StatusReason, ArrivedAt: utc(after.ArrivedAt),
		CompletedAt: utc(after.CompletedAt)}
	if job.AgreementID != nil && job.OccurrenceID != nil {
		a, o := typeid.AgreementID(*job.AgreementID), typeid.OccurrenceID(*job.OccurrenceID)
		data.Agreement, data.Occurrence = &a, &o
	}
	if after.ResourceID != nil {
		r := typeid.ResourceID(*after.ResourceID)
		data.Resource = &r
	}
	_, err := t.Record(ctx, tx, s.events, typeid.VisitID(after.ID), data, typeid.JobID(job.ID))
	return err
}

// visitParams is an update leaving v as it is.
func visitParams(v store.FieldserviceVisit) store.UpdateVisitParams {
	return store.UpdateVisitParams{ID: v.ID, Status: v.Status, StatusReason: v.StatusReason, StartLocal: v.StartLocal,
		Zone: v.Zone, StartsAt: v.StartsAt, DurationSeconds: v.DurationSeconds, WindowStartLocal: v.WindowStartLocal,
		WindowEndLocal: v.WindowEndLocal, ResourceID: v.ResourceID, BookingID: v.BookingID,
		RoutePosition: v.RoutePosition, IsLocked: v.IsLocked, ArrivedAt: v.ArrivedAt, CompletedAt: v.CompletedAt}
}
