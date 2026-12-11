// Package client is the scheduling service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Every call
// acts in the workspace of the request it's made for, which the call's service token carries, and every one is
// idempotent: a booking made with its ID, a move to absolute times, a cancellation.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The internal endpoints.
const (
	// BookingsPath makes a booking: Book in; 200 with Booking.
	BookingsPath = "/bookings"
	// BookingMovesPath moves one: Move in; 200 with Booking.
	BookingMovesPath = "/booking-moves"
	// BookingCancellationsPath cancels one: Cancellation in; 204, cancelled or never there alike.
	BookingCancellationsPath = "/booking-cancellations"
	// BookingLookupsPath answers bookings by ID: Lookup in; 200 with Bookings, cancelled ones left out.
	BookingLookupsPath = "/booking-lookups"
	// ResourceLookupsPath answers resources by ID: Lookup in; 200 with Resources, deleted ones left out.
	ResourceLookupsPath = "/resource-lookups"
	// RosterPath answers who can work a day: RosterQuery in; 200 with Roster.
	RosterPath = "/rosters"
	// SubjectBookingsPath answers one object's bookings starting in a span: SubjectBookingsQuery in; 200 with
	// Bookings, or 422 past MaxSubjectBookings.
	SubjectBookingsPath = "/subject-bookings"
)

// MaxLookup is the most IDs one lookup names.
const MaxLookup = 200

// MaxSubjectBookings is the most bookings one SubjectBookingsQuery answers: a span with more is ErrTooMany.
const MaxSubjectBookings = 2000

// ErrTooMany is a span with more than MaxSubjectBookings bookings.
var ErrTooMany = errors.New("scheduling: too many bookings in the span")

// RosterQuery asks for the active resources named, or those of the members named (at most MaxLookup of each), and
// each one's day: Day is the date (2006-01-02) its licenses are checked on, and [From, Until) the span its calendar is
// opened over.
type RosterQuery struct {
	ResourceIDs []typeid.ResourceID `json:"resource_ids"`
	UserIDs     []typeid.UserID     `json:"user_ids"`
	Day         string              `json:"day"`
	From        time.Time           `json:"from"`
	Until       time.Time           `json:"until"`
}

// Roster is the resources found, by name: inactive and deleted ones, and another workspace's, are absent.
type Roster struct {
	Resources []RosterResource `json:"resources"`
}

// RosterResource is a resource as a day's planning sees it.
type RosterResource struct {
	ID     typeid.ResourceID `json:"id"`
	Name   string            `json:"name"`
	UserID *typeid.UserID    `json:"user_id"`
	// Skills are what it can do that day: its skills, and those of its licenses valid on the day.
	Skills []string `json:"skills"`
	// Home is where its day starts and ends, or nil for wherever its planner says.
	Home *Point `json:"home"`
	// Open is its calendar's open intervals in the span, in order: none is a day off.
	Open []Interval `json:"open"`
}

// Point is a place on the map, in WGS 84 degrees.
type Point struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// Interval is a half-open span of instants.
type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// SubjectBookingsQuery asks for the live bookings for one object's records (Subject.Object) starting in [From, Until).
type SubjectBookingsQuery struct {
	Object string    `json:"object"`
	From   time.Time `json:"from"`
	Until  time.Time `json:"until"`
}

// Errors a call answers.
var (
	// ErrBooked is a booking or a move that would overlap another of the resource's.
	ErrBooked = errors.New("scheduling: the resource is already booked for some of that time")
	// ErrInvalid is a booking or a move the service refused: a resource that isn't the workspace's or can't be
	// booked, times that don't read, or an ID that's another's.
	ErrInvalid = errors.New("scheduling: refused")
	// ErrNotFound is a move of a booking that isn't there.
	ErrNotFound = errors.New("scheduling: no such booking")
)

// Subject is what a booking is for: an object's key and the record's TypeID.
type Subject struct {
	Object string `json:"object"`
	ID     string `json:"id"`
}

// Book is a booking to make, with the ID the caller made for it, so making it again is safe.
type Book struct {
	ID         typeid.BookingID  `json:"id"`
	ResourceID typeid.ResourceID `json:"resource_id"`
	StartAt    localtime.Time    `json:"start_at"`
	Duration   int64             `json:"duration"`
	Title      string            `json:"title"`
	Subject    *Subject          `json:"subject"`
}

// Move moves a booking: to another resource, another start (keeping its length unless Duration says), or both.
type Move struct {
	ID         typeid.BookingID   `json:"id"`
	ResourceID *typeid.ResourceID `json:"resource_id"`
	StartAt    *localtime.Time    `json:"start_at"`
	Duration   *int64             `json:"duration"`
}

// Cancellation names the booking to cancel.
type Cancellation struct {
	ID typeid.BookingID `json:"id"`
}

// Lookup names the records wanted: at most MaxLookup.
type Lookup struct {
	IDs []string `json:"ids"`
}

// Booking is what another service reads of a booking.
type Booking struct {
	ID         typeid.BookingID  `json:"id"`
	ResourceID typeid.ResourceID `json:"resource_id"`
	StartAt    localtime.Time    `json:"start_at"`
	EndAt      localtime.Time    `json:"end_at"`
	Start      time.Time         `json:"start"`
	End        time.Time         `json:"end"`
	Title      string            `json:"title"`
	// Subject is what it's for, or nil.
	Subject *Subject `json:"subject"`
	Version int32    `json:"version"`
}

// Bookings is the bookings found.
type Bookings struct {
	Bookings []Booking `json:"bookings"`
}

// Resource is what another service reads of a resource.
type Resource struct {
	ID     typeid.ResourceID `json:"id"`
	Name   string            `json:"name"`
	UserID *typeid.UserID    `json:"user_id"`
	Zone   string            `json:"zone"`
	Active bool              `json:"active"`
}

// Resources is the resources found.
type Resources struct {
	Resources []Resource `json:"resources"`
}

// Client calls the scheduling service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// SCHEDULING_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Book makes the booking, or answers the one made with its ID before.
func (c *Client) Book(ctx context.Context, b Book) (Booking, error) {
	var out Booking
	err := c.call(ctx, BookingsPath, b, &out)
	return out, err
}

// Move moves a booking.
func (c *Client) Move(ctx context.Context, m Move) (Booking, error) {
	var out Booking
	err := c.call(ctx, BookingMovesPath, m, &out)
	return out, err
}

// Cancel cancels a booking: one already cancelled, or never there, is no error.
func (c *Client) Cancel(ctx context.Context, id typeid.BookingID) error {
	return c.call(ctx, BookingCancellationsPath, Cancellation{ID: id}, nil)
}

// Bookings answers the bookings with these IDs, by ID: cancelled ones, and another workspace's, are absent.
func (c *Client) Bookings(ctx context.Context, ids []typeid.BookingID) (map[typeid.BookingID]Booking, error) {
	out := make(map[typeid.BookingID]Booking, len(ids))
	for chunk := range chunks(ids) {
		var answer Bookings
		if err := c.call(ctx, BookingLookupsPath, Lookup{IDs: chunk}, &answer); err != nil {
			return nil, err
		}
		for _, b := range answer.Bookings {
			out[b.ID] = b
		}
	}
	return out, nil
}

// Resources answers the resources with these IDs, by ID: deleted ones, and another workspace's, are absent.
func (c *Client) Resources(ctx context.Context, ids []typeid.ResourceID) (map[typeid.ResourceID]Resource, error) {
	out := make(map[typeid.ResourceID]Resource, len(ids))
	for chunk := range chunks(ids) {
		var answer Resources
		if err := c.call(ctx, ResourceLookupsPath, Lookup{IDs: chunk}, &answer); err != nil {
			return nil, err
		}
		for _, r := range answer.Resources {
			out[r.ID] = r
		}
	}
	return out, nil
}

// Roster answers the active resources among resources, and those of the members among users, each with its day: its
// skills on q.Day, its home, and its calendar's open intervals in [q.From, q.Until).
func (c *Client) Roster(ctx context.Context, q RosterQuery) ([]RosterResource, error) {
	if len(q.ResourceIDs) > MaxLookup || len(q.UserIDs) > MaxLookup {
		return nil, fmt.Errorf("scheduling: a roster names at most %d resources and %d members", MaxLookup, MaxLookup)
	}
	var out Roster
	if err := c.call(ctx, RosterPath, q, &out); err != nil {
		return nil, err
	}
	return out.Resources, nil
}

// SubjectBookings answers the live bookings for object's records starting in [from, until), by start: ErrTooMany past
// MaxSubjectBookings.
func (c *Client) SubjectBookings(ctx context.Context, object string, from, until time.Time) ([]Booking, error) {
	var out Bookings
	err := c.call(ctx, SubjectBookingsPath, SubjectBookingsQuery{Object: object, From: from, Until: until}, &out)
	if errors.Is(err, ErrInvalid) {
		return nil, ErrTooMany
	}
	return out.Bookings, err
}

func chunks[T fmt.Stringer](ids []T) func(func([]string) bool) {
	return func(yield func([]string) bool) {
		for i := 0; i < len(ids); i += MaxLookup {
			part := ids[i:min(i+MaxLookup, len(ids))]
			s := make([]string, 0, len(part))
			for _, id := range part {
				s = append(s, id.String())
			}
			if !yield(s) {
				return
			}
		}
	}
}

func (c *Client) call(ctx context.Context, path string, in, out any) error {
	status, err := c.rpc.Post(ctx, path, in, out)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusConflict:
		return ErrBooked
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusUnprocessableEntity:
		return ErrInvalid
	default:
		return fmt.Errorf("scheduling %s: %d", path, status)
	}
}
