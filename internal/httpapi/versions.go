package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// A record's version is an integer from 1, bumped by each change in its transaction
// (docs/engineering/architecture.md#offline-ready-writes). It's in every response as the record's `version` and as its
// ETag, and a write may send it back in If-Match: if the record has changed since, the write is 412 and changes
// nothing.

// VersionTag is the ETag of a record at version v: the version, quoted.
func VersionTag(v int32) string { return `"` + strconv.Itoa(int(v)) + `"` }

// Precondition is a write's If-Match: embed it in the input of an operation that changes or deletes a record.
type Precondition struct {
	IfMatch string `header:"If-Match" maxLength:"64" doc:"The record's version as you last saw it, its ETag (\"3\"): the write is refused with 412 if the record has changed since. Leave it out to write whatever the version." example:"\"3\""`
}

// Expected is the version If-Match names, and whether it names one: none, or "*", is any version. One that isn't a
// version this API gave out is 412, as a version that's changed would be: it can't be the record's.
func (p Precondition) Expected() (int32, bool, error) {
	tag := strings.TrimSpace(p.IfMatch)
	if tag == "" || tag == "*" {
		return 0, false, nil
	}
	tag = strings.TrimPrefix(tag, "W/")
	tag = strings.TrimSuffix(strings.TrimPrefix(tag, `"`), `"`)
	v, err := strconv.ParseInt(tag, 10, 32)
	if err != nil || v < 1 {
		return 0, false, PreconditionFailed()
	}
	return int32(v), true, nil
}

// PreconditionFailed is the answer to a write whose If-Match names a version the record no longer has.
func PreconditionFailed() huma.StatusError {
	return NewError(http.StatusPreconditionFailed,
		"The record has changed since the version you sent in If-Match. Get it again, then retry your change.")
}

// Feed cuts rows, fetched with Page.Fetch in the feed's order, to the page, and returns the Link header naming where
// to ask next: after the page's last row, or, for an empty page (caught up), the same place again. Unlike a list's,
// a feed's Link is never empty: there's always a next time to ask.
func Feed[T any](ctx context.Context, p Page, rows []T, key func(T) any) ([]T, string, error) {
	if len(rows) > p.Limit {
		rows = rows[:p.Limit]
	}
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	q := info.query
	if q == nil {
		q = map[string][]string{}
	}
	if len(rows) > 0 {
		k, err := json.Marshal(key(rows[len(rows)-1]))
		if err != nil {
			return nil, "", err
		}
		c, err := json.Marshal(cursor{Key: k, Operation: info.operation, Filters: info.filters})
		if err != nil {
			return nil, "", err
		}
		q.Set("cursor", base64.RawURLEncoding.EncodeToString(c))
	}
	q.Set("limit", strconv.Itoa(p.Limit))
	return rows, "<" + info.publicURL + info.path + "?" + q.Encode() + `>; rel="next"`, nil
}
