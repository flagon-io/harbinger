package apps

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// importURL is a client_id new to this test run, the test database being shared.
func importURL(name string) string {
	return "https://agent.example/import-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "") +
		"/" + name
}

func importable(u, redirect string) string {
	return `{"client_id": "` + u + `", "client_name": "An agent", "redirect_uris": ["` + redirect + `"]}`
}

func imported(t *testing.T, pool *pgxpool.Pool, u string) bool {
	t.Helper()
	var is bool
	if err := pool.QueryRow(t.Context(), `SELECT metadata_imported FROM apps.clients WHERE client_id = $1`,
		u).Scan(&is); err != nil {
		t.Fatal(err)
	}
	return is
}

// askAgain lets a client's host be asked again, as if its last refusal were over a minute ago.
func askAgain(t *testing.T, pool *pgxpool.Pool, u string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_attempted_at = now() - interval '61 seconds'
		WHERE client_id = $1`, u); err != nil {
		t.Fatal(err)
	}
}

// A client whose host refuses us from first contact: its imported document stands in, logged, for as long as the
// refusals last, its host asked first every time, at most once a minute.
func TestImportedDocumentStandsIn(t *testing.T) { //nolint:paralleltest // it swaps the default logger, process-wide
	l := captureLogs(t)
	s, d, pool := newService(t)
	u := importURL("refused")
	d.refuse(u, http.StatusForbidden, true)
	if name, err := s.ImportDocument(t.Context(), u, []byte(importable(u, "https://agent.example/cb"))); err != nil ||
		name != "An agent" {
		t.Fatalf("importing: %q, %v", name, err)
	}
	c, err := s.resolveClient(t.Context(), u)
	if err != nil || c.RedirectURIs[0] != "https://agent.example/cb" || d.count(u) != 1 {
		t.Fatalf("refused, imported: %+v, %v, fetched %d times", c, err, d.count(u))
	}
	if got := l.lines("an imported metadata document stands in"); len(got) != 1 || got[0]["client_id"] != u {
		t.Errorf("logged %v", got)
	}
	if got := l.lines("a client's metadata document can't be fetched"); len(got) != 1 || got[0]["imported"] != any(true) {
		t.Errorf("logged %v", got)
	}
	// Within a minute, not asked again.
	if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != 1 {
		t.Errorf("within a minute: %v, fetched %d times", err, d.count(u))
	}
	// No time limit: a month on, still standing in.
	if _, err := pool.Exec(t.Context(), `UPDATE apps.clients SET metadata_fetched_at = now() - interval '30 days',
		metadata_attempted_at = NULL WHERE client_id = $1`, u); err != nil {
		t.Fatal(err)
	}
	if _, err := s.resolveClient(t.Context(), u); err != nil || d.count(u) != 2 {
		t.Errorf("a month on: %v, fetched %d times", err, d.count(u))
	}
}

// A live fetch that succeeds replaces an imported copy and clears its mark; one that finds the document gone, or
// invalid, ends it.
func TestImportedDocumentEnds(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)

	u := importURL("answered")
	if _, err := s.ImportDocument(t.Context(), u, []byte(importable(u, "https://agent.example/old"))); err != nil {
		t.Fatal(err)
	}
	d.set(u, importable(u, "https://agent.example/new"), "max-age=3600")
	if c, err := s.resolveClient(t.Context(), u); err != nil || c.RedirectURIs[0] != "https://agent.example/new" ||
		imported(t, pool, u) {
		t.Errorf("answered: %+v, %v, imported %v", c, err, imported(t, pool, u))
	}

	for name, answer := range map[string]func(u string){
		"gone":    func(u string) { d.refuse(u, http.StatusNotFound, false) },
		"removed": func(u string) { d.refuse(u, http.StatusGone, false) },
		"invalid": func(u string) { d.set(u, `{"client_id": "`+u+`", "client_name": "An agent"}`, "") },
	} {
		u := importURL(name)
		if _, err := s.ImportDocument(t.Context(), u, []byte(importable(u, "https://agent.example/cb"))); err != nil {
			t.Fatal(err)
		}
		answer(u)
		if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errUnknownClient) || imported(t, pool, u) {
			t.Errorf("%s: %v, imported %v: want unknown, the mark cleared", name, err, imported(t, pool, u))
		}
		d.refuse(u, http.StatusForbidden, true)
		askAgain(t, pool, u)
		if _, err := s.resolveClient(t.Context(), u); !errors.Is(err, errClientUnreachable) {
			t.Errorf("%s, then refused: %v, want can't be fetched now", name, err)
		}
	}
}

// An import is checked as a fetched document is, and refused for a client whose app isn't active.
func TestImportDocumentChecks(t *testing.T) {
	t.Parallel()
	s, d, pool := newService(t)
	u := importURL("checked")
	for name, tc := range map[string]struct{ clientID, body string }{
		"another client_id": {u, importable("https://agent.example/other", "https://agent.example/cb")},
		"no redirect URIs":  {u, `{"client_id": "` + u + `", "client_name": "An agent"}`},
		"an http redirect":  {u, importable(u, "http://agent.example/cb")},
		"a shared secret": {u, `{"client_id": "` + u + `", "client_name": "A", "redirect_uris": ["https://a.example/cb"],
			"token_endpoint_auth_method": "client_secret_basic"}`},
		"not JSON":      {u, `<html>`},
		"too large":     {u, importable(u, "https://agent.example/"+strings.Repeat("a", MaxDocument))},
		"not https":     {"http://agent.example/c", importable("http://agent.example/c", "https://agent.example/cb")},
		"with a query":  {"https://agent.example/c?x=1", importable("https://agent.example/c?x=1", "https://a.example/cb")},
		"not a URL":     {"harbinger-local", importable("harbinger-local", "https://agent.example/cb")},
		"empty, a host": {"https://agent.example/", importable("https://agent.example/", "https://agent.example/cb")},
	} {
		if _, err := s.ImportDocument(t.Context(), tc.clientID, []byte(tc.body)); err == nil {
			t.Errorf("%s: imported", name)
		}
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.clients WHERE client_id = $1`, u).Scan(&n); err != nil ||
		n != 0 {
		t.Errorf("%d recorded (%v), want none", n, err)
	}

	suspended := staleClient(t, s, d, pool, "import-suspended", time.Hour)
	if _, err := pool.Exec(t.Context(), `UPDATE apps.apps SET status = 'suspended' WHERE id =
		(SELECT app_id FROM apps.clients WHERE client_id = $1)`, suspended); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportDocument(t.Context(), suspended,
		[]byte(importable(suspended, "https://agent.example/cb"))); err == nil {
		t.Error("a suspended app's client: imported")
	}
}
