package apps

import (
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// A seeded workspace has the apps seeded on it installed, by its owner, once however often it's seeded; another
// workspace has none; an app that isn't one of Harbinger's own, a foundation app, a planned app, or a workspace no
// seeded owner holds is refused; and what the seed installs (seed.Installs) is never planned, so seeding works.
func TestSeedingInstalls(t *testing.T) {
	t.Parallel()
	for _, in := range seed.Installs {
		if planned(in.Slug) {
			t.Errorf("the seed installs %s on %s, which is planned", in.Slug, in.Workspace.Slug)
		}
	}
	d := newDevs(t)
	d.publishFirstParty()
	acme := seed.Workspace{ID: typeid.WorkspaceID(d.acme), Slug: "acme"}
	globex := seed.Workspace{ID: typeid.WorkspaceID(d.globex), Slug: "globex"}
	accounts := []seed.Account{
		{ID: typeid.UserID(d.carol), Memberships: []seed.Membership{{Workspace: acme, Role: auth.RoleMember}}},
		{ID: typeid.UserID(d.alice), Memberships: []seed.Membership{{Workspace: acme, Role: auth.RoleOwner}}},
		{ID: typeid.UserID(d.bob), Memberships: []seed.Membership{{Workspace: globex, Role: auth.RoleOwner}}},
	}
	svc := New(d.pool)
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := svc.Installs([]seed.Install{{Workspace: acme, Slug: "pipeline"}}).Seed(t.Context(), mode,
			accounts); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	var installs []Installation
	d.do(session(d.alice, time.Minute), http.MethodGet, ws(d.acme)+"/installations", nil, &installs)
	if len(installs) != 1 || installs[0].App.Slug != "pipeline" ||
		installs[0].InstalledBy != typeid.UserID(d.alice) {
		t.Errorf("acme's installations: %+v, want pipeline once, by its owner", installs)
	}
	var theirs []Installation
	d.do(session(d.bob, time.Minute), http.MethodGet, ws(d.globex)+"/installations", nil, &theirs)
	if len(theirs) != 0 {
		t.Errorf("globex's installations: %+v, want none", theirs)
	}
	for _, bad := range []seed.Install{{Workspace: globex, Slug: "contacts"}, {Workspace: globex, Slug: "no-such-app"},
		{Workspace: globex, Slug: "forecasting"},
		{Workspace: seed.Workspace{ID: typeid.WorkspaceID(d.carol), Slug: "nobodys"}, Slug: "pipeline"}} {
		if err := svc.Installs([]seed.Install{bad}).Seed(t.Context(), seed.Missing, accounts); err == nil {
			t.Errorf("installing %s on %s: want refused", bad.Slug, bad.Workspace.Slug)
		}
	}
}
