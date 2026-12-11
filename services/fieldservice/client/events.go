package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces the field service's events are named in: visit, theirs alone.
var EventNamespaces = []string{"visit"}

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
	return []events.Declaration{VisitAssigned.Declared(), VisitCompleted.Declared(), VisitNotCompleted.Declared(),
		VisitCancelled.Declared()}
}

// Events is the field service's log, for a follower (events.Subscription's Source).
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "fieldservice") }
