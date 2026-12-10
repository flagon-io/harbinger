package apps

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Seeder returns the seed.Seeder that makes apps, each as its team would have registered and published it, with its
// installations and members' requests for it. The people and workspaces they name are identity's and tenants', which
// seed them first; apps never reads either's tables, only their fixed IDs, from the seed.
func (s *Service) Seeder(apps []seed.App) seed.Seeder { return seeder{s: s, apps: apps} }

type seeder struct {
	s    *Service
	apps []seed.App
}

// Seed implements seed.Seeder. Its apps name the people they need, so accounts isn't read.
//
// seed.Missing makes an app that doesn't exist yet, whole: its client, its version 1, published, and its redirect URIs;
// an app that does is left as it is, whatever its owner changed. Each installation missing is made, holding version 1
// and all it asks for, unless the app is installed there already; each request missing is made pending, unless the
// app is installed there, or a request for it is pending.
//
// seed.Reset puts each app back as written: undeleted, active, version 1 current, with no draft, its redirect URIs
// version 1's, and its client secrets revoked. A version published since stays, as a published version always does,
// and is no longer current. On each workspace an installation is seeded on, the app is installed as written, and every
// request for it is gone; on each a request is seeded on, it isn't installed, and that request is pending again.
//
// Each app is seeded in a transaction of its own, holding its lock, so two seedings at once take turns; its
// installations and requests are each written in their own tenant.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	for _, a := range sd.apps {
		raw, err := seededManifest(a)
		if err != nil {
			return fmt.Errorf("seeding the app %s: %w", a.Slug, err)
		}
		err = pgx.BeginFunc(ctx, sd.s.pool, func(tx pgx.Tx) error {
			return seedApp(ctx, tx, mode, a, raw)
		})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "apps_slug_key" {
			err = errors.New("the slug is another app's")
		}
		if err != nil {
			return fmt.Errorf("seeding the app %s: %w", a.Slug, err)
		}
	}
	for _, slug := range seed.Featured {
		if _, err := store.New(sd.s.pool).FeatureListing(ctx, store.FeatureListingParams{Featured: true,
			Slug: slug}); err != nil {
			return fmt.Errorf("featuring %s: %w", slug, err)
		}
	}
	return nil
}

// seededManifest is version 1's manifest, built as registering the app through the API builds it, and refused for
// the same reasons.
func seededManifest(a seed.App) ([]byte, error) {
	f := appFields{Name: a.Name, Description: a.Description, HomepageURL: a.HomepageURL, RedirectURIs: a.RedirectURIs}
	for _, sc := range a.OAuthScopes {
		f.OAuthScopes = append(f.OAuthScopes, ScopeReason(sc))
	}
	for _, sc := range a.InstallationScopes {
		f.InstallationScopes = append(f.InstallationScopes, ScopeReason(sc))
	}
	m, problems := draftManifest(a.Slug, "1", f)
	problems = append(problems, checkSlug(a.Slug)...)
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s %s", problems[0].Location, problems[0].Message)
	}
	return json.Marshal(m)
}

// seedApp seeds one app, its installations and its requests, in tx.
func seedApp(ctx context.Context, tx pgx.Tx, mode seed.Mode, a seed.App, manifest []byte) error {
	q := store.New(tx)
	if err := q.LockSeededApp(ctx, a.ID.String()); err != nil {
		return err
	}
	visibility := "private"
	if a.Public {
		visibility = "public"
	}
	app := store.AddSeededAppParams{ID: a.ID.UUID(), Slug: a.Slug, Name: a.Name, OwnerID: new(a.Owner.ID.UUID()),
		Visibility: visibility, CreatedBy: new(a.RegisteredBy.ID.UUID())}
	whole := mode == seed.Reset
	if mode == seed.Missing {
		made, err := q.AddSeededApp(ctx, app)
		if err != nil {
			return err
		}
		whole = made == 1
	} else if err := q.PutSeededApp(ctx, store.PutSeededAppParams(app)); err != nil {
		return err
	}
	if whole {
		if err := seedRegistry(ctx, q, mode, a, manifest); err != nil {
			return err
		}
	}
	scopes := make([]string, 0, len(a.InstallationScopes))
	for _, sc := range a.InstallationScopes {
		scopes = append(scopes, sc.Name)
	}
	for _, i := range a.Installations {
		err := database.InTenant(ctx, tx, i.Workspace.ID.UUID(), func(tx pgx.Tx) error {
			q := store.New(tx)
			in := store.AddSeededInstallationParams{ID: i.ID.UUID(), AppID: a.ID.UUID(), AppVersionID: a.VersionID.UUID(), Scopes: scopes,
				Events: []string{}, InstalledBy: i.By.ID.UUID()}
			if mode == seed.Missing {
				return q.AddSeededInstallation(ctx, in)
			}
			if err := q.DeleteAppInstallationsExcept(ctx, store.DeleteAppInstallationsExceptParams{AppID: a.ID.UUID(),
				Keep: new(i.ID.UUID())}); err != nil {
				return err
			}
			if err := q.DeleteAppRequests(ctx, a.ID.UUID()); err != nil {
				return err
			}
			return q.PutSeededInstallation(ctx, store.PutSeededInstallationParams(in))
		})
		if err != nil {
			return fmt.Errorf("installing it on %s: %w", i.Workspace.Slug, err)
		}
	}
	if err := seedListing(ctx, tx, mode, a); err != nil {
		return fmt.Errorf("listing it: %w", err)
	}
	for _, r := range a.Requests {
		err := database.InTenant(ctx, tx, r.Workspace.ID.UUID(), func(tx pgx.Tx) error {
			q := store.New(tx)
			if mode == seed.Reset {
				if err := q.DeleteAppInstallationsExcept(ctx, store.DeleteAppInstallationsExceptParams{
					AppID: a.ID.UUID()}); err != nil {
					return err
				}
				if err := q.DeleteAppRequests(ctx, a.ID.UUID()); err != nil {
					return err
				}
			}
			return q.AddSeededRequest(ctx, store.AddSeededRequestParams{ID: r.ID.UUID(), AppID: a.ID.UUID(),
				AppVersionID: a.VersionID.UUID(), RequestedBy: new(r.By.ID.UUID())})
		})
		if err != nil {
			return fmt.Errorf("asking for it on %s: %w", r.Workspace.Slug, err)
		}
	}
	return nil
}

// seedRegistry makes an app's client and version 1, and makes that version current with its redirect URIs: for an
// app just made, or one put back as written.
func seedRegistry(ctx context.Context, q *store.Queries, mode seed.Mode, a seed.App, manifest []byte) error {
	if err := q.AddSeededClient(ctx, store.AddSeededClientParams{ID: a.ClientID.UUID(), AppID: a.ID.UUID(),
		ClientID: a.ClientIdentifier}); err != nil {
		return err
	}
	if err := q.AddSeededVersion(ctx, store.AddSeededVersionParams{ID: a.VersionID.UUID(), AppID: a.ID.UUID(),
		Manifest: manifest}); err != nil {
		return err
	}
	if mode == seed.Reset {
		if err := q.DeleteDrafts(ctx, a.ID.UUID()); err != nil {
			return err
		}
		if err := q.RevokeClientSecrets(ctx, a.ClientID.UUID()); err != nil {
			return err
		}
	}
	if err := q.MakeCurrent(ctx, store.MakeCurrentParams{ID: a.ID.UUID(), VersionID: new(a.VersionID.UUID()), Name: a.Name}); err != nil {
		return err
	}
	if err := q.DeleteRedirectURIs(ctx, a.ClientID.UUID()); err != nil {
		return err
	}
	for _, u := range a.RedirectURIs {
		if err := q.AddRedirectURI(ctx, store.AddRedirectURIParams{ClientID: a.ClientID.UUID(), Uri: u}); err != nil {
			return err
		}
	}
	return nil
}

// seedListing publishes the app's listing, as the operator approving its one revision would: made where it's missing,
// and with seed.Reset put back as written, its other revisions gone. A listing that exists is left as it is with
// seed.Missing.
func seedListing(ctx context.Context, tx pgx.Tx, mode seed.Mode, a seed.App) error {
	l := a.Listing
	if l == nil {
		return nil
	}
	app := a.ID.UUID()
	if mode == seed.Missing {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM apps.listings WHERE app_id = $1)`, app).
			Scan(&exists); err != nil || exists {
			return err
		}
	}
	return database.InTenant(ctx, tx, a.Owner.ID.UUID(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM apps.listing_revisions WHERE app_id = $1`, app); err != nil {
			return err
		}
		var revision uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO apps.listing_revisions (app_id, state, name, summary, description, categories, submitted_by,
			                                    decided_at)
			VALUES ($1, 'published', $2, $3, $4, $5, $6, now()) RETURNING id`,
			app, a.Name, l.Summary, a.Description, l.Categories, a.RegisteredBy.ID.UUID()).Scan(&revision); err != nil {
			return err
		}
		inserted, err := store.New(tx).PutListingInReview(ctx, store.PutListingInReviewParams{AppID: app,
			RevisionID: &revision})
		if err != nil {
			return err
		}
		if inserted {
			if err := countInstallations(ctx, tx, app); err != nil {
				return err
			}
		}
		return store.New(tx).PublishListing(ctx, store.PublishListingParams{Name: a.Name, Summary: l.Summary,
			Description: a.Description, Categories: l.Categories, RevisionID: &revision, AppID: app})
	})
}
