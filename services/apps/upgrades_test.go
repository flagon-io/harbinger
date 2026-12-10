package apps

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// held is the version and scopes of the workspace's installation of the app with this slug, read in its tenant.
func (d *devs) held(workspace uuid.UUID, slug string) (string, []string) {
	d.t.Helper()
	var version string
	var scopes []string
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(d.t.Context(), `SELECT v.version, i.scopes FROM apps.installations i
			JOIN apps.app_versions v ON v.id = i.app_version_id JOIN apps.apps a ON a.id = i.app_id
			WHERE a.slug = $1`, slug).Scan(&version, &scopes)
	}); err != nil {
		d.t.Fatalf("%s's %s: %v", workspace, slug, err)
	}
	return version, scopes
}

// pendingUpgrades counts the workspace's upgrade requests still waiting, read in its tenant.
func (d *devs) pendingUpgrades(workspace uuid.UUID) int {
	d.t.Helper()
	var n int
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(d.t.Context(), `SELECT count(*) FROM apps.installation_requests
			WHERE kind = 'upgrade' AND status = 'pending'`).Scan(&n)
	}); err != nil {
		d.t.Fatal(err)
	}
	return n
}

// upgradeEntry is the workspace's one installation.upgraded entry: its subjects and details, read in its tenant.
func (d *devs) upgradeEntry(workspace uuid.UUID) (map[string]string, map[string]any) {
	d.t.Helper()
	var subjects, details []byte
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(d.t.Context(), `SELECT subjects, details FROM securitylog.workspace_events
			WHERE action = $1`, securitylog.InstallationUpgraded).Scan(&subjects, &details)
	}); err != nil {
		d.t.Fatal(err)
	}
	var s map[string]string
	var dt map[string]any
	if err := json.Unmarshal(subjects, &s); err != nil {
		d.t.Fatal(err)
	}
	if err := json.Unmarshal(details, &dt); err != nil {
		d.t.Fatal(err)
	}
	return s, dt
}

// installOwn installs the first-party app with this slug on workspace, as its owner would from Add apps.
func (d *devs) installOwn(owner, workspace uuid.UUID, slug string) {
	d.t.Helper()
	row, err := store.New(d.pool).InstallableApp(d.t.Context(), slug)
	if err != nil {
		d.t.Fatal(err)
	}
	a, err := readInstallable(row)
	if err != nil {
		d.t.Fatal(err)
	}
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		_, _, err := New(d.pool).install(d.t.Context(), tx, auth.Principal{User: owner}, workspace, a, a.VersionID,
			a.m, viaMarketplace, "apps")
		return err
	}); err != nil {
		d.t.Fatal(err)
	}
}

// Harbinger's own apps are kept on their current version: a release whose version of one asks for more (a scope, and
// an app the workspaces don't have) moves both workspaces' installations to it at once, with no request and no
// approval, installing what it now requires and settling a request still waiting, and writes each workspace's
// security log with both versions and the scope it added. Each workspace's log is its own. The app is a copy of the
// pipeline under a slug of its own, so the registry every other test reads keeps its versions.
func TestFirstPartyVersionsApplyAtOnce(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	svc := New(d.pool)
	own, _ := firstPartyApp("pipeline")
	own.Slug = slug("pipeline")
	own.Manifest.Slug = own.Slug
	publish := func(a FirstPartyApp) uuid.UUID {
		var v uuid.UUID
		if err := pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
			if err := svc.publishOne(t.Context(), tx, a); err != nil {
				return err
			}
			return tx.QueryRow(t.Context(), `SELECT current_version_id FROM apps.apps WHERE slug = $1`,
				a.Slug).Scan(&v)
		}); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v1 := publish(own)
	d.installOwn(d.alice, d.acme, own.Slug)
	d.installOwn(d.bob, d.globex, own.Slug)

	// The next release's version asks for a scope neither workspace gave it, and requires the knowledge base too.
	next := own
	in := *own.Manifest.Installation
	in.Scopes = append(slices.Clone(in.Scopes), manifest.ScopeRequest{Name: scope.InvitationsRead,
		Reason: "Shows who's been invited to sell."})
	next.Manifest.Installation, next.Manifest.Version = &in, "2"
	next.Manifest.Requires = append(slices.Clone(own.Manifest.Requires),
		manifest.Requirement{App: "knowledge-base", Version: ">=" + firstPartyVersion})
	v2 := publish(next)
	// A request for it already waiting in globex, as an earlier release could have left one, is settled too.
	if err := database.InTenant(t.Context(), d.pool, d.globex, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO apps.installation_requests (kind, app_id, app_version_id,
			installation_id) SELECT 'upgrade', app_id, $1, id FROM apps.installations WHERE app_version_id = $2`,
			v2, v1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := d.pendingUpgrades(d.globex); n != 1 {
		t.Fatalf("globex's waiting request: %d", n)
	}
	keep := func() {
		if err := pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
			return svc.keepCurrent(t.Context(), tx, own.Slug)
		}); err != nil {
			t.Fatal(err)
		}
	}
	keep()

	for _, w := range []uuid.UUID{d.acme, d.globex} {
		version, scopes := d.held(w, own.Slug)
		if version != "2" || !slices.Contains(scopes, scope.InvitationsRead) {
			t.Errorf("%s's installation: version %s, %v, want 2 with %s", w, version, scopes, scope.InvitationsRead)
		}
		if version, _ := d.held(w, "knowledge-base"); version != firstPartyVersion {
			t.Errorf("%s's knowledge base, which version 2 requires: %q", w, version)
		}
		// The app brought it, for no person: none chose it.
		var person, app *uuid.UUID
		if err := database.InTenant(t.Context(), d.pool, w, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT actor_user_id, actor_app_id FROM securitylog.workspace_events
				WHERE action = $1`, securitylog.InstallationCreated).Scan(&person, &app)
		}); err != nil || person != nil || app == nil {
			t.Errorf("%s's entry for what it brought: by %v and %v, %v, want the app alone", w, person, app, err)
		}
		if n := d.pendingUpgrades(w); n != 0 {
			t.Errorf("%s has %d upgrade requests waiting, want 0", w, n)
		}
		if up, asked, made := d.logged(w, securitylog.InstallationUpgraded),
			d.logged(w, securitylog.InstallationUpgradeRequested),
			d.logged(w, securitylog.InstallationCreated); up != 1 || asked != 0 || made != 1 {
			t.Errorf("%s's log: %d upgraded, %d upgrade_requested, %d created, want 1, 0 and 1", w, up, asked, made)
		}
		subjects, details := d.upgradeEntry(w)
		added, _ := details["added_scopes"].([]any)
		if details["previous_version"] != "1" || details["version"] != "2" || len(added) != 1 ||
			added[0] != scope.InvitationsRead || subjects["app_version_id"] != v2.String() ||
			subjects["previous_app_version_id"] != v1.String() {
			t.Errorf("%s's upgrade entry: %v, %v", w, subjects, details)
		}
	}

	// Keeping it current again, as every release does, finds nothing to move.
	keep()
	if n := d.logged(d.acme, securitylog.InstallationUpgraded); n != 1 {
		t.Errorf("acme's log after keeping it current again: %d upgraded, want 1", n)
	}
}

// Anyone else's version that asks for more still waits in each workspace, as an upgrade request for its owners and
// admins: both workspaces keep the version they accepted, each asked once, in its own log.
func TestThirdPartyVersionsAskForMore(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob := session(d.alice, time.Minute), session(d.bob, time.Minute)
	app := d.register(alice, d.acme, map[string]any{"visibility": "public"})
	v1 := d.publish(alice, app)
	for _, w := range []struct{ who, workspace uuid.UUID }{{d.alice, d.acme}, {d.bob, d.globex}} {
		if rec := d.do(session(w.who, time.Minute), http.MethodPost, ws(w.workspace)+"/installations",
			map[string]string{"app_id": app.ID.String(), "app_version_id": v1.ID.String()},
			nil); rec.Code != http.StatusCreated {
			t.Fatalf("installing: %d %s", rec.Code, rec.Body)
		}
	}
	d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), asksFor("members:read", "invitations:read"), nil)
	d.publish(alice, app)
	for _, w := range []uuid.UUID{d.acme, d.globex} {
		if _, scopes := d.held(w, app.Slug); len(scopes) != 1 {
			t.Errorf("%s's installation took the version asking for more: %v", w, scopes)
		}
		if n := d.pendingUpgrades(w); n != 1 {
			t.Errorf("%s has %d upgrade requests, want 1", w, n)
		}
		if up, asked := d.logged(w, securitylog.InstallationUpgraded),
			d.logged(w, securitylog.InstallationUpgradeRequested); up != 0 || asked != 1 {
			t.Errorf("%s's log: %d upgraded, %d upgrade_requested, want 0 and 1", w, up, asked)
		}
	}
	var pending []InstallationRequest
	d.do(bob, http.MethodGet, ws(d.globex)+"/installation-requests", nil, &pending)
	if len(pending) != 1 || pending[0].Kind != "upgrade" {
		t.Errorf("globex's requests: %+v", pending)
	}
}
