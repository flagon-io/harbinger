package server

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/errortracking"
	"github.com/flagon-io/harbinger/internal/service"
)

// A request that panics is answered 500, in the API's error shape, with its Request-Id, rather than a dropped
// connection; one whose operation fails with a cause of ours is 500 too. Each is reported to error tracking with that
// same request ID, so the error there finds the request's log lines.
func TestPanicsAndFailuresAreReported(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var bodies []string
	posthog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"status":1}`))
	}))
	defer posthog.Close()
	vars := map[string]string{"POSTHOG_KEY": "phc_test", "POSTHOG_HOST": posthog.URL}
	tracker, err := errortracking.FromEnv(func(k string) string { return vars[k] }, config.EnvLocal, "v1", discard())
	if err != nil {
		t.Fatal(err)
	}
	h := New(discard(), testConfig, Edge{}, failingService{}).ReportTo(tracker)

	panicked := get(h, "/failures/panic", nil)
	var shape struct {
		Message string `json:"message"`
	}
	if panicked.Code != http.StatusInternalServerError || json.Unmarshal(panicked.Body.Bytes(), &shape) != nil ||
		shape.Message == "" || panicked.Header().Get(RequestIDHeader) == "" {
		t.Fatalf("GET /failures/panic: %d %v %s", panicked.Code, panicked.Header(), panicked.Body)
	}
	failed := get(h, "/failures", nil)
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "the database") {
		t.Fatalf("GET /failures: %d %s", failed.Code, failed.Body)
	}

	_ = tracker.Close()
	mu.Lock()
	sent := strings.Join(bodies, "\n")
	mu.Unlock()
	for _, want := range []string{
		`"request_id":"` + panicked.Header().Get(RequestIDHeader) + `"`, `"type":"panic"`, `"value":"boom"`,
		`"route":"GET /failures/panic"`,
		`"request_id":"` + failed.Header().Get(RequestIDHeader) + `"`, `"value":"the database is down"`,
		`"route":"/failures"`,
	} {
		if !strings.Contains(sent, want) {
			t.Errorf("PostHog was sent %s, want %s", sent, want)
		}
	}
}

// Without a tracker, a panic is still answered 500, and nothing is sent anywhere.
func TestPanicsAreAnsweredWithoutATracker(t *testing.T) {
	t.Parallel()
	rec := get(New(discard(), testConfig, Edge{}, failingService{}), "/failures/panic", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("GET /failures/panic: %d", rec.Code)
	}
}

// A handler's deliberate abort still reaches net/http, which drops the connection as it's meant to.
func TestAbortIsNotRecovered(t *testing.T) {
	t.Parallel()
	defer func() {
		if v := recover(); v != http.ErrAbortHandler { //nolint:errorlint // by identity, as net/http matches it
			t.Errorf("recovered %v, want http.ErrAbortHandler to go on", v)
		}
	}()
	get(New(discard(), testConfig, Edge{}, failingService{}), "/failures/abort", nil)
}

type failingService struct{}

func (failingService) Name() string      { return "failures" }
func (failingService) Migrations() fs.FS { return nil }
func (failingService) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-failures", Method: http.MethodGet, Path: "/failures", Summary: "Fail",
		Description: "For a test.",
	}, func(context.Context, *struct{}) (*struct{}, error) {
		return nil, errors.New("the database is down") // an unexpected failure, as a service returns one
	})
}
func (failingService) Routes(mux service.Mux) {
	mux.HandleFunc("GET /failures/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	mux.HandleFunc("GET /failures/abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
}
