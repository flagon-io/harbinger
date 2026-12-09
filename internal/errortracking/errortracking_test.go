package errortracking

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// Outside local and test, POSTHOG_KEY is required, and may say off; a key needs a host there. Locally, unset is
// off; in test, it's off whatever's set. Errors name the setting, never its value.
func TestFromEnvFailsClosed(t *testing.T) {
	t.Parallel()
	const key = "phc_secretlooking"
	off := []struct {
		env  config.Env
		vars map[string]string
	}{
		{config.EnvLocal, nil},
		{config.EnvLocal, map[string]string{"POSTHOG_KEY": "off"}},
		{config.EnvTest, map[string]string{"POSTHOG_KEY": key, "POSTHOG_HOST": DefaultHost}},
		{config.EnvStaging, map[string]string{"POSTHOG_KEY": "off"}},
		{config.EnvProduction, map[string]string{"POSTHOG_KEY": "off"}},
	}
	for _, c := range off {
		if tr, err := FromEnv(env(c.vars), c.env, "v1", discard()); tr != nil || err != nil {
			t.Errorf("%s %v: %v, %v; want off", c.env, c.vars, tr, err)
		}
	}
	bad := []struct {
		vars map[string]string
		want string
	}{
		{nil, "POSTHOG_KEY is not set"},
		{map[string]string{"POSTHOG_KEY": key}, "POSTHOG_HOST is not set"},
		{map[string]string{"POSTHOG_KEY": "not a key!"}, "POSTHOG_KEY is not"},
		{map[string]string{"POSTHOG_KEY": key, "POSTHOG_HOST": "http://us.i.posthog.com"}, "POSTHOG_HOST is not"},
		{map[string]string{"POSTHOG_KEY": key, "POSTHOG_HOST": "https://us.i.posthog.com/x"}, "POSTHOG_HOST is not"},
	}
	for _, c := range bad {
		_, err := FromEnv(env(c.vars), config.EnvProduction, "v1", discard())
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), key) {
			t.Errorf("%v: %v, want %q and no value", c.vars, err, c.want)
		}
	}
	tr, err := FromEnv(env(map[string]string{"POSTHOG_KEY": key, "POSTHOG_HOST": DefaultHost}), config.EnvProduction,
		"v1", discard())
	if err != nil || tr == nil {
		t.Fatalf("a key and a host: %v, %v", tr, err)
	}
	_ = tr.Close()
}

// A nil Tracker, and a context without one, report nothing and never fail.
func TestOffReportsNothing(t *testing.T) {
	t.Parallel()
	var tr *Tracker
	ctx := WithRequest(context.Background(), tr, "r1", http.MethodGet)
	Error(ctx, "/x", "failed", errors.New("cause"))
	Panic(ctx, "/x", "boom")
	if err := tr.Close(); err != nil {
		t.Error(err)
	}
}

// PostHog, for a test: every body it's sent.
type fakePostHog struct {
	mu     sync.Mutex
	bodies []string
}

func (f *fakePostHog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.bodies = append(f.bodies, string(b))
	f.mu.Unlock()
	_, _ = w.Write([]byte(`{"status":1}`))
}

func (f *fakePostHog) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.bodies, "\n")
}

// NewTestTracker is a Tracker sending to a fake PostHog, and what it was sent once the Tracker is closed.
func newTestTracker(t *testing.T) (*Tracker, func() string) {
	t.Helper()
	fake := &fakePostHog{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	tr, err := FromEnv(env(map[string]string{"POSTHOG_KEY": "phc_test", "POSTHOG_HOST": srv.URL}), config.EnvLocal,
		"v1", discard())
	if err != nil {
		t.Fatal(err)
	}
	return tr, func() string {
		_ = tr.Close()
		return fake.sent()
	}
}

// An error and a panic each arrive as an exception, with the request's ID, its route's template, the environment and
// the build: the signed-in user's ID as who it's about, and with no one signed in, no person at all.
func TestReportsCarryTheRequest(t *testing.T) {
	t.Parallel()
	tr, sent := newTestTracker(t)
	user := uuid.NewV7()
	ctx := WithRequest(context.Background(), tr, "request-1", http.MethodPost)
	Error(auth.WithUser(ctx, user), "/workspaces/{workspaceId}", "failed", errors.New("the database is down"))
	Panic(WithRequest(context.Background(), tr, "request-2", http.MethodGet), "/notes", "boom")
	body := sent()
	for _, want := range []string{`"$exception"`, `"request_id":"request-1"`, `"route":"/workspaces/{workspaceId}"`,
		`"distinct_id":"` + user.String() + `"`, `"the database is down"`, `"*errors.errorString"`,
		`"request_id":"request-2"`, `"type":"panic"`, `"value":"boom"`, `"$process_person_profile":false`,
		`"environment":"local"`, `"version":"v1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("sent %s, want %s", body, want)
		}
	}
}
