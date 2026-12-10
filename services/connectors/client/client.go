// Package client is the connectors service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
//
// It's the seam calendar sync gives an app with a schedule (Scheduling): put what's assigned to a member on their
// calendar (PutCalendarEntry), take it off (RemoveCalendarEntry), and ask when members are busy by their connected
// calendars (BusyTimes), to block their availability. The core knows no app's words: an entry is a title, a place and
// a time on a member's calendar, keyed by the app's own ID for it.
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The endpoints.
const (
	// CalendarEntriesPath puts an entry on a member's calendar, or changes it: CalendarEntry in; PutAnswer out, 200.
	// The same source and source ID is the same entry, so putting it again changes it, and putting it unchanged changes
	// nothing. It's written to each of the member's connected calendars in the background; reassigning it to another
	// member moves it. 422 for an entry that isn't one.
	CalendarEntriesPath = "/calendar-entries"
	// CalendarEntryRemovalsPath takes an entry off: EntryKey in; 204, also for one never put.
	CalendarEntryRemovalsPath = "/calendar-entry-removals"
	// BusyTimeQueriesPath answers when members are busy: BusyQuery in; []BusyTime out, 200.
	BusyTimeQueriesPath = "/busy-time-queries"
)

// CalendarEntry is an entry an app puts on a member's calendar.
type CalendarEntry struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Member    typeid.UserID      `json:"member_id"`
	// Source is the app's namespace (scheduling), and SourceID its own ID for what the entry is (a booking's).
	Source      string    `json:"source"`
	SourceID    string    `json:"source_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Location    string    `json:"location"`
	StartAt     time.Time `json:"start_at"`
	EndAt       time.Time `json:"end_at"`
}

// PutAnswer is the entry put: its ID and version.
type PutAnswer struct {
	ID      typeid.CalendarEntryID `json:"id"`
	Version int64                  `json:"version"`
}

// EntryKey names an entry by its source.
type EntryKey struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Source    string             `json:"source"`
	SourceID  string             `json:"source_id"`
}

// BusyQuery asks when members are busy within [StartAt, EndAt), at most 62 days.
type BusyQuery struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Members   []typeid.UserID    `json:"member_ids"`
	StartAt   time.Time          `json:"start_at"`
	EndAt     time.Time          `json:"end_at"`
}

// BusyTime is a time a member is busy by one of their connected calendars, half-open: [StartAt, EndAt).
type BusyTime struct {
	Member  typeid.UserID `json:"member_id"`
	StartAt time.Time     `json:"start_at"`
	EndAt   time.Time     `json:"end_at"`
	// Test marks one from a test connection: made up, so a booking page can say so.
	Test bool `json:"test"`
}

// Client calls the connectors service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// CONNECTORS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// PutCalendarEntry puts e on its member's calendar, or changes it.
func (c *Client) PutCalendarEntry(ctx context.Context, e CalendarEntry) (PutAnswer, error) {
	var out PutAnswer
	status, err := c.rpc.Post(ctx, CalendarEntriesPath, e, &out)
	switch {
	case err != nil:
		return out, err
	case status != http.StatusOK:
		return out, fmt.Errorf("connectors: putting a calendar entry: %d", status)
	}
	return out, nil
}

// RemoveCalendarEntry takes an entry off its member's calendar.
func (c *Client) RemoveCalendarEntry(ctx context.Context, k EntryKey) error {
	status, err := c.rpc.Post(ctx, CalendarEntryRemovalsPath, k, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("connectors: removing a calendar entry: %d", status)
	}
	return nil
}

// BusyTimes is when the members are busy by their connected calendars, earliest first.
func (c *Client) BusyTimes(ctx context.Context, q BusyQuery) ([]BusyTime, error) {
	var out []BusyTime
	status, err := c.rpc.Post(ctx, BusyTimeQueriesPath, q, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("connectors: asking when members are busy: %d", status)
	}
	return out, nil
}
