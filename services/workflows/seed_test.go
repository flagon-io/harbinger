package workflows_test

import (
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/workflows"
)

// The demo's workflows are checked as saving one checks it: a trigger no producer declares is refused. Seeded, they
// are active and owned by the office manager; seeding again leaves them as they are, in either mode, and a reset turns
// one someone paused back on. Another workspace sees none of them.
func TestSeeder(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	w := seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}
	if err := a.svc.Seeder(w, seed.DemoWorkflows).Seed(t.Context(), seed.Missing, nil); err == nil {
		t.Error("seeded workflows on triggers no producer declares")
	}
	svc := workflows.New(a.pool).WithProducers(workflows.Producer{Types: tenantsclient.EventTypes()},
		workflows.Producer{Types: tasksclient.EventTypes()}, workflows.Producer{Types: messagingclient.EventTypes()})
	sd := svc.Seeder(w, seed.DemoWorkflows)
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	get := func(id typeid.WorkflowID) workflows.Workflow {
		var v workflows.Workflow
		decode(t, a.do(ws, auth.RoleAdmin, http.MethodGet, "/workflows/"+id.String(), ""), &v)
		return v
	}
	for _, s := range seed.DemoWorkflows {
		got := get(s.ID)
		if got.Status != "active" || got.OwnerID != seed.DemoOfficeManager.ID || got.Version != 1 ||
			got.DefinitionVersion != 1 {
			t.Errorf("%s: %s, owned by %s, version %d (%d)", s.Name, got.Status, got.OwnerID, got.Version,
				got.DefinitionVersion)
		}
	}

	paused := seed.DemoWorkflows[0].ID
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPatch, "/workflows/"+paused.String(), `{"status":"paused"}`); rec.Code != http.StatusOK {
		t.Fatalf("pausing: %d %s", rec.Code, rec.Body)
	}
	if err := sd.Seed(t.Context(), seed.Missing, nil); err != nil {
		t.Fatal(err)
	}
	if got := get(paused); got.Status != "paused" {
		t.Errorf("seed.Missing turned a paused workflow %s", got.Status)
	}
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if got := get(paused); got.Status != "active" || got.DefinitionVersion != 1 {
		t.Errorf("after a reset: %s, what it does at %d", got.Status, got.DefinitionVersion)
	}
	if rec := a.do(other, auth.RoleAdmin, http.MethodGet, "/workflows/"+paused.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's workflow: %d", rec.Code)
	}
}
