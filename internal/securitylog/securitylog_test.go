package securitylog_test

import (
	"net/netip"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/server"
)

// Two people and two workspaces: each log is its owner's alone, holds who acted, the subjects, the request and a hash
// of the network, never the address, and nothing in it can be changed or removed.
func TestLogsAreTheirOwnersAlone(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, securitylog.Source())
	ctx := server.WithRequestID(auth.WithClientIP(t.Context(), netip.MustParseAddr("203.0.113.9")), "req-1")
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme, globex := uuid.NewV7(), uuid.NewV7()
	app, grant := uuid.NewV7(), uuid.NewV7()
	e := securitylog.Event{Action: securitylog.AuthorizationCreated, User: alice, App: app,
		Subjects: map[string]uuid.UUID{"authorization_id": grant}}
	for _, err := range []error{
		securitylog.ForUser(ctx, pool, alice, e),
		securitylog.ForUser(ctx, pool, bob, securitylog.Event{Action: securitylog.TokenRevoked, User: bob}),
		securitylog.ForWorkspace(ctx, pool, acme, e),
		securitylog.ForWorkspace(ctx, pool, globex, securitylog.Event{Action: securitylog.TokenRevoked, User: bob}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	as := func(user uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.AsUser(ctx, pool, user, fn) }
	}
	in := func(tenant uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.InTenant(ctx, pool, tenant, fn) }
	}
	for _, tc := range []struct {
		name, table, action string
		run                 func(func(pgx.Tx) error) error
	}{
		{"alice's", "securitylog.user_events", securitylog.AuthorizationCreated, as(alice)},
		{"bob's", "securitylog.user_events", securitylog.TokenRevoked, as(bob)},
		{"acme's", "securitylog.workspace_events", securitylog.AuthorizationCreated, in(acme)},
		{"globex's", "securitylog.workspace_events", securitylog.TokenRevoked, in(globex)},
	} {
		var actions []string
		err := tc.run(func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT action FROM `+tc.table)
			if err != nil {
				return err
			}
			actions, err = pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			// Append-only: neither a change nor a removal touches a row.
			for _, sql := range []string{`UPDATE ` + tc.table + ` SET action = 'x.y'`, `DELETE FROM ` + tc.table} {
				tag, err := tx.Exec(ctx, sql)
				if err != nil || tag.RowsAffected() != 0 {
					t.Errorf("%s: %s touched %d (%v)", tc.name, sql, tag.RowsAffected(), err)
				}
			}
			return nil
		})
		if err != nil || len(actions) != 1 || actions[0] != tc.action {
			t.Errorf("%s log: %v (%v), want %s alone", tc.name, actions, err, tc.action)
		}
	}
	var subjects map[string]string
	var request string
	var network []byte
	var actor *uuid.UUID
	err := as(alice)(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT subjects, request_id, client_network, actor_app_id
			FROM securitylog.user_events`).Scan(&subjects, &request, &network, &actor)
	})
	if err != nil || subjects["authorization_id"] != grant.String() || request != "req-1" || len(network) != 32 ||
		actor == nil || *actor != app {
		t.Errorf("alice's entry: %v %q %x %v (%v)", subjects, request, network, actor, err)
	}
	// From a workspace, a person's log errors; as no one, both do.
	for _, run := range []func(func(pgx.Tx) error) error{in(acme), func(fn func(pgx.Tx) error) error {
		return pgx.BeginFunc(ctx, pool, fn)
	}} {
		if err := run(func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT count(*) FROM securitylog.user_events`)
			return err
		}); err == nil {
			t.Error("a person's log, read as no person: no error")
		}
	}
}

// A workspace's own access token acting is recorded by its ID, as who acted, with no person: By takes it from the
// principal, and the person from any other.
func TestWorkspaceAccessTokenActs(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, securitylog.Source())
	ctx := t.Context()
	acme, token, alice := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	p := auth.Principal{Kind: credential.WorkspaceAccessToken, CredentialID: token, Workspace: acme,
		Role: auth.RoleAdmin}
	e := securitylog.Event{Action: securitylog.MemberRemoved}.By(p)
	if e.User != uuid.Nil() || e.WorkspaceAccessToken != token {
		t.Fatalf("By a workspace access token: %+v", e)
	}
	if e := (securitylog.Event{}).By(auth.Principal{Kind: credential.Session, User: alice,
		CredentialID: uuid.NewV7()}); e.User != alice || e.WorkspaceAccessToken != uuid.Nil() {
		t.Errorf("By a session: %+v, want alice alone", e)
	}
	if err := securitylog.ForWorkspace(ctx, pool, acme, e); err != nil {
		t.Fatal(err)
	}
	var user, byToken *uuid.UUID
	err := database.InTenant(ctx, pool, acme, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT actor_user_id, actor_workspace_access_token_id
			FROM securitylog.workspace_events`).Scan(&user, &byToken)
	})
	if err != nil || user != nil || byToken == nil || *byToken != token {
		t.Errorf("acme's entry: by %v and %v (%v), want the token alone", user, byToken, err)
	}
}
