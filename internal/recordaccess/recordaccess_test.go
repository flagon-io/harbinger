package recordaccess_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordaccess"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

const (
	schema = "recordaccesstest"
	object = "testrl.thing"
)

func TestMain(m *testing.M) {
	ps := []access.Permission{}
	for _, a := range []access.Action{access.Read, access.Create, access.Edit, access.Delete, access.Assign,
		access.Share} {
		ps = append(ps, access.Permission{Name: object + ":" + string(a), Description: "For a test.",
			Scope: scope.TeamsWrite, Object: object, Action: a, Members: access.Own, Admins: access.All})
	}
	access.Register(ps...)
	access.ProtectRecords(access.Protected{Object: object, Table: schema + ".things"})
	m.Run()
}

// things is a table of the test's with the record level on.
var things = fstest.MapFS{"20261215000000_things.sql": {Data: []byte(`-- +goose Up
CREATE TABLE recordaccesstest.things (
  tenant_id uuid NOT NULL DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  owner_id uuid,
  team_id uuid,
  name text NOT NULL,
  PRIMARY KEY (tenant_id, id)
);
ALTER TABLE recordaccesstest.things ENABLE ROW LEVEL SECURITY;
ALTER TABLE recordaccesstest.things FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON recordaccesstest.things
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CALL recordaccesstest.protect_records('recordaccesstest.things', 'testrl.thing');
`)}}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return databasetest.Open(t, recordaccess.Migrations(schema), migrate.Source{Schema: schema, FS: things})
}

// as is ctx carrying an access holding the thing's actions at reach, for user in teams.
func as(ctx context.Context, user uuid.UUID, teams []uuid.UUID, reach map[access.Action]access.Reach) context.Context {
	a := access.Access{User: user, Teams: teams, Grants: map[string]access.Reach{}}
	for act, r := range reach {
		a.Grants[object+":"+string(act)] = r
	}
	return access.WithAccess(ctx, a)
}

// seen is the names of the things a transaction begun with ctx sees in tenant.
func seen(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenant uuid.UUID) []string {
	t.Helper()
	var names []string
	err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name FROM recordaccesstest.things ORDER BY name`)
		if err != nil {
			return err
		}
		names, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	return names
}

// Each reach reaches what it says, a share reaches past it, a write stays in reach, and a transaction without the
// request's access reaches nothing; the system reaches everything, in its own workspace alone.
func TestTheRecordLevel(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	acme, globex := uuid.NewV7(), uuid.NewV7()
	ann, ben, cat := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	sales, east := uuid.NewV7(), uuid.NewV7()
	system := access.AsSystem(ctx)
	insert := func(tenant uuid.UUID, name string, owner, team *uuid.UUID) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		err := database.InTenant(system, pool, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `INSERT INTO recordaccesstest.things (name, owner_id, team_id) VALUES ($1, $2, $3)
				RETURNING id`, name, owner, team).Scan(&id)
		})
		if err != nil {
			t.Fatalf("inserting %s: %v", name, err)
		}
		return id
	}
	insert(acme, "ann's", &ann, nil)
	insert(acme, "ben's", &ben, nil)
	insert(acme, "east's", nil, &east)
	shared := insert(acme, "shared", &cat, nil)
	insert(globex, "globex's", &ann, nil)
	if err := database.InTenant(system, pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO recordaccesstest.record_shares (object, record_id, user_id, access)
			VALUES ($1, $2, $3, 'read')`, object, shared, ann)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		ctx  context.Context
		want []string
	}{
		"own":                      {as(ctx, ann, nil, map[access.Action]access.Reach{access.Read: access.Own}), []string{"ann's", "shared"}},
		"team, in Sales over East": {as(ctx, ben, []uuid.UUID{sales, east}, map[access.Action]access.Reach{access.Read: access.Team}), []string{"ben's", "east's"}},
		"all":                      {as(ctx, cat, nil, map[access.Action]access.Reach{access.Read: access.All}), []string{"ann's", "ben's", "east's", "shared"}},
		"none, by no grant":        {as(ctx, cat, nil, nil), nil},
		"no person, own":           {as(ctx, uuid.Nil(), nil, map[access.Action]access.Reach{access.Read: access.Own}), nil},
		"the system":               {system, []string{"ann's", "ben's", "east's", "shared"}},
	} {
		if got := seen(c.ctx, t, pool, acme); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := seen(system, t, pool, globex); !slices.Equal(got, []string{"globex's"}) {
		t.Errorf("the system in Globex: %v", got)
	}

	// Without the request's access, nor as the system, a protected table refuses: it fails closed.
	err := database.InTenant(ctx, pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT 1 FROM recordaccesstest.things`)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || !strings.Contains(pgErr.Message, "no reach") {
		t.Errorf("no reach set: %v, want refused", err)
	}

	// Writes stay in reach: Ann edits her own, can't hand it to Ben and keep editing it, nor edit Ben's; holding
	// assign, she may hand it on.
	update := func(ctx context.Context, set, where string, args ...any) int64 {
		t.Helper()
		var n int64
		err := database.InTenant(ctx, pool, acme, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE recordaccesstest.things SET `+set+` WHERE `+where, args...)
			n = tag.RowsAffected()
			return err
		})
		if err != nil {
			if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "42501" {
				return -1
			}
			t.Fatalf("updating: %v", err)
		}
		return n
	}
	editor := as(ctx, ann, nil, map[access.Action]access.Reach{access.Read: access.All, access.Edit: access.Own})
	if n := update(editor, "name = name", "name = 'ann''s'"); n != 1 {
		t.Errorf("Ann editing her own: %d rows", n)
	}
	if n := update(editor, "name = name", "name = 'ben''s'"); n != 0 {
		t.Errorf("Ann editing Ben's: %d rows, want none", n)
	}
	if n := update(editor, "owner_id = $1", "name = 'ann''s'", ben); n != -1 {
		t.Errorf("Ann handing hers to Ben: %d, want refused", n)
	}
	assigner := as(ctx, ann, nil, map[access.Action]access.Reach{access.Read: access.All, access.Edit: access.Own,
		access.Assign: access.Own})
	if n := update(assigner, "owner_id = $1", "name = 'ann''s'", ben); n != 1 {
		t.Errorf("Ann, who may assign, handing hers to Ben: %d rows", n)
	}

	// Deleting needs delete's reach; a share never gives it.
	deleter := as(ctx, ann, nil, map[access.Action]access.Reach{access.Read: access.Own, access.Delete: access.Own})
	err = database.InTenant(deleter, pool, acme, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM recordaccesstest.things WHERE id = $1`, shared)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("Ann deleting what's shared with her: %d rows", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The settings a transaction carries name only protected objects, and only the actions the policies ask about.
func TestSettings(t *testing.T) {
	t.Parallel()
	user, team := uuid.NewV7(), uuid.NewV7()
	a := access.Compile(auth.Membership{Role: auth.RoleMember, Teams: []uuid.UUID{team}})
	a.User = user
	s := a.Settings()
	if s.Member != user.String() || s.Teams != "{"+team.String()+"}" {
		t.Errorf("member and teams: %+v", s)
	}
	if !strings.Contains(s.Reach, `"read":{"own":["testrl.thing"]}`) || strings.Contains(s.Reach, "share") ||
		strings.Contains(s.Reach, "create") {
		t.Errorf("reach: %s", s.Reach)
	}
	if _, ok := access.SettingsFrom(t.Context()); ok {
		t.Error("settings from a context with no access")
	}
}

// Sharing: a record is listed and shared by who may read it and edit it; a share to read lets its member read it,
// never edit it or share it on; one to edit lets them edit it; taken back, it's gone.
func TestShares(t *testing.T) {
	t.Parallel()
	pool := open(t)
	ctx := t.Context()
	acme := uuid.NewV7()
	ann, ben := uuid.NewV7(), uuid.NewV7()
	var annsID uuid.UUID
	err := database.InTenant(access.AsSystem(ctx), pool, acme, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO recordaccesstest.things (name, owner_id) VALUES ('ann''s', $1)
			RETURNING id`, ann).Scan(&annsID)
	})
	if err != nil {
		t.Fatal(err)
	}
	own := map[access.Action]access.Reach{access.Read: access.Own, access.Edit: access.Own}
	asAnn, asBen := as(ctx, ann, nil, own), as(ctx, ben, nil, own)
	shares := recordaccess.For(pool, object)
	status := func(err error) int {
		if se, ok := errors.AsType[huma.StatusError](err); ok {
			return se.GetStatus()
		}
		if err != nil {
			t.Fatalf("unexpected: %v", err)
		}
		return 0
	}
	page := httpapi.Page{Limit: 25}
	if _, _, err := shares.List(asBen, acme, annsID, "thing", page); status(err) != 404 {
		t.Errorf("Ben listing Ann's shares: %v, want 404", err)
	}
	benID := typeid.UserID(ben)
	sh, err := shares.Create(asAnn, acme, annsID, ann, "thing", recordaccess.NewShare{UserID: &benID, Access: "read"})
	if err != nil || sh.UserID == nil || *sh.UserID != benID {
		t.Fatalf("Ann sharing hers with Ben: %+v %v", sh, err)
	}
	if got := seen(asBen, t, pool, acme); !slices.Equal(got, []string{"ann's"}) {
		t.Errorf("Ben, shared it to read: %v", got)
	}
	if _, err := shares.Create(asBen, acme, annsID, ben, "thing", recordaccess.NewShare{UserID: &benID,
		Access: "edit"}); status(err) != 403 {
		t.Errorf("Ben, who may read it, sharing it on to edit: %v, want 403", err)
	}
	list, _, err := shares.List(asBen, acme, annsID, "thing", page)
	if err != nil || len(list) != 1 {
		t.Errorf("Ben listing who it's shared with: %v %v", list, err)
	}
	if _, err := shares.Create(asAnn, acme, annsID, ann, "thing", recordaccess.NewShare{UserID: &benID,
		Access: "edit"}); err != nil {
		t.Fatalf("Ann letting Ben edit it: %v", err)
	}
	if err := shares.Delete(asBen, acme, annsID, uuid.NewV7(), "thing"); status(err) != 404 {
		t.Errorf("Ben, who may edit it now, taking back a share there isn't: %v, want 404", err)
	}
	if err := shares.Delete(asAnn, acme, annsID, sh.ID.UUID(), "thing"); err != nil {
		t.Fatalf("Ann taking it back: %v", err)
	}
	if got := seen(asBen, t, pool, acme); len(got) != 0 {
		t.Errorf("Ben, after: %v", got)
	}
	if _, err := shares.Create(asAnn, acme, annsID, ann, "thing", recordaccess.NewShare{Access: "read"}); status(err) != 422 {
		t.Errorf("a share with nobody: %v, want 422", err)
	}
}
