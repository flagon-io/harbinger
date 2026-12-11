// Package client is the application records service's client, for other services: its log of events, over HTTP
// (internal/rpc), in process or remote. It holds the events' wire format, which the service records in.
package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Client calls the application records service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// APPLICATIONRECORDS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is the service's log, as a follower reads it, through this client: in process, or remote over
// APPLICATIONRECORDS_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "applicationrecords") }

// EventNamespaces are the namespaces the service's events are named in: application_record, theirs alone.
var EventNamespaces = []string{"application_record"}

// Application is an application record as its event carries it: what was applied, how much, when and for whom,
// without the regulator's detail (weather, licence, address), which the record keeps. Amounts are decimals as
// written, with their units.
type Application struct {
	ID typeid.ApplicationRecordID `json:"id"`
	// CorrectsID is the record this one corrects: a record corrected is replaced by its newest correction.
	CorrectsID    *typeid.ApplicationRecordID `json:"corrects_id"`
	Jurisdiction  string                      `json:"jurisdiction"`
	ProductItemID *typeid.ItemID              `json:"product_item_id"`
	ProductName   string                      `json:"product_name"`
	AmountValue   string                      `json:"amount_value"`
	AmountUnit    string                      `json:"amount_unit"`
	AreaValue     *string                     `json:"area_value"`
	AreaUnit      *string                     `json:"area_unit"`
	AppliedAt     time.Time                   `json:"applied_at"`
	Zone          string                      `json:"zone"`
	ApplicatorID  *typeid.UserID              `json:"applicator_id"`
	CustomerID    *typeid.CustomerID          `json:"customer_id"`
	VisitID       *typeid.VisitID             `json:"visit_id"`
	// JobID is the job it was applied on, when it was one.
	JobID *typeid.JobID `json:"job_id"`
}

// ApplicationRecorded is a record made: an application, or a correction of one.
var ApplicationRecorded = events.Type[Application]{Name: "application_record.recorded", Version: 1,
	Subject: "application_record", Visibility: events.Public, Scope: scope.ApplicationRecordsRead,
	Description: "An application record was made: a product applied, or a correction of an earlier record " +
		"(corrects_id), which replaces it. It carries the product, the amount and area with their units, when, and " +
		"the applicator, customer and visit."}

// EventTypes are every type of event the service records.
func EventTypes() []events.Declaration { return []events.Declaration{ApplicationRecorded.Declared()} }
