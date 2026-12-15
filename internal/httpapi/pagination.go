package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
)

// A list is paginated by cursor: a page holds Limit items, and when there are more, the response's Link header names
// the next page's URL (rel="next"), which a client follows as it is, never building one itself. The body is the bare
// array. The last page has no next link, which is how a client knows it's done.
//
// A cursor is opaque: base64url over JSON holding the last item's sort key, the operation it came from and the
// request's other query parameters, so one handed to another list, or with other filters, is refused (422) rather than
// quietly returning the wrong rows. A cursor marks where the reader is, not how many to skip, so rows added or removed
// elsewhere never shift a page, and every page is as fast as the first.
const (
	// DefaultLimit is a page's size when the request doesn't say.
	DefaultLimit = 25
	// MaxLimit is the largest page a request may ask for. Past it is 422, never a silent clamp: a client that asked
	// for 500 and got 100 would believe it had everything.
	MaxLimit = 100
)

// Page is the query parameters of a list operation: embed it in the operation's input, and give its output a
// `header:"Link"` field for Paginate's link.
type Page struct {
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"25" doc:"How many items to return: 1 to 100, 25 when not given." example:"25"`
	Cursor string `query:"cursor" maxLength:"2048" doc:"Where to start: the cursor in the previous page's Link header (rel=\"next\"). Opaque: follow the link as it is." example:"eyJrIjoiMDE5YjBhNGUtOGYzYy03ZDJhLTliMWUtNGM1ZDZlN2Y4YTliIn0"`
}

// cursor is what a cursor holds: the last item's sort key, the operation, and the request's other query parameters.
type cursor struct {
	Key       jsontext.Value `json:"k"`
	Operation string         `json:"o"`
	Filters   string         `json:"f,omitempty"`
}

// After reads the page's cursor into key, the sort key of the item the page starts after, and reports whether there
// was one: false is the first page. A cursor that isn't one this list gave out, for these filters, is 422.
func (p Page) After(ctx context.Context, key any) (bool, error) {
	if p.Cursor == "" {
		return false, nil
	}
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	raw, err := base64.RawURLEncoding.DecodeString(p.Cursor)
	var c cursor
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err == nil && (c.Operation != info.operation || c.Filters != info.filters || len(c.Key) == 0) {
		err = errBadCursor
	}
	if err == nil {
		err = json.Unmarshal(c.Key, key)
	}
	if err != nil {
		return false, badCursor()
	}
	return true, nil
}

var errBadCursor = errors.New("a cursor for another list")

func badCursor() error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{Location: "query.cursor",
		Message: "isn't one this list gave out: follow the Link header of the page before"})
}

// Fetch is how many rows a list's query fetches for the page: one more than its limit, so the page knows whether
// there's another after it.
func (p Page) Fetch() int32 { return int32(p.Limit) + 1 } //nolint:gosec // Limit is at most MaxLimit

// Paginate cuts rows, fetched with Page.Fetch, to the page, and returns the Link header naming the next page, or ""
// on the last. key is the sort key of a row, which the next page's After reads back.
func Paginate[T any](ctx context.Context, p Page, rows []T, key func(T) any) ([]T, string, error) {
	if len(rows) <= p.Limit {
		return rows, "", nil
	}
	rows = rows[:p.Limit]
	link, err := NextLink(ctx, p, key(rows[len(rows)-1]))
	if err != nil {
		return nil, "", err
	}
	return rows, link, nil
}

// NextLink is the Link header naming the page after the item whose sort key is key. A list's last page has none
// (Paginate); a changes feed's always has one, which is where to ask next, whether or not anything came back.
func NextLink(ctx context.Context, p Page, key any) (string, error) {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	k, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	c, err := json.Marshal(cursor{Key: k, Operation: info.operation, Filters: info.filters})
	if err != nil {
		return "", err
	}
	q := url.Values{}
	maps.Copy(q, info.query)
	q.Set("cursor", base64.RawURLEncoding.EncodeToString(c))
	q.Set("limit", strconv.Itoa(p.Limit))
	return "<" + info.publicURL + info.path + "?" + q.Encode() + `>; rel="next"`, nil
}

// CursorLink is the Link header naming a changes feed's next page: the request again, from cursor, a feed's own cursor
// rather than Paginate's, since a feed's reader keeps it to ask again later.
func CursorLink(ctx context.Context, cursor string) string {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	q := url.Values{}
	for k, v := range info.query {
		q[k] = slices.Clone(v)
	}
	q.Set("cursor", cursor)
	return "<" + info.publicURL + info.path + "?" + q.Encode() + `>; rel="next"`
}

// PageLink is the Link header naming a list's next page at path, the request's own when "", with query: what a list
// that keeps its own cursor (internal/filter's) gives, as Paginate gives its own.
func PageLink(ctx context.Context, path string, query url.Values) string {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	if path == "" {
		path = info.path
	}
	return "<" + info.publicURL + path + "?" + query.Encode() + `>; rel="next"`
}

// RequestPath is the request's path, as it was sent.
func RequestPath(ctx context.Context) string {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	return info.path
}

// RequestQuery is the request's query parameters, as they were sent: a copy.
func RequestQuery(ctx context.Context) url.Values {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	q := url.Values{}
	for k, v := range info.query {
		q[k] = slices.Clone(v)
	}
	return q
}

type requestKey struct{}

// requestInfo is what Paginate needs of the request: where it was sent, by which operation, with which query.
type requestInfo struct {
	publicURL, path, operation, filters string
	query                               url.Values
}

// withRequest puts the request's address and operation in its context, for Paginate.
func withRequest(publicURL string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		u := ctx.URL()
		query := u.Query()
		filters := url.Values{}
		for name, values := range query {
			if name != "cursor" && name != "limit" {
				filters[name] = values
			}
		}
		info := requestInfo{publicURL: publicURL, path: u.Path, operation: ctx.Operation().OperationID,
			filters: filters.Encode(), query: query}
		next(huma.WithContext(ctx, context.WithValue(ctx.Context(), requestKey{}, info)))
	}
}
