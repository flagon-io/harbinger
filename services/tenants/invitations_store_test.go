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

// An invitation is its workspace's, and the invited person's: seen from its workspace, by the account it names, or by
// someone who has verified the address it names; never from another workspace, by anyone else, or by no one at all.
// The invited person sees the workspace's name through it, may decline it, and may write nothing else.
func TestInvitationsAreTheirWorkspacesAndInvitees(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob, invitee, stranger := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	acme := uuid.MustParse(a.create(alice, "Acme", slug("acme")).ID)
	globex := uuid.MustParse(a.create(bob, "Globex", slug("globex")).ID)
	address := "Invitee-" + uuid.NewV7().String() + "@example.com"

	var byEmail, byAccount store.TenantsInvitation
	err := database.InTenant(t.Context(), a.db, acme, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if byEmail, err = q.CreateInvitation(t.Context(), store.CreateInvitationParams{Email: &address,
			Role: "member", InvitedBy: alice}); err != nil {
			return err
		}
		byAccount, err = q.CreateInvitation(t.Context(), store.CreateInvitationParams{UserID: &invitee,
			Role: "admin", InvitedBy: alice})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if byEmail.ExpiresAt.Sub(byEmail.SentAt).Hours() != 7*24 {
		t.Errorf("expires %v after it was sent, want 7 days", byEmail.ExpiresAt.Sub(byEmail.SentAt))
	}

	count := func(ctx func(func(pgx.Tx) error) error) (n int, err error) {
		err = ctx(func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.invitations`).Scan(&n)
		})
		return n, err
	}
	inTenant := func(id uuid.UUID) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return database.InTenant(t.Context(), a.db, id, fn) }
	}
	asUser := func(id uuid.UUID, emails ...string) func(func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error {
			return database.AsUser(t.Context(), a.db, id, func(tx pgx.Tx) error {
				if err := store.New(tx).SetUserEmails(t.Context(), emails); err != nil {
					return err
				}
				return fn(tx)
			})
		}
	}
	lower := "invitee-" + address[len("Invitee-"):]
	for name, tc := range map[string]struct {
		ctx  func(func(pgx.Tx) error) error
		want int
	}{
		"its workspace":                           {inTenant(acme), 2},
		"another workspace":                       {inTenant(globex), 0},
		"the invited account":                     {asUser(invitee), 1},
		"the invited address, however it's cased": {asUser(stranger, lower), 1},
		"both":                       {asUser(invitee, lower), 2},
		"someone else":               {asUser(stranger, "someone@example.com"), 0},
		"the inviter, as themselves": {asUser(alice), 0},
	} {
		if n, err := count(tc.ctx); err != nil || n != tc.want {
			t.Errorf("%s: saw %d (%v), want %d", name, n, err, tc.want)
		}
	}
	if _, err := count(func(fn func(pgx.Tx) error) error { return pgx.BeginFunc(t.Context(), a.db, fn) }); err == nil {
		t.Error("as no one: saw invitations, want an error")
	}

	// The invited person reads the workspace's name through their invitation, and nothing of a workspace that hasn't
	// invited them.
	err = asUser(invitee)(func(tx pgx.Tx) error {
		rows, err := store.New(tx).InviteeInvitations(t.Context(), store.InviteeInvitationsParams{UserID: invitee,
			Emails: []string{}, RowLimit: 10})
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].ID != byAccount.ID || rows[0].WorkspaceName != "Acme" {
			t.Errorf("the invitee's invitations: %+v, want Acme's", rows)
		}
		var others int
		if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.workspaces WHERE id = $1`, globex).
			Scan(&others); err != nil || others != 0 {
			t.Errorf("a workspace that hasn't invited them: %d (%v)", others, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// They may decline it, and may not write one, or change one.
	err = asUser(invitee)(func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.invitations SET role = 'owner' WHERE id = $1`, byAccount.ID)
		return err
	})
	if err == nil {
		t.Error("the invitee changed their invitation's role")
	}
	var declined int64
	err = asUser(invitee)(func(tx pgx.Tx) (err error) {
		declined, err = store.New(tx).DeleteInvitation(t.Context(), byAccount.ID)
		return err
	})
	if err != nil || declined != 1 {
		t.Errorf("declining: %d (%v), want 1", declined, err)
	}
	// Another workspace can't remove one.
	var removed int64
	err = inTenant(globex)(func(tx pgx.Tx) (err error) {
		removed, err = store.New(tx).DeleteInvitation(t.Context(), byEmail.ID)
		return err
	})
	if err != nil || removed != 0 {
		t.Errorf("another workspace removing one: %d (%v), want 0", removed, err)
	}

	// One invitation to a workspace for an address, however it's cased.
	upper := "INVITEE-" + address[len("Invitee-"):]
	err = inTenant(acme)(func(tx pgx.Tx) error {
		_, err := store.New(tx).CreateInvitation(t.Context(), store.CreateInvitationParams{Email: &upper,
			Role: "member", InvitedBy: alice})
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "invitations_tenant_id_email_key" {
		t.Errorf("a second invitation to the address: %v, want invitations_tenant_id_email_key", err)
	}
}

// A workspace always has an owner: its last can't be demoted or removed, even by a query that skips the code's
// checks; deleting the workspace takes its memberships, invitations and old slugs with it.
func TestAWorkspaceKeepsAnOwner(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := uuid.MustParse(a.create(alice, "Acme", slug("acme")).ID)
	inAcme := func(fn func(q *store.Queries) error) error {
		return database.InTenant(t.Context(), a.db, acme, func(tx pgx.Tx) error { return fn(store.New(tx)) })
	}
	isOwnerCheck := func(err error) bool {
		pgErr, ok := errors.AsType[*pgconn.PgError](err)
		return ok && pgErr.ConstraintName == "memberships_owner_check"
	}

	if err := inAcme(func(q *store.Queries) error {
		_, err := q.SetRole(t.Context(), store.SetRoleParams{UserID: alice, Role: "admin"})
		return err
	}); !isOwnerCheck(err) {
		t.Errorf("demoting the last owner: %v, want memberships_owner_check", err)
	}
	if err := inAcme(func(q *store.Queries) error {
		_, err := q.RemoveMember(t.Context(), alice)
		return err
	}); !isOwnerCheck(err) {
		t.Errorf("removing the last owner: %v, want memberships_owner_check", err)
	}
	// With a second owner, the first may step down: what matters is when the transaction ends.
	if err := inAcme(func(q *store.Queries) error {
		if err := q.AddMember(t.Context(), store.AddMemberParams{UserID: bob, Role: "member"}); err != nil {
			return err
		}
		if _, err := q.SetRole(t.Context(), store.SetRoleParams{UserID: alice, Role: "member"}); err != nil {
			return err
		}
		_, err := q.SetRole(t.Context(), store.SetRoleParams{UserID: bob, Role: "owner"})
		return err
	}); err != nil {
		t.Errorf("handing ownership over in one transaction: %v", err)
	}

	if err := inAcme(func(q *store.Queries) error {
		if err := q.KeepSlug(t.Context(), store.KeepSlugParams{OldSlug: slug("old"), CurrentSlug: "x"}); err != nil {
			return err
		}
		_, err := q.CreateInvitation(t.Context(), store.CreateInvitationParams{UserID: &alice, Role: "member",
			InvitedBy: bob})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var deleted int64
	if err := inAcme(func(q *store.Queries) (err error) {
		deleted, err = q.DeleteWorkspace(t.Context())
		return err
	}); err != nil || deleted != 1 {
		t.Fatalf("deleting it: %d (%v)", deleted, err)
	}
	for _, table := range []string{"memberships", "invitations", "slug_redirects", "workspaces"} {
		var n int
		err := database.InTenant(t.Context(), a.db, acme, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.`+table).Scan(&n)
		})
		if err != nil || n != 0 {
			t.Errorf("tenants.%s after deleting it: %d (%v), want none", table, n, err)
		}
	}
}

// A workspace's old slugs are its own: another workspace sees none of them.
func TestOldSlugsAreTheWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := uuid.MustParse(a.create(alice, "Acme", slug("acme")).ID)
	globex := uuid.MustParse(a.create(bob, "Globex", slug("globex")).ID)
	if err := database.InTenant(t.Context(), a.db, acme, func(tx pgx.Tx) error {
		return store.New(tx).KeepSlug(t.Context(), store.KeepSlugParams{OldSlug: slug("old"), CurrentSlug: "x"})
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func(func(pgx.Tx) error) error
		want int
	}{
		{"its workspace", func(fn func(pgx.Tx) error) error { return database.InTenant(t.Context(), a.db, acme, fn) }, 1},
		{"its member", func(fn func(pgx.Tx) error) error { return database.AsUser(t.Context(), a.db, alice, fn) }, 1},
		{"another workspace", func(fn func(pgx.Tx) error) error { return database.InTenant(t.Context(), a.db, globex, fn) }, 0},
		{"another's member", func(fn func(pgx.Tx) error) error { return database.AsUser(t.Context(), a.db, bob, fn) }, 0},
	} {
		var n int
		err := tc.run(func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.slug_redirects`).Scan(&n)
		})
		if err != nil || n != tc.want {
			t.Errorf("%s: saw %d (%v), want %d", tc.name, n, err, tc.want)
		}
	}
}
