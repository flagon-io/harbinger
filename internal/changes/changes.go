// Package changes is what a service's records need to be worked on offline (docs/engineering/architecture.md#offline-ready-writes),
// in one place, so every object offers it the same way:
//
//   - A changes feed per object: every write takes the next number in its object's counter (Take), kept on the row
//     as change_seq, and a feed lists the rows changed after a cursor in that order, records and tombstones alike.
//     The counter's row stays locked until the write commits, so its numbers are dense and in commit
//     order: a reader past one never misses a change committed later with a lower number, which a timestamp or a
//     sequence's value would let happen. When the event spine's logs land, a feed reads them instead; the cursor
//     is opaque, so callers don't change.
//   - Versions and If-Match: every record carries a version, bumped by each write, and a write may send If-Match
//     with the version it saw (Precondition); one that moved since is 412.
//   - Two clocks: a write may carry Harbinger-Recorded-At, when the person did it by their device's clock (Clock),
//     kept beside the server's time, never instead of it.
//   - IDs made by the caller and soft deletes are each service's own columns and queries, by the same rules: a
//     create takes an optional id of its type, and the same create sent again answers with what it made; a delete
//     sets deleted_at, leaving a tombstone the feed reports.
package changes

import (
	"context"
	"embed"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations is the counters' table in schema, a service's (service.Components): applied before the service's own
// migrations, recorded apart from them.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "changes"}
}

// Take takes the next number in object's counter, in schema, in the tenant's transaction tx, holding the counter's
// row until tx ends: what the write stores as its row's change_seq.
func Take(ctx context.Context, tx pgx.Tx, schema, object string) (int64, error) {
	var seq int64
	err := tx.QueryRow(ctx, `INSERT INTO `+pgx.Identifier{schema, "change_heads"}.Sanitize()+` AS h (object)
		VALUES ($1)
		ON CONFLICT ON CONSTRAINT change_heads_pkey DO UPDATE SET seq = h.seq + 1
		RETURNING seq`, object).Scan(&seq)
	return seq, err
}

// Precondition is the If-Match header a write takes: the version of the record the caller last saw.
type Precondition struct {
	IfMatch string `header:"If-Match" doc:"The version of the record you last saw, quoted (\"3\"): the write is refused with 412 if it has changed since, so nobody's change is lost unseen. Leave it out to write whatever the version." example:"\"3\""`
}

// Check refuses the write when If-Match names a version other than current. With no If-Match, or *, any version
// does.
func (p Precondition) Check(current int64) error {
	tag := strings.TrimSpace(p.IfMatch)
	if tag == "" || tag == "*" {
		return nil
	}
	for t := range strings.SplitSeq(tag, ",") {
		t = strings.Trim(strings.TrimPrefix(strings.TrimSpace(t), "W/"), `"`)
		if n, err := strconv.ParseInt(t, 10, 64); err == nil && n == current {
			return nil
		}
	}
	return ErrPrecondition
}

// ErrPrecondition is the answer to a write whose If-Match names a version that's no longer current.
var ErrPrecondition = huma.NewError(412, "The record has changed since the version you sent in If-Match. Get it again, "+
	"and send your change against what's there now.")

// Clock is the Harbinger-Recorded-At header a write takes: when the person did it, by their device's clock.
type Clock struct {
	RecordedAt string `header:"Harbinger-Recorded-At" doc:"When the person did this, by their device's clock, in RFC 3339: kept beside the time it arrived, never instead of it. For work recorded offline and sent later." example:"2026-12-10T21:02:11Z"`
}

// At is the time the header gives, in UTC, or nil without one. A malformed one is 422.
func (c Clock) At() (*time.Time, error) {
	if c.RecordedAt == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, c.RecordedAt)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "header.Harbinger-Recorded-At", Message: "must be a time in RFC 3339: 2026-12-10T21:02:11Z"})
	}
	t = t.UTC()
	return &t, nil
}

// FeedKey is where a feed's next page starts: after this change.
type FeedKey struct {
	Seq int64 `json:"s"`
}
