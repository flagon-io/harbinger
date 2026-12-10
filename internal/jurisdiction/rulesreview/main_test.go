package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/flagon-io/harbinger/internal/jurisdiction"
)

const data = `{"family": "contact", "description": "Test.", "owner": "@syntaqx", "review_months": 3, "rules": [
	{"id": "us.window", "version": 1, "jurisdiction": "US", "everywhere": true, "effective_from": "2020-01-01",
	 "scope": {"channels": ["sms"], "purposes": ["marketing"]}, "kind": "window",
	 "value": {"start": "08:00", "end": "21:00"},
	 "source": {"citation": "47 CFR 64.1200(c)(1)", "title": "Hours", "url": "https://example.com",
	   "ecfr": {"title": 47, "part": "64", "section": "64.1200", "amended": "2026-11-25"}},
	 "checked": "2026-12-10"}]}`

// TestReview: a rule nearing its review, past it, and a watched source amended since its rules were checked each
// become an issue for the family's owner, keyed so the workflow keeps one open per thing.
func TestReview(t *testing.T) {
	t.Parallel()
	rules, err := jurisdiction.Load(fstest.MapFS{"contact.json": {Data: []byte(data)}})
	if err != nil {
		t.Fatal(err)
	}
	latest := "2026-11-25"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/title-47.json" || r.URL.Query().Get("section") != "64.1200" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"meta": {"latest_amendment_date": "` + latest + `"}}`))
	}))
	defer srv.Close()
	ecfrBase = srv.URL

	within := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if issues, err := review(t.Context(), rules, within, 30, true, srv.Client()); err != nil || len(issues) != 0 {
		t.Fatalf("within its review, its source unchanged: %v, %v", issues, err)
	}
	nearing := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)
	issues, err := review(t.Context(), rules, nearing, 30, false, srv.Client())
	if err != nil || len(issues) != 1 || issues[0].Past || issues[0].Owner != "@syntaqx" ||
		issues[0].Key != "review:us.window:1" {
		t.Fatalf("nearing its review: %+v, %v", issues, err)
	}
	past := time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)
	if issues, _ := review(t.Context(), rules, past, 30, false, srv.Client()); len(issues) != 1 || !issues[0].Past {
		t.Errorf("past its review: %+v", issues)
	}
	latest = "2027-01-15"
	issues, err = review(t.Context(), rules, within, 30, true, srv.Client())
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0].Title, "47 CFR 64.1200 was amended on 2027-01-15") ||
		!strings.Contains(issues[0].Body, "us.window") {
		t.Fatalf("amended: %+v, %v", issues, err)
	}
	// A source that can't be read is an error, never "unchanged".
	srv.Close()
	if _, err := review(t.Context(), rules, within, 30, true, srv.Client()); err == nil {
		t.Error("an unreachable source read as unchanged")
	}
}
