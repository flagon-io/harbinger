// Package offline is what every record an offline client keeps a copy of offers it, so a phone that works without a
// connection replays its writes later, through the same operations a browser calls, and nothing is lost or made twice:
//
//   - Creates take a client-made ID (a TypeID over a UUIDv7 the client generates) and are idempotent on it: the same ID
//     again answers the record it made, never a second. A create also takes an Idempotency-Key, as every write does.
//   - Each record carries a version, one more on every write. A write may send it as If-Match (IfMatch): a record
//     changed since is 412 Precondition Failed, so a queued write made against an older copy never silently overwrites
//     a newer one.
//   - Deletes are soft: the record keeps its row as a tombstone (deleted_at), so a client that was away learns it went.
//   - Each kind of record has a changes feed (Feed): every record written since the client's cursor, tombstones
//     included, in the order they committed, as a list whose Link always names where to ask next. Its order is the writing transaction's
//     ID (xid8), read only below the oldest transaction still running (pg_snapshot_xmin), so a write committed late
//     never lands behind a cursor a client already holds.
//   - What a person did in the field (a visit's start and completion, a regulated record) is appended, never edited,
//     and carries the client's time and place (Recorded) beside the server's.
//
// A table that's fed carries `version bigint`, `deleted_at timestamptz` and `changed_xact xid8 DEFAULT
// pg_current_xact_id()`, which each write sets again, with an index on (tenant_id, changed_xact, id).
package offline

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/httpapi"
)

// IfMatch is a write's precondition: embed it in the input of an operation that changes a versioned record.
type IfMatch struct {
	IfMatch string `header:"If-Match" doc:"The record's version the write was made against, as its version field has it (\"3\", quoted or not): if the record has changed since, the write is 412 and changes nothing. Leave it out to write whatever the version." example:"\"3\""`
}

// Version is the version If-Match names, and whether it names one. One that isn't a version is 400.
func (m IfMatch) Version() (int64, bool, error) {
	s := strings.TrimSpace(m.IfMatch)
	if s == "" || s == "*" {
		return 0, false, nil
	}
	s = strings.Trim(strings.TrimPrefix(s, "W/"), `"`)
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 1 {
		return 0, false, huma.Error400BadRequest("If-Match is a record's version, such as \"3\".")
	}
	return v, true, nil
}

// Check is 412 when If-Match names a version other than current.
func (m IfMatch) Check(current int64) error {
	want, ok, err := m.Version()
	if err != nil {
		return err
	}
	if ok && want != current {
		return Stale(current)
	}
	return nil
}

// Stale is the answer to a write made against an older version than current.
func Stale(current int64) error {
	return huma.NewError(http.StatusPreconditionFailed, "It has changed since: version "+strconv.FormatInt(current, 10)+
		" is current. Get it again, and make the change to that.")
}

// Recorded is when and where a person in the field did something, as their device recorded it, kept beside the
// server's time of arrival: the device's clock may be wrong, and it may have been offline for hours.
type Recorded struct {
	At       time.Time `json:"at" doc:"When it was done, by the device's clock, in UTC." example:"2026-12-10T15:42:10Z"`
	Point    *Point    `json:"point,omitempty" doc:"Where the device was when it was done, if it could tell."`
	Accuracy *float64  `json:"accuracy_meters,omitempty" minimum:"0" doc:"How far off point may be, in metres, as the device reported it." example:"12"`
}

// Point is a WGS 84 coordinate, GeoJSON's order written out: longitude, then latitude.
type Point struct {
	Longitude float64 `json:"longitude" minimum:"-180" maximum:"180" doc:"Degrees east of Greenwich, WGS 84." example:"-104.9903"`
	Latitude  float64 `json:"latitude" minimum:"-90" maximum:"90" doc:"Degrees north of the equator, WGS 84." example:"39.7392"`
}

// Cursor is where a client is in a changes feed: after the record ID written by transaction Xact. It's the feed's
// sort key, which httpapi.Page carries opaquely: read it with the page's After.
type Cursor struct {
	Xact uint64    `json:"x"`
	ID   uuid.UUID `json:"i"`
}

// Feed cuts rows, fetched with page.Fetch() after the cursor the page's After read (from), into a changes feed's
// answer: the records, oldest change first, and the Link naming where to ask next, which a feed always has, so an
// empty page means caught up and its Link is where to ask again later. Each row's place is given by at.
func Feed[R, T any](ctx context.Context, page httpapi.Page, from Cursor, rows []R, at func(R) Cursor,
	conv func(R) T) ([]T, string, error) {
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
	}
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		out = append(out, conv(r))
	}
	if len(rows) > 0 {
		from = at(rows[len(rows)-1])
	}
	link, err := httpapi.NextLink(ctx, page, from)
	return out, link, err
}

// ClientID is a create's optional client-made ID's UUID, or a new UUIDv7 when the client made none.
func ClientID(id uuid.UUID) uuid.UUID {
	if id == uuid.Nil() {
		return uuid.NewV7()
	}
	return id
}
