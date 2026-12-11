package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// The internal endpoints route planning calls (services/routing, through the client): a day's visits to plan, and
// the assignments a plan makes.

// planningVisitsEndpoint answers the visits of open jobs in a span: those booked to start in it (Scheduling's
// bookings for jobs), and those not yet booked whose arrival windows meet it.
func (s *Service) planningVisitsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.PlanningQuery
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || !in.Until.After(in.From) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	bookings, err := s.scheduling.SubjectBookings(ctx, JobObject, in.From, in.Until)
	if errors.Is(err, schedulingclient.ErrTooMany) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		internalError(w, r, "listing visits to plan", err)
		return
	}
	booked := map[uuid.UUID]schedulingclient.Booking{}
	ids := make([]uuid.UUID, 0, len(bookings))
	for _, b := range bookings {
		if b.Subject == nil {
			continue
		}
		id, err := typeid.Decode("job", b.Subject.ID)
		if err != nil {
			continue
		}
		booked[id] = b
		ids = append(ids, id)
	}
	var views []view
	err = s.run(ctx, func(q *store.Queries) error {
		var rows []store.FieldserviceJob
		if len(ids) > 0 {
			var err error
			rows, err = q.ListJobs(ctx, store.ListJobsParams{Statuses: []string{StatusNew, StatusScheduled,
				StatusInProgress}, Ids: ids, RowLimit: int32(len(ids))}) //nolint:gosec // at most MaxSubjectBookings
			if err != nil {
				return err
			}
		}
		// A job is booked when Scheduling's booking is the one the job names: any other is stale.
		rows = slices.DeleteFunc(rows, func(r store.FieldserviceJob) bool {
			return r.BookingID == nil || *r.BookingID != booked[r.ID].ID.UUID()
		})
		unbooked, err := q.UnbookedJobs(ctx, store.UnbookedJobsParams{FromAt: &in.From, UntilAt: &in.Until,
			RowLimit: fieldserviceclient.MaxPlanningVisits + 1})
		if err != nil {
			return err
		}
		rows = append(rows, unbooked...)
		if len(rows) > fieldserviceclient.MaxPlanningVisits {
			return errTooMany
		}
		views, err = loadLines(ctx, q, rows)
		return err
	})
	if errors.Is(err, errTooMany) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		internalError(w, r, "listing visits to plan", err)
		return
	}
	out := fieldserviceclient.PlanningVisits{Visits: make([]fieldserviceclient.PlanningVisit, 0, len(views))}
	for _, v := range views {
		j, err := toJob(v)
		if err != nil {
			internalError(w, r, "listing visits to plan", err)
			return
		}
		row := v.row
		pv := fieldserviceclient.PlanningVisit{JobID: j.ID, Version: j.Version, Summary: j.Summary, Status: j.Status,
			CustomerName: j.Customer.Name, Address: oneLine(j.Place.Address), PostalCode: j.Place.Address.PostalCode,
			Fixed: !movable(row), PinnedResourceID: j.PinnedResourceID, DurationSeconds: visitLength(v.lines),
			Windows:        make([]fieldserviceclient.Window, 0, len(j.ArrivalWindows)),
			RequiredSkills: j.RequiredSkills, Priority: j.Priority, RoutePosition: j.RoutePosition}
		if j.Point != nil {
			pv.Point = &fieldserviceclient.Point{Longitude: j.Point.Longitude, Latitude: j.Point.Latitude}
		}
		if row.ResourceID != nil {
			pv.ResourceID = new(typeid.ResourceID(*row.ResourceID))
		}
		if b, ok := booked[row.ID]; ok && row.BookingID != nil {
			pv.Start, pv.End = new(b.Start.UTC()), new(b.End.UTC())
			pv.DurationSeconds = int64(b.End.Sub(b.Start) / time.Second)
		}
		for _, aw := range j.ArrivalWindows {
			pv.Windows = append(pv.Windows, fieldserviceclient.Window{StartAt: aw.StartAt, EndAt: aw.EndAt})
		}
		out.Visits = append(out.Visits, pv)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

var errTooMany = errors.New("fieldservice: too many visits")

// visitAssignmentsEndpoint books each visit as a plan placed it, through the same code as scheduling one by hand, with
// the version the plan read as If-Match: a job changed since, gone, locked, under way or closed is skipped, with why,
// never overwritten. An assignment already made (the same technician, start and place in the day) is assigned again,
// changing nothing, so a retry is safe.
func (s *Service) visitAssignmentsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.VisitAssignments
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<20), &in); err != nil ||
		len(in.Assignments) > fieldserviceclient.MaxAssignments {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Each visit is its own write; the caller's Idempotency-Key is the caller's to claim, in its own.
	ctx := idempotency.Unclaimed(r.Context())
	out := fieldserviceclient.AssignedVisits{Assigned: []typeid.JobID{}, Skipped: []fieldserviceclient.SkippedVisit{}}
	skip := func(id typeid.JobID, reason string) {
		out.Skipped = append(out.Skipped, fieldserviceclient.SkippedVisit{JobID: id, Reason: reason})
	}
	for _, a := range in.Assignments {
		if done, err := s.assigned(ctx, a); err != nil {
			internalError(w, r, "assigning visits", err)
			return
		} else if done {
			out.Assigned = append(out.Assigned, a.JobID)
			continue
		}
		position, duration := a.RoutePosition, a.DurationSeconds
		_, err := s.schedule(ctx, a.JobID.UUID(), httpapi.Precondition{IfMatch: httpapi.VersionTag(a.Version)},
			visitPlan{resource: a.ResourceID, start: a.StartAt, duration: &duration, position: &position})
		var status huma.StatusError
		switch {
		case err == nil:
			out.Assigned = append(out.Assigned, a.JobID)
		case errors.Is(err, errNotFound):
			skip(a.JobID, "It was deleted while planning.")
		case errors.Is(err, errFixed):
			skip(a.JobID, "It was locked, or started, while planning: left as it is.")
		case errors.Is(err, errClosed):
			skip(a.JobID, "It was done or cancelled while planning.")
		case errors.Is(err, errTechnicianBooked):
			skip(a.JobID, "Its technician is already booked for some of that time: left as it was.")
		case errors.As(err, &status) && status.GetStatus() == http.StatusPreconditionFailed:
			skip(a.JobID, "It changed after the plan was made: left as it is, so nothing anyone did is overwritten.")
		case errors.As(err, &status) && status.GetStatus() < http.StatusInternalServerError:
			skip(a.JobID, "It couldn't be booked as planned: "+status.Error())
		default:
			internalError(w, r, "assigning visits", err)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// assigned says whether the job's visit is already as a: its technician, its place in their day, and a booking
// starting then.
func (s *Service) assigned(ctx context.Context, a fieldserviceclient.VisitAssignment) (bool, error) {
	var row store.FieldserviceJob
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetJob(ctx, a.JobID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // gone: the write says so
	}
	if err != nil {
		return false, err
	}
	if row.Version == a.Version || row.ResourceID == nil || *row.ResourceID != a.ResourceID.UUID() ||
		row.RoutePosition == nil || *row.RoutePosition != a.RoutePosition || row.BookingID == nil {
		return false, nil
	}
	have, err := s.scheduling.Bookings(ctx, []typeid.BookingID{typeid.BookingID(*row.BookingID)})
	if err != nil {
		return false, err
	}
	b, ok := have[typeid.BookingID(*row.BookingID)]
	return ok && b.StartAt == a.StartAt, nil
}

func internalError(w http.ResponseWriter, r *http.Request, what string, err error) {
	slog.ErrorContext(r.Context(), "fieldservice: an internal call failed", "doing", what, "error", err.Error())
	w.WriteHeader(http.StatusInternalServerError)
}
