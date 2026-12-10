package apps_test

import (
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
)

// The seeded local client and its version (migrations/00002_local_client.sql), for grants to be to.
var (
	localClient  = uuid.MustParse("019b0a4e-0000-7000-8000-00000000a003")
	localVersion = uuid.MustParse("019b0a4e-0000-7000-8000-00000000a002")
)

// grant records user's grant to the local client, reaching workspaces, as they'd approve it, and returns its ID.
func grant(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, workspaces ...uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := database.AsUser(t.Context(), pool, user, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), `INSERT INTO apps.authorizations (client_id, app_version_id, scopes,
			workspace_mode) VALUES ($1, $2, '{workspaces:read}', 'selected') RETURNING id`,
			localClient, localVersion).Scan(&id); err != nil {
			return err
		}
		for _, w := range workspaces {
			if _, err := tx.Exec(t.Context(), `INSERT INTO apps.authorization_workspaces (tenant_id,
				authorization_id, user_id, client_id) VALUES ($1, $2, $3, $4)`, w, id, user, localClient); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// count counts table's rows as fn's transaction sees them.
func count(t *testing.T, run func(func(pgx.Tx) error) error, table string) (int, error) {
	t.Helper()
	var n int
	err := run(func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&n)
	})
	return n, err
}

// Two people and two workspaces: alice grants acme and globex, bob globex. Each person sees their own grant and its
// workspaces, never the other's; each workspace sees the rows reaching it and the grants they belong to, never
// another's, and changes no grant; with no one set, every query errors.
func TestAuthorizationsAreEachSidesAlone(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme, globex := uuid.NewV7(), uuid.NewV7()
	hers := grant(t, pool, alice, acme, globex)
	grant(t, pool, bob, globex)

	as := func(user uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.AsUser(ctx, pool, user, fn) }
	}
	in := func(tenant uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.InTenant(ctx, pool, tenant, fn) }
	}
	nobody := func(fn func(pgx.Tx) error) error { return pgx.BeginFunc(ctx, pool, fn) }
	for _, tc := range []struct {
		name  string
		run   func(func(pgx.Tx) error) error
		table string
		want  int
		fails bool
	}{
		{"alice's grants", as(alice), "apps.authorizations", 1, false},
		{"alice's grants' workspaces", as(alice), "apps.authorization_workspaces", 2, false},
		{"bob's grants", as(bob), "apps.authorizations", 1, false},
		{"bob's grants' workspaces", as(bob), "apps.authorization_workspaces", 1, false},
		{"acme's grants' rows", in(acme), "apps.authorization_workspaces", 1, false},
		{"globex's grants' rows", in(globex), "apps.authorization_workspaces", 2, false},
		{"acme's grants", in(acme), "apps.authorizations", 1, false},
		{"globex's grants", in(globex), "apps.authorizations", 2, false},
		{"a workspace no grant reaches", in(uuid.NewV7()), "apps.authorizations", 0, false},
		{"grants, as no one", nobody, "apps.authorizations", 0, true},
		{"grants' workspaces, as no one", nobody, "apps.authorization_workspaces", 0, true},
	} {
		n, err := count(t, tc.run, tc.table)
		if (err != nil) != tc.fails || n != tc.want {
			t.Errorf("%s: %d (%v), want %d, failing: %v", tc.name, n, err, tc.want, tc.fails)
		}
	}

	// alice can't write as bob, add to his grant, nor change it; acme's admins can't add to hers.
	for _, tc := range []struct {
		name string
		run  func(func(pgx.Tx) error) error
		sql  string
		args []any
		code string // the SQLSTATE refusing it, or "" for any error
	}{
		{"a grant for bob", as(alice), `INSERT INTO apps.authorizations (user_id, client_id, app_version_id, scopes,
			workspace_mode) VALUES ($1, $2, $3, '{user:read}', 'all')`, []any{bob, localClient, localVersion}, "42501"},
		{"a workspace on bob's grant", as(alice), `INSERT INTO apps.authorization_workspaces (tenant_id,
			authorization_id, user_id, client_id) VALUES ($1, $2, $3, $4)`, []any{acme, hers, bob, localClient}, "42501"},
		{"a workspace, from it", in(acme), `INSERT INTO apps.authorization_workspaces (tenant_id, authorization_id,
			user_id, client_id) VALUES ($1, $2, $3, $4)`, []any{acme, hers, alice, localClient}, ""},
		{"another client, repeated wrong", as(alice), `INSERT INTO apps.authorization_workspaces (tenant_id,
			authorization_id, user_id, client_id) VALUES ($1, $2, $3, $4)`, []any{uuid.NewV7(), hers, alice,
			uuid.NewV7()}, "23503"},
		{"a second live grant", as(alice), `INSERT INTO apps.authorizations (client_id, app_version_id, scopes,
			workspace_mode) VALUES ($1, $2, '{user:read}', 'all')`, []any{localClient, localVersion}, "23505"},
	} {
		err := tc.run(func(tx pgx.Tx) error { _, err := tx.Exec(ctx, tc.sql, tc.args...); return err })
		if err == nil || (tc.code != "" && code(err) != tc.code) {
			t.Errorf("%s: %v, want refused (SQLSTATE %q)", tc.name, err, tc.code)
		}
	}
	err := as(bob)(func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE apps.authorizations SET scopes = '{user:write}' WHERE id = $1`, hers)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("bob changed alice's grant")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = in(acme)(func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE apps.authorizations SET scopes = '{user:write}' WHERE id = $1`, hers)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("acme changed alice's grant")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// carol's grant to every workspace has no rows: a workspace sees it only while tenants names her among its
	// members, and alice, as herself, never does.
	carol := uuid.NewV7()
	if err := database.AsUser(ctx, pool, carol, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO apps.authorizations (client_id, app_version_id, scopes, workspace_mode)
			VALUES ($1, $2, '{workspaces:read}', 'all')`, localClient, localVersion)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	withMembers := func(tenant uuid.UUID, members string) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error {
			return database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.member_ids', $1, true)`, members); err != nil {
					return err
				}
				return fn(tx)
			})
		}
	}
	for _, tc := range []struct {
		name string
		run  func(func(pgx.Tx) error) error
		want int
	}{
		{"acme, carol among its members", withMembers(acme, "{"+carol.String()+"}"), 2},
		{"acme, carol not among them", withMembers(acme, "{"+bob.String()+"}"), 1},
		{"alice, carol named", func(fn func(pgx.Tx) error) error {
			return database.AsUser(ctx, pool, alice, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.member_ids', $1, true)`,
					"{"+carol.String()+"}"); err != nil {
					return err
				}
				return fn(tx)
			})
		}, 1},
	} {
		if n, err := count(t, tc.run, "apps.authorizations"); err != nil || n != tc.want {
			t.Errorf("%s: %d grants (%v), want %d", tc.name, n, err, tc.want)
		}
	}

	// acme's admins remove acme from her grant, and only that: globex's row is out of their reach.
	removed := func(run func(func(pgx.Tx) error) error) int64 {
		var n int64
		if err := run(func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `DELETE FROM apps.authorization_workspaces WHERE authorization_id = $1`, hers)
			n = tag.RowsAffected()
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := removed(in(acme)); n != 1 {
		t.Errorf("acme removed %d of her rows, want 1", n)
	}
	if n, _ := count(t, as(alice), "apps.authorization_workspaces"); n != 1 {
		t.Errorf("after acme's removal she has %d, want globex's alone", n)
	}

	// Revoked, a grant stays, and a new one may be made.
	if err := as(alice)(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE apps.authorizations SET revoked_at = now() WHERE id = $1`, hers)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	grant(t, pool, alice, acme)
}
