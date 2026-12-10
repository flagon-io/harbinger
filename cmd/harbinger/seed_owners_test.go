package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// accountState is what's a real owner's own: their name, password, addresses and sessions, which seeding never
// touches.
type accountState struct {
	Name     string
	Hash     string
	Emails   string
	Sessions string
}

func (a *platformAPI) accountState(t *testing.T, user uuid.UUID) accountState {
	t.Helper()
	var s accountState
	tx, err := a.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	err = tx.QueryRow(t.Context(), `SELECT coalesce(u.name, ''), p.hash,
		(SELECT string_agg(email || ':' || is_primary, ',' ORDER BY email) FROM identity.emails WHERE user_id = u.id),
		(SELECT string_agg(token_hash::text || ':' || expires_at::text, ',' ORDER BY id) FROM identity.sessions
		 WHERE user_id = u.id)
		FROM identity.users u JOIN identity.passwords p ON p.user_id = u.id WHERE u.id = $1`, user).
		Scan(&s.Name, &s.Hash, &s.Emails, &s.Sessions)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// roles is everyone in a workspace with their role, "id:role", sorted.
func (a *platformAPI) roles(t *testing.T, w seed.Workspace) []string {
	t.Helper()
	var out []string
	err := database.InTenant(t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT user_id::text || ':' || role FROM tenants.memberships ORDER BY 1`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ownerInvitation is a workspace's invitations: to an address, as what, from whom, sent when.
type ownerInvitation struct {
	Email     string
	Role      string
	InvitedBy uuid.UUID
	SentAt    time.Time
	ExpiresAt time.Time
}

func (a *platformAPI) workspaceInvitations(t *testing.T, w seed.Workspace) []ownerInvitation {
	t.Helper()
	var out []ownerInvitation
	err := database.InTenant(t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT coalesce(email, ''), role, invited_by, sent_at, expires_at
			FROM tenants.invitations WHERE tenant_id = $1 ORDER BY id`, w.ID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ownerInvitation])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The real owners (SEED_WORKSPACE_OWNERS) of one of two seeded workspaces: someone with an account is made its owner,
// demoted or not, every run, and a reset keeps them, their account (name, password, addresses, sessions) untouched and
// their session still theirs. An address nobody has gets one invitation to own it, from its seeded owner, never made
// again or sent again by later runs; once its person signs up, the next run makes them an owner and the invitation is
// gone. The other workspace has none of it.
func TestSeedRealOwners(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	ours, other := workspace("Ours"), workspace("Other")
	inviter := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Inviter", Email: address("inviter"),
		Password: "a-test-password-of-length", Memberships: []seed.Membership{{Workspace: ours, Role: auth.RoleOwner}}}
	theirs := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Theirs", Email: address("theirs"),
		Password: "a-test-password-of-length", Memberships: []seed.Membership{{Workspace: other, Role: auth.RoleOwner}}}
	accounts := []seed.Account{inviter, theirs}
	own := a.seedAccount(t, "Real", address("real"))
	if rec := a.do(own.Token, http.MethodPatch, "/users/me", `{"name":"Their Own Name"}`); rec.Code != http.StatusOK {
		t.Fatalf("naming themselves: %d %s", rec.Code, rec.Body)
	}
	later := address("later")
	owners := a.p.tenants.Seeder(seed.Owners{Workspace: ours, InvitedBy: inviter,
		Emails: []string{strings.ToUpper(own.Email), later}})
	run := func(mode seed.Mode) {
		t.Helper()
		if err := seed.Run(t.Context(), config.EnvTest, mode, accounts, a.p.identity, owners); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}

	before := a.accountState(t, own.ID.UUID())
	run(seed.Missing)
	invited := a.workspaceInvitations(t, ours)
	if len(invited) != 1 || invited[0].Email != later || invited[0].Role != "owner" ||
		invited[0].InvitedBy != inviter.ID.UUID() {
		t.Fatalf("our invitations: %+v, want one to own it, to the address with no account, from its seeded owner",
			invited)
	}
	if owners.Owners != 1 || owners.Invited != 1 {
		t.Errorf("counted %d owners, %d invited: want 1 and 1", owners.Owners, owners.Invited)
	}
	want := []string{inviter.ID.UUID().String() + ":owner", own.ID.UUID().String() + ":owner"}
	slices.Sort(want)
	for i, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing, seed.Reset} {
		if i == 1 || i == 3 { // demoted, and someone else added: reset puts it back, but keeps the real owner
			a.setRole(t, ours, own.ID.UUID(), auth.RoleMember)
		}
		run(mode)
		if got := a.roles(t, ours); !slices.Equal(got, want) {
			t.Errorf("run %d (%s): ours has %v, want %v", i+2, mode, got, want)
		}
		if got := a.workspaceInvitations(t, ours); !slices.EqualFunc(got, invited, sameInvitation) {
			t.Errorf("run %d (%s): our invitations %+v, want the one there was, as it was", i+2, mode, got)
		}
		if got := a.accountState(t, own.ID.UUID()); got != before {
			t.Errorf("run %d (%s): their account %+v, want it untouched: %+v", i+2, mode, got, before)
		}
	}
	rec := a.do(own.Token, http.MethodGet, "/workspaces", "")
	var list []tenants.Workspace
	decodeJSON(t, rec, &list)
	if rec.Code != http.StatusOK || len(list) != 1 || list[0].ID != ours.ID || list[0].Role != auth.RoleOwner {
		t.Errorf("their own session, after seeding: %d %+v, want it working, an owner of ours alone", rec.Code, list)
	}
	if got := a.roles(t, other); !slices.Equal(got, []string{theirs.ID.UUID().String() + ":owner"}) {
		t.Errorf("the other workspace has %v, want its seeded owner alone", got)
	}
	if got := a.workspaceInvitations(t, other); len(got) != 0 {
		t.Errorf("the other workspace's invitations: %+v, want none", got)
	}

	// The invited address signs up: the next run makes them an owner, their invitation gone.
	signedUp := a.seedAccount(t, "Later", later)
	run(seed.Missing)
	want = append(want, signedUp.ID.UUID().String()+":owner")
	slices.Sort(want)
	if got := a.roles(t, ours); !slices.Equal(got, want) {
		t.Errorf("once they've signed up, ours has %v, want %v", got, want)
	}
	if got := a.workspaceInvitations(t, ours); len(got) != 0 {
		t.Errorf("once they're in, our invitations: %+v, want none", got)
	}
	if owners.Owners != 2 || owners.Invited != 0 {
		t.Errorf("counted %d owners, %d invited: want 2 and 0", owners.Owners, owners.Invited)
	}
	if got := a.roles(t, other); !slices.Equal(got, []string{theirs.ID.UUID().String() + ":owner"}) {
		t.Errorf("the other workspace has %v, want its seeded owner alone", got)
	}
}

func (a *platformAPI) setRole(t *testing.T, w seed.Workspace, user uuid.UUID, role auth.Role) {
	t.Helper()
	err := database.InTenant(t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `UPDATE tenants.memberships SET role = $1 WHERE user_id = $2`, role,
			user); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `INSERT INTO tenants.memberships (user_id, role) VALUES ($1, 'member')`,
			uuid.NewV7())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A real owner's workspace must be one the seed makes, and their inviter its seeded owner: anything else is refused
// before anything is written.
func TestSeedRealOwnersRefusesAWorkspaceNotSeeded(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	ours, elsewhere := workspace("Ours"), workspace("Elsewhere")
	owner := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Owner", Email: address("owner"), Password: "a-test-password-of-length",
		Memberships: []seed.Membership{{Workspace: ours, Role: auth.RoleOwner}}}
	member := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Member", Email: address("member"),
		Password: "a-test-password-of-length", Memberships: []seed.Membership{{Workspace: ours, Role: auth.RoleMember}}}
	for name, owners := range map[string]seed.Owners{
		"a workspace not seeded": {Workspace: elsewhere, InvitedBy: owner, Emails: []string{address("real")}},
		"a member inviting":      {Workspace: ours, InvitedBy: member, Emails: []string{address("real")}},
	} {
		err := seed.Run(t.Context(), config.EnvTest, seed.Missing, []seed.Account{owner, member}, a.p.identity,
			a.p.tenants.Seeder(owners))
		if err == nil {
			t.Errorf("%s: want refused", name)
		}
	}
	if got := a.roles(t, ours); len(got) != 0 {
		t.Errorf("ours has %v, want nothing written", got)
	}
}

func sameInvitation(a, b ownerInvitation) bool {
	return a.Email == b.Email && a.Role == b.Role && a.InvitedBy == b.InvitedBy && a.SentAt.Equal(b.SentAt) &&
		a.ExpiresAt.Equal(b.ExpiresAt)
}

// A sample workspace, as the demo is seeded: labelled sample data, with made-up people who have no password, and the
// real owners owning it beside the other workspace they own, in one seeding. Another workspace isn't sample data.
func TestSeedASampleWorkspace(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	ours, sample := workspace("Ours"), workspace("Sample")
	sample.SampleData = true
	owner := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Owner", Email: address("owner"),
		Password: "a-test-password-of-length", Memberships: []seed.Membership{{Workspace: ours, Role: auth.RoleOwner},
			{Workspace: sample, Role: auth.RoleOwner}}}
	madeUp := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: "Made Up", Email: "made.up-" + uuid.NewV7().String() +
		"@example.com", Sample: true, Memberships: []seed.Membership{{Workspace: sample, Role: auth.RoleMember}}}
	own := a.seedAccount(t, "Real", address("real"))
	owners := a.p.tenants.Seeder(seed.Owners{Workspace: ours, InvitedBy: owner, Emails: []string{own.Email}},
		seed.Owners{Workspace: sample, InvitedBy: owner, Emails: []string{own.Email}})
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset} {
		if err := seed.Run(t.Context(), config.EnvTest, mode, []seed.Account{owner, madeUp}, a.p.identity,
			owners); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
		if owners.Owners != 2 {
			t.Errorf("%s: counted %d owners, want them in both", mode, owners.Owners)
		}
	}
	rec := a.do(own.Token, http.MethodGet, "/workspaces", "")
	var list []tenants.Workspace
	decodeJSON(t, rec, &list)
	got := map[typeid.WorkspaceID]bool{}
	for _, w := range list {
		if w.Role != auth.RoleOwner {
			t.Errorf("%s: %s, want owner", w.Slug, w.Role)
		}
		got[w.ID] = w.SampleData
	}
	if len(got) != 2 || !got[sample.ID] || got[ours.ID] {
		t.Errorf("their workspaces: %+v, want both, the sample one alone labelled sample data", list)
	}
	var passwords int
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM identity.passwords WHERE user_id = $1`,
			madeUp.ID.UUID()).Scan(&passwords)
	})
	if err != nil || passwords != 0 {
		t.Errorf("the made-up person has %d passwords (%v), want none", passwords, err)
	}
	if err := a.p.identity.Seed(t.Context(), seed.Missing, []seed.Account{{ID: typeid.UserID(uuid.NewV7()),
		Name: "Half", Email: address("half"), Sample: true, Password: "a-test-password-of-length"}}); err == nil {
		t.Error("a sample person with a password: want refused")
	}
}
