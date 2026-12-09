package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A GET's 200 carries a strong ETag over its body, and a request naming it in If-None-Match gets 304 with no body;
// errors and other methods carry none.
func TestETag(t *testing.T) {
	t.Parallel()
	h := testAPI("https://api.example.test")
	get := func(path, ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	first := get("/", "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) ||
		first.Body.Len() == 0 {
		t.Fatalf("GET /: %d, ETag %q", first.Code, etag)
	}
	if again := get("/", ""); again.Header().Get("ETag") != etag {
		t.Errorf("the same body, ETag %q then %q", etag, again.Header().Get("ETag"))
	}
	for _, inm := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		rec := get("/", inm)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag ||
			rec.Header().Get("Content-Type") != "" || rec.Header().Get(VersionHeader) == "" {
			t.Errorf("If-None-Match %s: %d %v %q, want 304 with the ETag and no body", inm, rec.Code, rec.Header(),
				rec.Body)
		}
	}
	if rec := get("/", `"other"`); rec.Code != http.StatusOK || rec.Body.String() != first.Body.String() {
		t.Errorf("If-None-Match another: %d, want 200 with the body", rec.Code)
	}
	if rec := get("/widgets/w1", ""); rec.Code != http.StatusNotFound || rec.Header().Get("ETag") != "" ||
		!strings.Contains(rec.Body.String(), "There's no such widget.") {
		t.Errorf("an error: %d %v %s, want it as it was, without an ETag", rec.Code, rec.Header(), rec.Body)
	}
	if rec, _ := send(h, http.MethodPost, "/widgets", `{"name":"x","parts":[]}`); rec.Header().Get("ETag") != "" {
		t.Errorf("a POST: ETag %q, want none", rec.Header().Get("ETag"))
	}
}
