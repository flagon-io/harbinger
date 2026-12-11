// Package geo is where an address becomes a point: the provider contract every geocoder keeps, the values it speaks in
// (an address in its country's shape, a point with its precision, source and license), and what the platform works
// out without any provider: an address's match key, the radius a pin may move within, distances, shapes, and the time
// zone at a point (docs/engineering/time-place-money.md#places).
//
// A provider is an adapter behind Geocoder: Nominatim, the open-source geocoder on OpenStreetMap a deployment runs
// itself (NewNominatim), and Fake, a stand-in for local work and tests. Which one an install uses is configuration
// (LoadConfig). Only the places service calls one; everything else reads stored points and never calls a provider.
package geo

import (
	"context"
	"errors"
	"math"
	"time"
)

// Point is a place on the earth in WGS 84 decimal degrees, as named fields so their order can't be swapped.
type Point struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Valid says whether the point is on the earth.
func (p Point) Valid() bool {
	return p.Latitude >= -90 && p.Latitude <= 90 && p.Longitude >= -180 && p.Longitude <= 180 &&
		!math.IsNaN(p.Latitude) && !math.IsNaN(p.Longitude)
}

// Rounded is the point to six decimal places, about 10 centimetres: more digits say nothing of how accurate it is,
// which its precision says.
func (p Point) Rounded() Point {
	return Point{Latitude: math.Round(p.Latitude*1e6) / 1e6, Longitude: math.Round(p.Longitude*1e6) / 1e6}
}

// Precision is how closely a point picks out its address: the finest first.
type Precision string

// The precisions, finest first.
const (
	// Rooftop is the building itself, or a person's pin on it.
	Rooftop Precision = "rooftop"
	// Parcel is the lot the address is on, or a point for its number between two known ones.
	Parcel Precision = "parcel"
	// Street is somewhere on the address's street.
	Street Precision = "street"
	// Locality is the town or neighbourhood.
	Locality Precision = "locality"
	// PostalCode is the postal code's area: a mail route, never an area to place anything by.
	PostalCode Precision = "postal_code"
)

// Precisions are every precision, finest first.
var Precisions = []Precision{Rooftop, Parcel, Street, Locality, PostalCode}

// Rank is the precision's place, finest 0, and len(Precisions) for one that isn't a precision.
func (p Precision) Rank() int {
	for i, q := range Precisions {
		if q == p {
			return i
		}
	}
	return len(Precisions)
}

// Routable says whether a point this precise may be routed to, placed in an area, or sent someone to: street or
// finer. A coarser one asks a person for a pin.
func (p Precision) Routable() bool { return p.Rank() <= Street.Rank() }

// The sources a point has that no provider made.
const (
	// PersonPin is a pin a person dropped or confirmed: the business's own point, kept for good.
	PersonPin = "person_pin"
	// Sample is a sample workspace's made-up place.
	Sample = "sample"
)

// Retention is how long a provider's license lets us keep what it answered: for good (the zero value), for the
// contract's term, or a number of days.
type Retention struct {
	// Days, when above 0, is how many days an answer may be kept, then deleted.
	Days int
	// Term is kept while the contract runs: deleted when it ends, not before.
	Term bool
	// NoDerived forbids building areas, radius searches or reports on its points, however long they're kept.
	NoDerived bool
}

// Forever is a license to keep an answer for good and build on it.
var Forever = Retention{}

// Until is when an answer fetched at fetched must be deleted, or nil when it may be kept (for good, or for the term).
func (r Retention) Until(fetched time.Time) *time.Time {
	if r.Days <= 0 {
		return nil
	}
	t := fetched.Add(time.Duration(r.Days) * 24 * time.Hour)
	return &t
}

// Keepable says whether an answer under the license may become a stored point that areas, routing and reports read:
// kept for good or for the term, and built on.
func (r Retention) Keepable() bool { return r.Days <= 0 && !r.NoDerived }

// Address is an address in its country's shape: the country leads (ISO 3166-1 alpha-2), then the lines, the unit, and
// the administrative levels as the common postal address model names them.
type Address struct {
	Country           string   `json:"country"`
	Lines             []string `json:"lines"`
	Unit              string   `json:"unit,omitzero"`
	DependentLocality string   `json:"dependent_locality,omitzero"`
	Locality          string   `json:"locality,omitzero"`
	Region            string   `json:"region,omitzero"`
	PostalCode        string   `json:"postal_code,omitzero"`
	SortingCode       string   `json:"sorting_code,omitzero"`
}

// Jurisdiction is which administrative areas contain a point, by their boundaries: apart from the postal address,
// whose locality is where mail is delivered from. A tax provider decides tax; this is what the map's boundaries say.
type Jurisdiction struct {
	Country      string `json:"country,omitzero"`
	Region       string `json:"region,omitzero"`
	County       string `json:"county,omitzero"`
	Municipality string `json:"municipality,omitzero"`
}

// Geocode is a point and everything needed to decide what may be done with it.
type Geocode struct {
	Point     Point
	Precision Precision
	// Source is the provider's key.
	Source string
	// Keep is how long the provider's license lets us keep the point and Standard.
	Keep Retention
	// PlaceRef is the provider's own reference to the place, where it gives one: kept for good.
	PlaceRef string
	// Standard is the provider's form of the address, kept under Keep.
	Standard *Address
}

// Reverse is what a provider knows at a point: the nearest address, when there's one, and the areas containing it.
type Reverse struct {
	Address      *Address
	Jurisdiction Jurisdiction
}

// SuggestQuery is what a person has typed so far, and what to rank suggestions toward.
type SuggestQuery struct {
	Text    string
	Country string // ISO 3166-1 alpha-2, or "" for any
	Near    *Point
	Limit   int
}

// Suggestion is one address a provider suggests while a person types.
type Suggestion struct {
	Address  Address
	PlaceRef string
	Source   string
}

// Geocoder turns addresses into points. Each provider is one implementation.
type Geocoder interface {
	// Key is the provider's key, the Source of every point it makes.
	Key() string
	// Attribution is what its data's license asks shown beside its answers, or "".
	Attribution() string
	// Geocode finds the address's point: ErrNoMatch when the provider doesn't know it.
	Geocode(ctx context.Context, a Address) (Geocode, error)
	// Reverse says what's at a point.
	Reverse(ctx context.Context, p Point) (Reverse, error)
	// Suggest suggests addresses for what a person has typed so far.
	Suggest(ctx context.Context, q SuggestQuery) ([]Suggestion, error)
}

var (
	// ErrNoMatch is a provider that doesn't know the address: new construction, a private road, a typo.
	ErrNoMatch = errors.New("geo: no match")
	// ErrUnavailable is a provider that couldn't be reached or failed: retried later, never a reason to guess.
	ErrUnavailable = errors.New("geo: the geocoder is unavailable")
)

// PinRadius is how far, in metres, a pin may move from a point this precise: 50 around a rooftop, 100 around a
// parcel, 300 around a street. A coarser point is too coarse to hold a pin: 0, and the person places it.
func PinRadius(p Precision) float64 {
	switch p {
	case Rooftop:
		return 50
	case Parcel:
		return 100
	case Street:
		return 300
	case Locality, PostalCode:
		return 0
	}
	return 0
}

// ErrPinTooFar is a pin outside the radius its address's point allows.
var ErrPinTooFar = errors.New("geo: the pin is too far from the address")

// CheckPin checks a pin against the address's point and its precision: within PinRadius of it, or anywhere when the
// address has no point or one too coarse to hold a pin.
func CheckPin(pin Point, point *Point, precision Precision) error {
	if point == nil {
		return nil
	}
	r := PinRadius(precision)
	if r == 0 {
		return nil
	}
	if Distance(pin, *point) > r {
		return ErrPinTooFar
	}
	return nil
}

// earthRadius is the earth's mean radius, in metres.
const earthRadius = 6371008.8

// Distance is the great-circle distance between two points, in metres.
func Distance(a, b Point) float64 {
	rad := math.Pi / 180
	dLat, dLng := (b.Latitude-a.Latitude)*rad, (b.Longitude-a.Longitude)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(a.Latitude*rad)*math.Cos(b.Latitude*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(h)))
}

// Box is a latitude and longitude range: what an index answers first, before the exact test.
type Box struct {
	MinLatitude, MaxLatitude, MinLongitude, MaxLongitude float64
}

// Contains says whether p is in the box.
func (b Box) Contains(p Point) bool {
	return p.Latitude >= b.MinLatitude && p.Latitude <= b.MaxLatitude && p.Longitude >= b.MinLongitude &&
		p.Longitude <= b.MaxLongitude
}

// Around is the box holding every point within metres of p, clamped to the earth: near a pole, or across the
// antimeridian, it widens to every longitude rather than wrap.
func Around(p Point, metres float64) Box {
	dLat := metres / earthRadius * 180 / math.Pi
	b := Box{MinLatitude: max(-90, p.Latitude-dLat), MaxLatitude: min(90, p.Latitude+dLat),
		MinLongitude: -180, MaxLongitude: 180}
	if b.MinLatitude > -90 && b.MaxLatitude < 90 {
		cos := math.Cos(math.Max(math.Abs(b.MinLatitude), math.Abs(b.MaxLatitude)) * math.Pi / 180)
		dLng := dLat / cos
		if p.Longitude-dLng >= -180 && p.Longitude+dLng <= 180 {
			b.MinLongitude, b.MaxLongitude = p.Longitude-dLng, p.Longitude+dLng
		}
	}
	return b
}
