package apps

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// seededApps are two apps no other test or run uses (the test database is shared, so never seed.Apps): acme's, public,
// installed on globex by bob; and globex's, public, which carol, a member of acme, has asked acme for.
func (d *devs) seededApps() (ours, theirs seed.App) {
	acct := func(id, workspace uuid.UUID) seed.Account {
		return seed.Account{ID: typeid.UserID(id), Memberships: []seed.Membership{{Workspace: seed.Workspace{ID: typeid.WorkspaceID(workspace)}}}}
	}
	acme, globex := seed.Workspace{ID: typeid.WorkspaceID(d.acme), Slug: "acme"}, seed.Workspace{ID: typeid.WorkspaceID(d.globex), Slug: "globex"}
	scopes := []seed.Scope{{Name: "members:read", Reason: "Finds who each submission goes to."},
		{Name: "teams:read", Reason: "Sends a submission to a team."}}
	ours = seed.App{ID: typeid.AppID(uuid.NewV7()), ClientID: typeid.ClientID(uuid.NewV7()), VersionID: typeid.AppVersionID(uuid.NewV7()),
		ClientIdentifier: uuid.NewV7().String(), Slug: slug("relay"), Name: "Relay", Description: "Relays forms.",
		HomepageURL: "https://relay.example.test", Owner: acme, RegisteredBy: acct(d.alice, d.acme), Public: true,
		RedirectURIs: []string{"https://relay.example.test/callback"},
		OAuthScopes:  []seed.Scope{{Name: "user:read", Reason: "Shows your name."}}, InstallationScopes: scopes,
		Installations: []seed.Installation{{ID: typeid.InstallationID(uuid.NewV7()), Workspace: globex, By: acct(d.bob, d.globex)}}}
	theirs = seed.App{ID: typeid.AppID(uuid.NewV7()), ClientID: typeid.ClientID(uuid.NewV7()), VersionID: typeid.AppVersionID(uuid.NewV7()),
		ClientIdentifier: uuid.NewV7().String(), Slug: slug("digest"), Name: "Digest", Owner: globex,
		RegisteredBy: acct(d.bob, d.globex), Public: true, InstallationScopes: scopes,
		Requests: []seed.Request{{ID: typeid.InstallationRequestID(uuid.NewV7()), Workspace: acme, By: acct(d.carol, d.acme)}}}
	return ours, theirs
}

func (d *devs) seed(mode seed.Mode, apps ...seed.App) {
	d.t.Helper()
	if err := New(d.pool).Seeder(apps).Seed(d.t.Context(), mode, nil); err != nil {
		d.t.Fatalf("seeding (%s): %v", mode, err)
	}
}

// seededState is what a test checks of two seeded apps: ours as acme's owner sees it, its installation on globex,
// and acme's pending requests.
type seededState struct {
	app           App
	installations []Installation
	requests      []InstallationRequest
}

func (d *devs) seededState(ours seed.App) seededState {
	d.t.Helper()
	var s seededState
	if rec := d.do(session(d.alice, time.Minute), http.MethodGet, "/apps/"+ours.ID.String(), nil, &s.app); rec.Code != 200 {
		d.t.Fatalf("getting the seeded app: %d %s", rec.Code, rec.Body)
	}
	d.do(session(d.bob, time.Minute), http.MethodGet, ws(d.globex)+"/installations", nil, &s.installations)
	d.do(session(d.alice, time.Minute), http.MethodGet, ws(d.acme)+"/installation-requests", nil, &s.requests)
	return s
}

// asWritten fails the test unless the seeded apps are as written: ours published at version 1, public, with no
// draft; installed on globex holding version 1 and its scopes; and theirs asked for, pending, on acme, by carol.
func (d *devs) asWritten(ours, theirs seed.App) {
	d.t.Helper()
	s := d.seededState(ours)
	if s.app.Name != ours.Name || s.app.Visibility != "public" || s.app.Status != "active" || s.app.Draft != nil ||
		s.app.CurrentVersion == nil || s.app.CurrentVersion.ID != ours.VersionID ||
		s.app.CurrentVersion.Version != "1" || s.app.ClientID != ours.ClientIdentifier ||
		s.app.WorkspaceID != typeid.WorkspaceID(d.acme) || len(s.app.RedirectURIs) != 1 || len(s.app.InstallationScopes) != 2 {
		d.t.Errorf("the seeded app: %+v", s.app)
	}
	if len(s.installations) != 1 || s.installations[0].ID != ours.Installations[0].ID ||
		s.installations[0].Version.ID != ours.VersionID || s.installations[0].Status != "active" ||
		s.installations[0].InstalledBy != typeid.UserID(d.bob) || len(s.installations[0].Scopes) != 2 {
		d.t.Errorf("globex's installations: %+v", s.installations)
	}
	if len(s.requests) != 1 || s.requests[0].ID != theirs.Requests[0].ID ||
		s.requests[0].App.ID != theirs.ID || s.requests[0].Kind != "install" ||
		s.requests[0].Status != "pending" || s.requests[0].RequestedBy == nil ||
		*s.requests[0].RequestedBy != typeid.UserID(d.carol) {
		d.t.Errorf("acme's requests: %+v", s.requests)
	}
}

// Seeded, each app is as written. Seeding what's missing again leaves what's changed since as it is: a draft, and an
// installation suspended.
func TestSeedAppsMissingTwiceIsANoOp(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, theirs := d.seededApps()
	d.seed(seed.Missing, ours, theirs)
	d.asWritten(ours, theirs)

	alice, bob := session(d.alice, time.Minute), session(d.bob, time.Minute)
	if rec := d.do(alice, http.MethodPatch, "/apps/"+ours.ID.String(), map[string]string{"name": "Relay Two"},
		nil); rec.Code != 200 {
		t.Fatalf("changing it: %d %s", rec.Code, rec.Body)
	}
	installation := ws(d.globex) + "/installations/" + ours.Installations[0].ID.String()
	if rec := d.do(bob, http.MethodPatch, installation, map[string]string{"status": "suspended"}, nil); rec.Code != 200 {
		t.Fatalf("suspending it: %d %s", rec.Code, rec.Body)
	}
	d.seed(seed.Missing, ours, theirs)
	s := d.seededState(ours)
	if s.app.Draft == nil || s.app.Name != "Relay Two" {
		t.Errorf("a draft made since, after seeding what's missing: %+v, want it left", s.app)
	}
	if len(s.installations) != 1 || s.installations[0].Status != "suspended" {
		t.Errorf("an installation suspended since, after seeding what's missing: %+v, want it left", s.installations)
	}
}

// Resetting puts every app back as written: one deleted is back, a draft is gone, an installation uninstalled is back,
// and a request declined is pending again.
func TestSeedAppsResetRestores(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, theirs := d.seededApps()
	d.seed(seed.Reset, ours, theirs)
	d.asWritten(ours, theirs)

	alice, bob := session(d.alice, time.Minute), session(d.bob, time.Minute)
	d.do(alice, http.MethodPatch, "/apps/"+ours.ID.String(), map[string]any{"name": "Relay Two",
		"visibility": "private"}, nil)
	installation := ws(d.globex) + "/installations/" + ours.Installations[0].ID.String()
	if rec := d.do(bob, http.MethodDelete, installation, nil, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("uninstalling: %d %s", rec.Code, rec.Body)
	}
	request := ws(d.acme) + "/installation-requests/" + theirs.Requests[0].ID.String()
	if rec := d.do(alice, http.MethodPatch, request, map[string]string{"status": "declined"}, nil); rec.Code != 200 {
		t.Fatalf("declining: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(bob, http.MethodDelete, "/apps/"+theirs.ID.String(), nil, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting theirs: %d %s", rec.Code, rec.Body)
	}

	d.seed(seed.Reset, ours, theirs)
	d.asWritten(ours, theirs)
	if rec := d.do(bob, http.MethodGet, "/apps/"+theirs.ID.String(), nil, nil); rec.Code != 200 {
		t.Errorf("an app deleted since, after a reset: %d, want it back", rec.Code)
	}
}

// Two seedings at once take turns and both finish, leaving one of each; an app's slug that's another app's is never
// taken from it.
func TestSeedAppsConcurrentlyAndRefuses(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, theirs := d.seededApps()
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() {
			mode := seed.Reset
			if i%2 == 1 {
				mode = seed.Missing
			}
			errs[i] = New(d.pool).Seeder([]seed.App{ours, theirs}).Seed(t.Context(), mode, nil)
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("seeding at once, %d: %v", i, err)
		}
	}
	d.asWritten(ours, theirs)

	thief := theirs
	thief.ID, thief.ClientID, thief.VersionID, thief.ClientIdentifier = typeid.AppID(uuid.NewV7()), typeid.ClientID(uuid.NewV7()), typeid.AppVersionID(uuid.NewV7()),
		uuid.NewV7().String()
	thief.Slug, thief.Requests = ours.Slug, nil
	err := New(d.pool).Seeder([]seed.App{thief}).Seed(t.Context(), seed.Reset, nil)
	if err == nil || !strings.Contains(err.Error(), "another app's") {
		t.Errorf("another app's slug: %v, want a refusal", err)
	}
	d.asWritten(ours, theirs)
}

// A seeded app asks for nothing the API would refuse: one that would is never seeded.
func TestSeedAppsRefusesWhatTheAPIWould(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, _ := d.seededApps()
	ours.InstallationScopes = []seed.Scope{{Name: "user:read", Reason: "Not a workspace's to give."}}
	if err := New(d.pool).Seeder([]seed.App{ours}).Seed(t.Context(), seed.Reset, nil); err == nil {
		t.Error("an installation asking for a person's scope: want a refusal")
	}
	var n int
	if err := d.pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.apps WHERE id = $1`, ours.ID).Scan(&n); err != nil ||
		n != 0 {
		t.Errorf("the refused app: %d rows (%v), want none", n, err)
	}
}

// A seeded public app installs on any other workspace as one registered through the API does, and each workspace
// sees its own installation alone: two tenants, globex with the seeded one and initech with its own.
func TestSeededAppInstallsElsewhere(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, theirs := d.seededApps()
	d.seed(seed.Missing, ours, theirs)
	initech, erin := uuid.NewV7(), uuid.NewV7()
	d.roster.set(erin, initech, auth.RoleOwner)
	e, bob := session(erin, time.Minute), session(d.bob, time.Minute)

	var found []InstallableApp
	d.do(e, http.MethodGet, "/installable-apps?slug="+ours.Slug, nil, &found)
	if len(found) != 1 || found[0].Version.ID != ours.VersionID || len(found[0].Scopes) != 2 {
		t.Fatalf("finding the seeded app from initech: %+v", found)
	}
	var mine Installation
	rec := d.do(e, http.MethodPost, ws(initech)+"/installations", map[string]string{"app_id": ours.ID.String(),
		"app_version_id": ours.VersionID.String()}, &mine)
	if rec.Code != http.StatusCreated || mine.App.ID != ours.ID || mine.InstalledBy != typeid.UserID(erin) {
		t.Fatalf("installing it on initech: %d %s", rec.Code, rec.Body)
	}

	var theirsListed, mineListed []Installation
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &theirsListed)
	d.do(e, http.MethodGet, ws(initech)+"/installations", nil, &mineListed)
	if len(theirsListed) != 1 || theirsListed[0].ID != ours.Installations[0].ID {
		t.Errorf("globex's installations: %+v, want the seeded one alone", theirsListed)
	}
	if len(mineListed) != 1 || mineListed[0].ID != mine.ID {
		t.Errorf("initech's installations: %+v, want its own alone", mineListed)
	}
	seeded := "/installations/" + ours.Installations[0].ID.String()
	if rec := d.do(e, http.MethodGet, ws(initech)+seeded, nil, nil); rec.Code != 404 {
		t.Errorf("initech getting globex's seeded installation: %d, want 404", rec.Code)
	}
	if rec := d.do(bob, http.MethodGet, ws(d.globex)+"/installations/"+mine.ID.String(), nil, nil); rec.Code != 404 {
		t.Errorf("globex getting initech's installation: %d, want 404", rec.Code)
	}
	var none []InstallationRequest
	d.do(e, http.MethodGet, ws(initech)+"/installation-requests", nil, &none)
	if len(none) != 0 {
		t.Errorf("initech sees acme's seeded request: %+v", none)
	}

	// Seeding again, in either mode, leaves initech's own installation alone.
	d.seed(seed.Missing, ours, theirs)
	d.seed(seed.Reset, ours, theirs)
	mineListed = nil
	d.do(e, http.MethodGet, ws(initech)+"/installations", nil, &mineListed)
	if len(mineListed) != 1 || mineListed[0].ID != mine.ID {
		t.Errorf("initech's installation after seeding again: %+v, want it left", mineListed)
	}
}
