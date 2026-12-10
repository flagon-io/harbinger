package tenants_test

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// seededAccounts are four people in two workspaces no other test or run uses (the test database is shared, so never
// seed.Accounts): someone new, an owner and a member of the first, and someone in both.
func seededAccounts() (accounts []seed.Account, first seed.Workspace) {
	first = seed.Workspace{ID: typeid.WorkspaceID(uuid.NewV7()), Name: "First Seeded", Slug: slug("first")}
	second := seed.Workspace{ID: typeid.WorkspaceID(uuid.NewV7()), Name: "Second Seeded", Slug: slug("second")}
	return []seed.Account{
		{ID: typeid.UserID(uuid.NewV7()), Name: "New"},
		{ID: typeid.UserID(uuid.NewV7()), Name: "Owner", Memberships: []seed.Membership{{Workspace: first, Role: auth.RoleOwner}}},
		{ID: typeid.UserID(uuid.NewV7()), Name: "Member", Memberships: []seed.Membership{{Workspace: first, Role: auth.RoleMember}}},
		{ID: typeid.UserID(uuid.NewV7()), Name: "Both", Memberships: []seed.Membership{
			{Workspace: second, Role: auth.RoleOwner}, {Workspace: first, Role: auth.RoleAdmin}}},
	}, first
}

func (a *api) seed(mode seed.Mode, accounts []seed.Account) {
	a.t.Helper()
	if err := a.svc.Seed(a.t.Context(), mode, accounts); err != nil {
		a.t.Fatalf("seeding (%s): %v", mode, err)
	}
}

// holds is what user's list of workspaces says they're in: "slug:role" each, sorted.
func (a *api) holds(user uuid.UUID) []string {
	a.t.Helper()
	rec := a.do(user, http.MethodGet, "/workspaces", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("listing %s's workspaces: %d %s", user, rec.Code, rec.Body)
	}
	var list []tenants.Workspace
	decode(a.t, rec, &list)
	held := []string{}
	for _, w := range list {
		held = append(held, w.Slug+":"+string(w.Role))
	}
	slices.Sort(held)
	return held
}

// written is what an account holds as written.
func written(acct seed.Account) []string {
	held := []string{}
	for _, m := range acct.Memberships {
		held = append(held, m.Workspace.Slug+":"+string(m.Role))
	}
	slices.Sort(held)
	return held
}

func (a *api) setRole(workspace, user uuid.UUID, role auth.Role) {
	a.t.Helper()
	err := database.InTenant(a.t.Context(), a.db, workspace, func(tx pgx.Tx) error {
		_, err := tx.Exec(a.t.Context(), `UPDATE tenants.memberships SET role = $1 WHERE user_id = $2`, role, user)
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
}

// Seeded, each person is in the workspaces written, in the roles written, and sees the other workspace nowhere.
// Seeding what's missing again leaves what's changed since as it is: a role, and a workspace someone made.
func TestSeedMissingTwiceIsANoOp(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts, first := seededAccounts()
	newcomer, member := accounts[0], accounts[2]
	a.seed(seed.Missing, accounts)
	for _, acct := range accounts {
		if got, want := a.holds(acct.ID.UUID()), written(acct); !slices.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", acct.Name, got, want)
		}
	}

	a.setRole(first.ID.UUID(), member.ID.UUID(), auth.RoleAdmin)
	own := a.create(newcomer.ID.UUID(), "Made Since", slug("made"))
	a.seed(seed.Missing, accounts)
	if got := a.holds(member.ID.UUID()); !slices.Equal(got, []string{first.Slug + ":admin"}) {
		t.Errorf("a changed role after seeding what's missing: %v, want it left as it was", got)
	}
	if got := a.holds(newcomer.ID.UUID()); !slices.Equal(got, []string{own.Slug + ":owner"}) {
		t.Errorf("a workspace made since, after seeding what's missing: %v, want it left", got)
	}
}

// Resetting puts every membership back as written: a changed role restored, someone added since taken out, and a
// seeded person out of a workspace they made since, which stays, with nobody in it. Nobody else is touched.
func TestSeedResetRestoresMemberships(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts, first := seededAccounts()
	newcomer, member := accounts[0], accounts[2]
	a.seed(seed.Reset, accounts)
	a.setRole(first.ID.UUID(), member.ID.UUID(), auth.RoleOwner)
	stranger := uuid.NewV7()
	err := database.InTenant(t.Context(), a.db, first.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO tenants.memberships (user_id, role) VALUES ($1, 'member')`, stranger)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	a.create(newcomer.ID.UUID(), "Made Since", slug("made"))
	outsider := uuid.NewV7()
	theirs := a.create(outsider, "Someone Else's", slug("else"))

	a.seed(seed.Reset, accounts)
	for _, acct := range accounts {
		if got, want := a.holds(acct.ID.UUID()), written(acct); !slices.Equal(got, want) {
			t.Errorf("%s after a reset holds %v, want %v", acct.Name, got, want)
		}
	}
	if got := a.holds(stranger); len(got) != 0 {
		t.Errorf("someone added to a seeded workspace, after a reset: %v, want out of it", got)
	}
	if got := a.holds(outsider); !slices.Equal(got, []string{theirs.Slug + ":owner"}) {
		t.Errorf("someone else after a reset: %v, want untouched", got)
	}
}

// Resetting a seeded workspace that moved since puts it back at its written slug, though that slug was held for it
// while it redirected, and leaves the slug it moved to free for anyone.
func TestSeedResetTakesBackAMovedSlug(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts, first := seededAccounts()
	owner := accounts[1]
	a.seed(seed.Reset, accounts)
	moved := slug("moved")
	if rec := a.do(owner.ID.UUID(), http.MethodPatch, "/workspaces/"+first.ID.String(), `{"slug":"`+moved+`"}`); rec.Code != 200 {
		t.Fatalf("moving it: %d %s", rec.Code, rec.Body)
	}

	a.seed(seed.Reset, accounts)
	if got := a.holds(owner.ID.UUID()); !slices.Equal(got, []string{first.Slug + ":owner"}) {
		t.Errorf("after a reset: %v, want it back at %s", got, first.Slug)
	}
	if w := a.create(uuid.NewV7(), "Taking It", moved); w.Slug != moved {
		t.Errorf("the slug it had moved to, after a reset: %+v, want it free", w)
	}
}

// Two seedings at once take turns and both finish; a slug that's another workspace's is never taken from it.
func TestSeedConcurrentlyAndRefuses(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts, _ := seededAccounts()
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() {
			mode := seed.Reset
			if i%2 == 1 {
				mode = seed.Missing
			}
			errs[i] = a.svc.Seed(t.Context(), mode, accounts)
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("seeding at once, %d: %v", i, err)
		}
	}

	owner := uuid.NewV7()
	taken := a.create(owner, "Taken", slug("taken"))
	thief := []seed.Account{{ID: typeid.UserID(uuid.NewV7()), Memberships: []seed.Membership{{Role: auth.RoleOwner,
		Workspace: seed.Workspace{ID: typeid.WorkspaceID(uuid.NewV7()), Name: "Thief", Slug: taken.Slug}}}}}
	err := a.svc.Seed(t.Context(), seed.Reset, thief)
	if err == nil || !strings.Contains(err.Error(), "another workspace's") {
		t.Errorf("another workspace's slug: %v, want a refusal", err)
	}
	if got := a.holds(owner); !slices.Equal(got, []string{taken.Slug + ":owner"}) {
		t.Errorf("the slug's owner after a refused seeding: %v", got)
	}
}
