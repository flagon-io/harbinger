package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
)

// The command takes one client_id and a document on stdin, or says how to use it, before connecting to anything.
func TestImportClientDocumentUsage(t *testing.T) {
	t.Parallel()
	getenv := func(k string) string {
		return map[string]string{"APP_ENV": "test", "DATABASE_URL": "postgres://nobody@127.0.0.1:1/none"}[k]
	}
	for _, tc := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{nil, "{}", "usage"},
		{[]string{"https://a.example/c", "extra"}, "{}", "usage"},
		{[]string{"https://a.example/c"}, "", "no document on stdin"},
	} {
		err := importClientDocument(t.Context(), getenv, tc.args, strings.NewReader(tc.stdin), &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v with %q: %v, want %q", tc.args, tc.stdin, err, tc.want)
		}
	}
}

// Through the command, a document is recorded as the client's, marked imported; an invalid one is refused.
func TestImportClientDocument(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	getenv := func(k string) string {
		return map[string]string{"APP_ENV": "test", "DATABASE_URL": databasetest.AppURL()}[k]
	}
	u := "https://agent.example/command-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "") + "/c"
	doc := `{"client_id": "` + u + `", "client_name": "An agent", "redirect_uris": ["https://agent.example/cb"]}`
	var out bytes.Buffer
	if err := importClientDocument(t.Context(), getenv, []string{u}, strings.NewReader(doc), &out); err != nil ||
		!strings.Contains(out.String(), "An agent") {
		t.Fatalf("importing: %v, said %q", err, out.String())
	}
	var imported bool
	if err := pool.QueryRow(t.Context(), `SELECT metadata_imported FROM apps.clients WHERE client_id = $1`,
		u).Scan(&imported); err != nil || !imported {
		t.Errorf("recorded imported %v (%v)", imported, err)
	}
	bad := strings.Replace(doc, u, "https://agent.example/other", 1)
	if err := importClientDocument(t.Context(), getenv, []string{u}, strings.NewReader(bad), &out); err == nil {
		t.Error("another client_id's document: imported")
	}
}
