package apps

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// Two clients' documents, shaped as agents publish theirs and served by a test server: a coding agent on a person's
// computer, whose callback is loopback on any port, and a hosted agent, whose callback is one https URL.
const (
	agentCLI    = "https://agent.example/oauth/client-metadata"
	hostedAgent = "https://chat.example/oauth/client-metadata"
)

var fixtures = map[string]string{
	agentCLI: `{"client_id": "` + agentCLI + `", "client_name": "A coding agent",
		"redirect_uris": ["http://localhost/callback", "http://127.0.0.1/callback"],
		"grant_types": ["authorization_code", "refresh_token"], "response_types": ["code"],
		"token_endpoint_auth_method": "none"}`,
	hostedAgent: `{"client_id": "` + hostedAgent + `", "client_name": "A hosted agent",
		"redirect_uris": ["https://chat.example/api/mcp/auth_callback"], "token_endpoint_auth_method": "none"}`,
}

// documents serves client metadata documents from a test server, by URL: what it serves, with which Cache-Control,
// and how many times each was asked for. A URL refused is answered with its status instead, as a host refusing us
// would, with a bot challenge's header or without; a status of 0 is no answer at all.
type documents struct {
	srv     *httptest.Server
	mu      sync.Mutex
	body    map[string]string
	cache   map[string]string
	hits    map[string]int
	refused map[string]refusal
}

type refusal struct {
	status     int
	challenged bool
}

func newDocuments(t *testing.T) *documents {
	t.Helper()
	d := &documents{body: map[string]string{}, cache: map[string]string{}, hits: map[string]int{},
		refused: map[string]refusal{}}
	maps.Copy(d.body, fixtures)
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		u := r.URL.Query().Get("u")
		d.hits[u]++
		if no, ok := d.refused[u]; ok {
			if no.challenged {
				w.Header().Set("Cf-Mitigated", "challenge")
			}
			w.WriteHeader(no.status)
			return
		}
		body, ok := d.body[u]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", d.cache[u])
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(d.srv.Close)
	return d
}

// Get implements Getter, through the test server.
func (d *documents) Get(ctx context.Context, rawURL string) (*fetch.Response, error) {
	d.mu.Lock()
	no, ok := d.refused[rawURL]
	if ok && no.status == 0 {
		d.hits[rawURL]++
		d.mu.Unlock()
		return nil, context.DeadlineExceeded
	}
	d.mu.Unlock()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, d.srv.URL+"/?u="+url.QueryEscape(rawURL), nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return &fetch.Response{Status: res.StatusCode, Header: res.Header, Body: body}, err
}

func (d *documents) set(u, body, cache string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.body[u], d.cache[u] = body, cache
}

// refuse has the URL's host answer status from now on, with a bot challenge's header if challenged; serve undoes it.
func (d *documents) refuse(u string, status int, challenged bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.refused[u] = refusal{status, challenged}
}

func (d *documents) serve(u string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.refused, u)
}

func (d *documents) count(u string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hits[u]
}

func newService(t *testing.T) (*Service, *documents, *pgxpool.Pool) {
	t.Helper()
	pool := databasetest.Open(t, migrate.Source{Schema: Name, FS: New(nil).Migrations()})
	d := newDocuments(t)
	return New(pool).WithFetcher(d), d, pool
}

// expire makes a recorded client's document stale, as if fetched long ago: the test database is shared, so a fixture
// another run recorded is fetched afresh.
func expire(t *testing.T, pool *pgxpool.Pool, clientID string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_fetched_at = now() - interval '2 days',
		metadata_expires_at = now() - interval '1 day' WHERE client_id = $1`, clientID); err != nil {
		t.Fatal(err)
	}
}

// Both documents resolve: an unverified public client of an app of its own, with the document's redirect URIs.
func TestMetadataDocumentClients(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	for u, want := range map[string]string{
		agentCLI:    "http://127.0.0.1/callback http://localhost/callback",
		hostedAgent: "https://chat.example/api/mcp/auth_callback",
	} {
		expire(t, pool, u)
		c, err := s.resolveClient(t.Context(), u)
		if err != nil {
			t.Fatalf("%s: %v", u, err)
		}
		if c.Source != "metadata_document" || c.Verified || !c.Public || c.Scopes != nil || c.ClientID != u ||
			strings.Join(c.RedirectURIs, " ") != want {
			t.Errorf("%s: %+v", u, c)
		}
		// Fresh now: the next resolves read the record, not the document.
		before := d.count(u)
		if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != before {
			t.Errorf("%s again: %v, fetched %d more", u, err, d.count(u)-before)
		}
	}
	if c, err := s.resolveClient(t.Context(), "harbinger-local"); err != nil || c.Source != "first_party" ||
		len(c.RedirectURIs) != 3 {
		t.Errorf("the seeded client: %+v, %v", c, err)
	}
}

// A document is kept for its max-age, within 5 minutes and a day, and fetched again after; a changed document is a
// new version, its redirect URIs replacing the old, and one changed back is the version it was.
func TestMetadataDocumentCache(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	u := "https://agent.example/" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "") + "/client.json"
	doc := func(redirect string) string {
		return `{"client_id": "` + u + `", "client_name": "An agent", "redirect_uris": ["` + redirect + `"]}`
	}
	kept := func() time.Duration {
		var fetched, expires time.Time
		if err := pool.QueryRow(t.Context(), `SELECT metadata_fetched_at, metadata_expires_at FROM apps.clients
			WHERE client_id = $1`, u).Scan(&fetched, &expires); err != nil {
			t.Fatal(err)
		}
		return expires.Sub(fetched).Round(time.Minute)
	}
	versions := map[string]bool{}
	for _, tc := range []struct {
		redirect, cache string
		kept            time.Duration
	}{
		{"https://agent.example/a", "max-age=60", MinCache},
		{"https://agent.example/b", "public, max-age=3600", time.Hour},
		{"https://agent.example/c", "max-age=999999", MaxCache},
		{"https://agent.example/a", "no-store", MinCache},
	} {
		d.set(u, doc(tc.redirect), tc.cache)
		expire(t, pool, u)
		c, err := s.resolveClient(t.Context(), u)
		if err != nil || len(c.RedirectURIs) != 1 || c.RedirectURIs[0] != tc.redirect {
			t.Fatalf("%s: %+v, %v", tc.redirect, c, err)
		}
		versions[c.VersionID.String()] = true
		if got := kept(); got != tc.kept {
			t.Errorf("%q: kept %s, want %s", tc.cache, got, tc.kept)
		}
	}
	if len(versions) != 3 {
		t.Errorf("%d versions, want 3: a, b, c, then a again", len(versions))
	}
	// Stale, but fetched under a minute ago: not fetched again, whatever its headers.
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_expires_at = now() - interval '1 second',
		metadata_fetched_at = now() WHERE client_id = $1`, u); err != nil {
		t.Fatal(err)
	}
	before := d.count(u)
	if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != before {
		t.Errorf("within a minute: %v, fetched %d more", err, d.count(u)-before)
	}
}

// A document that fails a check is refused, and recorded nowhere: the next request fetches it again. A client_id
// that isn't a metadata document's URL, or names no one, is never fetched.
func TestMetadataDocumentRefused(t *testing.T) {
	t.Parallel()
	s, d, _ := newService(t)
	base := "https://agent.example/refused-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "")
	for name, body := range map[string]string{
		"another client_id": `{"client_id": "https://evil.example/c", "client_name": "A", "redirect_uris": ["https://a.example/cb"]}`,
		"no redirect URIs":  `{"client_id": "%s", "client_name": "A"}`,
		"no name":           `{"client_id": "%s", "redirect_uris": ["https://a.example/cb"]}`,
		"a shared secret":   `{"client_id": "%s", "client_name": "A", "redirect_uris": ["https://a.example/cb"], "token_endpoint_auth_method": "client_secret_basic"}`,
		"an http redirect":  `{"client_id": "%s", "client_name": "A", "redirect_uris": ["http://a.example/cb"]}`,
		"not JSON":          `<html>`,
	} {
		u := base + "/" + strings.ReplaceAll(name, " ", "-")
		d.set(u, strings.ReplaceAll(body, "%s", u), "max-age=3600")
		for i := 1; i <= 2; i++ {
			if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errUnknownClient) || d.count(u) != i {
				t.Errorf("%s, try %d: %v, fetched %d times", name, i, err, d.count(u))
			}
		}
	}
	for _, id := range []string{"http://agent.example/client.json", "https://agent.example", "https://agent.example/",
		"https://agent.example/c?x=1", "https://agent.example/c#f", "nobody", base + "/missing"} {
		before := d.count(id)
		if _, err := s.resolveClient(t.Context(), id); !errors.Is(err, errUnknownClient) {
			t.Errorf("%q: %v, want unknown", id, err)
		}
		if id != base+"/missing" && d.count(id) != before {
			t.Errorf("%q was fetched", id)
		}
	}
}
