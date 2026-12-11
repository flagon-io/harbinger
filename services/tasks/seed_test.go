package tasks_test

import (
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tasks"
)

// The demo's tasks are made by their makers for their assignees, open or done as the seed has them. Seeding again
// leaves them as they are, in either mode; a reset brings back a deleted one, and puts back one someone finished.
// Another workspace sees none of them.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	want := seed.DemoTasks(today, seed.DemoJobs(today))
	sd := a.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}, func() []seed.Task { return want })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	// The customers and jobs they're on, as Customers and Field service have them.
	a.world.mu.Lock()
	a.world.recs[ws] = map[uuid.UUID]string{}
	for _, w := range want {
		if w.Object != "" {
			a.world.recs[ws][w.Record] = w.Title
		}
	}
	a.world.mu.Unlock()
	office := seed.DemoOfficeManager.ID.UUID()
	get := func(id typeid.TaskID) *tasks.Task {
		rec := a.do(ws, office, http.MethodGet, "/tasks/"+id.String(), "")
		if rec.Code != http.StatusOK {
			return nil
		}
		v := decode[tasks.Task](t, rec)
		return &v
	}
	var open seed.Task
	for _, w := range want {
		got := get(w.ID)
		if got == nil {
			t.Errorf("%s: not there", w.ID)
			continue
		}
		if got.Title != w.Title || (got.Status == "done") != w.Done || got.Version != 1 {
			t.Errorf("%s: %q %s version %d", w.ID, got.Title, got.Status, got.Version)
		}
		if !w.Done && w.Object == "" {
			open = w
		}
	}
	if open.Title == "" {
		t.Fatal("no open task on no record, to change")
	}

	if rec := a.do(ws, office, http.MethodPatch, "/tasks/"+open.ID.String(), `{"status":"done"}`); rec.Code != http.StatusOK {
		t.Fatalf("finishing: %d %s", rec.Code, rec.Body)
	}
	gone := want[0].ID
	if rec := a.do(ws, office, http.MethodDelete, "/tasks/"+gone.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting: %d %s", rec.Code, rec.Body)
	}
	if err := sd.Seed(t.Context(), seed.Missing, nil); err != nil {
		t.Fatal(err)
	}
	if got := get(open.ID); got == nil || got.Status != "done" {
		t.Errorf("seed.Missing changed a task someone finished: %+v", got)
	}
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if got := get(open.ID); got == nil || got.Status != "todo" {
		t.Errorf("a reset left a finished task: %+v", got)
	}
	if got := get(gone); got == nil {
		t.Error("a reset left a deleted task deleted")
	}
	if rec := a.do(other, office, http.MethodGet, "/tasks/"+open.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's task: %d", rec.Code)
	}
}
