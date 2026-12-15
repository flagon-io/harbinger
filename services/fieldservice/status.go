package fieldservice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// next is where each status may go by a status change. A job becomes scheduled, and new again, by its visit.
var next = map[string][]string{
	StatusNew:        {StatusInProgress, StatusCancelled},
	StatusScheduled:  {StatusInProgress, StatusCancelled},
	StatusInProgress: {StatusDone, StatusCancelled},
	StatusCancelled:  {StatusNew},
	StatusDone:       {},
}

func (s *Service) registerStatus(api huma.API) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "change-job-status", Method: http.MethodPost, Path: jobs + "/{jobId}/status-changes",
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Tags:       tags, Security: auth.Workspace(scope.JobsWrite),
		Summary: "Change a job's status",
		Description: "Moves the job along: `in_progress` when the technician starts (from new or scheduled), `done` " +
			"when the work is finished (from in progress), `cancelled` from any open status, which also cancels its " +
			"visit under way (with `reason`) and frees the technician's time, and `new` to reopen a cancelled one. " +
			"Its visit under way follows: on site, completed or cancelled. The technician's own record of a visit, " +
			"from their device, is `POST /visits/{visitId}/events`. A job is `scheduled` by " +
			"booking its visit (`PUT /jobs/{jobId}/visit`), not here. Another move is 409. Asking for the status it " +
			"already has changes nothing and answers with the job, so a device replaying its queue is safe. A " +
			"device that recorded the change offline sends when in `Harbinger-Recorded-At`; it's kept in the job's " +
			"history beside when the server took it. Send `If-Match` with the version you saw to be refused (412) if " +
			"it changed since, and an `Idempotency-Key` to retry safely. Answers with the job.",
	}), s.changeStatus)
}

type statusInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
	RecordedAt string `header:"Harbinger-Recorded-At" doc:"When the change happened, by the device that recorded it offline: an RFC 3339 instant. Kept as it says, never trusted for anything else." example:"2027-01-05T16:42:00Z"`
	Body       struct {
		Status string `json:"status" enum:"new,in_progress,done,cancelled" doc:"The status to move the job to." example:"in_progress"`
		Reason string `json:"reason,omitempty" required:"false" enum:"weather,technician_unavailable,customer_asked" doc:"Why a job is cancelled: its visit under way is cancelled with it, for this reason (customer_asked unless it says)." example:"customer_asked"`
	}
}

// move refuses a status change the job can't make; the status it has already is no change, and fine.
func move(from, to string) error {
	if from == to || slices.Contains(next[from], to) {
		return nil
	}
	return huma.Error409Conflict("A " + strings.ReplaceAll(from, "_", " ") + " job can't become " +
		strings.ReplaceAll(to, "_", " ") + ".")
}

func (s *Service) changeStatus(ctx context.Context, in *statusInput) (*jobOutput, error) {
	id := in.JobID.UUID()
	to := in.Body.Status
	var recorded *time.Time
	if raw := strings.TrimSpace(in.RecordedAt); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, httpapi.Invalid("header.Harbinger-Recorded-At", "must be an RFC 3339 instant")
		}
		t = t.UTC()
		recorded = &t
	}
	if to == StatusCancelled {
		// The visit goes first, so a cancelled job never holds the technician's time: once the move is known to be
		// one the job can make.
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
		if err := move(row.Status, to); err != nil {
			return nil, err
		}
		if row.Status != to {
			if err := s.releaseVisit(ctx, id, in.Precondition); err != nil {
				return nil, err
			}
		}
	}
	var v view
	err := s.writeTx(ctx, id, in.Precondition, func(tx pgx.Tx, q *store.Queries, r store.FieldserviceJob) error {
		if err := move(r.Status, to); err != nil {
			return err
		}
		if r.Status != to {
			r2, err := q.SetJobStatus(ctx, store.SetJobStatusParams{Status: to, UpdatedBy: who(ctx), ID: id})
			if err != nil {
				return err
			}
			from := r.Status
			if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: id, FromStatus: &from, ToStatus: to,
				RecordedAt: recorded, ChangedBy: who(ctx)}); err != nil {
				return err
			}
			// Its visit under way follows: on site, completed, or cancelled with why.
			at := time.Now().UTC()
			if recorded != nil {
				at = *recorded
			}
			switch to {
			case StatusInProgress:
				err = s.endOpenVisit(ctx, tx, r2, VisitOnSite, nil, at)
			case StatusDone:
				err = s.endOpenVisit(ctx, tx, r2, VisitCompleted, nil, at)
			case StatusCancelled:
				reason := in.Body.Reason
				if reason == "" {
					reason = "customer_asked"
				}
				err = s.endOpenVisit(ctx, tx, r2, VisitCancelled, &reason, at)
			}
			if err != nil {
				return err
			}
		}
		var err error
		v, err = s.load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}
