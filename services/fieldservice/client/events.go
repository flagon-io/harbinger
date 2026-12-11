package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces the field service's events are named in: job and visit, theirs alone.
var EventNamespaces = []string{"job", "visit"}

// JobState is a job as its events carry it: as it stands after the change, never a diff, so a follower keeps the
// newest by the event's subject version and a replay changes nothing.
type JobState struct {
	ID      typeid.JobID `json:"id"`
	Summary string       `json:"summary"`
	// ServiceName is what was done: its first service line's name, or its summary when it has none.
	ServiceName  string            `json:"service_name"`
	Status       string            `json:"status"`
	CustomerID   typeid.CustomerID `json:"customer_id"`
	CustomerName string            `json:"customer_name"`
	// TechnicianID is the resource it's booked with, when it's booked.
	TechnicianID *typeid.ResourceID `json:"technician_id"`
	// AgreementID and OccurrenceID are the agreement's occurrence the job does, when an occurrence made it: that
	// occurrence's events say how the promised service went.
	AgreementID  *typeid.AgreementID  `json:"agreement_id"`
	OccurrenceID *typeid.OccurrenceID `json:"occurrence_id"`
	// CompletedAt is when it was last marked done: by the technician's device when it said, else by the server.
	CompletedAt *time.Time `json:"completed_at"`
	// Amount is its lines added up, in Currency's minor units, before tax: zero with no lines. A job priced in
	// several currencies carries the first.
	Amount    int64      `json:"amount"`
	Currency  string     `json:"currency"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// JobChanged is a job made, changed, booked, moved along or deleted.
var JobChanged = events.Type[JobState]{Name: "job.changed", Version: 1, Subject: "job",
	Visibility: events.Public, Scope: scope.JobsRead,
	Description: "A job was made, changed, booked, moved along (in progress, done, cancelled) or deleted, or its " +
		"lines changed. It carries the job as it now stands, deleted_at set once it's deleted."}

// Visit is a visit as its events carry it: where it stands, the job it performs, and the agreement's occurrence the
// job does, when an occurrence made it.
type Visit struct {
	Visit        typeid.VisitID       `json:"visit_id"`
	Job          typeid.JobID         `json:"job_id"`
	Agreement    *typeid.AgreementID  `json:"agreement_id"`
	Occurrence   *typeid.OccurrenceID `json:"occurrence_id"`
	Status       string               `json:"status"`
	StatusReason *string              `json:"status_reason"`
	Resource     *typeid.ResourceID   `json:"resource_id"`
	ArrivedAt    *time.Time           `json:"arrived_at"`
	CompletedAt  *time.Time           `json:"completed_at"`
}

// VisitAssigned is a visit given a technician: booked on their schedule, or moved to another.
var VisitAssigned = events.Type[Visit]{Name: "visit.assigned", Version: 1, Subject: "visit",
	Visibility:  events.Internal,
	Description: "A visit was given a technician, its time booked on their schedule."}

// VisitCompleted is a visit whose work was done.
var VisitCompleted = events.Type[Visit]{Name: "visit.completed", Version: 1, Subject: "visit",
	Visibility:  events.Internal,
	Description: "A visit was completed: the work was done on site."}

// VisitNotCompleted is a visit the technician made where nothing could be done, with why (status_reason).
var VisitNotCompleted = events.Type[Visit]{Name: "visit.not_completed", Version: 1, Subject: "visit",
	Visibility:  events.Internal,
	Description: "A visit ended with nothing done on site: nobody home, no access, the customer declined, and the like."}

// VisitCancelled is a visit called off before anyone went, with why (status_reason).
var VisitCancelled = events.Type[Visit]{Name: "visit.cancelled", Version: 1, Subject: "visit",
	Visibility:  events.Internal,
	Description: "A visit was called off before the technician went, or with its job."}

// EventTypes are every type the field service records, for its log and the registry.
func EventTypes() []events.Declaration {
	return []events.Declaration{JobChanged.Declared(), VisitAssigned.Declared(), VisitCompleted.Declared(),
		VisitNotCompleted.Declared(), VisitCancelled.Declared()}
}

// Events is the field service's log, as a follower reads it, through this client: in process, or remote over
// FIELDSERVICE_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "fieldservice") }
