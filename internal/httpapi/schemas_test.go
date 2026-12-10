package httpapi

import (
	"reflect"
	"testing"
)

// A type's service is the one its package is in, or below; the platform's types have none.
func TestServiceOf(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		servicesPath + "customers.Customer":                                          "customers",
		servicesPath + "agreements.Customer":                                         "agreements",
		servicesPath + "customers/client.Customer":                                   "customers",
		servicesPath + "customers_test.Customer":                                     "customers",
		servicesPath + "customers.(*Service).Register.func1":                         "customers",
		"Page[" + servicesPath + "sales.Deal]":                                       "sales",
		servicesPath[:len(servicesPath)-len("services/")] + "internal/httpapi.Error": "",
		"github.com/danielgtaylor/huma/v2.ErrorDetail":                               "",
		"time.Time":  "",
		servicesPath: "",
	} {
		if got := serviceOf(in); got != want {
			t.Errorf("serviceOf(%q) = %q, want %q", in, got, want)
		}
	}
}

type page[T any] struct {
	Items []T `json:"items"`
}

// The platform's types keep their names alone, a generic one's spelled out as Huma would; one with no name described
// by the platform's code takes Huma's hint alone. Every name is a valid OpenAPI component key.
func TestSchemaNameOfThePlatform(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		t    reflect.Type
		hint string
		want string
	}{
		{reflect.TypeFor[Error](), "", "Error"},
		{reflect.TypeFor[*Error](), "", "Error"},
		{reflect.TypeFor[page[Error]](), "", "PageError"},
		{reflect.TypeFor[struct{ A int }](), "CreateThingInputBody", "CreateThingInputBody"},
	} {
		if got := SchemaName(tc.t, tc.hint); got != tc.want {
			t.Errorf("SchemaName(%s) = %q, want %q", tc.t, got, tc.want)
		}
	}
}

// The registry names its schemas by SchemaName, and refers to them under the document's components.
func TestNewRegistry(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	s := reg.Schema(reflect.TypeFor[page[Error]](), true, "")
	if s.Ref != SchemaPrefix+"PageError" || reg.SchemaFromRef(s.Ref) == nil || reg.Map()["Error"] == nil {
		t.Errorf("ref %q, schemas %v", s.Ref, reg.Map())
	}
}
