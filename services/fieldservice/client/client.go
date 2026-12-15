// Package client is the field service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Every call
// acts in the workspace of the request it's made for, which the call's service token carries.
//
// It's the seam Invoicing bills through (Jobs: a done job's customer, place and lines, each at the price it was added
// at), the one Agreements makes its occurrences' jobs through (Occurrences, occurrences.go), the log of what happens
// to visits that Agreements follows (Events, events.go), and the one route planning plans and assigns visits through
// (PlanningVisits, AssignVisits).
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// JobLookupsPath answers jobs by their IDs: JobLookup in; 200 with JobLookupAnswer, the workspace's jobs among them
// that exist, deleted ones left out.
const JobLookupsPath = "/job-lookups"

// DoneJobsPath answers the jobs done in a span: DoneJobsQuery in; 200 with JobLookupAnswer; 422 when more than
// MaxDoneJobs were.
const DoneJobsPath = "/done-jobs"

// MaxDoneJobs is the most jobs DoneJobs answers: a span with more is asked about in shorter spans.
const MaxDoneJobs = 500

// DoneJobsQuery is a span of time, at most 93 days: the jobs last marked done in [From, Until).
type DoneJobsQuery struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

// MaxLookup is the most jobs one lookup names.
const MaxLookup = 100

// JobLookup names the jobs wanted: at most MaxLookup.
type JobLookup struct {
	IDs []typeid.JobID `json:"ids"`
}

// JobLookupAnswer is the jobs found.
type JobLookupAnswer struct {
	Jobs []Job `json:"jobs"`
}

// Job is what another service reads of a job: enough to bill it, and where it came from and where its visit stands.
type Job struct {
	ID         typeid.JobID      `json:"id"`
	Summary    string            `json:"summary"`
	Status     string            `json:"status"`
	CustomerID typeid.CustomerID `json:"customer_id"`
	PlaceID    typeid.PlaceID    `json:"place_id"`
	Lines      []Line            `json:"lines"`
	Version    int32             `json:"version"`
	// Source is occurrence, for a job an agreement's occurrence made (AgreementID and OccurrenceID name them), or
	// request.
	Source       string               `json:"source"`
	AgreementID  *typeid.AgreementID  `json:"agreement_id"`
	OccurrenceID *typeid.OccurrenceID `json:"occurrence_id"`
	// Visit is its latest visit, the one under way if there is one; nil before it has any.
	Visit *VisitState `json:"visit"`
}

// VisitState is where a visit stands, as another service reads it.
type VisitState struct {
	ID           typeid.VisitID     `json:"id"`
	Status       string             `json:"status"`
	StatusReason *string            `json:"status_reason"`
	ResourceID   *typeid.ResourceID `json:"resource_id"`
	ArrivedAt    *time.Time         `json:"arrived_at"`
	CompletedAt  *time.Time         `json:"completed_at"`
}

// Line is one line of a job, at the price it was added at.
type Line struct {
	ID          typeid.JobLineID `json:"id"`
	ItemID      typeid.ItemID    `json:"item_id"`
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Quantity    money.Quantity   `json:"quantity"`
	UnitPrice   money.Rate       `json:"unit_price"`
	TaxBehavior string           `json:"tax_behavior"`
	TaxCode     string           `json:"tax_code"`
	Amount      money.Amount     `json:"amount"`
}

// Route planning (services/routing) plans a day's visits through these two: what there is to plan, and the
// assignments a plan makes. A job has one visit today, so a visit is named by its job; when a job has several, each
// visit gets its own ID here, beside the job's.

// PlanningVisitsPath answers the visits to plan in a span: PlanningQuery in; 200 with PlanningVisits, or 422 past
// MaxPlanningVisits.
const PlanningVisitsPath = "/planning-visits"

// VisitAssignmentsPath assigns visits as a plan placed them: VisitAssignments in; 200 with AssignedVisits.
const VisitAssignmentsPath = "/visit-assignments"

// MaxPlanningVisits is the most visits a PlanningQuery answers, and MaxAssignments the most one VisitAssignments
// names.
const (
	MaxPlanningVisits = 2000
	MaxAssignments    = 500
)

// ErrTooMany is a span with more than one answer holds: MaxPlanningVisits visits to plan, or MaxDoneJobs jobs done.
var ErrTooMany = errors.New("fieldservice: more in the span than one answer holds")

// PlanningQuery asks for the visits of open jobs in [From, Until): those booked to start in it, and those not yet
// booked with an arrival window meeting it.
type PlanningQuery struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

// PlanningVisits are the visits to plan.
type PlanningVisits struct {
	Visits []PlanningVisit `json:"visits"`
}

// PlanningVisit is a visit as a planner sees it.
type PlanningVisit struct {
	// VisitID is the job's visit under way, or nil for a job with none yet, which the assignment makes; JobID the
	// job. An assignment names both.
	VisitID *typeid.VisitID `json:"visit_id"`
	JobID   typeid.JobID    `json:"job_id"`
	// Version is the job's, as read: an assignment sends it back, and a job changed since is skipped, never
	// overwritten.
	Version      int32  `json:"version"`
	Summary      string `json:"summary"`
	Status       string `json:"status"`
	CustomerName string `json:"customer_name"`
	Address      string `json:"address"` // on one line
	PostalCode   string `json:"postal_code"`
	// Point is where it is, or nil when that isn't known.
	Point *Point `json:"point"`
	// Fixed is a visit a plan must leave as it is: locked (the visit, or its job), or under way. It still takes its
	// technician's time.
	Fixed bool `json:"fixed"`
	// ResourceID is its technician, once assigned; PinnedResourceID the one it must go to, whatever the time.
	ResourceID       *typeid.ResourceID `json:"resource_id"`
	PinnedResourceID *typeid.ResourceID `json:"pinned_resource_id"`
	// Start and End are its booking, once booked.
	Start *time.Time `json:"start"`
	End   *time.Time `json:"end"`
	// DurationSeconds is how long it takes: its booking's length, or its services' usual times.
	DurationSeconds int64 `json:"duration_seconds"`
	// Windows are when the customer was told the technician would arrive, local in the place's zone.
	Windows        []Window `json:"windows"`
	RequiredSkills []string `json:"required_skills"`
	// Priority is low, normal, high or urgent.
	Priority      string `json:"priority"`
	RoutePosition *int32 `json:"route_position"`
}

// Point is a place on the map, in WGS 84 degrees.
type Point struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// Window is an arrival window: a local start and end, in one zone.
type Window struct {
	StartAt localtime.Time `json:"start_at"`
	EndAt   localtime.Time `json:"end_at"`
}

// VisitAssignments are a plan's assignments, at most MaxAssignments.
type VisitAssignments struct {
	Assignments []VisitAssignment `json:"assignments"`
}

// VisitAssignment books a job's visit with a technician from a local start, for a length, at a place in their day,
// if the job is still at Version.
type VisitAssignment struct {
	// VisitID, when given, is the visit planned: one that's no longer its job's visit under way is skipped.
	VisitID         *typeid.VisitID   `json:"visit_id,omitzero"`
	JobID           typeid.JobID      `json:"job_id"`
	Version         int32             `json:"version"`
	ResourceID      typeid.ResourceID `json:"resource_id"`
	StartAt         localtime.Time    `json:"start_at"`
	DurationSeconds int64             `json:"duration_seconds"`
	RoutePosition   int32             `json:"route_position"`
}

// AssignedVisits says which visits were assigned, and which were skipped, with why.
type AssignedVisits struct {
	Assigned []typeid.JobID `json:"assigned"`
	Skipped  []SkippedVisit `json:"skipped"`
}

// SkippedVisit is a visit an assignment left as it was, and why, in words a person reads.
type SkippedVisit struct {
	JobID  typeid.JobID `json:"job_id"`
	Reason string       `json:"reason"`
}

// Client calls the field service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// FIELDSERVICE_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// IDs answers another service's list about jobs, for a related condition (filter.IDsQuery), as the caller in ctx:
// what a list reaching jobs from another service is given (filter.Related's IDs).
func (c *Client) IDs(ctx context.Context, q filter.IDsQuery) ([]uuid.UUID, error) {
	return filter.RemoteIDs(c.rpc)(ctx, q)
}

// Jobs are the request's workspace's jobs among ids, by ID: those that don't exist, or are another workspace's, or
// deleted, aren't in it.
func (c *Client) Jobs(ctx context.Context, ids []typeid.JobID) (map[typeid.JobID]Job, error) {
	out := map[typeid.JobID]Job{}
	for start := 0; start < len(ids); start += MaxLookup {
		chunk := ids[start:min(start+MaxLookup, len(ids))]
		var answer JobLookupAnswer
		status, err := c.rpc.Post(ctx, JobLookupsPath, JobLookup{IDs: chunk}, &answer)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("fieldservice: looking up jobs: %d", status)
		}
		for _, j := range answer.Jobs {
			out[j.ID] = j
		}
	}
	return out, nil
}

// PlanningVisits are the visits of the request's workspace to plan in [from, until): ErrTooMany past
// MaxPlanningVisits.
func (c *Client) PlanningVisits(ctx context.Context, from, until time.Time) ([]PlanningVisit, error) {
	var out PlanningVisits
	status, err := c.rpc.Post(ctx, PlanningVisitsPath, PlanningQuery{From: from, Until: until}, &out)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusUnprocessableEntity:
		return nil, ErrTooMany
	case status != http.StatusOK:
		return nil, fmt.Errorf("fieldservice: visits to plan: %d", status)
	}
	return out.Visits, nil
}

// AssignVisits books each visit as assigned, a few at a time: each is assigned, or skipped with why (changed since
// its version, gone, locked, under way, or its technician booked then). Assigning the same again changes nothing more.
func (c *Client) AssignVisits(ctx context.Context, as []VisitAssignment) (AssignedVisits, error) {
	out := AssignedVisits{Assigned: []typeid.JobID{}, Skipped: []SkippedVisit{}}
	for start := 0; start < len(as); start += MaxAssignments {
		var answer AssignedVisits
		status, err := c.rpc.Post(ctx, VisitAssignmentsPath,
			VisitAssignments{Assignments: as[start:min(start+MaxAssignments, len(as))]}, &answer)
		switch {
		case err != nil:
			return out, err
		case status != http.StatusOK:
			return out, fmt.Errorf("fieldservice: assigning visits: %d", status)
		}
		out.Assigned = append(out.Assigned, answer.Assigned...)
		out.Skipped = append(out.Skipped, answer.Skipped...)
	}
	return out, nil
}

// DoneJobs are the request's workspace's requested jobs done in [from, until), by when their last completed visit
// ended: at most MaxDoneJobs, or ErrTooMany.
func (c *Client) DoneJobs(ctx context.Context, from, until time.Time) ([]Job, error) {
	var answer JobLookupAnswer
	status, err := c.rpc.Post(ctx, DoneJobsPath, DoneJobsQuery{From: from, Until: until}, &answer)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusUnprocessableEntity:
		return nil, ErrTooMany
	case status != http.StatusOK:
		return nil, fmt.Errorf("fieldservice: done jobs: %d", status)
	}
	return answer.Jobs, nil
}
