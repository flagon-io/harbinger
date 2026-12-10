package apps

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Installs returns the seed.Seeder that installs Harbinger's own apps on seeded workspaces (seed.Installs), each with
// what it requires, as one of the workspace's seeded owners (from the accounts' memberships) adding it would, and in
// its security log. Tenants seeds the workspaces first, and apps publishes its own apps when it migrates.
func (s *Service) Installs(installs []seed.Install) seed.Seeder {
	return installsSeeder{s: s, installs: installs}
}

type installsSeeder struct {
	s        *Service
	installs []seed.Install
}

// Seed implements seed.Seeder. Either mode installs each app a workspace names that it doesn't have, and leaves one it
// has as it is: reset never removes an app, which would take what the workspace keeps in it.
func (sd installsSeeder) Seed(ctx context.Context, _ seed.Mode, accounts []seed.Account) error {
	owners := map[uuid.UUID]uuid.UUID{}
	for _, a := range accounts {
		for _, m := range a.Memberships {
			if _, ok := owners[m.Workspace.ID.UUID()]; !ok && m.Role == auth.RoleOwner {
				owners[m.Workspace.ID.UUID()] = a.ID.UUID()
			}
		}
	}
	for _, in := range sd.installs {
		owner, ok := owners[in.Workspace.ID.UUID()]
		err := errors.New("no seeded owner to install it")
		if ok {
			err = sd.install(ctx, in.Workspace.ID.UUID(), owner, in.Slug)
		}
		if err != nil {
			return fmt.Errorf("installing %s on %s: %w", in.Slug, in.Workspace.Slug, err)
		}
	}
	return nil
}

func (sd installsSeeder) install(ctx context.Context, ws, owner uuid.UUID, slug string) error {
	if IsFoundation(slug) {
		return errors.New("a foundation app: every workspace has it")
	}
	if _, ok := firstPartyApp(slug); !ok {
		return errors.New("not one of Harbinger's own apps")
	}
	row, err := store.New(sd.s.pool).InstallableApp(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("not published: run harbinger migrate first")
	} else if err != nil {
		return err
	}
	a, err := readInstallable(row)
	if err != nil {
		return err
	}
	p := auth.Principal{User: owner}
	return database.InTenant(ctx, sd.s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockInstallations(ctx); err != nil {
			return err
		}
		if _, err := q.InstalledVersion(ctx, a.ID); err == nil {
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		made, _, err := sd.s.install(ctx, tx, p, ws, a, a.VersionID, a.m, viaMarketplace, "apps")
		if err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: securitylog.InstallationCreated,
			User: owner, Subjects: map[string]uuid.UUID{"installation_id": made.id, "app_id": a.ID,
				"app_version_id": a.VersionID}})
	})
}
