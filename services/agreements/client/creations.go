package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// CreationsPath makes an agreement in a workspace, as the public create does: Creation in; 201 with Made when it's
// made, 200 when the same ID made the same agreement before (a retry, which changes nothing); 409 when the ID is
// another agreement's; 422 when what's sent can't be an agreement. Quotes makes one when a customer accepts a quote
// for a recurring plan: the workspace is named here, as the acceptance comes with no session.
const CreationsPath = "/agreement-creations"

// Creation is an agreement to make, in a workspace, with the ID its caller made: the same ID again is the same
// agreement, never a second.
type Creation struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Agreement NewAgreement       `json:"agreement"`
}

// NewAgreement is an agreement as the public create takes one, its fields named alike.
type NewAgreement struct {
	ID         typeid.AgreementID `json:"id"`
	Customer   Customer           `json:"customer"`
	PlaceID    *typeid.PlaceID    `json:"place_id,omitempty"`
	Address    Address            `json:"address"`
	Point      *Point             `json:"point,omitempty"`
	Service    Service            `json:"service"`
	Recurrence recurrence.Rule    `json:"recurrence"`
	Initial    *Initial           `json:"initial,omitempty"`
	Price      Price              `json:"price"`
	Notes      string             `json:"notes,omitempty"`
}

// Customer is who an agreement is for: Customers' customer, or a name alone.
type Customer struct {
	ID   *typeid.CustomerID `json:"id,omitempty"`
	Name string             `json:"name"`
}

// Address is where an agreement's visits are, in its country's shape.
type Address struct {
	Country    string   `json:"country"`
	Lines      []string `json:"lines"`
	Locality   string   `json:"locality,omitzero"`
	Region     string   `json:"region,omitzero"`
	PostalCode string   `json:"postal_code,omitzero"`
}

// Point is an address's point, in WGS 84 degrees.
type Point struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// Service is what's provided at each visit, and how long one takes.
type Service struct {
	Name            string `json:"name"`
	DurationSeconds int32  `json:"duration_seconds"`
}

// Initial is the first visit, apart from the recurrence: a local time in the recurrence's zone, and its price.
type Initial struct {
	At    LocalTime `json:"at"`
	Price Amount    `json:"price"`
}

// LocalTime is a wall-clock time in an IANA zone.
type LocalTime struct {
	Local string `json:"local"`
	Zone  string `json:"zone"`
}

// Amount is an amount in its currency's minor units.
type Amount struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// Price is what an agreement costs: an amount per visit, or per period (P1M, P3M, P6M, P1Y).
type Price struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Per      string `json:"per"`
}

// Made is the agreement a creation made, or made before.
type Made struct {
	ID typeid.AgreementID `json:"id"`
}

// The answers a creation can't succeed with: its ID taken by another agreement, or what it sent refused.
var (
	ErrTaken   = errors.New("agreements: the ID is another agreement's")
	ErrInvalid = errors.New("agreements: not an agreement")
)

// Create makes the agreement, or answers the one its ID made before. Retrying is always safe.
func (c *Client) Create(ctx context.Context, in Creation) (Made, error) {
	var out Made
	status, err := c.rpc.Post(ctx, CreationsPath, in, &out)
	switch {
	case err != nil:
		return Made{}, err
	case status == http.StatusConflict:
		return Made{}, ErrTaken
	case status == http.StatusUnprocessableEntity:
		return Made{}, ErrInvalid
	case status != http.StatusOK && status != http.StatusCreated:
		return Made{}, fmt.Errorf("agreements: making an agreement: %d", status)
	}
	return out, nil
}
