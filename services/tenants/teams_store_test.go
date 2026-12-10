package tenants_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A team, and who's in it, are its workspace's alone: seen and written from it, never from another workspace, nor as
// a person, nor as no one. A team's member is a member of its workspace, and stops being one with their membership.
func TestTeamsAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob, dan := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme")).ID.UUID()
	globex := a.create(bob, "Globex", slug("globex")).ID.UUID()
	inTenant := func(id uuid.UUID, fn func(tx pgx.Tx, q *store.Queries) error) error {
		return database.InTenant(t.Context(), a.db, id, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
	}

	var design store.TenantsTeam
	err := inTenant(acme, func(_ pgx.Tx, q *store.Queries) (err error) {
		if err := q.AddMember(t.Context(), store.AddMemberParams{UserID: dan, Role: "member"}); err != nil {
			return err
		}
		if design, err = q.CreateTeam(t.Context(), store.CreateTeamParams{Slug: "design", Name: "Design"}); err != nil {
			return err
		}
		_, err = q.AddTeamMember(t.Context(), store.AddTeamMemberParams{TeamID: design.ID, UserID: dan,
			Role: "maintainer"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// Another workspace may have a team at the same address: slugs are unique in a workspace, not across them.
	if err := inTenant(globex, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.CreateTeam(t.Context(), store.CreateTeamParams{Slug: "design", Name: "Design"})
		return err
	}); err != nil {
		t.Fatalf("Globex's own design team: %v", err)
	}

	count := func(in func(func(pgx.Tx) error) error, table string) (n int, err error) {
		err = in(func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.`+table).Scan(&n)
		})
		return n, err
	}
	tenant := func(id uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.InTenant(t.Context(), a.db, id, fn) }
	}
	asUser := func(id uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.AsUser(t.Context(), a.db, id, fn) }
	}
	for name, tc := range map[string]struct {
		in           func(func(pgx.Tx) error) error
		teams, inOne int
	}{
		"Acme":                         {tenant(acme), 1, 1},
		"Globex":                       {tenant(globex), 1, 0},
		"Dan, as himself":              {asUser(dan), 0, 0},
		"Alice, its owner, as herself": {asUser(alice), 0, 0},
	} {
		if n, err := count(tc.in, "teams"); err != nil || n != tc.teams {
			t.Errorf("%s: saw %d teams (%v), want %d", name, n, err, tc.teams)
		}
		if n, err := count(tc.in, "team_members"); err != nil || n != tc.inOne {
			t.Errorf("%s: saw %d team members (%v), want %d", name, n, err, tc.inOne)
		}
	}
	for _, table := range []string{"teams", "team_members"} {
		if _, err := count(func(fn func(pgx.Tx) error) error { return pgx.BeginFunc(t.Context(), a.db, fn) },
			table); err == nil {
			t.Errorf("as no one: saw %s, want an error", table)
		}
	}

	// From Globex, Acme's team can't be changed, deleted or joined, and nothing can be written as Acme's.
	err = inTenant(globex, func(_ pgx.Tx, q *store.Queries) error {
		name := "Taken"
		if _, err := q.UpdateTeam(t.Context(), store.UpdateTeamParams{ID: design.ID, Name: &name}); !errors.Is(err,
			pgx.ErrNoRows) {
			t.Errorf("renaming Acme's team from Globex: %v, want no rows", err)
		}
		if n, err := q.DeleteTeam(t.Context(), store.DeleteTeamParams{ID: design.ID}); err != nil || n != 0 {
			t.Errorf("deleting Acme's team from Globex: %d %v, want none", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"a team as Acme's": `INSERT INTO tenants.teams (tenant_id, slug, name) VALUES ($1, 'sneaky', 'Sneaky')`,
		"a member into Acme's": `INSERT INTO tenants.team_members (tenant_id, team_id, user_id, role) VALUES ($1, '` +
			design.ID.String() + `', '` + bob.String() + `', 'member')`,
	} {
		err := inTenant(globex, func(tx pgx.Tx, _ *store.Queries) error {
			_, err := tx.Exec(t.Context(), stmt, acme)
			return err
		})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "42501" {
			t.Errorf("writing %s from Globex: %v, want refused by its policy", name, err)
		}
	}
	// Bob isn't in Acme, so he can't be in its team, from Acme itself either.
	err = inTenant(acme, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.AddTeamMember(t.Context(), store.AddTeamMemberParams{TeamID: design.ID, UserID: bob,
			Role: "member"})
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok ||
		pgErr.ConstraintName != "team_members_tenant_id_user_id_fkey" {
		t.Errorf("adding someone outside Acme to its team: %v, want team_members_tenant_id_user_id_fkey", err)
	}

	// Dan leaving Acme takes him out of its team in the same statement.
	err = inTenant(acme, func(_ pgx.Tx, q *store.Queries) error {
		if _, err := q.RemoveMember(t.Context(), dan); err != nil {
			return err
		}
		team, err := q.Team(t.Context(), store.TeamParams{ID: design.ID, UserID: dan})
		if err != nil {
			return err
		}
		if team.MemberCount != 0 || team.CallerRole != nil {
			t.Errorf("Acme's team once Dan has left: %+v, want nobody in it", team)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
