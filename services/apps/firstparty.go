package apps

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
)

// The first-party registry (docs/engineering/marketplace.md#harbingers-own-apps): a manifest for each of the
// official catalog's apps and bundles a workspace has or installs, built from the catalog (Official), never a second
// list of them. The catalog says what each is; the registry adds what it asks for: the apps it requires, the scopes
// it needs, and the configuration it installs.
//
// Every entry is written into the registry's tables as `harbinger migrate` runs (Publish), a first-party app owned by
// the install, so a workspace installs its apps and bundles through the same installations as anyone's. Foundation
// apps are apps in every way, with a manifest in the same registry, but every workspace has every one of them: no
// installation is ever made of one, no install or uninstall takes one (422), and the security log never records one
// installed. A workspace has them on from the moment it's made (InstalledApps), each once it's past planned: one that
// does nothing yet is on nowhere, and an app planned, or a bundle whose apps all are, is never installed.

// Kind is what a first-party entry is.
type Kind string

// The kinds.
const (
	// KindFoundation is a foundation app: always installed.
	KindFoundation Kind = "foundation"
	// KindApp is an app a workspace installs.
	KindApp Kind = "app"
	// KindBundle is a bundle: a configured app whose requirements are the apps it puts together.
	KindBundle Kind = "bundle"
)

// BundleSuffix ends every bundle's slug in the registry, where it shares a namespace with apps: the catalog's CRM
// bundle (crm) is crm-bundle there, beside the CRM app (crm).
const BundleSuffix = "-bundle"

// FirstPartyApp is one entry of the first-party registry.
type FirstPartyApp struct {
	// Slug is its slug in the registry: the catalog's, with BundleSuffix for a bundle.
	Slug string
	// CatalogSlug is its slug in the catalog.
	CatalogSlug string
	Kind        Kind
	// Area is its area of a business, from the catalog; empty for a bundle.
	Area string
	// Status is how far along it is, from the catalog; a bundle's, bundleStatus.
	Status   AppStatus
	Manifest manifest.Manifest
}

// need is what a first-party app asks of a workspace and says of itself, beyond what the catalog says of it: the apps
// it builds on, by their catalog slugs; the workspace scopes it needs, each with its reason; who it's for; what it
// adds (the kinds of record it keeps, and its pages); and the ways of selling it suits, by the catalog's sells. What
// a business does and its size, its listing's other tags, come from the bundles that hold it (tagsOf).
type need struct {
	requires []string
	scopes   []manifest.ScopeRequest
	audience string
	objects  []string
	pages    []string
	sells    []string
	// version is its manifest's version, when it's past the first: a manifest that changes takes the next, which
	// reaches every installation of it (Publish refuses one changed under the same version).
	version string
}

func because(name, reason string) manifest.ScopeRequest {
	return manifest.ScopeRequest{Name: name, Reason: reason}
}

// needs are the first-party apps' requirements, scopes and listings. A foundation app requires only foundation apps
// below it; an app requires foundation apps, or the app an add-on extends, never a peer
// (docs/product/core-and-apps.md#how-apps-depend-on-each-other). Every app in the registry has an entry, which
// TestFirstPartyRegistry holds to.
var needs = map[string]need{
	"contacts": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns each contact to the member who owns it.")},
		audience: "Every business: the people and companies it deals with, in one place.",
		objects:  []string{"Contact", "Company"}, pages: []string{"Contacts", "Companies"}},
	"customers": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names each customer's account manager.")},
		audience: "Any business with customers it keeps: their accounts, sites and history.",
		objects:  []string{"Customer", "Site"}, pages: []string{"Customers"}},
	"catalog": {
		audience: "Any business that sells products or services at a price.",
		objects:  []string{"Product", "Service", "Price"}, pages: []string{"Catalog"}},
	"invoicing": {requires: []string{"customers", "catalog"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names who issued each invoice.")},
		audience: "Any business that bills its customers and tracks what it's owed.",
		objects:  []string{"Invoice", "Payment"}, pages: []string{"Invoices", "Payments"}},
	"scheduling": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Books members' time."),
		because(scope.TeamsRead, "Books a team's time together.")},
		audience: "Businesses whose people's time is booked: visits, appointments and shifts.",
		objects:  []string{"Booking", "Availability"}, pages: []string{"Schedule"}},
	"field-service": {requires: []string{"customers", "catalog", "scheduling"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names the technician each job is booked for.")},
		audience: "Businesses that do their work at their customers' places, booked on technicians' days.",
		objects:  []string{"Job", "Job line"}, pages: []string{"Jobs", "Dispatch"}},
	"inventory": {requires: []string{"catalog"},
		audience: "Businesses that stock what they sell or use.",
		objects:  []string{"Stock item", "Location", "Stock movement"}, pages: []string{"Inventory"}},
	"time": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Records each member's hours, and who approves their timesheets.")},
		audience: "Teams that track hours, for payroll, billing or projects.",
		objects:  []string{"Time entry", "Timesheet"}, pages: []string{"Time"}},
	"agreements": {requires: []string{"customers", "catalog", "invoicing"},
		audience: "Businesses with contracts, memberships or recurring service plans.",
		objects:  []string{"Agreement", "Renewal"}, pages: []string{"Agreements"}},
	"employees": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Links each employee to their member account, when they have one.")},
		audience: "Any business with a team: who works here and in what role.",
		objects:  []string{"Employee", "Role"}, pages: []string{"Employees"}},
	"inbox": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns each conversation to the member who answers it."),
		because(scope.TeamsRead, "Shares a team's conversations with it.")},
		audience: "Every business: its email and messages, shared with the people who answer them.",
		objects:  []string{"Conversation", "Message"}, pages: []string{"Inbox"}},
	"pipeline": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns each deal to the member who owns it."),
		because(scope.TeamsRead, "Splits the pipeline by the team that sells it.")},
		audience: "Businesses that sell through conversations: leads that become deals that close.",
		objects:  []string{"Lead", "Deal", "Stage"}, pages: []string{"Pipeline", "Leads"},
		sells: []string{"in-person", "quotes"}},
	"quotes": {requires: []string{"customers", "catalog", "agreements"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names the member who sends each quote.")},
		audience: "Businesses that price work before it's agreed: one-time work, or a recurring plan the customer " +
			"signs for.",
		objects: []string{"Quote", "Quote line"}, pages: []string{"Quotes"},
		sells: []string{"quotes", "subscriptions"},
		// 2 builds on customers and agreements, and sells subscriptions.
		version: "2"},
	"forecasting": {requires: []string{"pipeline"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Forecasts by the member who owns each deal."),
		because(scope.TeamsRead, "Forecasts by team.")},
		audience: "Sales teams that plan by what's likely to close.",
		objects:  []string{"Forecast", "Target"}, pages: []string{"Forecasts"}},
	"support-desk": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns each ticket to the member who answers it."),
		because(scope.TeamsRead, "Routes tickets to a team's queue.")},
		audience: "Businesses that answer customers' questions and requests as a team.",
		objects:  []string{"Ticket", "Queue"}, pages: []string{"Tickets"}},
	"knowledge-base": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Shows who wrote and last changed each answer.")},
		audience: "Businesses whose customers or staff look answers up for themselves.",
		objects:  []string{"Article", "Collection"}, pages: []string{"Knowledge base"}},
	"campaigns": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names each campaign's owner.")},
		audience: "Businesses that market to lists: newsletters, launches and offers.",
		objects:  []string{"Campaign", "Audience"}, pages: []string{"Campaigns"}},
	"email": {requires: []string{"contacts"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Sends each sequence from the member who owns it.")},
		audience: "Businesses that follow up by email at volume: sequences and templates.",
		objects:  []string{"Sequence", "Template"}, pages: []string{"Sequences", "Templates"}},
	"orders": {requires: []string{"customers", "catalog", "invoicing"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names who took each order.")},
		audience: "Businesses that take orders for goods, online or in person.",
		objects:  []string{"Order", "Fulfillment"}, pages: []string{"Orders"},
		sells: []string{"online", "in-person"}},
	"purchasing": {requires: []string{"contacts", "catalog", "inventory"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names who raised each purchase order, and who approves it.")},
		audience: "Businesses that buy stock or materials from suppliers.",
		objects:  []string{"Purchase order", "Supplier"}, pages: []string{"Purchase orders", "Suppliers"}},
	"projects": {scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns work to the members who do it."),
		because(scope.TeamsRead, "Staffs a project from a team.")},
		audience: "Businesses that deliver work as projects, for clients or themselves.",
		objects:  []string{"Project", "Milestone", "Task"}, pages: []string{"Projects"}},
	"onboarding": {requires: []string{"employees"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Assigns a new hire's checklist to the members who run it.")},
		audience: "Teams that hire, and want every new person started the same way.",
		objects:  []string{"Onboarding plan", "Checklist item"}, pages: []string{"Onboarding"}},
	"time-off": {requires: []string{"employees"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Routes each request to the member who approves it."),
		because(scope.TeamsRead, "Shows who's out on each team.")},
		audience: "Teams whose people take leave that someone approves.",
		objects:  []string{"Leave request", "Allowance"}, pages: []string{"Time off"}},
	"recognition": {requires: []string{"employees"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Lets members recognize each other, and managers give from their budgets."),
		because(scope.TeamsRead, "Recognizes a whole team at once.")},
		audience: "Businesses that want their people thanked for good work, often and in the open.",
		objects:  []string{"Recognition", "Reward", "Budget"}, pages: []string{"Recognition"}},
	"expenses": {requires: []string{"employees"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Routes each expense to the member who approves it.")},
		audience: "Teams whose people spend the business's money and claim it back.",
		objects:  []string{"Expense", "Receipt"}, pages: []string{"Expenses"}},
	"billing": {requires: []string{"invoicing"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Names who set up each subscription.")},
		audience: "Businesses that charge on a schedule: subscriptions and plans.",
		objects:  []string{"Subscription", "Plan"}, pages: []string{"Subscriptions"},
		sells: []string{"subscriptions"}},
	"financial-reporting": {requires: []string{"invoicing"}, scopes: []manifest.ScopeRequest{
		because(scope.MembersRead, "Shares each report with the members who may see it.")},
		audience: "Owners and finance staff who need the numbers without a spreadsheet.",
		objects:  []string{"Report"}, pages: []string{"Financial reports"}},
}

// firstPartyVersion is a first-party manifest's first version, and the floor each requirement on one is written at.
// An app's next is its need's version; a bundle's, bundleVersions'.
const firstPartyVersion = "1"

// bundleVersions are the bundles' manifest versions past the first, by catalog slug: a bundle whose apps or listing
// change takes the next.
var bundleVersions = map[string]string{
	// 2 brings the Field service app.
	"field-service": "2",
	// 2 brings Quotes' second version.
	"crm": "2",
}

// versionOr is v, or the first version when it's empty.
func versionOr(v string) string {
	if v == "" {
		return firstPartyVersion
	}
	return v
}

// FirstParty is the first-party registry, built from the official catalog: foundation apps, then installable apps,
// in the catalog's order, then bundles.
var FirstParty = firstParty(Official)

func firstParty(c Catalog) []FirstPartyApp {
	tierOf := map[string]Tier{}
	for _, a := range c.Apps {
		tierOf[a.Slug] = a.Tier
	}
	requirement := func(slug string) manifest.Requirement {
		return manifest.Requirement{App: slug, Version: ">=" + firstPartyVersion}
	}
	var out []FirstPartyApp
	for _, tier := range []Tier{Foundation, Installable} {
		for _, a := range c.Apps {
			if a.Tier != tier {
				continue
			}
			m := manifest.Manifest{ManifestVersion: manifest.Version, Slug: a.Slug, Name: a.Name,
				Description: a.Summary, Version: versionOr(needs[a.Slug].version),
				Installation:  &manifest.Installation{Scopes: []manifest.ScopeRequest{}},
				Configuration: &manifest.Configuration{Version: 1}}
			kind := KindFoundation
			if tier == Installable {
				kind = KindApp
			}
			n := needs[a.Slug]
			m.Installation.Scopes = append(m.Installation.Scopes, n.scopes...)
			activities, sizes := tagsOf(c, a.Slug)
			m.Listing = &manifest.Listing{Audience: n.audience,
				Adds: manifest.Adds{Objects: n.objects, Pages: n.pages},
				Tags: manifest.Tags{Activities: activities, Sizes: sizes, Sells: n.sells}}
			for _, r := range n.requires {
				m.Requires = append(m.Requires, requirement(r))
			}
			out = append(out, FirstPartyApp{Slug: a.Slug, CatalogSlug: a.Slug, Kind: kind, Area: a.Area,
				Status: a.Status, Manifest: m})
		}
	}
	for _, b := range c.Bundles {
		m := manifest.Manifest{ManifestVersion: manifest.Version, Slug: b.Slug + BundleSuffix, Name: b.Name,
			Description: b.For, Version: versionOr(bundleVersions[b.Slug]),
			Installation:  &manifest.Installation{Scopes: []manifest.ScopeRequest{}},
			Configuration: &manifest.Configuration{Version: 1}}
		listing := &manifest.Listing{Audience: b.For, Tags: manifest.Tags{Activities: slices.Sorted(maps.Keys(b.Activities)),
			Sizes: sizesFrom(c, b.MinSize)}}
		for _, app := range b.Apps {
			if tierOf[app] == Core { // the core is every workspace's: nothing to require
				continue
			}
			m.Requires = append(m.Requires, requirement(app))
			n := needs[app]
			listing.Adds.Objects = append(listing.Adds.Objects, n.objects...)
			listing.Adds.Pages = append(listing.Adds.Pages, n.pages...)
			for _, sell := range n.sells {
				if !slices.Contains(listing.Tags.Sells, sell) {
					listing.Tags.Sells = append(listing.Tags.Sells, sell)
				}
			}
		}
		m.Listing = listing
		out = append(out, FirstPartyApp{Slug: m.Slug, CatalogSlug: b.Slug, Kind: KindBundle,
			Status: bundleStatus(c, b), Manifest: m})
	}
	return out
}

// bundleStatus is how far along a bundle is, from the apps it puts together beyond the core: planned when every one
// of them is, since installing it would do nothing; otherwise its least finished app's that isn't planned, since
// installing it installs those and leaves the planned ones for when they're built.
func bundleStatus(c Catalog, b Bundle) AppStatus {
	status := Planned
	for _, a := range c.Apps {
		if !slices.Contains(b.Apps, a.Slug) || a.Tier == Core || a.Status == Planned {
			continue
		}
		if status == Planned || a.Status == InDevelopment {
			status = a.Status
		}
	}
	return status
}

// planned reports whether slug is one of Harbinger's own apps or bundles that's planned: it does nothing yet, so
// nothing installs it.
func planned(slug string) bool {
	a, ok := firstPartyApp(slug)
	return ok && a.Status == Planned
}

// isBundle reports whether slug is one of Harbinger's own bundles.
func isBundle(slug string) bool {
	a, ok := firstPartyApp(slug)
	return ok && a.Kind == KindBundle
}

// errPlanned is the 409 for installing, or asking for, an app that's planned.
func errPlanned(name string) error {
	return huma.Error409Conflict(name + " is planned: it does nothing yet, so it can't be installed until it's in " +
		"development.")
}

// tagsOf are what a business does and its sizes that point to the catalog app slug: the activities of every bundle
// holding it, and the sizes from the smallest any of them is for. None (any business) for an app no bundle holds, and
// any size when one of them is for any.
func tagsOf(c Catalog, slug string) (activities, sizes []string) {
	least := ""
	anySize := false
	for _, b := range c.Bundles {
		if !slices.Contains(b.Apps, slug) {
			continue
		}
		for act := range b.Activities {
			if !slices.Contains(activities, act) {
				activities = append(activities, act)
			}
		}
		switch {
		case b.MinSize == "":
			anySize = true
		case least == "" || sizeIndex(c, b.MinSize) < sizeIndex(c, least):
			least = b.MinSize
		}
	}
	slices.Sort(activities)
	if anySize || least == "" {
		return activities, nil
	}
	return activities, sizesFrom(c, least)
}

// sizesFrom are the catalog's sizes from least up, or none (any size) without one.
func sizesFrom(c Catalog, least string) []string {
	if least == "" {
		return nil
	}
	var out []string
	for _, s := range c.Questions.Sizes[max(sizeIndex(c, least), 0):] {
		out = append(out, s.Slug)
	}
	return out
}

func sizeIndex(c Catalog, size string) int {
	return slices.IndexFunc(c.Questions.Sizes, func(s Choice) bool { return s.Slug == size })
}

// FirstPartyApp is the first-party registry's entry with this slug, if it has one.
func firstPartyApp(slug string) (FirstPartyApp, bool) {
	i := slices.IndexFunc(FirstParty, func(a FirstPartyApp) bool { return a.Slug == slug })
	if i < 0 {
		return FirstPartyApp{}, false
	}
	return FirstParty[i], true
}

// IsFoundation reports whether slug is a foundation app's: every workspace has it.
func IsFoundation(slug string) bool {
	a, ok := firstPartyApp(slug)
	return ok && a.Kind == KindFoundation
}

// listedAsApp reports whether an app, by its source and slug, is one a workspace finds, views or installs as an app:
// any but a foundation app, which is part of Harbinger in every workspace, never listed, searched or shown as an app.
func listedAsApp(source, slug string) bool {
	return source != sourceFirstParty || !IsFoundation(slug)
}

// FoundationApps are the foundation apps' slugs, sorted.
func FoundationApps() []string {
	var out []string
	for _, a := range FirstParty {
		if a.Kind == KindFoundation {
			out = append(out, a.Slug)
		}
	}
	slices.Sort(out)
	return out
}

// FoundationAppsOn are the foundation apps every workspace has on, by slug, sorted: those past planned. A planned one
// does nothing yet, so it's on nowhere until it's in development.
func FoundationAppsOn() []string {
	return slices.DeleteFunc(FoundationApps(), planned)
}

// registries are what every app's manifest is validated against, Harbinger's own and anyone's alike: the platform's
// scopes and events, and the apps any app may require: Harbinger's own, which every install has (a bundle is no app to
// build on).
func registries() manifest.Registries {
	r := manifest.Default()
	r.App = func(slug string) (string, bool) {
		a, ok := firstPartyApp(slug)
		if !ok || a.Kind == KindBundle { // nothing builds on a bundle
			return "", false
		}
		return a.Manifest.Version, true
	}
	r.Tag = func(kind, slug string) bool {
		var choices []Choice
		switch kind {
		case "activities":
			choices = Official.Questions.Activities
		case "sizes":
			choices = Official.Questions.Sizes
		case "sells":
			choices = Official.Sells
		}
		return slices.ContainsFunc(choices, func(c Choice) bool { return c.Slug == slug })
	}
	return r
}

// requirementsOf is every app slug installs with it, deepest first, each once: what it requires, what those
// require, and so on, foundation apps included. ok is false where the requirements close a loop.
func requirementsOf(slug string, requires func(string) []string) (out []string, ok bool) {
	visiting := map[string]bool{}
	done := map[string]bool{}
	var visit func(string) bool
	visit = func(s string) bool {
		if done[s] {
			return true
		}
		if visiting[s] {
			return false
		}
		visiting[s] = true
		for _, r := range requires(s) {
			if !visit(r) {
				return false
			}
		}
		visiting[s], done[s] = false, true
		if s != slug {
			out = append(out, s)
		}
		return true
	}
	return out, visit(slug)
}

// firstPartyRequires is what a first-party app's manifest requires, by slug.
func firstPartyRequires(slug string) []string {
	a, ok := firstPartyApp(slug)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(a.Manifest.Requires))
	for _, r := range a.Manifest.Requires {
		out = append(out, r.App)
	}
	return out
}

// firstPartyLock is the advisory lock Publish holds, so two releases, or two tests, publish one at a time.
const firstPartyLock = 0x617070_7331 // "apps1"

// Publish writes the first-party registry's apps, foundation apps, and bundles into the registry's tables, through db, as
// `harbinger migrate` runs (service.Publisher): each a public first-party app owned by the install, verified, its
// manifest a published version. A version already there stays as it is; a manifest changed under the same version is
// refused, so a change asks for the next version, which becomes the app's current one. Harbinger's own apps are kept on
// their current version: then every installation not on it moves there at once, whatever more it asks for, with no
// request and no approval, each written to its workspace's security log (installation.upgraded, with both versions and
// what it added). What a first-party version asks for was reviewed in the pull request that changed it. Apps go
// after those they require, so a requirement is current before what needs it. A slug a registered app took first is
// refused.
func (s *Service) Publish(ctx context.Context, db service.Beginner) error {
	reg := registries()
	for _, a := range FirstParty {
		if err := a.Manifest.Validate(reg); err != nil {
			return fmt.Errorf("apps: first-party app %s: %w", a.Slug, err)
		}
		if _, ok := requirementsOf(a.Slug, firstPartyRequires); !ok {
			return fmt.Errorf("apps: first-party app %s: its requirements close a loop", a.Slug)
		}
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(firstPartyLock)); err != nil {
			return err
		}
		for _, a := range FirstParty {
			if err := s.publishOne(ctx, tx, a); err != nil {
				return fmt.Errorf("apps: publishing %s: %w", a.Slug, err)
			}
		}
		done := map[string]bool{}
		for _, a := range FirstParty {
			order, _ := requirementsOf(a.Slug, firstPartyRequires)
			for _, slug := range append(order, a.Slug) {
				if done[slug] {
					continue
				}
				done[slug] = true
				if err := s.keepCurrent(ctx, tx, slug); err != nil {
					return fmt.Errorf("apps: keeping %s current: %w", slug, err)
				}
			}
		}
		if err := publishListings(ctx, tx); err != nil {
			return fmt.Errorf("apps: listing Harbinger's apps: %w", err)
		}
		return nil
	})
}

// keepCurrent moves every installation of Harbinger's own app slug to its current version (reachInstallations), and
// with that settles any upgrade request still waiting for one.
func (s *Service) keepCurrent(ctx context.Context, tx pgx.Tx, slug string) error {
	var app, version uuid.UUID
	var doc []byte
	err := tx.QueryRow(ctx, `
		SELECT a.id, v.id, v.manifest
		FROM apps.apps a JOIN apps.app_versions v ON v.id = a.current_version_id
		WHERE a.slug = $1 AND a.source = 'first_party'`, slug).Scan(&app, &version, &doc)
	if err != nil {
		return err
	}
	m, err := manifest.Parse(doc)
	if err != nil {
		return err
	}
	_, err = s.reachInstallations(ctx, tx, app, version, m, true)
	return err
}

var _ service.Publisher = (*Service)(nil)

func (s *Service) publishOne(ctx context.Context, tx pgx.Tx, a FirstPartyApp) error {
	doc, err := json.Marshal(a.Manifest)
	if err != nil {
		return err
	}
	var id uuid.UUID
	var source string
	err = tx.QueryRow(ctx, `
		INSERT INTO apps.apps (slug, name, owner_kind, source, verified, visibility)
		VALUES ($1, $2, 'platform', 'first_party', true, 'public')
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, updated_at = now()
		  WHERE apps.apps.source = 'first_party'
		RETURNING id, source`, a.Slug, a.Manifest.Name).Scan(&id, &source)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("its slug is another app's")
	} else if err != nil {
		return err
	}
	var versionID uuid.UUID
	var same bool
	err = tx.QueryRow(ctx, `
		SELECT id, manifest_sha256 = sha256(convert_to($3::jsonb::text, 'UTF8'))
		FROM apps.app_versions WHERE app_id = $1 AND version = $2`, id, a.Manifest.Version, doc).
		Scan(&versionID, &same)
	switch {
	case err == nil && !same:
		return fmt.Errorf("its manifest changed under version %s: give it the next version", a.Manifest.Version)
	case err == nil:
		return nil
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO apps.app_versions (app_id, version, manifest, state, published_at)
		VALUES ($1, $2, $3, 'published', now()) RETURNING id`,
		id, a.Manifest.Version, doc).Scan(&versionID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE apps.apps SET current_version_id = $2, updated_at = now() WHERE id = $1`,
		id, versionID)
	return err
}

// FirstPartyKinds is each first-party slug's kind, for what the API shows of an app: the registry's tables don't say.
func firstPartyKind(slug string) (Kind, AppStatus, string) {
	a, ok := firstPartyApp(slug)
	if !ok {
		return "", "", ""
	}
	return a.Kind, a.Status, a.Area
}
