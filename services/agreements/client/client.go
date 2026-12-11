// Package client is the agreements service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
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

// PlanningVisitsPath answers a workspace's visits to plan in a span: PlanningVisits in, PlannableVisits out (200).
// Only visits not yet started, in [From, Until), at most MaxPlanningVisits of them.
const PlanningVisitsPath = "/planning-visits"

// AssignmentsPath assigns and orders visits: Assignments in; Assigned out (200). Each visit not yet started is given
// its technician, place in their day and start, in one transaction; one that's started, done or gone since is left
// as it is and named in Skipped. Assigning the same again changes nothing more.
const AssignmentsPath = "/visit-assignments"

// MaxPlanningVisits is the most visits one PlanningVisits answers: a span with more is 422.
const MaxPlanningVisits = 2000

// PlanningVisits asks for a workspace's visits to plan.
type PlanningVisits struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	From      time.Time          `json:"from"`
	Until     time.Time          `json:"until"`
}

// PlannableVisits are the visits to plan, by start.
type PlannableVisits struct {
	Visits []PlannableVisit `json:"visits"`
}

// PlannableVisit is a visit as planning sees it.
type PlannableVisit struct {
	ID              typeid.VisitID     `json:"id"`
	AgreementID     typeid.AgreementID `json:"agreement_id"`
	Local           string             `json:"local"` // when it's planned for, in Zone: 2006-01-02T15:04:05
	Zone            string             `json:"zone"`
	At              time.Time          `json:"at"`
	DurationSeconds int32              `json:"duration_seconds"`
	CustomerName    string             `json:"customer_name"`
	ServiceName     string             `json:"service_name"`
	PostalCode      string             `json:"postal_code"`
	AddressLine     string             `json:"address_line"`
	Longitude       *float64           `json:"longitude"`
	Latitude        *float64           `json:"latitude"`
	TechnicianID    *typeid.UserID     `json:"technician_id"`
	RoutePosition   *int32             `json:"route_position"`
}

// Assignments assigns visits in a workspace.
type Assignments struct {
	Workspace   typeid.WorkspaceID `json:"workspace_id"`
	Assignments []Assignment       `json:"assignments"`
}

// Assignment is one visit's technician, place in their day and start, a local time in the visit's zone. A nil
// technician takes the visit off anyone's day.
type Assignment struct {
	Visit         typeid.VisitID `json:"visit_id"`
	Technician    *typeid.UserID `json:"technician_id"`
	RoutePosition *int32         `json:"route_position"`
	Local         string         `json:"local"`
}

// Assigned says which visits were assigned, and which were skipped as no longer plannable.
type Assigned struct {
	Assigned int              `json:"assigned"`
	Skipped  []typeid.VisitID `json:"skipped"`
}

// ErrTooMany is a span with more than MaxPlanningVisits visits to plan.
var ErrTooMany = errors.New("agreements: too many visits to plan at once")

// Client calls the agreements service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// AGREEMENTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Plannable is a workspace's visits not yet started in [from, until).
func (c *Client) Plannable(ctx context.Context, workspace typeid.WorkspaceID, from, until time.Time) ([]PlannableVisit,
	error) {
	var out PlannableVisits
	status, err := c.rpc.Post(ctx, PlanningVisitsPath, PlanningVisits{Workspace: workspace, From: from, Until: until}, &out)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusUnprocessableEntity:
		return nil, ErrTooMany
	case status != http.StatusOK:
		return nil, fmt.Errorf("agreements: visits to plan: %d", status)
	}
	return out.Visits, nil
}

// Assign assigns and orders visits in a workspace. Retrying is always safe.
func (c *Client) Assign(ctx context.Context, workspace typeid.WorkspaceID, as []Assignment) (Assigned, error) {
	var out Assigned
	status, err := c.rpc.Post(ctx, AssignmentsPath, Assignments{Workspace: workspace, Assignments: as}, &out)
	switch {
	case err != nil:
		return Assigned{}, err
	case status != http.StatusOK:
		return Assigned{}, fmt.Errorf("agreements: assigning visits: %d", status)
	}
	return out, nil
}

// BillablesPath answers what's billable in a span: BillablesQuery in; 200 with Billables; 422 when more than
// MaxBillables of either were.
const BillablesPath = "/billables"

// MaxBillables is the most agreements, and the most visits, one answer holds.
const MaxBillables = 1000

// BillablesQuery names a workspace and a span, at most 93 days.
type BillablesQuery struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	From      time.Time          `json:"from"`
	Until     time.Time          `json:"until"`
}

// Billables are what Invoicing bills from agreements in a span: the agreements billed by the period that ran in it,
// and the visits completed in it on agreements billed by the visit.
type Billables struct {
	Agreements []BillableAgreement `json:"agreements"`
	Visits     []BillableVisit     `json:"visits"`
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

// BillableVisit is a completed visit on an agreement billed by the visit, at its price.
type BillableVisit struct {
	ID          typeid.VisitID     `json:"id"`
	AgreementID typeid.AgreementID `json:"agreement_id"`
	CustomerID  typeid.CustomerID  `json:"customer_id"`
	PlaceID     *typeid.PlaceID    `json:"place_id"`
	ServiceName string             `json:"service_name"`
	Price       money.Amount       `json:"price"`
	CompletedAt time.Time          `json:"completed_at"`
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
