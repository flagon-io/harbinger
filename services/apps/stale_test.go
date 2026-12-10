package apps

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
)

// staleClient records a client from its document, then makes its record stale, fetched ago: the URL is new to every
// test run, the test database being shared.
func staleClient(t *testing.T, s *Service, d *documents, pool *pgxpool.Pool, name string, ago time.Duration) string {
	t.Helper()
	u := "https://agent.example/stale-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "") +
		"/" + name
	d.set(u, `{"client_id": "`+u+`", "client_name": "An agent", "redirect_uris": ["https://agent.example/cb"]}`,
		"max-age=60")
	if _, err := s.resolveClient(t.Context(), u); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	fetchedAgo(t, pool, u, ago)
	return u
}

// fetchedAgo makes a client's document fetched ago, long expired, and its host never asked since.
func fetchedAgo(t *testing.T, pool *pgxpool.Pool, u string, ago time.Duration) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_fetched_at = now() - make_interval(secs => $2),
		metadata_expires_at = now() - make_interval(secs => $2) + interval '5 minutes', metadata_attempted_at = NULL
		WHERE client_id = $1`, u, ago.Seconds()); err != nil {
		t.Fatal(err)
	}
}

// logs captures what the service logs while a test runs: not parallel, since it swaps the default logger, so it runs
// while every parallel test waits.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) lines(msg string) []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(l.buf.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == msg {
			out = append(out, m)
		}
	}
	return out
}

func captureLogs(t *testing.T) *logs {
	t.Helper()
	l, before := &logs{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(l, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return l
}

// A refresh its host refuses leaves the last good copy standing in, logged with the refusal's status and whether it
// was a bot challenge, its host asked again at most once a minute; a refresh that succeeds replaces it.
func TestStaleCopyStandsIn(t *testing.T) { //nolint:paralleltest // it swaps the default logger, process-wide
	l := captureLogs(t)
	s, d, pool := newService(t)
	u := staleClient(t, s, d, pool, "refused", 2*24*time.Hour)
	d.refuse(u, http.StatusForbidden, true)
	before := d.count(u)
	c, err := s.resolveClient(t.Context(), u)
	if err != nil || len(c.RedirectURIs) != 1 || c.RedirectURIs[0] != "https://agent.example/cb" || d.count(u) != before+1 {
		t.Fatalf("refused: %+v, %v, fetched %d more", c, err, d.count(u)-before)
	}
	got := l.lines("a client's metadata document can't be fetched")
	if len(got) != 1 || got[0]["client_id"] != u || got[0]["status"] != float64(403) || got[0]["challenged"] != any(true) ||
		got[0]["stale_copy"] != any(true) || got[0]["level"] != "WARN" {
		t.Errorf("logged %v", got)
	}

	// Under a minute later: the copy, without asking.
	if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != before+1 {
		t.Errorf("within a minute: %v, fetched %d more", err, d.count(u)-before-1)
	}
	// A minute on, asked again: no answer at all, nor a 5xx, ends it either.
	for _, status := range []int{0, http.StatusTooManyRequests, http.StatusBadGateway} {
		if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_attempted_at = now() - interval '61 seconds'
			WHERE client_id = $1`, u); err != nil {
			t.Fatal(err)
		}
		d.refuse(u, status, false)
		n := d.count(u)
		if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != n+1 {
			t.Errorf("%d a minute on: %v, fetched %d more", status, err, d.count(u)-n)
		}
	}
	// Answered again: the document, fresh, its new redirect URI with it.
	d.serve(u)
	d.set(u, `{"client_id": "`+u+`", "client_name": "An agent", "redirect_uris": ["https://agent.example/new"]}`, "")
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_attempted_at = now() - interval '61 seconds'
		WHERE client_id = $1`, u); err != nil {
		t.Fatal(err)
	}
	if c, err := s.resolveClient(t.Context(), u); err != nil || c.RedirectURIs[0] != "https://agent.example/new" {
		t.Errorf("answered again: %+v, %v", c, err)
	}
	var attempted *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT metadata_attempted_at FROM apps.clients WHERE client_id = $1`,
		u).Scan(&attempted); err != nil || attempted != nil {
		t.Errorf("attempted at %v, %v: want cleared", attempted, err)
	}
}

// Past StaleFor, a refused refresh is refused: the client's document can't be fetched now, which isn't unknown.
func TestStaleCopyExpires(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	u := staleClient(t, s, d, pool, "expired", StaleFor+time.Hour)
	d.refuse(u, http.StatusForbidden, true)
	if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errClientUnreachable) ||
		errors.Is(err, errUnknownClient) {
		t.Errorf("past StaleFor: %v, want can't be fetched now", err)
	}
	// Within it, by a hair: still standing in.
	fetchedAgo(t, pool, u, StaleFor-time.Hour)
	if _, err := s.resolveClient(t.Context(), u); err != nil {
		t.Errorf("within StaleFor: %v", err)
	}
}

// A document gone, or no longer valid, ends the copy: it's unknown, and stays so whatever its host says next.
func TestStaleCopyEnds(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	for name, answer := range map[string]func(u string){
		"gone":    func(u string) { d.refuse(u, http.StatusNotFound, false) },
		"removed": func(u string) { d.refuse(u, http.StatusGone, false) },
		"invalid": func(u string) { d.set(u, `{"client_id": "`+u+`", "client_name": "An agent"}`, "") },
	} {
		u := staleClient(t, s, d, pool, name, time.Hour)
		answer(u)
		if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errUnknownClient) {
			t.Errorf("%s: %v, want unknown", name, err)
		}
		d.refuse(u, http.StatusForbidden, true)
		if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errClientUnreachable) {
			t.Errorf("%s, then refused: %v, want can't be fetched now, the copy not standing in", name, err)
		}
	}
}

// First contact refused: nothing to stand in, and the client can't be fetched now, which isn't unknown.
func TestFirstContactRefused(t *testing.T) {
	t.Parallel()
	s, d, _ := newService(t)
	base := "https://agent.example/first-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "")
	for _, status := range []int{0, http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout,
		http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		u := base + "/" + http.StatusText(status)
		u = strings.ReplaceAll(u, " ", "-")
		d.refuse(u, status, status == http.StatusForbidden)
		if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errClientUnreachable) ||
			errors.Is(err, errUnknownClient) {
			t.Errorf("%d: %v, want can't be fetched now", status, err)
		}
	}
}

// A client whose app isn't active is unknown: its copy never stands in, and its host is never asked.
func TestInactiveClientNeverExtended(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	u := staleClient(t, s, d, pool, "suspended", time.Hour)
	if _, err := pool.Exec(t.Context(), `UPDATE apps.apps SET status = 'suspended' WHERE id =
		(SELECT app_id FROM apps.clients WHERE client_id = $1)`, u); err != nil {
		t.Fatal(err)
	}
	d.refuse(u, http.StatusForbidden, true)
	before := d.count(u)
	if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errUnknownClient) || d.count(u) != before {
		t.Errorf("suspended: %v, fetched %d more", err, d.count(u)-before)
	}
}

// Consent says a client that can't be fetched now apart from an unknown one: 503, to try again, not 422.
func TestAuthorizationRequestUnreachableClient(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	u := "https://agent.example/consent-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "") + "/c"
	c.docs.refuse(u, http.StatusForbidden, true)
	var out struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	rec := c.post(session(uuid.NewV7(), time.Hour), "/authorization-requests", params(map[string]any{"client_id": u}),
		&out)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(out.Message, "right now") {
		t.Errorf("%d %s, want 503", rec.Code, rec.Body)
	}
}
