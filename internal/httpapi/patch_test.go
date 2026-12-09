package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

// A merge patch tells a field left out from one sent as null and one sent with a value, takes the field's tags for
// its value, and reads application/merge-patch+json as it reads JSON.
func TestPatch(t *testing.T) {
	t.Parallel()
	type input struct {
		Body struct {
			Name Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"5" doc:"A name." example:"Ada"`
		} `contentType:"application/merge-patch+json"`
	}
	var got Patch[string]
	mux := http.NewServeMux()
	api := New(mux, "", testSites)
	huma.Register(api, op("update-widget", http.MethodPatch, "/widgets"),
		func(_ context.Context, in *input) (*struct{}, error) { got = in.Body.Name; return nil, nil })
	s := api.OpenAPI().Paths["/widgets"].Patch.RequestBody.Content[MergePatch].Schema
	if s.Ref != "" {
		s = api.OpenAPI().Components.Schemas.SchemaFromRef(s.Ref)
	}
	if name := s.Properties["name"]; name == nil || !name.Nullable || name.MaxLength == nil || *name.MaxLength != 5 ||
		len(s.Required) != 0 {
		t.Fatalf("the body's schema: %+v", s)
	}
	for body, want := range map[string]Patch[string]{
		`{}`:                  {},
		`{"name":null}`:       {Sent: true, Null: true},
		`{"name":"Ada"}`:      {Sent: true, Value: "Ada"},
		`{"name":"long one"}`: {}, // 422: the value's tags hold
	} {
		for _, ct := range []string{MergePatch, "application/json"} {
			got = Patch[string]{}
			req := httptest.NewRequest(http.MethodPatch, "/widgets", strings.NewReader(body))
			req.Header.Set("Content-Type", ct)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			wantStatus := http.StatusNoContent
			if strings.Contains(body, "long") {
				wantStatus = http.StatusUnprocessableEntity
			}
			if rec.Code != wantStatus || got != want {
				t.Errorf("%s as %s: %d %+v, want %d %+v", body, ct, rec.Code, got, wantStatus, want)
			}
		}
	}
}
