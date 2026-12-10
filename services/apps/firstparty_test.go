package apps

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
)

// The first-party registry holds together: every catalog app that isn't the core's is in it, once, with a manifest
// that validates; the foundation apps are exactly the ten every workspace has, each requiring only foundation apps
// below it, as the owner's diagram has them; every installable app says what it needs; a bundle requires its apps but
// never the core's; and no requirements close a loop.
func TestFirstPartyRegistry(t *testing.T) {
	t.Parallel()
	foundation := map[string][]string{
		"contacts": nil, "customers": {"contacts"}, "catalog": nil, "invoicing": {"customers", "catalog"},
		"scheduling": nil, "inventory": {"catalog"}, "time": nil,
		"agreements": {"customers", "catalog", "invoicing"}, "employees": nil, "inbox": {"contacts"},
	}
	reg := registries()
	seen := map[string]bool{}
	for _, a := range FirstParty {
		if seen[a.Slug] {
			t.Errorf("%s is in the registry twice", a.Slug)
		}
		seen[a.Slug] = true
		if err := a.Manifest.Validate(reg); err != nil {
			t.Errorf("%s: %v", a.Slug, err)
		}
		if _, ok := requirementsOf(a.Slug, firstPartyRequires); !ok {
			t.Errorf("%s: its requirements close a loop", a.Slug)
		}
		requires := requiredSlugs(&a.Manifest)
		switch a.Kind {
		case KindFoundation:
			want, ok := foundation[a.Slug]
			if !ok || (!slices.Equal(requires, want) && (len(requires) != 0 || len(want) != 0)) {
				t.Errorf("foundation app %s requires %v, want %v", a.Slug, requires, want)
			}
		case KindApp:
			if _, ok := needs[a.Slug]; !ok {
				t.Errorf("app %s says nothing of what it needs", a.Slug)
			}
		case KindBundle:
			if !strings.HasSuffix(a.Slug, BundleSuffix) || len(requires) == 0 {
				t.Errorf("bundle %s: %v", a.Slug, requires)
			}
		}
		if l := a.Manifest.Listing; l == nil || l.Audience == "" || len(l.Adds.Objects)+len(l.Adds.Pages) == 0 ||
			a.Manifest.Description == "" {
			t.Errorf("%s says too little of itself: %+v", a.Slug, l)
		}
		for _, r := range requires {
			if a.Kind == KindFoundation && !IsFoundation(r) {
				t.Errorf("foundation app %s requires %s, which isn't one", a.Slug, r)
			}
		}
	}
	var got []string
	for _, a := range FirstParty {
		if a.Kind == KindFoundation {
			got = append(got, a.Slug)
		}
	}
	if len(got) != len(foundation) {
		t.Errorf("foundation apps: %v, want the ten", got)
	}
	for _, c := range Official.Apps {
		if _, ok := firstPartyApp(c.Slug); ok == (c.Tier == Core) {
			t.Errorf("catalog app %s (%s): in the registry %v", c.Slug, c.Tier, ok)
		}
	}
	// Tags match an app to the business it fits: a business working at its customers' places is pointed to field
	// service, never to a shop's orders unless it also sells online.
	orders, _ := firstPartyApp("orders")
	field, _ := firstPartyApp("field-service" + BundleSuffix)
	if slices.Contains(orders.Manifest.Listing.Tags.Activities, "on-site") ||
		!slices.Contains(orders.Manifest.Listing.Tags.Activities, "online") ||
		!slices.Contains(field.Manifest.Listing.Tags.Activities, "on-site") {
		t.Errorf("tags: orders %v, field service %v", orders.Manifest.Listing.Tags, field.Manifest.Listing.Tags)
	}
	if !held("pipeline") || !held("webhooks") || !held("crm-bundle") || held("field-planner") {
		t.Error("held slugs: every first-party one and the catalog's, nothing else")
	}
}

// A requirement's range takes a version by its leading number.
func TestRequirementSatisfies(t *testing.T) {
	t.Parallel()
	r := manifest.Requirement{App: "contacts", Version: ">=2"}
	for version, want := range map[string]bool{"1": false, "2": true, "10.1.0": true, "x": false} {
		if r.Satisfies(version) != want {
			t.Errorf("%s: %v, want %v", version, !want, want)
		}
	}
}

// availableApp is the app with this slug in a workspace's list.
func availableApp(t *testing.T, list []InstallableApp, slug string) InstallableApp {
	t.Helper()
	i := slices.IndexFunc(list, func(a InstallableApp) bool { return a.Slug == slug })
	if i < 0 {
		t.Fatalf("%s isn't listed", slug)
	}
	return list[i]
}

// publishFirstParty writes the registry into the test database, as harbinger migrate does: twice, since publishing
// is idempotent.
func (d *devs) publishFirstParty() {
	d.t.Helper()
	for range 2 {
		if err := New(d.pool).Publish(d.t.Context(), d.pool); err != nil {
			d.t.Fatal(err)
		}
	}
}

// Installing a bundle installs the apps it requires that the workspace lacks, each its own installation, came as a
// requirement, and in the workspace's security log; foundation apps are never installed, and never logged. Each
// workspace sees only its own. Nothing another installed app requires can be removed until that one is; a member can
// neither install nor remove.
func TestInstallingFirstParty(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	alice, carol, bob := session(d.alice, time.Minute), session(d.carol, time.Minute), session(d.bob, time.Minute)

	var list []InstallableApp
	if rec := d.do(alice, http.MethodGet, ws(d.acme)+"/available-apps?limit=100", nil, &list); rec.Code != 200 {
		t.Fatalf("listing: %d %s", rec.Code, rec.Body)
	}
	// A page at a time, by name: the pages follow on, with nothing twice.
	var first, second []InstallableApp
	rec := d.do(alice, http.MethodGet, ws(d.acme)+"/available-apps?limit=5", nil, &first)
	link := rec.Header().Get("Link")
	next, _, _ := strings.Cut(strings.TrimPrefix(link, "<"+testAPI), ">")
	d.do(alice, http.MethodGet, next, nil, &second)
	if len(first) != 5 || len(second) != 5 || first[4].Name > second[0].Name || first[0].Name != list[0].Name ||
		second[0].ID != list[5].ID {
		t.Errorf("paging: %d then %d, from %q", len(first), len(second), link)
	}
	bundle := availableApp(t, list, "crm-bundle")
	if !bundle.ByHarbinger || bundle.Kind != "bundle" || bundle.WorkspaceID != nil || bundle.InstallationID != nil ||
		bundle.Configuration == nil || *bundle.Configuration != 1 || bundle.Listing == nil ||
		bundle.Listing.Audience == "" || !slices.Contains(bundle.Listing.Pages, "Pipeline") ||
		!slices.Contains(bundle.Listing.Tags.Activities, "sell") {
		t.Errorf("the CRM bundle: %+v", bundle)
	}
	var brings, included []string
	for _, r := range bundle.Requires {
		if r.Foundation {
			included = append(included, r.Slug)
		} else {
			brings = append(brings, r.Slug)
		}
	}
	slices.Sort(brings)
	if !slices.Equal(brings, []string{"forecasting", "pipeline", "quotes"}) ||
		!slices.Contains(included, "contacts") || !slices.Contains(included, "catalog") {
		t.Errorf("what it brings: %v, and what's included: %v", brings, included)
	}

	post := func(who uuid.UUID, workspace uuid.UUID, app InstallableApp) (int, Installation) {
		var out Installation
		rec := d.do(session(who, time.Minute), http.MethodPost, ws(workspace)+"/installations",
			map[string]string{"app_id": app.ID.String(), "app_version_id": app.Version.ID.String()}, &out)
		return rec.Code, out
	}
	if code, _ := post(d.carol, d.acme, bundle); code != http.StatusForbidden {
		t.Errorf("a member installing: %d, want 403", code)
	}
	code, made := post(d.alice, d.acme, bundle)
	if code != http.StatusCreated || made.Via != "marketplace" || made.App.Kind != "bundle" ||
		!made.App.ByHarbinger || made.Configuration == nil {
		t.Fatalf("installing the bundle: %d %+v", code, made)
	}
	var installs []Installation
	d.do(carol, http.MethodGet, ws(d.acme)+"/installations", nil, &installs)
	vias := map[string]string{}
	for _, i := range installs {
		vias[i.App.Slug] = i.Via
	}
	if len(vias) != 4 || vias["pipeline"] != "requirement" || vias["quotes"] != "requirement" ||
		vias["forecasting"] != "requirement" || vias["crm-bundle"] != "marketplace" {
		t.Errorf("acme's installations: %v", vias)
	}
	if n := d.logged(d.acme, securitylog.InstallationCreated); n != 4 {
		t.Errorf("acme's log: %d installed, want 4, and no foundation app", n)
	}
	var theirs []Installation
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &theirs)
	if len(theirs) != 0 || d.logged(d.globex, securitylog.InstallationCreated) != 0 {
		t.Errorf("globex sees acme's installations: %+v", theirs)
	}

	svc := New(d.pool)
	on, err := svc.InstalledApps(t.Context(), d.acme)
	if err != nil || !slices.Contains(on, "pipeline") || !slices.Contains(on, "contacts") {
		t.Errorf("acme's apps on: %v, %v", on, err)
	}
	fresh, err := svc.InstalledApps(t.Context(), uuid.NewV7()) // a workspace made this moment
	if err != nil || !slices.Equal(fresh, FoundationApps()) {
		t.Errorf("a new workspace's apps on: %v, %v, want every foundation app", fresh, err)
	}
	if theirs, _ := svc.InstalledApps(t.Context(), d.globex); slices.Contains(theirs, "pipeline") {
		t.Errorf("globex has acme's apps on: %v", theirs)
	}

	d.do(alice, http.MethodGet, ws(d.acme)+"/available-apps?limit=100", nil, &list)
	if p := availableApp(t, list, "pipeline"); p.InstallationID == nil || !slices.Contains(p.UsedBy, "Quotes") ||
		!slices.Contains(p.UsedBy, "CRM") {
		t.Errorf("pipeline in acme's list: %+v", p)
	}
	var globexList []InstallableApp
	d.do(bob, http.MethodGet, ws(d.globex)+"/available-apps?limit=100", nil, &globexList)
	if p := availableApp(t, globexList, "pipeline"); p.InstallationID != nil || len(p.UsedBy) != 0 {
		t.Errorf("globex's list shows acme's installations: %+v", p)
	}

	id := func(slug string) string {
		for _, i := range installs {
			if i.App.Slug == slug {
				return i.ID.String()
			}
		}
		t.Fatalf("no installation of %s", slug)
		return ""
	}
	remove := func(p uuid.UUID, slug string) (int, string) {
		rec := d.do(session(p, time.Minute), http.MethodDelete, ws(d.acme)+"/installations/"+id(slug), nil, nil)
		return rec.Code, rec.Body.String()
	}
	if code, body := remove(d.alice, "pipeline"); code != http.StatusConflict || !strings.Contains(body, "Quotes") ||
		!strings.Contains(body, "Forecasting") || !strings.Contains(body, "CRM") {
		t.Errorf("removing what others require: %d %s", code, body)
	}
	if code, _ := remove(d.carol, "crm-bundle"); code != http.StatusForbidden {
		t.Errorf("a member removing: %d, want 403", code)
	}
	for _, slug := range []string{"crm-bundle", "quotes", "forecasting", "pipeline"} {
		if code, body := remove(d.alice, slug); code != http.StatusNoContent {
			t.Errorf("removing %s: %d %s", slug, code, body)
		}
	}
	if n := d.logged(d.acme, securitylog.InstallationRemoved); n != 4 {
		t.Errorf("acme's log: %d removed, want 4", n)
	}
}

// A foundation app is part of Harbinger, not an app: in either workspace it's in neither the workspace's list nor
// the install screens' (by its slug too), never installed, nor asked for (422), and nothing's logged.
func TestFoundationAppsAreUnlisted(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	var contactsID, versionID uuid.UUID
	if err := d.pool.QueryRow(t.Context(), `SELECT id, current_version_id FROM apps.apps
		WHERE slug = 'contacts' AND source = 'first_party'`).Scan(&contactsID, &versionID); err != nil {
		t.Fatal(err)
	}
	foundation := func(a InstallableApp) bool { return a.ByHarbinger && IsFoundation(a.Slug) }
	for _, c := range []struct {
		owner, member, workspace uuid.UUID
	}{{d.alice, d.carol, d.acme}, {d.bob, d.dave, d.globex}} {
		owner := session(c.owner, time.Minute)
		var list []InstallableApp
		d.do(owner, http.MethodGet, ws(c.workspace)+"/available-apps?limit=100", nil, &list)
		if len(list) == 0 || slices.ContainsFunc(list, foundation) {
			t.Errorf("the workspace's list: %d apps, with a foundation app: %v", len(list),
				slices.ContainsFunc(list, foundation))
		}
		var bySlug []InstallableApp
		if rec := d.do(owner, http.MethodGet, "/installable-apps?slug=contacts", nil, &bySlug); rec.Code != 200 ||
			len(bySlug) != 0 {
			t.Errorf("contacts by its slug: %d %+v", rec.Code, bySlug)
		}
		// Every page of the install screens' list, a few at a time: the pages still follow on without them.
		var all []InstallableApp
		for next := "/installable-apps?limit=7"; next != ""; {
			var page []InstallableApp
			rec := d.do(owner, http.MethodGet, next, nil, &page)
			all = append(all, page...)
			next, _, _ = strings.Cut(strings.TrimPrefix(rec.Header().Get("Link"), "<"+testAPI), ">")
		}
		if !slices.ContainsFunc(all, func(a InstallableApp) bool { return a.Slug == "pipeline" }) ||
			slices.ContainsFunc(all, foundation) {
			t.Errorf("installable apps, every page: %d, with a foundation app: %v", len(all),
				slices.ContainsFunc(all, foundation))
		}
		body := map[string]string{"app_id": typeid.AppID(contactsID).String(),
			"app_version_id": typeid.AppVersionID(versionID).String()}
		if rec := d.do(session(c.owner, time.Minute), http.MethodPost, ws(c.workspace)+"/installations", body,
			nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "included") {
			t.Errorf("installing a foundation app: %d %s", rec.Code, rec.Body)
		}
		if rec := d.do(session(c.member, time.Minute), http.MethodPost, ws(c.workspace)+"/installation-requests",
			map[string]string{"app_id": typeid.AppID(contactsID).String()}, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("asking for a foundation app: %d %s", rec.Code, rec.Body)
		}
		if n := d.logged(c.workspace, securitylog.InstallationCreated) +
			d.logged(c.workspace, securitylog.InstallationRequested); n != 0 {
			t.Errorf("logged %d", n)
		}
	}
}

// Publishing again changes nothing; a first-party manifest changed under the same version is refused, so a change
// asks for the next one.
func TestPublishRefusesAChangedVersion(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	var versions int
	if err := d.pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.app_versions v JOIN apps.apps a
		ON a.id = v.app_id WHERE a.slug = 'pipeline'`).Scan(&versions); err != nil || versions != 1 {
		t.Errorf("pipeline's versions: %d, %v", versions, err)
	}
	changed, _ := firstPartyApp("pipeline")
	changed.Manifest.Description = "Something else."
	err := pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
		return New(d.pool).publishOne(t.Context(), tx, changed)
	})
	if err == nil || !strings.Contains(err.Error(), "next version") {
		t.Errorf("a changed manifest: %v", err)
	}
}
