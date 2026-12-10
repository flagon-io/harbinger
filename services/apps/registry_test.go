package apps_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/services/apps"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
)

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return databasetest.Open(t, migrate.Source{Schema: apps.Name, FS: apps.New(nil).Migrations()})
}

// code is the SQLSTATE err carries, or "" for none.
func code(err error) string {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pg.Code
	}
	return ""
}

// newApp makes a registered app, with a slug no other test run uses (the test database is shared), and returns its
// ID and slug.
func newApp(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, string) {
	t.Helper()
	slug := "app-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	var id uuid.UUID
	err := pool.QueryRow(t.Context(), `INSERT INTO apps.apps (slug, name, owner_kind, owner_id, source)
		VALUES ($1, 'An app', 'workspace', $2, 'registered') RETURNING id`, slug, uuid.NewV7()).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id, slug
}

func manifestJSON(slug, version string) string {
	return `{"manifest_version": 1, "slug": "` + slug + `", "name": "An app", "version": "` + version + `",
		"oauth": {"redirect_uris": ["https://app.example/cb"]}}`
}

// The seeded local client is a public client of an unverified first-party app, on loopback alone, its published
// manifest valid and saying the same.
func TestLocalClientIsSeeded(t *testing.T) {
	t.Parallel()
	pool := open(t)
	var source, kind, method, state string
	var verified bool
	var raw []byte
	err := pool.QueryRow(t.Context(), `
		SELECT a.source, a.verified, c.client_type, c.token_endpoint_auth_method, v.state, v.manifest::text
		FROM apps.clients c JOIN apps.apps a ON a.id = c.app_id JOIN apps.app_versions v ON v.app_id = a.id
		WHERE c.client_id = 'harbinger-local'`).Scan(&source, &verified, &kind, &method, &state, &raw)
	if err != nil {
		t.Fatal(err)
	}
	if source != "first_party" || verified || kind != "public" || method != "none" || state != "published" {
		t.Errorf("harbinger-local: %s, verified %v, %s, %s, %s", source, verified, kind, method, state)
	}
	m, err := manifest.Parse(raw)
	if err == nil {
		err = m.Validate(manifest.Default())
	}
	if err != nil {
		t.Fatalf("its manifest: %v", err)
	}
	rows, err := pool.Query(t.Context(), `SELECT r.uri FROM apps.redirect_uris r
		JOIN apps.clients c ON c.id = r.client_id WHERE c.client_id = 'harbinger-local' ORDER BY r.uri`)
	if err != nil {
		t.Fatal(err)
	}
	uris, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(uris, " ") != "http://127.0.0.1/callback http://[::1]/callback http://localhost/callback" ||
		len(m.OAuth.RedirectURIs) != len(uris) {
		t.Errorf("its redirect URIs: %v, its manifest's: %v", uris, m.OAuth.RedirectURIs)
	}
}

// Slugs, versions of an app, client IDs and a client's redirect URIs are each unique; a redirect URI is https, or
// http on loopback, with no wildcard or fragment.
func TestRegistryIsUnique(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	app, slug := newApp(t, pool)
	insertVersion := `INSERT INTO apps.app_versions (app_id, version, manifest) VALUES ($1, $2, $3)`
	if _, err := pool.Exec(ctx, insertVersion, app, "1", manifestJSON(slug, "1")); err != nil {
		t.Fatal(err)
	}
	clientID := "https://app.example/" + slug
	var client uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO apps.clients (app_id, client_id, client_type, token_endpoint_auth_method)
		VALUES ($1, $2, 'public', 'none') RETURNING id`, app, clientID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	insertURI := `INSERT INTO apps.redirect_uris (client_id, uri) VALUES ($1, $2)`
	if _, err := pool.Exec(ctx, insertURI, client, "https://app.example/cb"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, sql string
		args      []any
		code      string
	}{
		{"a slug twice", `INSERT INTO apps.apps (slug, name, owner_kind, source)
			VALUES ($1, 'Another', 'platform', 'first_party')`, []any{slug}, "23505"},
		{"a version twice", insertVersion, []any{app, "1", manifestJSON(slug, "1")}, "23505"},
		{"a version not the manifest's", insertVersion, []any{app, "2", manifestJSON(slug, "3")}, "23514"},
		{"a client ID twice", `INSERT INTO apps.clients (app_id, client_id, client_type, token_endpoint_auth_method)
			VALUES ($1, $2, 'public', 'none')`, []any{app, clientID}, "23505"},
		{"a public client with a secret", `INSERT INTO apps.clients (app_id, client_id, client_type,
			token_endpoint_auth_method) VALUES ($1, $2, 'public', 'client_secret_basic')`,
			[]any{app, clientID + "/2"}, "23514"},
		{"a redirect URI twice", insertURI, []any{client, "https://app.example/cb"}, "23505"},
		{"http, not loopback", insertURI, []any{client, "http://app.example/cb"}, "23514"},
		{"a wildcard", insertURI, []any{client, "https://*.app.example/cb"}, "23514"},
		{"a fragment", insertURI, []any{client, "https://app.example/cb#x"}, "23514"},
		{"loopback's lookalike", insertURI, []any{client, "http://localhost.evil.example/cb"}, "23514"},
	} {
		if _, err := pool.Exec(ctx, tc.sql, tc.args...); code(err) != tc.code {
			t.Errorf("%s: %v, want SQLSTATE %s", tc.name, err, tc.code)
		}
	}
	if _, err := pool.Exec(ctx, insertURI, client, "http://127.0.0.1:8123/cb"); err != nil {
		t.Errorf("loopback with a port: %v", err)
	}
}

// A draft changes freely, its manifest's hash and version following; once published, a version changes only by
// retiring, and is never deleted.
func TestPublishedVersionsAreImmutable(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	app, slug := newApp(t, pool)
	var id uuid.UUID
	var hash []byte
	if err := pool.QueryRow(ctx, `INSERT INTO apps.app_versions (app_id, version, manifest) VALUES ($1, '1', $2)
		RETURNING id, manifest_sha256`, app, manifestJSON(slug, "1")).Scan(&id, &hash); err != nil {
		t.Fatal(err)
	}
	var edited []byte
	var mv int
	if err := pool.QueryRow(ctx, `UPDATE apps.app_versions SET manifest = manifest || '{"description": "New."}'
		WHERE id = $1 RETURNING manifest_sha256, manifest_version`, id).Scan(&edited, &mv); err != nil {
		t.Fatal(err)
	}
	if len(hash) != 32 || bytes.Equal(edited, hash) || mv != 1 {
		t.Errorf("a draft edited: hash %x then %x, manifest_version %d", hash, edited, mv)
	}
	if _, err := pool.Exec(ctx, `UPDATE apps.app_versions SET state = 'published', published_at = now()
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	refused := "55000"
	for _, tc := range []struct{ name, sql, code string }{
		{"its manifest changed", `UPDATE apps.app_versions SET manifest = manifest || '{"name": "Other"}'
			WHERE id = $1`, refused},
		{"its hash changed", `UPDATE apps.app_versions SET manifest_sha256 = sha256('x') WHERE id = $1`, refused},
		{"back to a draft", `UPDATE apps.app_versions SET state = 'draft', published_at = NULL WHERE id = $1`, refused},
		{"deleted", `DELETE FROM apps.app_versions WHERE id = $1`, refused},
		{"retired", `UPDATE apps.app_versions SET state = 'retired' WHERE id = $1`, ""},
		{"published again", `UPDATE apps.app_versions SET state = 'published' WHERE id = $1`, refused},
		{"deleted, retired", `DELETE FROM apps.app_versions WHERE id = $1`, refused},
	} {
		if _, err := pool.Exec(ctx, tc.sql, id); code(err) != tc.code || (tc.code == "" && err != nil) {
			t.Errorf("%s: %v, want SQLSTATE %q", tc.name, err, tc.code)
		}
	}
	var draft uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO apps.app_versions (app_id, version, manifest) VALUES ($1, '2', $2)
		RETURNING id`, app, manifestJSON(slug, "2")).Scan(&draft); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM apps.app_versions WHERE id = $1`, draft); err != nil {
		t.Errorf("a draft deleted: %v", err)
	}
}
