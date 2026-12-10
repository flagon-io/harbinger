package httpapi

import (
	"maps"

	"github.com/danielgtaylor/huma/v2"
)

// AppExtension names, in the OpenAPI document as on the operation, the app an operation is part of: one of
// Harbinger's own apps, by its slug (docs/engineering/marketplace.md#installed-is-on).
const AppExtension = "x-harbinger-app"

// App is the Extensions of an operation that's part of the app with this slug, merged with others (Tool's). The edge
// answers 404 for it in a workspace that doesn't have the app on (auth.Apps), as for a workspace the caller can't
// reach: installing the app is what switches its operations on. Only an operation under a workspace can be one.
func App(slug string, with ...map[string]any) map[string]any {
	out := map[string]any{AppExtension: slug}
	for _, w := range with {
		maps.Copy(out, w)
	}
	return out
}

// AppOf is the app op is part of (App), or "".
func AppOf(op *huma.Operation) string {
	slug, _ := op.Extensions[AppExtension].(string)
	return slug
}
