package apps

import (
	"context"
	"errors"
	"slices"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Installing with requirements (docs/product/core-and-apps.md#how-apps-depend-on-each-other): an app installs with
// every app it requires that the workspace doesn't have, in one transaction, each its own installation, came as a
// requirement, and in the workspace's security log. The same for every app, Harbinger's own and anyone's: what an app
// may require is Harbinger's own apps (registries), and its requirements are resolved as a graph that must not loop.
// Foundation apps are always there, and never installed. An app another installed app requires can't be removed
// until that one is. One install, upgrade or removal at a time a workspace (LockInstallations), so what's required is
// never removed under an install that needs it.

// Ways an installation came (apps.installations.via).
const (
	viaMarketplace  = "marketplace"
	viaLink         = "link"
	viaOwnWorkspace = "own_workspace"
	viaRequirement  = "requirement"
)

// via is how an installation of a, chosen in ws from where the caller says (marketplace or link), came: the
// workspace's own app is its own, whichever way it was chosen; Harbinger's own apps have no link, only the Marketplace.
func via(a installable, ws uuid.UUID, chosen string) string {
	switch {
	case a.OwnerKind == ownerWorkspace && a.workspace() == ws:
		return viaOwnWorkspace
	case a.Source == sourceFirstParty || chosen == viaMarketplace:
		return viaMarketplace
	}
	return viaLink
}

// sourceFirstParty is the source of an app the binary brings: the first-party registry's, and our own clients.
const sourceFirstParty = "first_party"

// configurationVersion is the configuration version m installs, or nil when it installs none.
func configurationVersion(m *manifest.Manifest) *int32 {
	if m.Configuration == nil {
		return nil
	}
	v := int32(m.Configuration.Version) //nolint:gosec // a manifest's configuration version is small
	return &v
}

// installed is one installation made: its ID, its app, and the version it accepted.
type installed struct {
	id, app, version uuid.UUID
	name             string
	scopes           []string
}

// install installs a at version (its manifest m) on ws, as p, in tx: first every app it requires that ws doesn't
// have (bring), then a itself, whose entry in the security log is the caller's to write. It returns a's installation
// and those it brought. A requirement that can't be met is 422 at field; one of Harbinger's own apps that's planned,
// or a bundle whose apps all are, is 409 (errPlanned).
func (s *Service) install(ctx context.Context, tx pgx.Tx, p auth.Principal, ws uuid.UUID, a installable,
	version uuid.UUID, m *manifest.Manifest, how, field string) (installed, []installed, error) {
	if a.Source == sourceFirstParty && planned(a.Slug) {
		return installed{}, nil, errPlanned(a.Name)
	}
	q := store.New(tx)
	if err := q.LockInstallations(ctx); err != nil {
		return installed{}, nil, err
	}
	brought, err := s.bring(ctx, tx, p, uuid.Nil(), ws, a.ID, a.Name, a.Slug, m, field)
	if err != nil {
		return installed{}, nil, err
	}
	made, err := create(ctx, q, p, a, version, m, how)
	return made, brought, err
}

// bring installs, in tx, every app the app with this ID and slug (its manifest m) requires that ws doesn't have,
// deepest first, each written to the security log as it's made (installation.created, naming the app it came for):
// installed by p, and done by p, or by the app asApp when it isn't zero, as when a new version of Harbinger's own app
// brings one. One installed already must be at a version the requirement takes. The caller holds LockInstallations.
func (s *Service) bring(ctx context.Context, tx pgx.Tx, p auth.Principal, asApp, ws, app uuid.UUID, name,
	slug string, m *manifest.Manifest, field string) ([]installed, error) {
	q := store.New(tx)
	required, err := requirements(ctx, q, slug, name, m, field)
	if err != nil {
		return nil, err
	}
	var brought []installed
	for _, r := range required {
		at, err := q.InstalledVersion(ctx, r.ID)
		switch {
		case err == nil:
			if !r.wanted.Satisfies(at) {
				return nil, invalid(field, r.by+" needs "+r.Name+" at "+r.wanted.Version+", and the workspace has "+
					"version "+at+": it takes the newer version, waiting for an owner or admin, first")
			}
			continue
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
		made, err := create(ctx, q, p, r.installable, r.VersionID, r.m, viaRequirement)
		if err != nil {
			return nil, err
		}
		e := securitylog.Event{Action: securitylog.InstallationCreated, User: p.User,
			Subjects: map[string]uuid.UUID{"installation_id": made.id, "app_id": made.app,
				"app_version_id": made.version, "required_by_app_id": app}}
		if asApp != uuid.Nil() {
			e.User, e.App = uuid.Nil(), asApp
		}
		if err := securitylog.ForWorkspace(ctx, tx, ws, e); err != nil {
			return nil, err
		}
		brought = append(brought, made)
	}
	return brought, nil
}

// create makes one installation of a at version, in its workspace's transaction.
func create(ctx context.Context, q *store.Queries, p auth.Principal, a installable, version uuid.UUID,
	m *manifest.Manifest, how string) (installed, error) {
	scopes, events := asks(m)
	id, err := q.CreateInstallation(ctx, store.CreateInstallationParams{AppID: a.ID, AppVersionID: version,
		Scopes: scopes, Events: events, InstalledBy: p.User, Via: how,
		ConfigurationVersion: configurationVersion(m)})
	if isUnique(err) {
		return installed{}, huma.Error409Conflict("The app is installed on this workspace already.")
	} else if err != nil {
		return installed{}, err
	}
	return installed{id: id, app: a.ID, version: version, name: a.Name, scopes: scopes}, nil
}

// requirement is an app another requires, as published now, with the range it was required at and by whom.
type requirement struct {
	installable
	wanted manifest.Requirement
	by     string
}

// requirements are the apps slug (named name, its manifest m) brings, deepest first: what it requires, and what
// those require, as published now, foundation apps left out, since every workspace has them. Each must be one of
// Harbinger's own apps, active, at a version in the range asked, and the requirements mustn't loop: otherwise it's
// 422 at field, saying which. A planned app is left out of a bundle, which brings its other apps now and that one
// once it's built; any other app that requires one is 409, since it can't work without it.
func requirements(ctx context.Context, q *store.Queries, slug, name string, m *manifest.Manifest, field string) (
	[]requirement, error) {
	found := map[string]requirement{}
	var walk func(by string, mf *manifest.Manifest) error
	walk = func(by string, mf *manifest.Manifest) error {
		for _, r := range mf.Requires {
			if IsFoundation(r.App) {
				continue
			}
			if planned(r.App) {
				if isBundle(mf.Slug) {
					continue
				}
				a, _ := firstPartyApp(r.App)
				return huma.Error409Conflict(by + " needs " + a.Manifest.Name + ", which is planned: it does " +
					"nothing yet, so it can't be installed until it's in development.")
			}
			if seen, ok := found[r.App]; ok {
				if !r.Satisfies(seen.Version) {
					return invalid(field, by+" needs "+seen.Name+" at "+r.Version+", and it's at version "+
						seen.Version)
				}
				continue
			}
			if r.App == slug {
				return invalid(field, name+"'s requirements loop back to it")
			}
			row, err := q.InstallableApp(ctx, r.App)
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid(field, by+" needs "+r.App+", which can't be installed here")
			} else if err != nil {
				return err
			}
			a, err := readInstallable(row)
			if err != nil {
				return err
			}
			if a.Source != sourceFirstParty {
				return invalid(field, by+" needs "+r.App+", which can't be installed here")
			}
			if !r.Satisfies(a.Version) {
				return invalid(field, by+" needs "+a.Name+" at "+r.Version+", and it's at version "+a.Version)
			}
			found[r.App] = requirement{installable: a, wanted: r, by: by}
			if err := walk(a.Name, a.m); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(name, m); err != nil {
		return nil, err
	}
	order, ok := requirementsOf(slug, func(s string) []string {
		if s == slug {
			return requiredSlugs(m)
		}
		if a, ok := found[s]; ok {
			return requiredSlugs(a.m)
		}
		return nil
	})
	if !ok {
		return nil, invalid(field, name+"'s requirements loop back on themselves")
	}
	out := make([]requirement, 0, len(found))
	for _, r := range order {
		if a, ok := found[r]; ok {
			out = append(out, a)
		}
	}
	return out, nil
}

// requiredSlugs is what m requires, by slug, in its order.
func requiredSlugs(m *manifest.Manifest) []string {
	out := make([]string, 0, len(m.Requires))
	for _, r := range m.Requires {
		out = append(out, r.App)
	}
	return out
}

// missing reports whether m requires an app, not a foundation one, that isn't among installed (slugs): a version
// that would bring more apps than the one installed.
func missing(m *manifest.Manifest, installed []string) bool {
	return slices.ContainsFunc(m.Requires, func(r manifest.Requirement) bool {
		return !IsFoundation(r.App) && !slices.Contains(installed, r.App)
	})
}

// requiredBy refuses removing the installation with this ID, of the app slug, while another installed app requires
// it, naming them: 409, since removing them first lets it go. Nil when nothing does.
func requiredBy(ctx context.Context, q *store.Queries, id uuid.UUID, slug string) error {
	rows, err := q.InstalledRequirements(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, r := range rows {
		if r.ID != id && slices.Contains(r.Requires, slug) {
			names = append(names, r.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	verb := "requires"
	if len(names) > 1 {
		verb = "require"
	}
	return huma.Error409Conflict("It can't be removed while " + listed(names) + " " + verb +
		" it: remove those first.")
}

// allScopes is every scope an install granted, the app's and those it brought, each once.
func allScopes(made installed, brought []installed) []string {
	out := slices.Clone(made.scopes)
	for _, b := range brought {
		for _, sc := range b.scopes {
			if !slices.Contains(out, sc) {
				out = append(out, sc)
			}
		}
	}
	return out
}

// listed is names in a sentence: "A", "A and B", "A, B and C".
func listed(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
