package httpapi

import (
	"reflect"
	"runtime"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// SchemaPrefix is where the OpenAPI document keeps its schemas, which a $ref names.
const SchemaPrefix = "#/components/schemas/"

// NewRegistry is a registry of schemas named by SchemaName: the API's, and any other made from the services' types
// (the assistant's tools'), so a type has one name wherever it's described.
func NewRegistry() huma.Registry {
	return huma.NewMapRegistry(SchemaPrefix, SchemaName)
}

// SchemaName names the schema of a Go type in the OpenAPI document. A service's type is named for its service, then
// itself, as Huma would name it: customers' Customer is customers.Customer, and another service's Customer can't take
// its name. The platform's own types (under internal/), shared by every service, keep their name alone: Error.
//
// A type's service is the one its package is in (services/<name>/, or a package below it). A generic type of the
// platform's over a service's type (Page[customers.Customer]) is that service's. A type with no name (an operation's
// anonymous Body struct) is named from Huma's hint (CreateCustomerInputBody) and belongs to the service whose code is
// describing it: the one registering the operation. Every name matches OpenAPI's ^[a-zA-Z0-9._-]+$.
func SchemaName(t reflect.Type, hint string) string {
	name := huma.DefaultSchemaNamer(t, hint)
	if owner := schemaOwner(t); owner != "" {
		return owner + "." + name
	}
	return name
}

// schemaOwner is the service a type belongs to, or "" for the platform's.
func schemaOwner(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Name() == "" {
		return describingService()
	}
	if owner := serviceOf(t.PkgPath() + "."); owner != "" {
		return owner
	}
	// A generic type's name spells out its type arguments' packages: Page[github.com/…/services/customers.Customer].
	return serviceOf(t.Name())
}

// servicesPath is the import path every service's package starts with: github.com/flagon-io/harbinger/services/.
var servicesPath = strings.TrimSuffix(reflect.TypeFor[Error]().PkgPath(), "internal/httpapi") + "services/"

// serviceOf is the service named in s, an import path followed by "." and a name (a type's, or a function's), or ""
// when it names none. A service's external test package (customers_test) is the service's.
func serviceOf(s string) string {
	_, rest, ok := strings.Cut(s, servicesPath)
	if !ok {
		return ""
	}
	end := strings.IndexAny(rest, "./")
	if end <= 0 {
		return ""
	}
	return strings.TrimSuffix(rest[:end], "_test")
}

// describingService is the service whose code is describing a type now, from the calls under way: the nearest
// function of a service's package, or "" when the platform's code is (its own operations, the root's).
func describingService() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for {
		frame, more := frames.Next()
		if owner := serviceOf(frame.Function); owner != "" {
			return owner
		}
		if !more {
			return ""
		}
	}
}
