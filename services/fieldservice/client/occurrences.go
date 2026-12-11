package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// OccurrenceJobsPath makes each occurrence's job as its agreement wants it now: OccurrenceJobs in; 200 with
// OccurrenceJobsAnswer, in the order asked. Every item is idempotent, and safe to send again, concurrently too: an
// occurrence has one job, ever.
const OccurrenceJobsPath = "/occurrence-jobs"

// MaxOccurrenceJobs is the most occurrences one call names.
const MaxOccurrenceJobs = 100

// What an agreement wants of an occurrence's job.
const (
	// WantOpen is a job to do: made if there's none, with a visit at the occurrence's time and window, nobody
	// assigned yet; made over as the occurrence now is if nobody has touched it since (new, its visit unassigned);
	// reopened if it was cancelled; left as it is once it's under way or done.
	WantOpen = "open"
	// WantCancelled is a job not to do (its agreement paused or cancelled): cancelled with its visit, freeing the
	// technician's time, unless it's under way or done, when it's kept.
	WantCancelled = "cancelled"
	// WantWithdrawn is a job that shouldn't exist (the occurrence was taken back): deleted if nobody has touched it,
	// kept otherwise. A job never made stays unmade.
	WantWithdrawn = "withdrawn"
	// WantState changes nothing: it only answers how the occurrence's job stands, for a caller making sure it missed
	// no event.
	WantState = "state"
)

// OccurrenceJobs names the occurrences' jobs: at most MaxOccurrenceJobs.
type OccurrenceJobs struct {
	Jobs []OccurrenceJob `json:"jobs"`
}

// OccurrenceJob is one occurrence's job, as its agreement wants it.
type OccurrenceJob struct {
	// ID is the job's ID, made by the caller and kept on its occurrence before the call, so a retry names the same
	// job. An occurrence that has a job already answers that one's.
	ID           typeid.JobID        `json:"id"`
	AgreementID  typeid.AgreementID  `json:"agreement_id"`
	OccurrenceID typeid.OccurrenceID `json:"occurrence_id"`
	Want         string              `json:"want"`
	// What's to be done, for whom and where: Customers' customer and one of its places, and Catalog's service, the
	// job's one line, at Price (the agreement's price for the visit; nil for one billed by period, which the line
	// carries at nothing).
	Summary    string            `json:"summary"`
	Notes      string            `json:"notes"`
	CustomerID typeid.CustomerID `json:"customer_id"`
	PlaceID    typeid.PlaceID    `json:"place_id"`
	ServiceID  *typeid.ItemID    `json:"service_id"`
	Price      *money.Amount     `json:"price"`
	// When: the visit's start, a local time in the place's zone, how long it takes, and the window the customer was
	// promised, if there is one.
	Start           localtime.Time `json:"start"`
	DurationSeconds int32          `json:"duration_seconds"`
	Window          *Window        `json:"window"`
}

// Window is the time the customer was promised the technician would arrive in: local wall-clock times, in Start's
// zone.
type Window struct {
	Start string `json:"start"` // 2006-01-02T15:04:05
	End   string `json:"end"`
}

// OccurrenceJobsAnswer is each occurrence's job as it now stands.
type OccurrenceJobsAnswer struct {
	Jobs []OccurrenceJobState `json:"jobs"`
}

// OccurrenceJobState is an occurrence's job as it stands after the call.
type OccurrenceJobState struct {
	OccurrenceID typeid.OccurrenceID `json:"occurrence_id"`
	// JobID is its job, or nil for none (withdrawn, or never made).
	JobID *typeid.JobID `json:"job_id"`
	// Status is the job's, or empty for none.
	Status string `json:"status"`
	// Visit is its latest visit, or nil.
	Visit *VisitState `json:"visit"`
	// Kept says the job was under way, or done, so what was wanted of it wasn't done.
	Kept bool `json:"kept"`
	// Refused says why the job couldn't be made: its customer, place or service isn't the workspace's any more.
	Refused string `json:"refused,omitzero"`
}

// Occurrences makes each occurrence's job as its agreement wants it, in the request's workspace, a call per
// MaxOccurrenceJobs, and answers each as it stands. Retrying is always safe.
func (c *Client) Occurrences(ctx context.Context, jobs []OccurrenceJob) ([]OccurrenceJobState, error) {
	out := make([]OccurrenceJobState, 0, len(jobs))
	for start := 0; start < len(jobs); start += MaxOccurrenceJobs {
		var answer OccurrenceJobsAnswer
		status, err := c.rpc.Post(ctx, OccurrenceJobsPath,
			OccurrenceJobs{Jobs: jobs[start:min(start+MaxOccurrenceJobs, len(jobs))]}, &answer)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("fieldservice: occurrences' jobs: %d", status)
		}
		out = append(out, answer.Jobs...)
	}
	return out, nil
}
