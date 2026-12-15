// Package client is the customers service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Sales
// checks a deal's customer through it; apps that work at a customer's places (jobs, visits) read the places here;
// and a list in another service reaches customers' records for a related condition through IDs.
package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The internal endpoints. Each takes its request in one workspace and answers 200 with what it found there: an ID
// that isn't the workspace's, another workspace's included, is left out; a trashed one is there, Deleted.
const (
	// LookupsPath finds customers by ID: Lookup in, Found out.
	LookupsPath = "/customer-lookups"
	// PlaceLookupsPath finds places by ID, or every place of some customers: PlaceLookup in, FoundPlaces out.
	PlaceLookupsPath = "/place-lookups"
)

// MaxLookup is the most IDs one lookup takes.
const MaxLookup = 100

// Lookup names the customers to find, in one workspace.
type Lookup struct {
	Workspace typeid.WorkspaceID  `json:"workspace_id"`
	IDs       []typeid.CustomerID `json:"ids"`
}

// Found is what a lookup found.
type Found struct {
	Customers []Customer `json:"customers"`
}

// Customer is what another service learns of a customer.
type Customer struct {
	ID typeid.CustomerID `json:"id"`
	// Contact holds it: a person or an organization (Kind).
	Contact typeid.ContactID `json:"contact_id"`
	Kind    string           `json:"kind"`
	Name    string           `json:"name"`
	// Currency is its ISO 4217 code, or "" when it has none.
	Currency string `json:"currency"`
	Deleted  bool   `json:"deleted"`
}

// PlaceLookup names the places to find, by their IDs, by their customers', or both, in one workspace.
type PlaceLookup struct {
	Workspace typeid.WorkspaceID  `json:"workspace_id"`
	IDs       []typeid.PlaceID    `json:"ids"`
	Customers []typeid.CustomerID `json:"customer_ids"`
}

// FoundPlaces is what a place lookup found. By customer, it's the places not in the trash, oldest first.
type FoundPlaces struct {
	Places []Place `json:"places"`
}

// Place is one of a customer's places, where work happens for it.
type Place struct {
	ID       typeid.PlaceID    `json:"id"`
	Customer typeid.CustomerID `json:"customer_id"`
	Label    string            `json:"label"`
	Address  Address           `json:"address"`
	// Point is where it is on the map, or nil when that isn't known.
	Point *Point `json:"point"`
	// Precision and Source say how good Point is and where it came from (internal/geo): "" when that isn't known.
	Precision string `json:"precision"`
	Source    string `json:"source"`
	// AddressID is the address it's at in Places, or nil until it's resolved there; Zone the IANA zone at the
	// point, or "".
	AddressID *typeid.AddressID `json:"address_id"`
	Zone      string            `json:"zone"`
	Notes     string            `json:"notes"`
	Deleted   bool              `json:"deleted"`
}

// Point is a place on the map, in WGS 84 degrees.
type Point struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// Address is a place's address as entered: the country (ISO 3166-1 alpha-2) leads, then lines and the
// administrative levels, "" where it has none (docs/engineering/time-place-money.md#addresses).
type Address struct {
	Country           string   `json:"country"`
	Lines             []string `json:"lines"`
	DependentLocality string   `json:"dependent_locality"`
	Locality          string   `json:"locality"`
	Region            string   `json:"region"`
	PostalCode        string   `json:"postal_code"`
	SortingCode       string   `json:"sorting_code"`
}

// Client calls the customers service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// CUSTOMERS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Lookup finds the workspace's customers of ids, at most MaxLookup, by ID.
func (c *Client) Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Customer, error) {
	out := map[uuid.UUID]Customer{}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > MaxLookup {
		return nil, fmt.Errorf("customers: looking up %d customers, more than %d", len(ids), MaxLookup)
	}
	var found Found
	status, err := c.rpc.Post(ctx, LookupsPath, Lookup{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.CustomerID](ids)}, &found)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("customers: looking up customers: %d", status)
	}
	for _, cu := range found.Customers {
		out[cu.ID.UUID()] = cu
	}
	return out, nil
}

// IDs answers another service's list about customers, for a related condition (filter.IDsQuery), as the caller in
// ctx: what a list reaching customers from another service is given (filter.Related's IDs).
func (c *Client) IDs(ctx context.Context, q filter.IDsQuery) ([]uuid.UUID, error) {
	return filter.RemoteIDs(c.rpc)(ctx, q)
}

// Places finds the workspace's places of ids, and every place of customers, at most MaxLookup of each.
func (c *Client) Places(ctx context.Context, workspace uuid.UUID, ids, customers []uuid.UUID) ([]Place, error) {
	if len(ids) == 0 && len(customers) == 0 {
		return []Place{}, nil
	}
	if len(ids) > MaxLookup || len(customers) > MaxLookup {
		return nil, fmt.Errorf("customers: looking up places of more than %d", MaxLookup)
	}
	var found FoundPlaces
	status, err := c.rpc.Post(ctx, PlaceLookupsPath, PlaceLookup{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.PlaceID](ids), Customers: typeid.IDs[typeid.CustomerID](customers)}, &found)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("customers: looking up places: %d", status)
	}
	return found.Places, nil
}
