package fieldservice

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

func (s *Service) registerVisits(api huma.API) {
	write := auth.Workspace(scope.JobsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "schedule-job", Method: http.MethodPut, Path: jobs + "/{jobId}/visit", Tags: tags,
		Extensions: httpapi.Extensions(httpapi.App(App), httpapi.Tool()),
		Security:   write,
		Summary:    "Schedule or move a job's visit",
		Description: "Assigns the job to a technician (`resource_id`, a resource in Scheduling) and books its visit on " +
			"their schedule from `start_at`, a local time in a zone, for `duration` seconds (left out: the job's " +
			"services' usual times, or an hour). A job with a visit already has it moved: to another time, another " +
			"technician, or both, so \"move Tuesday's 2pm job to Thursday\" is this with Thursday's 2pm and the same " +
			"technician. A new job becomes `scheduled`; one in progress keeps its status. A time the technician is " +
			"already booked for is 409, and nothing changes: find a free one with Scheduling's open slots. A done or " +
			"cancelled job is 409. Send `If-Match` with the version you saw to be refused (412) if it changed since, " +
			"and an `Idempotency-Key` to retry safely. Answers with the job.",
	}), s.scheduleJob)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "unschedule-job", Method: http.MethodDelete, Path: jobs + "/{jobId}/visit", Tags: tags,
		Extensions: httpapi.Extensions(httpapi.App(App), httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Unschedule a job",
		Description: "Cancels the job's visit, freeing the technician's time, and unassigns them: a scheduled job is " +
			"`new` again. One in progress, done or cancelled is 409. Idempotent: a job with no visit is 204 too. " +
			"Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.unscheduleJob)
}

type scheduleInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
	Body struct {
		ResourceID typeid.ResourceID `json:"resource_id" doc:"The technician: a resource_ TypeID, from Scheduling."`
		StartAt    localtime.Time    `json:"start_at" doc:"When the visit starts, on the clock where it happens."`
		Duration   *int64            `json:"duration,omitempty" required:"false" minimum:"300" maximum:"1209600" doc:"How long it is, in whole seconds: the job's services' usual times unless it says." example:"5400"`
	}
}

var (
	errClosed = huma.Error409Conflict("The job is done or cancelled, so it can't be changed. Reopen a cancelled one " +
		"first, as new.")
	errFixed = huma.Error409Conflict("The job's visit is locked, or under way, so a route plan leaves it as it " +
		"is.")
	errTechnicianBooked = huma.Error409Conflict("The technician is already booked for some of that time. Find an " +
		"open slot in Scheduling, or choose another technician.")
)

func closed(status string) bool { return status == StatusDone || status == StatusCancelled }

func (s *Service) scheduleJob(ctx context.Context, in *scheduleInput) (*jobOutput, error) {
	v, err := s.schedule(ctx, in.JobID.UUID(), in.Precondition, visitPlan{resource: in.Body.ResourceID,
		start: in.Body.StartAt, duration: in.Body.Duration})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

// visitPlan is where and when a job's visit is booked: by whom, from when, for how long (nil: the job's services'
// usual times), and its place in their day (nil: scheduled by hand, in no route). One with a place in a day is a route
// plan's, which never moves a locked visit or one under way (errFixed).
type visitPlan struct {
	resource typeid.ResourceID
	start    localtime.Time
	duration *int64
	position *int32
}

// schedule books or moves the job's visit as p says, after checking If-Match, answering the job as it then is.
func (s *Service) schedule(ctx context.Context, id uuid.UUID, pre httpapi.Precondition, p visitPlan) (view, error) {
	if err := p.start.Validate(); err != nil {
		return view{}, httpapi.Invalid("body.start_at", err.Error())
	}
	// A booking the job named that Scheduling no longer has (cancelled there) is never made again under its ID: the
	// visit gets a new one.
	var before store.FieldserviceJob
	err := s.run(ctx, func(q *store.Queries) (err error) {
		before, err = q.GetJob(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, errNotFound
	}
	if err != nil {
		return view{}, err
	}
	stale := false
	if before.BookingID != nil {
		have, err := s.scheduling.Bookings(ctx, []typeid.BookingID{typeid.BookingID(*before.BookingID)})
		if err != nil {
			return view{}, err
		}
		_, ok := have[typeid.BookingID(*before.BookingID)]
		stale = !ok
	}
	// The booking's ID is kept on the job before the booking is made, so making it again, after a failure between the
	// two, books the same one.
	var row store.FieldserviceJob
	var lines []store.JobLinesRow
	err = s.write(ctx, id, pre, func(q *store.Queries, r store.FieldserviceJob) (err error) {
		if closed(r.Status) {
			return errClosed
		}
		if p.position != nil && !movable(r) {
			return errFixed
		}
		row = r
		if r.BookingID == nil || stale && *r.BookingID == *before.BookingID {
			b := uuid.NewV7()
			if row, err = q.ReserveBooking(ctx, store.ReserveBookingParams{BookingID: &b, ID: id}); err != nil {
				return err
			}
		}
		views, err := loadLines(ctx, q, []store.FieldserviceJob{row})
		if err == nil {
			lines = views[0].lines
		}
		return err
	})
	if err != nil {
		return view{}, err
	}
	booking := typeid.BookingID(*row.BookingID)
	duration := visitLength(lines)
	if p.duration != nil {
		duration = *p.duration
	}
	have, err := s.scheduling.Bookings(ctx, []typeid.BookingID{booking})
	if err != nil {
		return view{}, err
	}
	if _, ok := have[booking]; ok {
		_, err = s.scheduling.Move(ctx, schedulingclient.Move{ID: booking, ResourceID: &p.resource,
			StartAt: &p.start, Duration: &duration})
	} else {
		_, err = s.scheduling.Book(ctx, schedulingclient.Book{ID: booking, ResourceID: p.resource,
			StartAt: p.start, Duration: duration, Title: row.Summary,
			Subject: &schedulingclient.Subject{Object: JobObject, ID: typeid.JobID(id).String()}})
	}
	switch {
	case errors.Is(err, schedulingclient.ErrBooked), errors.Is(err, schedulingclient.ErrNotFound):
		return view{}, errTechnicianBooked
	case errors.Is(err, schedulingclient.ErrInvalid):
		return view{}, httpapi.Invalid("body.resource_id", "isn't a technician that can be booked then: check the "+
			"resource is active, and the start a time that exists in its zone")
	case err != nil:
		return view{}, err
	}
	status := row.Status
	if status == StatusNew {
		status = StatusScheduled
	}
	resource, bookingID := p.resource.UUID(), booking.UUID()
	var v view
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		r, err := q.SetJobVisit(ctx, store.SetJobVisitParams{ResourceID: &resource, BookingID: &bookingID,
			Status: status, RoutePosition: p.position, UpdatedBy: who(ctx), ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if status != row.Status {
			from := row.Status
			if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: id, FromStatus: &from, ToStatus: status,
				ChangedBy: who(ctx)}); err != nil {
				return err
			}
		}
		views, err := loadLines(ctx, q, []store.FieldserviceJob{r})
		if err == nil {
			v = views[0]
		}
		return err
	})
	if err != nil {
		return view{}, err
	}
	return v, nil
}

func (s *Service) unscheduleJob(ctx context.Context, in *writeJobInput) (*struct{}, error) {
	id := in.JobID.UUID()
	var row store.FieldserviceJob
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetJob(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.Status != StatusNew && row.Status != StatusScheduled {
		return nil, huma.Error409Conflict("Only a new or scheduled job can be unscheduled: one in progress is " +
			"under way, and a done or cancelled one is closed.")
	}
	if err := s.releaseVisit(ctx, id, in.Precondition); err != nil {
		return nil, err
	}
	err = s.write(ctx, id, in.Precondition, func(q *store.Queries, r store.FieldserviceJob) error {
		if r.Status != StatusScheduled && r.BookingID == nil && r.ResourceID == nil {
			return nil
		}
		status := r.Status
		if status == StatusScheduled {
			status = StatusNew
		}
		if _, err := q.SetJobVisit(ctx, store.SetJobVisitParams{Status: status, UpdatedBy: who(ctx),
			ID: id}); err != nil {
			return err
		}
		if status == r.Status {
			return nil
		}
		from := r.Status
		return q.RecordStatus(ctx, store.RecordStatusParams{JobID: id, FromStatus: &from, ToStatus: status,
			ChangedBy: who(ctx)})
	})
	return nil, err
}

// releaseVisit cancels the job's visit in Scheduling, if it has one, after checking If-Match: it's done before the
// job is written, so a job never lets go of a visit with the technician's time still held.
func (s *Service) releaseVisit(ctx context.Context, id uuid.UUID, pre httpapi.Precondition) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	var row store.FieldserviceJob
	err = s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetJob(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if check && row.Version != want {
		return httpapi.PreconditionFailed()
	}
	if row.BookingID == nil {
		return nil
	}
	return s.scheduling.Cancel(ctx, typeid.BookingID(*row.BookingID))
}
