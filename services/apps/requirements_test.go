package apps

import (
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// One manifest model and one validator for every app: a foundation app's manifest, Harbinger's own app's and anyone
// else's are checked against the same registries, and anyone's may require Harbinger's own apps as ours do, but never
// a bundle, an app that isn't there, or itself.
func TestOneManifestModel(t *testing.T) {
	t.Parallel()
	reg := registries()
	contacts, _ := firstPartyApp("contacts")
	if err := contacts.Manifest.Validate(reg); err != nil {
		t.Errorf("a foundation app's manifest: %v", err)
	}
	theirs := manifest.Manifest{ManifestVersion: manifest.Version, Slug: "field-planner", Version: "1",
		Name: "Field Planner", Installation: &manifest.Installation{Scopes: []manifest.ScopeRequest{
			{Name: "members:read", Reason: "Assigns visits."}}},
		Requires: []manifest.Requirement{{App: "contacts", Version: ">=1"}, {App: "pipeline", Version: ">=1"}}}
	if err := theirs.Validate(reg); err != nil {
		t.Errorf("anyone's manifest requiring Harbinger's apps: %v", err)
	}
	for _, c := range []struct {
		requires manifest.Requirement
		field    string
	}{
		{manifest.Requirement{App: "crm-bundle", Version: ">=1"}, "requires.0.app"},
		{manifest.Requirement{App: "teleporter", Version: ">=1"}, "requires.0.app"},
		{manifest.Requirement{App: "field-planner", Version: ">=1"}, "requires.0.app"},
		{manifest.Requirement{App: "pipeline", Version: ">=2"}, "requires.0.version"},
		{manifest.Requirement{App: "pipeline", Version: "1"}, "requires.0.version"},
	} {
		m := theirs
		m.Requires = []manifest.Requirement{c.requires}
		err := m.Validate(reg)
		me, ok := errors.AsType[*manifest.Error](err)
		if !ok || len(me.Fields[c.field]) == 0 {
			t.Errorf("requiring %+v: %v, want an error at %s", c.requires, err, c.field)
		}
	}
}

// Requirements resolve as a graph: deepest first, each once however many apps need it, and a loop is refused.
func TestRequirementGraph(t *testing.T) {
	t.Parallel()
	graph := func(g map[string][]string) func(string) []string { return func(s string) []string { return g[s] } }
	order, ok := requirementsOf("quotes", graph(map[string][]string{
		"quotes": {"pipeline", "catalog"}, "pipeline": {"contacts"}, "catalog": nil, "contacts": nil}))
	if !ok || !slices.Equal(order, []string{"contacts", "pipeline", "catalog"}) {
		t.Errorf("quotes: %v %v", order, ok)
	}
	order, ok = requirementsOf("orders", graph(map[string][]string{
		"orders": {"invoicing", "customers"}, "invoicing": {"customers"}, "customers": {"contacts"}}))
	if !ok || !slices.Equal(order, []string{"contacts", "customers", "invoicing"}) {
		t.Errorf("a diamond: %v %v", order, ok)
	}
	for name, g := range map[string]map[string][]string{
		"to itself":   {"a": {"a"}},
		"through two": {"a": {"b"}, "b": {"a"}},
		"below it":    {"a": {"b"}, "b": {"c"}, "c": {"b"}},
	} {
		if _, ok := requirementsOf("a", graph(g)); ok {
			t.Errorf("a loop %s is taken", name)
		}
	}
}

// entries are a workspace's security log entries of an action, each its subjects, oldest first.
func (d *devs) entries(workspace uuid.UUID, action string) []map[string]string {
	d.t.Helper()
	var out []map[string]string
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		rows, err := tx.Query(d.t.Context(), `SELECT subjects FROM securitylog.workspace_events WHERE action = $1
			ORDER BY created_at, id`, action)
		if err != nil {
			return err
		}
		raws, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
		for _, raw := range raws {
			var s map[string]string
			if err := json.Unmarshal(raw, &s); err != nil {
				return err
			}
			out = append(out, s)
		}
		return err
	}); err != nil {
		d.t.Fatal(err)
	}
	return out
}

// Anyone's app may require Harbinger's own, and installs as ours do: installing brings what it requires, each written to the log as exactly what was
// made; another workspace's installations are 404 to the first, and its log holds nothing of them; and removing goes
// in order, each entry saying what went.
func TestInstallingWithRequirements(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob := session(d.alice, time.Minute), session(d.bob, time.Minute)
	reasons := []map[string]string{{"name": "members:read", "reason": "Assigns visits."}}
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/apps", map[string]any{"slug": slug("planner"),
		"name": "Field Planner", "installation_scopes": reasons,
		"requires": []map[string]string{{"app": "crm-bundle", "version": ">=1"}}}, nil); rec.Code != 422 {
		t.Errorf("requiring a bundle: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/apps", map[string]any{"slug": slug("planner"),
		"name": "Field Planner", "redirect_uris": []string{"https://planner.example/callback"},
		"oauth_scopes": []map[string]string{{"name": "user:read", "reason": "Shows your name."}},
		"requires":     []map[string]string{{"app": "pipeline", "version": ">=1"}}}, nil); rec.Code != 422 ||
		!strings.Contains(rec.Body.String(), `"requires"`) {
		t.Errorf("requiring with nothing to install: %d %s", rec.Code, rec.Body)
	}
	app := d.register(alice, d.acme, map[string]any{"visibility": "public",
		"requires": []map[string]string{{"app": "contacts", "version": ">=1"}, {"app": "pipeline", "version": ">=1"}}})
	if len(app.Requires) != 2 || app.Requires[1].App != "pipeline" {
		t.Errorf("what it requires: %+v", app.Requires)
	}
	v := d.publish(alice, app)
	install := func(who uuid.UUID, workspace uuid.UUID) (int, Installation, string) {
		var out Installation
		rec := d.do(session(who, time.Minute), http.MethodPost, ws(workspace)+"/installations",
			map[string]string{"app_id": app.ID.String(), "app_version_id": v.ID.String(), "via": "marketplace"}, &out)
		return rec.Code, out, rec.Body.String()
	}
	d.publishFirstParty()
	if code, _, _ := install(d.alice, d.globex); code != http.StatusNotFound {
		t.Errorf("installing on another workspace: %d, want 404", code)
	}
	code, made, body := install(d.bob, d.globex)
	if code != http.StatusCreated || made.Via != "marketplace" || !slices.Equal(made.Requires,
		[]string{"contacts", "pipeline"}) {
		t.Fatalf("installing: %d %s", code, body)
	}
	var installs []Installation
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installs)
	byApp := map[string]Installation{}
	for _, i := range installs {
		byApp[i.App.Slug] = i
	}
	pipeline := byApp["pipeline"]
	if len(installs) != 2 || pipeline.Via != "requirement" {
		t.Fatalf("globex's installations: %+v", installs)
	}
	want := []map[string]string{
		{"installation_id": pipeline.ID.UUID().String(), "app_id": pipeline.App.ID.UUID().String(),
			"app_version_id": pipeline.Version.ID.UUID().String(), "required_by_app_id": app.ID.UUID().String()},
		{"installation_id": made.ID.UUID().String(), "app_id": app.ID.UUID().String(),
			"app_version_id": v.ID.UUID().String()},
	}
	if got := d.entries(d.globex, securitylog.InstallationCreated); !slices.EqualFunc(got, want, maps.Equal) {
		t.Errorf("globex's log: %v, want %v", got, want)
	}
	if n := d.logged(d.acme, securitylog.InstallationCreated); n != 0 {
		t.Errorf("acme's log holds %d of globex's installations", n)
	}
	if rec := d.do(alice, http.MethodDelete, ws(d.globex)+"/installations/"+made.ID.String(), nil,
		nil); rec.Code != http.StatusNotFound {
		t.Errorf("removing another workspace's: %d, want 404", rec.Code)
	}
	if rec := d.do(alice, http.MethodDelete, ws(d.acme)+"/installations/"+made.ID.String(), nil,
		nil); rec.Code != http.StatusNoContent || len(d.entries(d.acme, securitylog.InstallationRemoved)) != 0 {
		t.Errorf("another workspace's installation by ID from acme: %d, and logged", rec.Code)
	}
	if rec := d.do(bob, http.MethodDelete, ws(d.globex)+"/installations/"+pipeline.ID.String(), nil,
		nil); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Field Planner") {
		t.Errorf("removing what it requires: %d %s", rec.Code, rec.Body)
	}
	for _, i := range []Installation{made, pipeline} {
		if rec := d.do(bob, http.MethodDelete, ws(d.globex)+"/installations/"+i.ID.String(), nil,
			nil); rec.Code != http.StatusNoContent {
			t.Errorf("removing %s: %d %s", i.App.Slug, rec.Code, rec.Body)
		}
	}
	want = []map[string]string{
		{"installation_id": made.ID.UUID().String(), "app_id": app.ID.UUID().String(),
			"app_version_id": v.ID.UUID().String()},
		{"installation_id": pipeline.ID.UUID().String(), "app_id": pipeline.App.ID.UUID().String(),
			"app_version_id": pipeline.Version.ID.UUID().String()},
	}
	if got := d.entries(d.globex, securitylog.InstallationRemoved); !slices.EqualFunc(got, want, maps.Equal) {
		t.Errorf("globex's removals: %v, want %v", got, want)
	}
}

// A requirement that can't be met is the caller's 422, saying which, never a 500: an app this install can't install
// (one the registry once had, say), or one at a version out of the range asked.
func TestUnmetRequirements(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	q := store.New(d.pool)
	for _, c := range []struct {
		requires manifest.Requirement
		says     string
	}{
		{manifest.Requirement{App: "teleporter", Version: ">=1"}, "needs teleporter, which can't be installed here"},
		{manifest.Requirement{App: "pipeline", Version: ">=9"}, "needs Pipeline at >=9, and it's at version 1"},
	} {
		m := &manifest.Manifest{Requires: []manifest.Requirement{c.requires}}
		_, err := requirements(t.Context(), q, "field-planner", "Field Planner", m, "body.app_id")
		var se huma.StatusError
		said, _ := json.Marshal(err)
		if !errors.As(err, &se) || se.GetStatus() != http.StatusUnprocessableEntity ||
			!strings.Contains(string(said), c.says) {
			t.Errorf("requiring %+v: %v", c.requires, err)
		}
	}
	// A planned app is 409 for an app that needs it, and left out of a bundle.
	_, err := requirements(t.Context(), q, "field-planner", "Field Planner", &manifest.Manifest{
		Requires: []manifest.Requirement{{App: "forecasting", Version: ">=1"}}}, "body.app_id")
	if se := huma.StatusError(nil); !errors.As(err, &se) || se.GetStatus() != http.StatusConflict {
		t.Errorf("requiring a planned app: %v, want 409", err)
	}
	crm, _ := firstPartyApp("crm" + BundleSuffix)
	brought, err := requirements(t.Context(), q, crm.Slug, crm.Manifest.Name, &crm.Manifest, "body.app_id")
	if err != nil || len(brought) != 2 || brought[0].Slug != "pipeline" || brought[1].Slug != "quotes" {
		t.Errorf("the CRM bundle brings %v, %v: want Pipeline and Quotes, its planned apps left out", brought, err)
	}
	got, err := requirements(t.Context(), q, "quotes", "Quotes", &FirstParty[slices.IndexFunc(FirstParty,
		func(a FirstPartyApp) bool { return a.Slug == "quotes" })].Manifest, "body.app_id")
	if err != nil || len(got) != 0 {
		t.Errorf("quotes brings %v, %v: want nothing, customers, catalog and agreements being included", got, err)
	}
}

// An install and a removal of the same app at once, in both workspaces: each answers as if it ran alone (201, 204, or
// 409 where the other got there first), never 500; nothing installed is ever left without what it requires; and the
// log holds an entry for each installation made and removed, no more.
func TestConcurrentInstallAndRemove(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	// An app that requires Pipeline, as an add-on would: anyone's, since every add-on of ours is still planned.
	planner := d.register(session(d.alice, time.Minute), d.acme, map[string]any{"visibility": "public",
		"requires": []map[string]string{{"app": "pipeline", "version": ">=1"}}})
	d.publish(session(d.alice, time.Minute), planner)
	for _, c := range []struct{ owner, workspace uuid.UUID }{{d.alice, d.acme}, {d.bob, d.globex}} {
		var list []InstallableApp
		d.do(session(c.owner, time.Minute), http.MethodGet, ws(c.workspace)+"/available-apps?limit=100", nil, &list)
		pipeline, addOn := availableApp(t, list, "pipeline"), availableApp(t, list, planner.Slug)
		post := func(a InstallableApp) int {
			return d.do(session(c.owner, time.Minute), http.MethodPost, ws(c.workspace)+"/installations",
				map[string]string{"app_id": a.ID.String(), "app_version_id": a.Version.ID.String()}, nil).Code
		}
		installed := func() map[string]Installation {
			var all []Installation
			d.do(session(c.owner, time.Minute), http.MethodGet, ws(c.workspace)+"/installations?limit=100", nil, &all)
			out := map[string]Installation{}
			for _, i := range all {
				out[i.App.Slug] = i
			}
			return out
		}
		for round := range 5 {
			if _, ok := installed()["pipeline"]; !ok {
				if code := post(pipeline); code != http.StatusCreated {
					t.Fatalf("round %d: installing pipeline: %d", round, code)
				}
			}
			there := installed()["pipeline"]
			var wg sync.WaitGroup
			codes := make([]int, 3)
			wg.Go(func() {
				codes[0] = d.do(session(c.owner, time.Minute), http.MethodDelete,
					ws(c.workspace)+"/installations/"+there.ID.String(), nil, nil).Code
			})
			wg.Go(func() { codes[1] = post(pipeline) })
			wg.Go(func() { codes[2] = post(addOn) })
			wg.Wait()
			if !slices.Contains([]int{204, 409}, codes[0]) || !slices.Contains([]int{201, 409}, codes[1]) ||
				!slices.Contains([]int{201, 409}, codes[2]) {
				t.Errorf("round %d: removing %d, installing pipeline %d, the add-on %d", round, codes[0], codes[1],
					codes[2])
			}
			now := installed()
			for slug, i := range now {
				for _, r := range i.Requires {
					if _, ok := now[r]; !ok && !IsFoundation(r) {
						t.Errorf("round %d: %s is installed without %s", round, slug, r)
					}
				}
			}
			if q, ok := now[planner.Slug]; ok {
				if rec := d.do(session(c.owner, time.Minute), http.MethodDelete,
					ws(c.workspace)+"/installations/"+q.ID.String(), nil, nil); rec.Code != http.StatusNoContent {
					t.Fatalf("round %d: removing the add-on: %d %s", round, rec.Code, rec.Body)
				}
			}
		}
		made := len(d.entries(c.workspace, securitylog.InstallationCreated))
		gone := len(d.entries(c.workspace, securitylog.InstallationRemoved))
		if made-gone != len(installed()) {
			t.Errorf("the log: %d made, %d removed, and %d installed", made, gone, len(installed()))
		}
	}
}
