package tenants

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Seed implements seed.Seeder: tenants' share of the seeded accounts, the workspaces they're in, by their fixed IDs and
// slugs, and their memberships, with their roles.
//
// seed.Missing makes a workspace or a membership that doesn't exist yet and leaves every one that does as it is.
// seed.Reset puts each seeded workspace back as written, its name and slug, with exactly its seeded members in their
// seeded roles; and takes each seeded person out of every other workspace, so someone brand new is again. A
// workspace one of them made stays, with nobody in it: a workspace can't be deleted yet.
//
// Each workspace is seeded in a transaction of its own, in its own tenant, holding its lock, so two seedings at once
// take turns; each person's other workspaces are left as that person.
func (s *Service) Seed(ctx context.Context, mode seed.Mode, accounts []seed.Account) error {
	_, err := s.seed(ctx, mode, accounts, nil)
	return err
}

// Seeder returns the seed.Seeder that seeds as Seed does, and makes each owners' people owners of its workspace, which
// the seed makes too (seed.Owners), one workspace each: in both modes, a reset keeping them. Each is found by their address through
// identity's client; one no account has proven yet gets a pending invitation to be an owner, from its InvitedBy,
// made once and never sent again, and its person is made an owner by the first seeding after they've signed up. The
// seed sends no mail: they find it among their invitations. Their accounts, and every other workspace, are left as
// they are.
func (s *Service) Seeder(owners ...seed.Owners) *OwnersSeeder {
	return &OwnersSeeder{s: s, owners: owners}
}

// OwnersSeeder is Seeder's seed.Seeder. Once it has seeded, Owners is how many of its owners have an account, each
// now an owner, and Invited how many addresses have a pending invitation instead, over every workspace: counts, never
// who.
type OwnersSeeder struct {
	s       *Service
	owners  []seed.Owners
	Owners  int
	Invited int
}

// Seed implements seed.Seeder.
func (o *OwnersSeeder) Seed(ctx context.Context, mode seed.Mode, accounts []seed.Account) error {
	found, err := o.s.seed(ctx, mode, accounts, o.owners)
	o.Owners, o.Invited = 0, 0
	for _, r := range found {
		o.Owners, o.Invited = o.Owners+len(r.owners), o.Invited+len(r.invite)
	}
	return err
}

// realOwners are a seeded workspace's real owners (seed.Owners): those with an account, by ID, and the addresses
// nobody's account has proven yet, to invite, from inviter.
type realOwners struct {
	owners  []uuid.UUID
	emails  []string // the owners' own addresses, for their invitations, gone once they're in
	invite  []string
	inviter uuid.UUID
}

// findOwners finds owners' people through identity, refusing owners whose workspace isn't among workspaces, or whose
// inviter isn't an owner the seed makes there.
func (s *Service) findOwners(ctx context.Context, owners seed.Owners, accounts []seed.Account,
	members map[uuid.UUID][]member) (realOwners, error) {
	r := realOwners{inviter: owners.InvitedBy.ID.UUID()}
	if len(owners.Emails) == 0 {
		return r, nil
	}
	if _, ok := members[owners.Workspace.ID.UUID()]; !ok {
		return r, fmt.Errorf("seeding %s's owners: it isn't a seeded workspace", owners.Workspace.Slug)
	}
	if !slices.Contains(members[owners.Workspace.ID.UUID()], member{user: r.inviter, role: auth.RoleOwner}) {
		return r, fmt.Errorf("seeding %s's owners: the inviter isn't a seeded owner of it", owners.Workspace.Slug)
	}
	if s.people == nil {
		return r, errors.New("tenants: no identity client to find real owners with (WithPeople)")
	}
	seeded := map[uuid.UUID]bool{}
	for _, a := range accounts {
		seeded[a.ID.UUID()] = true
	}
	for i, email := range owners.Emails {
		id, err := s.people.PersonByEmail(ctx, email)
		switch {
		case errors.Is(err, client.ErrNoPerson):
			r.invite = append(r.invite, email)
		case err != nil:
			return r, fmt.Errorf("seeding %s's owner %d: %w", owners.Workspace.Slug, i+1, err)
		case seeded[id]:
			return r, fmt.Errorf("seeding %s's owner %d: the address is a seeded account's", owners.Workspace.Slug, i+1)
		case !slices.Contains(r.owners, id): // two addresses of one person: once
			r.owners = append(r.owners, id)
			r.emails = append(r.emails, email)
		default:
			r.emails = append(r.emails, email)
		}
	}
	return r, nil
}

func (s *Service) seed(ctx context.Context, mode seed.Mode, accounts []seed.Account,
	owners []seed.Owners) (map[uuid.UUID]realOwners, error) {
	var workspaces []seed.Workspace
	members := map[uuid.UUID][]member{}
	for _, a := range accounts {
		for _, m := range a.Memberships {
			if _, seen := members[m.Workspace.ID.UUID()]; !seen {
				workspaces = append(workspaces, m.Workspace)
			}
			members[m.Workspace.ID.UUID()] = append(members[m.Workspace.ID.UUID()], member{user: a.ID.UUID(), role: m.Role})
		}
	}
	found := map[uuid.UUID]realOwners{}
	for _, o := range owners {
		if _, twice := found[o.Workspace.ID.UUID()]; twice {
			return nil, fmt.Errorf("seeding %s's owners: given twice", o.Workspace.Slug)
		}
		r, err := s.findOwners(ctx, o, accounts, members)
		if err != nil {
			return nil, err
		}
		found[o.Workspace.ID.UUID()] = r
	}
	for _, w := range workspaces {
		err := database.InTenant(ctx, s.pool, w.ID.UUID(), func(tx pgx.Tx) error {
			theirs, ok := found[w.ID.UUID()]
			if err := seedWorkspace(ctx, tx, mode, w, members[w.ID.UUID()], theirs.owners, ok); err != nil {
				return err
			}
			if !ok {
				return nil
			}
			return seedOwners(ctx, store.New(tx), theirs)
		})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "workspaces_slug_key" {
			err = errors.New("the slug is another workspace's")
		} else if ok && pgErr.ConstraintName == "claimed_domains_pkey" {
			err = fmt.Errorf("%s is verified by another workspace", w.VerifiedDomain)
		}
		if err != nil {
			return nil, fmt.Errorf("seeding the workspace %s: %w", w.Slug, err)
		}
	}
	if mode != seed.Reset {
		return found, nil
	}
	for _, a := range accounts {
		keep := make([]uuid.UUID, 0, len(a.Memberships))
		for _, m := range a.Memberships {
			keep = append(keep, m.Workspace.ID.UUID())
		}
		err := database.AsUser(ctx, s.pool, a.ID.UUID(), func(tx pgx.Tx) error {
			return store.New(tx).LeaveWorkspacesExcept(ctx, store.LeaveWorkspacesExceptParams{UserID: a.ID.UUID(), Keep: keep})
		})
		if err != nil {
			return nil, fmt.Errorf("seeding %s's workspaces: %w", a.Email, err)
		}
	}
	return found, nil
}

// seedOwners makes found's people owners of the transaction's workspace, their invitations gone, and invites each
// address nobody has proven yet to own it, unless it's invited already.
func seedOwners(ctx context.Context, q *store.Queries, found realOwners) error {
	if len(found.owners) == 0 && len(found.invite) == 0 {
		return nil
	}
	if err := q.LockMembers(ctx); err != nil {
		return err
	}
	for _, id := range found.owners {
		if err := q.PutOwner(ctx, id); err != nil {
			return err
		}
	}
	for _, email := range found.emails {
		if err := q.DeleteInvitationToAddress(ctx, email); err != nil {
			return err
		}
	}
	for _, email := range found.invite {
		if _, err := q.AddOwnerInvitationIfMissing(ctx, store.AddOwnerInvitationIfMissingParams{Email: &email,
			InvitedBy: found.inviter}); err != nil {
			return err
		}
	}
	return nil
}

// member is a seeded person in a seeded workspace, with their role there.
type member struct {
	user uuid.UUID
	role auth.Role
}

// seedWorkspace seeds one workspace and its members, in its tenant. Resetting it keeps keep's memberships, its real
// owners', when it's theirs.
func seedWorkspace(ctx context.Context, tx pgx.Tx, mode seed.Mode, w seed.Workspace, members []member,
	keep []uuid.UUID, theirs bool) error {
	q := store.New(tx)
	if err := q.LockSeededWorkspace(ctx, w.ID.String()); err != nil {
		return err
	}
	if mode == seed.Missing {
		if err := q.AddSeededWorkspace(ctx, store.AddSeededWorkspaceParams{ID: w.ID.UUID(), Slug: w.Slug, Name: w.Name,
			SampleData: w.SampleData}); err != nil {
			return err
		}
		if err := seedDomain(ctx, q, w); err != nil {
			return err
		}
		if w.Complimentary != "" {
			if err := q.AddSeededComplimentary(ctx, new(string(w.Complimentary))); err != nil {
				return err
			}
		}
		for _, m := range members {
			if err := q.AddMemberIfMissing(ctx, store.AddMemberIfMissingParams{UserID: m.user,
				Role: string(m.role)}); err != nil {
				return err
			}
		}
		return nil
	}
	// As written, it has no old slugs: any it took since are no longer held for it, so its own written slug, held
	// while it redirected, is its again.
	if err := q.ReleaseOwnSlugs(ctx, nil); err != nil {
		return err
	}
	if err := q.ForgetOldSlugs(ctx); err != nil {
		return err
	}
	if err := q.PutSeededWorkspace(ctx, store.PutSeededWorkspaceParams{ID: w.ID.UUID(), Slug: w.Slug, Name: w.Name,
		SampleData: w.SampleData}); err != nil {
		return err
	}
	if err := seedDomain(ctx, q, w); err != nil {
		return err
	}
	if w.Complimentary != "" {
		if err := q.PutSeededComplimentary(ctx, new(string(w.Complimentary))); err != nil {
			return err
		}
	}
	if !theirs {
		keep = nil
	}
	if err := q.DeleteMembers(ctx, store.DeleteMembersParams{TenantID: w.ID.UUID(), Keep: keep}); err != nil {
		return err
	}
	for _, m := range members {
		if err := q.AddMember(ctx, store.AddMemberParams{UserID: m.user, Role: string(m.role)}); err != nil {
			return err
		}
	}
	return nil
}

// seedDomain makes a seeded workspace's verified domain, if it has one, verified in it: in both modes, since the
// domain is part of the workspace as written, and adding it again changes nothing. No DNS is asked: it's on .test,
// where no record could be found. The workspace's other domains are left as they are.
func seedDomain(ctx context.Context, q *store.Queries, w seed.Workspace) error {
	if w.VerifiedDomain == "" {
		return nil
	}
	return q.PutSeededDomain(ctx, store.PutSeededDomainParams{Domain: w.VerifiedDomain,
		Token: tokens.EncodeToString(randomBytes())})
}
