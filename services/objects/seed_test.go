package objects_test

import (
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/objects"
)

// Seeding gives each seeded workspace its project once, whichever mode and however often, and leaves one the
// workspace changed as it is.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	accounts := []seed.Account{
		{Memberships: []seed.Membership{{Workspace: seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "one"}}}},
		{Memberships: []seed.Membership{{Workspace: seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "one"}},
			{Workspace: seed.Workspace{ID: typeid.WorkspaceID(other), Slug: "two"}}}},
	}
	sd := a.svc.Seeder()
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, accounts); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []struct {
		id   typeid.WorkspaceID
		name string
	}{{typeid.WorkspaceID(ws), "one"}, {typeid.WorkspaceID(other), "two"}} {
		obj := decode[objects.ObjectOut](t, a.do(w.id.UUID(), auth.RoleMember, http.MethodGet, "/objects/custom.project", ""))
		if obj.Label != "Project" || len(obj.Fields) != 4 || obj.Revision != 1 {
			t.Errorf("%s's seeded project %+v", w.name, obj)
		}
	}
	// Changed by the workspace, it stays changed.
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPatch, "/objects/custom.project", `{"label": "Job"}`), http.StatusOK,
		"a change")
	if err := sd.Seed(t.Context(), seed.Reset, accounts); err != nil {
		t.Fatal(err)
	}
	if obj := decode[objects.ObjectOut](t, a.do(ws, auth.RoleMember, http.MethodGet, "/objects/custom.project", "")); obj.Label != "Job" {
		t.Errorf("seeding again rewrote the workspace's change: %+v", obj.Label)
	}
}
