package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces the field service's events are named in: job, theirs alone.
var EventNamespaces = []string{"job"}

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

// EventTypes are every type of event the field service records.
func EventTypes() []events.Declaration { return []events.Declaration{JobChanged.Declared()} }

// Events is the field service's log, as a follower reads it, through this client: in process, or remote over
// FIELDSERVICE_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "fieldservice") }
