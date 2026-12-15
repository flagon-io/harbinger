package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ErrNoPrincipal is running a list for a request nobody's proved: there's no one to run it as.
var ErrNoPrincipal = errors.New("server: no principal to run the list as")

// listingKey marks a request ListAs dispatched: the edge takes it for an object's list alone. Unexported, and set only
// by ListAs: nothing from outside can put it there.
type listingKey struct{}

// ListAs runs object's list in workspace by QUERY, with body (a filter.Query, as JSON) and query (limit, cursor,
// count), through the API's router, edge included, as the person, token or app the request in ctx is from: what a
// saved view's records are (docs/engineering/filters.md#saved-views). The edge takes it for an object's list
// operation alone (httpapi.Object), and checks it as any request of the caller's: the list's scope and permission,
// their membership of the workspace, and the record level, so what comes back is exactly what they may see, and a
// list they can't run is its refusal. It isn't rate limited or metered again: the request that asked was.
//
// It answers the list's response whole, its status, headers (Link, Total-Count) and body, and an error only when
// there's no list for object (filter.ErrNoList) or no one to run it as (ErrNoPrincipal).
func (h *Handler) ListAs(ctx context.Context, object string, workspace uuid.UUID, query url.Values, body []byte) (
	mcp.Response, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return mcp.Response{}, ErrNoPrincipal
	}
	path, ok := h.listPath(object)
	if !ok {
		return mcp.Response{}, filter.ErrNoList
	}
	path = strings.Replace(path, "{"+httpapi.WorkspaceParam+"}", typeid.WorkspaceID(workspace).String(), 1)
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	r, err := http.NewRequestWithContext(context.WithValue(context.WithValue(ctx, dispatchedKey{}, p), listingKey{},
		true), httpapi.QueryMethod, path, bytes.NewReader(body))
	if err != nil {
		return mcp.Response{}, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	start := time.Now()
	rec := &capture{header: http.Header{}, status: http.StatusOK}
	h.mux.ServeHTTP(rec, r)
	h.logRequest(r, rec.status, start, "object", object)
	return mcp.Response{Status: rec.status, Header: rec.header, Body: rec.body.Bytes()}, nil
}

// listPath is the path of object's list operation, from the document: the GET an httpapi.Object names it on, or,
// when none names it, the list of many objects whose pattern takes its namespace (custom.*, filter.Listing's
// Objects), with object in its path's {objectId}.
func (h *Handler) listPath(object string) (string, bool) {
	pattern := fields.Namespace(object) + ".*"
	many := ""
	for path, item := range h.api.OpenAPI().Paths {
		if item.Get == nil {
			continue
		}
		switch httpapi.ObjectOf(item.Get) {
		case object:
			return path, true
		case pattern:
			many = path
		}
	}
	if many == "" || !fields.ValidObjectKey(object) {
		return "", false
	}
	return strings.Replace(many, "{objectId}", object, 1), true
}

// listsObject reports whether op is an object's list, its GET or its QUERY: the operations ListAs may reach.
func listsObject(api huma.API, op *huma.Operation) bool {
	if op.Method != http.MethodGet && op.Method != httpapi.QueryMethod {
		return false
	}
	item := api.OpenAPI().Paths[op.Path]
	return item != nil && item.Get != nil && httpapi.ObjectOf(item.Get) != ""
}
