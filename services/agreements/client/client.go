// Package client is the agreements service's client, for other services: its event log, the agreements Quotes
// makes, and what Invoicing bills, over HTTP (internal/rpc), in process or remote. It holds the endpoints' wire format,
// which the service answers in.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ErrTooMany is a span with more than one answer holds.
var ErrTooMany = errors.New("agreements: more in the span than one answer holds")

// Client calls the agreements service's internal endpoints.
type Client struct{ rpc *rpc.Client }

// New is a client over c: rpc.InProcess, or rpc.Remote at AGREEMENTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// BillablesPath answers what's billable in a span: BillablesQuery in; 200 with Billables; 422 when more than
// MaxBillables of either were.
const BillablesPath = "/billables"

// MaxBillables is the most agreements, and the most occurrences, one answer holds.
const MaxBillables = 1000

// BillablesQuery names a workspace and a span, at most 93 days.
type BillablesQuery struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	From      time.Time          `json:"from"`
	Until     time.Time          `json:"until"`
}

// Billables are what Invoicing bills from agreements in a span: the agreements billed by the period that ran in it,
// and the occurrences completed in it on agreements billed by the visit.
type Billables struct {
	Agreements  []BillableAgreement  `json:"agreements"`
	Occurrences []BillableOccurrence `json:"occurrences"`
}

// BillableAgreement is an agreement billed by the period: its price each Per (P1M, P3M, P6M, P1Y), from StartsOn
// until EndsOn ("" for none), both YYYY-MM-DD.
type BillableAgreement struct {
	ID          typeid.AgreementID `json:"id"`
	CustomerID  typeid.CustomerID  `json:"customer_id"`
	PlaceID     *typeid.PlaceID    `json:"place_id"`
	ServiceName string             `json:"service_name"`
	Price       money.Amount       `json:"price"`
	Per         string             `json:"per"`
	StartsOn    string             `json:"starts_on"`
	EndsOn      string             `json:"ends_on"`
}

// BillableOccurrence is an occurrence completed on an agreement billed by the visit, at its price: completed, and
// when, as Field service's events said of its visit.
type BillableOccurrence struct {
	ID          typeid.OccurrenceID `json:"id"`
	AgreementID typeid.AgreementID  `json:"agreement_id"`
	CustomerID  typeid.CustomerID   `json:"customer_id"`
	PlaceID     *typeid.PlaceID     `json:"place_id"`
	ServiceName string              `json:"service_name"`
	Price       money.Amount        `json:"price"`
	CompletedAt time.Time           `json:"completed_at"`
}

// Billable is what's billable in a workspace in [from, until): ErrTooMany past MaxBillables.
func (c *Client) Billable(ctx context.Context, workspace typeid.WorkspaceID, from, until time.Time) (Billables, error) {
	var out Billables
	status, err := c.rpc.Post(ctx, BillablesPath, BillablesQuery{Workspace: workspace, From: from, Until: until}, &out)
	switch {
	case err != nil:
		return Billables{}, err
	case status == http.StatusUnprocessableEntity:
		return Billables{}, ErrTooMany
	case status != http.StatusOK:
		return Billables{}, fmt.Errorf("agreements: billables: %d", status)
	}
	return out, nil
}
