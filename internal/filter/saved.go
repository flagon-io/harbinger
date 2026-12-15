package filter

import (
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/httpapi"
)

// ErrNoList is running an object's list as the caller (a saved view's records) when no operation lists that object:
// none registered through List for it.
var ErrNoList = errors.New("filter: no operation lists that object")

// CheckQuery checks a query kept to be run later, a saved view's (docs/engineering/filters.md#saved-views), as the
// list it will run through checks it: its filter parsed and checked against the object's definition and the caller's
// access, its time_zone (UTC when "") and as_of, and its sort's fields, each one a list may sort by. So a query that
// can't run is refused when it's saved, 422 with each problem where at says it is in the request (at("filter/and/2"),
// at("sort")), rather than when someone opens it. The definition is taken with created_at and updated_at, which every
// record has (System), unless it has fields of its own by those keys.
//
// It's checked again each time it runs, by the list, against the definition and access then.
func CheckQuery(d Definition, a access.Access, q Query, at func(path string) string) error {
	def := d.Object
	for _, f := range System {
		if _, ok := def.Field(f.Key); !ok {
			def.Fields = append(slices.Clone(def.Fields), f)
		}
	}
	raw := q.Filter.Raw
	if len(raw) == 0 || raw.Kind() == 'n' {
		raw = jsontext.Value(`{"and":[]}`)
	}
	n, err := Parse(raw)
	if err != nil {
		return invalid(err, func(path string) string { return filterAt(path, at) })
	}
	zone := q.TimeZone
	if zone == "" {
		zone = "UTC"
	}
	if _, err := Check(n, def, a, Context{TimeZone: zone, AsOf: q.AsOf, Prefix: d.Prefix}); err != nil {
		return invalid(err, func(path string) string { return filterAt(path, at) })
	}
	sort := q.Sort
	if sort == "" {
		sort = DefaultSort
	}
	if _, _, err := sorts(def, a, sort); err != nil {
		return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
			&huma.ErrorDetail{Location: at("sort"), Message: err.Error()})
	}
	return nil
}

// filterAt is where a problem Parse or Check found is: time_zone's and as_of's beside the filter, a condition's under it.
func filterAt(path string, at func(string) string) string {
	switch path {
	case "time_zone", "as_of":
		return at(path)
	case "":
		return at("filter")
	}
	return at("filter/" + path)
}
