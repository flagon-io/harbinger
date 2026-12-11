// Package client is the places service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. A service whose records sit at an address (a customer's place, a site)
// resolves the address here when it saves one, keeps the address's ID, and checks its use's entrance pin against the
// address's point; routing, areas and reports read the stored points here, and never call a geocoder.
package client

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The internal endpoints. Each acts in one workspace: an ID that isn't the workspace's, another's included, is left
// out of what it answers.
const (
	// ResolutionsPath finds an address by its match key, or adds it: Resolution in, Address out.
	ResolutionsPath = "/address-resolutions"
	// LookupsPath finds addresses by ID: Lookup in, Found out.
	LookupsPath = "/address-lookups"
	// SearchesPath finds the addresses whose stored points are in an area or a circle: Search in, Found out.
	SearchesPath = "/address-searches"
)

// MaxLookup is the most IDs one lookup takes, and the most addresses one search answers.
const MaxLookup = 100

// Entered is an address as a person entered it, in its country's shape.
type Entered struct {
	Country           string   `json:"country"`
	Lines             []string `json:"lines"`
	Unit              string   `json:"unit"`
	DependentLocality string   `json:"dependent_locality"`
	Locality          string   `json:"locality"`
	Region            string   `json:"region"`
	PostalCode        string   `json:"postal_code"`
	SortingCode       string   `json:"sorting_code"`
}

// Resolution is an address to find or add, in one workspace, by whom (nil: no person).
type Resolution struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Address   Entered            `json:"address"`
	By        *typeid.UserID     `json:"by"`
}

// Lookup names the addresses to find, in one workspace.
type Lookup struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	IDs       []typeid.AddressID `json:"ids"`
}

// Search names an area, a GeoJSON Polygon or MultiPolygon, or a circle (Near and Metres), in one workspace: the
// addresses whose stored points are in it, routable or not, at most MaxLookup.
type Search struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Area      jsontext.Value     `json:"area,omitzero"`
	Near      *geo.Point         `json:"near"`
	Metres    float64            `json:"metres"`
}

// Found is what a lookup or a search found.
type Found struct {
	Addresses []Address `json:"addresses"`
}

// Address is what another service learns of an address: as entered, and where it is.
type Address struct {
	ID      typeid.AddressID `json:"id"`
	Entered Entered          `json:"entered"`
	// Point is the stored point, from a source we may keep and build on, or nil until there's one: a state the reader
	// handles, never a reason to call a geocoder.
	Point *geo.Point `json:"point"`
	// Precision and Source say how good Point is and where it came from: "" with no point.
	Precision geo.Precision `json:"precision"`
	Source    string        `json:"source"`
	// PinRadius is how far a use's entrance pin may be from Point, in metres: 0 for anywhere (no point, or one too
	// coarse to hold a pin).
	PinRadius float64 `json:"pin_radius"`
	// Zone is the IANA time zone at the point, or "".
	Zone       string     `json:"zone"`
	Validation string     `json:"validation"`
	GeocodedAt *time.Time `json:"geocoded_at"`
}

// CheckPin checks a use's entrance pin against the address: within PinRadius of its point, or anywhere when it has
// none. ErrPinTooFar otherwise: the caller refuses the pin with 422.
func (a Address) CheckPin(pin geo.Point) error {
	if !pin.Valid() {
		return errors.New("places: a pin off the earth")
	}
	return geo.CheckPin(pin, a.Point, a.Precision)
}

// ErrPinTooFar is a pin outside the radius its address's point allows.
var ErrPinTooFar = geo.ErrPinTooFar

// ErrInvalid is an address the places service refused: no country, no line, or too long.
var ErrInvalid = errors.New("places: the address isn't one")

// Client calls the places service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// PLACES_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Resolve finds the workspace's address by the entered address's match key, or adds it, its seed point geocoded as
// it's added and the rest in the background. Two resolving one place at once get one address.
func (c *Client) Resolve(ctx context.Context, workspace uuid.UUID, a Entered, by *uuid.UUID) (Address, error) {
	in := Resolution{Workspace: typeid.WorkspaceID(workspace), Address: a}
	if by != nil {
		in.By = new(typeid.UserID(*by))
	}
	var out Address
	status, err := c.rpc.Post(ctx, ResolutionsPath, in, &out)
	if err != nil {
		return Address{}, err
	}
	switch status {
	case http.StatusOK:
		return out, nil
	case http.StatusUnprocessableEntity:
		return Address{}, ErrInvalid
	}
	return Address{}, fmt.Errorf("places: resolving an address: %d", status)
}

// Lookup finds the workspace's addresses of ids, at most MaxLookup, by ID.
func (c *Client) Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Address, error) {
	out := map[uuid.UUID]Address{}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > MaxLookup {
		return nil, fmt.Errorf("places: looking up %d addresses, more than %d", len(ids), MaxLookup)
	}
	var found Found
	status, err := c.rpc.Post(ctx, LookupsPath, Lookup{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.AddressID](ids)}, &found)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("places: looking up addresses: %d", status)
	}
	for _, a := range found.Addresses {
		out[a.ID.UUID()] = a
	}
	return out, nil
}

// Within finds the workspace's addresses whose stored points are in area (a GeoJSON Polygon or MultiPolygon), at most
// MaxLookup of them.
func (c *Client) Within(ctx context.Context, workspace uuid.UUID, area jsontext.Value) ([]Address, error) {
	return c.search(ctx, Search{Workspace: typeid.WorkspaceID(workspace), Area: area})
}

// Near finds the workspace's addresses whose stored points are within metres of p, at most MaxLookup of them.
func (c *Client) Near(ctx context.Context, workspace uuid.UUID, p geo.Point, metres float64) ([]Address, error) {
	return c.search(ctx, Search{Workspace: typeid.WorkspaceID(workspace), Near: &p, Metres: metres})
}

func (c *Client) search(ctx context.Context, s Search) ([]Address, error) {
	var found Found
	status, err := c.rpc.Post(ctx, SearchesPath, s, &found)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnprocessableEntity {
		return nil, ErrInvalid
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("places: searching addresses: %d", status)
	}
	return found.Addresses, nil
}
