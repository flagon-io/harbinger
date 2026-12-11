package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// JobCreationsPath makes a job in a workspace, for work another app sold: JobCreation in; 201 with Job when it's made,
// 200 when the same ID made the same job before (a retry, which changes nothing); 409 when the ID is another job's;
// 422 when the place isn't one of the customer's. Unlike the public create, each line keeps the price it was sold at,
// not the catalog's now. Quotes makes one when a customer accepts a quote's one-time work: the workspace is named
// here, as the acceptance comes with no session.
const JobCreationsPath = "/job-creations"

// JobCreation is a job to make, in a workspace, with the ID its caller made.
type JobCreation struct {
	Workspace  typeid.WorkspaceID `json:"workspace_id"`
	ID         typeid.JobID       `json:"id"`
	Summary    string             `json:"summary"`
	Notes      string             `json:"notes"`
	CustomerID typeid.CustomerID  `json:"customer_id"`
	PlaceID    typeid.PlaceID     `json:"place_id"`
	Lines      []SoldLine         `json:"lines"`
}

// SoldLine is one line of a job made for work sold elsewhere: the catalog item, and its name and price as sold.
type SoldLine struct {
	ID          typeid.JobLineID `json:"id"`
	ItemID      typeid.ItemID    `json:"item_id"`
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Quantity    money.Quantity   `json:"quantity"`
	UnitPrice   money.Rate       `json:"unit_price"`
	TaxBehavior string           `json:"tax_behavior"`
	TaxCode     string           `json:"tax_code"`
	Duration    *int64           `json:"duration"`
}

// The answers a creation can't succeed with: its ID taken by another job, or what it sent refused.
var (
	ErrTaken   = errors.New("fieldservice: the ID is another job's")
	ErrInvalid = errors.New("fieldservice: not a job")
)

// Create makes the job, or answers the one its ID made before. Retrying is always safe.
func (c *Client) Create(ctx context.Context, in JobCreation) (Job, error) {
	var out Job
	status, err := c.rpc.Post(ctx, JobCreationsPath, in, &out)
	switch {
	case err != nil:
		return Job{}, err
	case status == http.StatusConflict:
		return Job{}, ErrTaken
	case status == http.StatusUnprocessableEntity:
		return Job{}, ErrInvalid
	case status != http.StatusOK && status != http.StatusCreated:
		return Job{}, fmt.Errorf("fieldservice: making a job: %d", status)
	}
	return out, nil
}
