// Package client is the field service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Every call
// acts in the workspace of the request it's made for, which the call's service token carries.
//
// It's the seam Invoicing bills through (Jobs: a done job's customer, place and lines, each at the price it was added
// at), the one Agreements makes its occurrences' jobs through (Occurrences, occurrences.go), and the log of what
// happens to visits that Agreements follows (Events, events.go).
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// JobLookupsPath answers jobs by their IDs: JobLookup in; 200 with JobLookupAnswer, the workspace's jobs among them
// that exist, deleted ones left out.
const JobLookupsPath = "/job-lookups"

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

// Client calls the field service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// FIELDSERVICE_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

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
