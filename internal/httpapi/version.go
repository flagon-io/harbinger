package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// VersionHeader is the request header a caller pins the API's version with, and the response header saying which
// version served it.
const VersionHeader = "Api-Version"

// Versions are the API's supported versions, oldest first, each named by the date it was released (YYYY-MM-DD). A
// breaking change ships only in a new version; additions (an operation, an optional field, a response field) ship in
// every one. A request without Api-Version is served by the oldest, so a caller built before a newer one existed
// never breaks on the day it ships: the oldest changes only when one is retired, announced in advance.
var Versions = []string{"2026-12-08"}

type versionKey struct{}

// VersionFrom returns the version serving the request: what an operation reads to answer as that version did.
func VersionFrom(ctx context.Context) string {
	if v, ok := ctx.Value(versionKey{}).(string); ok {
		return v
	}
	return Versions[0]
}

// versioned settles the version a request is served by: the one it names in Api-Version, or the oldest when it names
// none. It's echoed on the response, with Vary: Api-Version, so no cache hands one version's answer to a request for
// another. A version the API doesn't have (unknown, or retired) is 400, listing those it does.
func versioned(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		ctx.AppendHeader("Vary", VersionHeader)
		v := strings.TrimSpace(ctx.Header(VersionHeader))
		if v == "" {
			v = Versions[0]
		}
		if !slices.Contains(Versions, v) {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "Api-Version names a version this API doesn't have. "+
				"It has "+strings.Join(Versions, ", ")+": send one of them, or none for the oldest.")
			return
		}
		ctx.SetHeader(VersionHeader, v)
		next(huma.WithContext(ctx, context.WithValue(ctx.Context(), versionKey{}, v)))
	}
}

// documentVersion adds Api-Version to every operation in the document, as the header it takes.
func documentVersion(_ *huma.OpenAPI, op *huma.Operation) {
	versions := make([]any, len(Versions))
	for i, v := range Versions {
		versions[i] = v
	}
	op.Parameters = append(op.Parameters, &huma.Param{
		Name: VersionHeader, In: "header",
		Description: "The API version to answer as, by its date. Without one, the oldest supported version answers; " +
			"an unknown or retired one is 400. The response's Api-Version says which answered.",
		Schema:  &huma.Schema{Type: huma.TypeString, Format: "date", Enum: versions, Default: Versions[0]},
		Example: Versions[len(Versions)-1],
	})
}
