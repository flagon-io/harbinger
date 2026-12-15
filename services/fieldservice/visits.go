package fieldservice

import (
	"context"
	"errors"
	"net/http"
	"time"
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
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Security:   write,
		Summary:    "Schedule or move a job's visit",
		Description: "Assigns the job's visit under way to a technician (`resource_id`, a resource in Scheduling) and " +
			"books it on their schedule from `start_at`, a local time in a zone, for `duration` seconds (left out: " +
			"the visit's own length, else the job's services' usual times, or an hour), at `route_position` in their " +
			"day if it says. A job with no visit under way (a new one, or one whose last visit ended with the work " +
			"not done) gets a new visit; one with a visit already has it moved: to another time, another technician, " +
			"or both, so \"move Tuesday's 2pm job to Thursday\" is this with Thursday's 2pm and the same technician. " +
			"A new job becomes `scheduled`; one in progress keeps its status. A time the technician is already " +
			"booked for is 409, and nothing changes: find a free one with Scheduling's open slots. A done or " +
			"cancelled job is 409. Send `If-Match` with the job's version to be refused (412) if it changed since, " +
			"and an `Idempotency-Key` to retry safely. Answers with the job.",
	}), s.scheduleJob)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "unschedule-job", Method: http.MethodDelete, Path: jobs + "/{jobId}/visit", Tags: tags,
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Unschedule a job",
		Description: "Takes the job's visit off its technician's schedule, freeing their time: the visit stays, with " +
			"its time and window, for nobody yet, and a scheduled job is `new` again. One in progress, done or " +
			"cancelled is 409. Idempotent: a job with no technician is 204 too. Send `If-Match` with the job's " +
			"version to be refused (412) if it changed since.",
	}), s.unscheduleJob)
}

type scheduleInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
	Body struct {
		ResourceID    typeid.ResourceID `json:"resource_id" doc:"The technician: a resource_ TypeID, from Scheduling."`
		StartAt       localtime.Time    `json:"start_at" doc:"When the visit starts, on the clock where it happens."`
		Duration      *int64            `json:"duration,omitempty" required:"false" minimum:"300" maximum:"1209600" doc:"How long it is, in whole seconds: the visit's own, else the job's services' usual times, unless it says." example:"5400"`
		RoutePosition *int32            `json:"route_position,omitempty" required:"false" minimum:"1" maximum:"500" doc:"Its place in the technician's day, from 1: none unless it says, so a visit scheduled by hand is in no route." example:"3"`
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

// openVisit is the job's visit under way, or nil for none, read in q.
func openVisit(ctx context.Context, q *store.Queries, job uuid.UUID) (*store.FieldserviceVisit, error) {
	v, err := q.OpenVisit(ctx, job)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Service) scheduleJob(ctx context.Context, in *scheduleInput) (*jobOutput, error) {
	v, err := s.schedule(ctx, in.JobID.UUID(), in.Precondition, visitPlan{resource: in.Body.ResourceID,
		start: in.Body.StartAt, duration: in.Body.Duration, position: in.Body.RoutePosition})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

// visitPlan is where and when a job's visit is booked: by whom, from when, for how long (nil: the visit's own length,
// else the job's services' usual times), and its place in their day (nil: none, scheduled by hand). A plan's (planned) never
// moves a locked visit or one under way (errFixed), and names the visit it planned, when it knows it (visit): one
// that's no longer the job's visit under way is errFixed too.
type visitPlan struct {
	resource typeid.ResourceID
	start    localtime.Time
	duration *int64
	position *int32
	planned  bool
	visit    *typeid.VisitID
}

// schedule books or moves the job's visit under way as p says (making one if it has none), after checking If-Match,
// answering the job as it then is.
func (s *Service) schedule(ctx context.Context, id uuid.UUID, pre httpapi.Precondition, p visitPlan) (view, error) {
	if err := p.start.Validate(); err != nil {
		return view{}, httpapi.Invalid("body.start_at", err.Error())
	}
	start, _ := p.start.Instant()
	wall, _ := p.start.Wall()
	// A booking the visit named that Scheduling no longer has (cancelled there) is never made again under its ID:
	// the visit gets a new one.
	var before *store.FieldserviceVisit
	err := s.run(ctx, func(q *store.Queries) error {
		if _, err := q.GetJob(ctx, id); err != nil {
			return err
		}
		v, err := q.JobVisits(ctx, []uuid.UUID{id})
		for i := range v {
			if open(v[i].Status) {
				before = &v[i]
			}
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, errNotFound
	}
	if err != nil {
		return view{}, err
	}
	stale := false
	if before != nil && before.BookingID != nil {
		have, err := s.scheduling.Bookings(ctx, []typeid.BookingID{typeid.BookingID(*before.BookingID)})
		if err != nil {
			return view{}, err
		}
		_, ok := have[typeid.BookingID(*before.BookingID)]
		stale = !ok
	}
	// The booking's ID is kept on the visit before the booking is made, so making it again, after a failure between
	// the two, books the same one.
	var job store.FieldserviceJob
	var visit store.FieldserviceVisit
	var lines []store.JobLinesRow
	err = s.write(ctx, id, pre, func(q *store.Queries, r store.FieldserviceJob) error {
		if closed(r.Status) {
			return errClosed
		}
		job = r
		v, err := openVisit(ctx, q, id)
		if err != nil {
			return err
		}
		if p.planned && (!movable(r, v) || p.visit != nil && (v == nil || v.ID != p.visit.UUID())) {
			return errFixed
		}
		if v == nil {
			made, err := q.CreateVisit(ctx, store.CreateVisitParams{JobID: id, Status: VisitScheduled,
				CreatedBy: who(ctx)})
			if err != nil {
				return err
			}
			v = &made
		}
		visit = *v
		if v.BookingID == nil || stale && before != nil && before.BookingID != nil && *v.BookingID == *before.BookingID {
			vp := visitParams(*v)
			b := uuid.NewV7()
			vp.BookingID = &b
			if visit, err = q.UpdateVisit(ctx, vp); err != nil {
				return err
			}
		}
		views, err := assemble(ctx, q, []store.FieldserviceJob{r})
		if err == nil {
			lines = views[0].lines
		}
		return err
	})
	if err != nil {
		return view{}, err
	}
	booking := typeid.BookingID(*visit.BookingID)
	duration := visitLength(lines)
	if visit.DurationSeconds != nil {
		duration = int64(*visit.DurationSeconds)
	}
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
			StartAt: p.start, Duration: duration, Title: job.Summary,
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
	resource := p.resource.UUID()
	seconds := int32(duration) //nolint:gosec // at most two weeks, checked on the way in
	var v view
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		r, err := q.LockJob(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		cur, err := q.LockVisit(ctx, visit.ID)
		if err != nil {
			return err
		}
		vp := visitParams(cur)
		vp.ResourceID, vp.BookingID = &resource, visit.BookingID
		vp.StartLocal, vp.Zone, vp.StartsAt, vp.DurationSeconds = &wall, &p.start.Zone, &start, &seconds
		vp.RoutePosition = p.position // by hand, in no route
		if vp.Status == VisitHeld {
			vp.Status = VisitScheduled
		}
		if err := s.setVisit(ctx, tx, r, cur, vp); err != nil {
			return err
		}
		status := r.Status
		if status == StatusNew {
			status = StatusScheduled
		}
		if r, err = q.SetJobStatus(ctx, store.SetJobStatusParams{Status: status, UpdatedBy: who(ctx), ID: id}); err != nil {
			return err
		}
		if status != job.Status {
			from := job.Status
			if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: id, FromStatus: &from, ToStatus: status,
				ChangedBy: who(ctx)}); err != nil {
				return err
			}
		}
		views, err := assemble(ctx, q, []store.FieldserviceJob{r})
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
	err = s.writeTx(ctx, id, in.Precondition, func(tx pgx.Tx, q *store.Queries, r store.FieldserviceJob) error {
		v, err := openVisit(ctx, q, id)
		if err != nil {
			return err
		}
		if v != nil && (v.ResourceID != nil || v.BookingID != nil) {
			p := visitParams(*v)
			p.ResourceID, p.BookingID, p.RoutePosition, p.Status = nil, nil, nil, VisitScheduled
			if err := s.setVisit(ctx, tx, r, *v, p); err != nil {
				return err
			}
		}
		if r.Status != StatusScheduled {
			return nil
		}
		if _, err := q.SetJobStatus(ctx, store.SetJobStatusParams{Status: StatusNew, UpdatedBy: who(ctx),
			ID: id}); err != nil {
			return err
		}
		from := r.Status
		return q.RecordStatus(ctx, store.RecordStatusParams{JobID: id, FromStatus: &from, ToStatus: StatusNew,
			ChangedBy: who(ctx)})
	})
	return nil, err
}

// releaseVisit cancels the booking of the job's visit under way in Scheduling, if it has one, after checking
// If-Match: it's done before the job is written, so a job never lets go of a visit with the technician's time still
// held.
func (s *Service) releaseVisit(ctx context.Context, id uuid.UUID, pre httpapi.Precondition) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	var row store.FieldserviceJob
	var visits []store.FieldserviceVisit
	err = s.run(ctx, func(q *store.Queries) (err error) {
		if row, err = q.GetJob(ctx, id); err != nil {
			return err
		}
		visits, err = q.JobVisits(ctx, []uuid.UUID{id})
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
	for _, v := range visits {
		if open(v.Status) && v.BookingID != nil {
			if err := s.scheduling.Cancel(ctx, typeid.BookingID(*v.BookingID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// endOpenVisit ends the job's visit under way, if it has one, as status with why: what a job's own status change
// does to it. arrived and completed are when, by the device, for an on-site visit and a completed one.
func (s *Service) endOpenVisit(ctx context.Context, tx pgx.Tx, job store.FieldserviceJob, status string,
	reason *string, at time.Time) error {
	q := store.New(tx)
	v, err := openVisit(ctx, q, job.ID)
	if err != nil || v == nil {
		return err
	}
	p := visitParams(*v)
	p.Status = status
	switch status {
	case VisitOnSite:
		p.ArrivedAt = coalesce(p.ArrivedAt, at)
	case VisitCompleted:
		p.ArrivedAt, p.CompletedAt = coalesce(p.ArrivedAt, at), &at
	case VisitCancelled, VisitNotCompleted:
		p.StatusReason = reason
	}
	err = s.setVisit(ctx, tx, job, *v, p)
	return err
}

func coalesce(t *time.Time, otherwise time.Time) *time.Time {
	if t != nil {
		return t
	}
	return &otherwise
}
