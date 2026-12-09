package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A request is served by the version it names, or by the oldest when it names none; the response says which, and
// varies by it. A version the API doesn't have is 400, listing those it does, never echoing what was sent.
func TestAPIVersion(t *testing.T) {
	t.Parallel()
	h := testAPI("")
	oldest, newest := Versions[0], Versions[len(Versions)-1]
	for sent, want := range map[string]struct {
		status  int
		version string
	}{
		"":           {http.StatusNotFound, oldest}, // get-widget's own answer: the version served it
		newest:       {http.StatusNotFound, newest},
		"2020-01-01": {http.StatusBadRequest, ""},
		"latest":     {http.StatusBadRequest, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/widgets/w1", nil)
		if sent != "" {
			req.Header.Set(VersionHeader, sent)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want.status || rec.Header().Get(VersionHeader) != want.version ||
			!strings.Contains(rec.Header().Get("Vary"), VersionHeader) {
			t.Errorf("Api-Version %q: %d, Api-Version %q, Vary %q; want %d, %q, varying by it", sent, rec.Code,
				rec.Header().Get(VersionHeader), rec.Header().Get("Vary"), want.status, want.version)
		}
		if want.status == http.StatusBadRequest {
			if body := rec.Body.String(); !strings.Contains(body, newest) || (strings.Contains(body, sent)) {
				t.Errorf("Api-Version %q: %s, want the supported versions listed and nothing echoed", sent, body)
			}
		}
	}
}

// Every operation documents the header, with the versions it may name and the default.
func TestAPIVersionIsDocumented(t *testing.T) {
	t.Parallel()
	api := New(http.NewServeMux(), "", testSites)
	for _, item := range api.OpenAPI().Paths {
		op := item.Get
		var found bool
		for _, p := range op.Parameters {
			if p.Name == VersionHeader && p.In == "header" && p.Schema.Default == Versions[0] {
				found = true
			}
		}
		if !found {
			t.Errorf("%s doesn't document %s", op.OperationID, VersionHeader)
		}
	}
}
