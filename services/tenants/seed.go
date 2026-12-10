package tenants

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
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
	var workspaces []seed.Workspace
	members := map[uuid.UUID][]member{}
	for _, a := range accounts {
		for _, m := range a.Memberships {
			if _, seen := members[m.Workspace.ID]; !seen {
				workspaces = append(workspaces, m.Workspace)
			}
			members[m.Workspace.ID] = append(members[m.Workspace.ID], member{user: a.ID, role: m.Role})
		}
	}
	for _, w := range workspaces {
		err := database.InTenant(ctx, s.pool, w.ID, func(tx pgx.Tx) error {
			return seedWorkspace(ctx, tx, mode, w, members[w.ID])
		})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "workspaces_slug_key" {
			err = errors.New("the slug is another workspace's")
		} else if ok && pgErr.ConstraintName == "claimed_domains_pkey" {
			err = fmt.Errorf("%s is verified by another workspace", w.VerifiedDomain)
		}
		if err != nil {
			return fmt.Errorf("seeding the workspace %s: %w", w.Slug, err)
		}
	}
	if mode != seed.Reset {
		return nil
	}
	for _, a := range accounts {
		keep := make([]uuid.UUID, 0, len(a.Memberships))
		for _, m := range a.Memberships {
			keep = append(keep, m.Workspace.ID)
		}
		err := database.AsUser(ctx, s.pool, a.ID, func(tx pgx.Tx) error {
			return store.New(tx).LeaveWorkspacesExcept(ctx, store.LeaveWorkspacesExceptParams{UserID: a.ID, Keep: keep})
		})
		if err != nil {
			return fmt.Errorf("seeding %s's workspaces: %w", a.Email, err)
		}
	}
	return nil
}

// member is a seeded person in a seeded workspace, with their role there.
type member struct {
	user uuid.UUID
	role auth.Role
}

// seedWorkspace seeds one workspace and its members, in its tenant.
func seedWorkspace(ctx context.Context, tx pgx.Tx, mode seed.Mode, w seed.Workspace, members []member) error {
	q := store.New(tx)
	if err := q.LockSeededWorkspace(ctx, w.ID.String()); err != nil {
		return err
	}
	if mode == seed.Missing {
		if err := q.AddSeededWorkspace(ctx, store.AddSeededWorkspaceParams{ID: w.ID, Slug: w.Slug, Name: w.Name}); err != nil {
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
	if err := q.PutSeededWorkspace(ctx, store.PutSeededWorkspaceParams{ID: w.ID, Slug: w.Slug, Name: w.Name}); err != nil {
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
	if err := q.DeleteMembers(ctx, w.ID); err != nil {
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
