package tasks_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tasks"
)

// world is the workspaces' members and records, for the tests: who's in each, and which records each has.
type world struct {
	mu      sync.Mutex
	members map[uuid.UUID][]uuid.UUID
	recs    map[uuid.UUID]map[uuid.UUID]string
}

func (w *world) Absent(_ context.Context, ws uuid.UUID, users, _ []uuid.UUID) (missingUsers, missingTeams []uuid.UUID,
	err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []uuid.UUID
	for _, u := range users {
		if !slices.Contains(w.members[ws], u) {
			out = append(out, u)
		}
	}
	return out, nil, nil
}

func (w *world) Readable(_ context.Context, ws uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if name, ok := w.recs[ws][id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

func (w *world) record(ws uuid.UUID, name string) uuid.UUID {
	w.mu.Lock()
	defer w.mu.Unlock()
	id := uuid.NewV7()
	if w.recs[ws] == nil {
		w.recs[ws] = map[uuid.UUID]string{}
	}
	w.recs[ws][id] = name
	return id
}

func (w *world) forget(ws, id uuid.UUID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.recs[ws], id)
}

func (w *world) member(ws uuid.UUID) uuid.UUID {
	w.mu.Lock()
	defer w.mu.Unlock()
	u := uuid.NewV7()
	w.members[ws] = append(w.members[ws], u)
	return u
}

type api struct {
	t     *testing.T
	mux   *http.ServeMux
	world *world
	svc   *tasks.Service
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := tasks.New(nil)
	sources := append(svc.Components(), migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	pool := databasetest.Open(t, sources...)
	w := &world{members: map[uuid.UUID][]uuid.UUID{}, recs: map[uuid.UUID]map[uuid.UUID]string{}}
	dir := recordref.NewDirectory(recordref.Object{Key: "customers.customer", Prefix: "customer", Owner: w},
		recordref.Object{Key: "fieldservice.job", Prefix: "job", Owner: w})
	mux := http.NewServeMux()
	svc = tasks.New(pool).WithDirectory(dir).WithMembers(w)
	svc.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, world: w, svc: svc}
}

func (a *api) do(ws, user uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(ws).String()+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	ctx := tenancy.WithTenant(req.Context(), ws)
	if user != uuid.Nil() {
		ctx = auth.WithUser(ctx, user)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (a *api) create(ws, user uuid.UUID, path, body string) tasks.Task {
	a.t.Helper()
	rec := a.do(ws, user, http.MethodPost, path, body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
	return decode[tasks.Task](a.t, rec)
}

func customer(id uuid.UUID) string {
	return "/objects/customers.customer/records/" + typeid.CustomerID(id).String()
}

func TestTasks(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	avery, blake := a.world.member(ws), a.world.member(ws)
	stranger := a.world.member(other)
	home := a.world.record(ws, "Avery Home")

	// On a record, for a member, due on a day.
	call := a.create(ws, avery, customer(home)+"/tasks",
		`{"title":" Call about the gate ","assignee_id":"`+typeid.UserID(blake).String()+`","due_on":"2026-12-14"}`)
	if call.Title != "Call about the gate" || call.Status != "todo" || call.Record == nil ||
		call.Record.Name != "Avery Home" || call.Record.ID != typeid.CustomerID(home).String() ||
		call.DueOn == nil || *call.DueOn != "2026-12-14" || call.AssigneeID == nil || call.AssigneeID.UUID() != blake ||
		call.CreatedBy == nil || call.CreatedBy.UUID() != avery || call.Version != 1 {
		t.Errorf("made %+v", call)
	}

	// Assignment rules: only a member of the workspace, another's member included, is refused; a day and a time
	// together are refused.
	for _, body := range []string{
		`{"title":"x","assignee_id":"` + typeid.UserID(stranger).String() + `"}`,
		`{"title":"x","assignee_id":"` + typeid.UserID(uuid.NewV7()).String() + `"}`,
		`{"title":"x","due_on":"2026-12-14","due_at":"2026-12-14T10:00:00Z"}`,
		`{"title":"x","record":{"object":"customers.customer","id":"` + typeid.CustomerID(uuid.NewV7()).String() + `"}}`,
		`{"title":"x","record":{"object":"customers.customer","id":"` + typeid.CustomerID(home).String() + `"}}`,
	} {
		path := "/tasks"
		if rec := a.do(map[bool]uuid.UUID{true: other, false: ws}[strings.Contains(body, typeid.CustomerID(home).String())],
			avery, http.MethodPost, path, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("POST %s: %d %s", body, rec.Code, rec.Body)
		}
	}

	// A record another workspace has is 404 there, and so are its tasks.
	if rec := a.do(other, stranger, http.MethodGet, customer(home)+"/tasks", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's record: %d", rec.Code)
	}
	if rec := a.do(other, stranger, http.MethodGet, "/tasks/"+call.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's task: %d", rec.Code)
	}

	// The client's ID: sent again, the same task; with another body, a conflict.
	id := typeid.TaskID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","title":"Order the part","due_at":"2026-12-12T15:00:00Z","assignee_id":"` +
		typeid.UserID(blake).String() + `"}`
	if first, again := a.do(ws, avery, http.MethodPost, "/tasks", body),
		a.do(ws, avery, http.MethodPost, "/tasks", body); first.Code != http.StatusCreated || again.Code != http.StatusOK {
		t.Errorf("sent again: %d, %d %s", first.Code, again.Code, again.Body)
	}
	if rec := a.do(ws, avery, http.MethodPost, "/tasks", `{"id":"`+id.String()+`","title":"Else"}`); rec.Code != http.StatusConflict {
		t.Errorf("a taken ID: %d", rec.Code)
	}
	a.create(ws, avery, "/tasks", `{"title":"Someday","assignee_id":"`+typeid.UserID(blake).String()+`"}`)
	a.create(ws, avery, "/tasks", `{"title":"Avery's own","assignee_id":"`+typeid.UserID(avery).String()+`"}`)

	// Blake's open tasks: soonest due first, undated last, a page at a time.
	var mine []tasks.Task
	next := "/tasks?assignee=me&status=open&limit=1"
	for range 10 {
		rec := a.do(ws, blake, http.MethodGet, next, "")
		mine = append(mine, decode[[]tasks.Task](t, rec)...)
		link := rec.Header().Get("Link")
		if link == "" {
			break
		}
		next = strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`),
			"/workspaces/"+typeid.WorkspaceID(ws).String())
	}
	if len(mine) != 3 || mine[0].ID != id || mine[1].ID != call.ID || mine[2].Title != "Someday" {
		t.Errorf("Blake's tasks: %+v", mine)
	}

	// Completing, at a stale version, then as it is; reopening clears it.
	path := "/tasks/" + call.ID.String()
	if rec := a.do(ws, blake, http.MethodPatch, path, `{"status":"done"}`, "If-Match", `"9"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("stale If-Match: %d", rec.Code)
	}
	done := decode[tasks.Task](t, a.do(ws, blake, http.MethodPatch, path, `{"status":"done"}`, "If-Match", `"1"`))
	if done.CompletedAt == nil || done.CompletedBy == nil || done.CompletedBy.UUID() != blake || done.Version != 2 {
		t.Errorf("done %+v", done)
	}
	open := decode[tasks.Task](t, a.do(ws, blake, http.MethodPatch, path, `{"status":"todo","assignee_id":null}`))
	if open.CompletedAt != nil || open.AssigneeID != nil {
		t.Errorf("reopened %+v", open)
	}
	if rec := a.do(ws, blake, http.MethodPatch, path, `{"assignee_id":"`+typeid.UserID(stranger).String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("giving it to a stranger: %d", rec.Code)
	}

	// A record no longer readable: its task is hidden from whoever's neither its assignee nor its maker, and named
	// for no one.
	a.do(ws, avery, http.MethodPatch, path, `{"assignee_id":"`+typeid.UserID(blake).String()+`"}`)
	a.world.forget(ws, home)
	carol := a.world.member(ws)
	if rec := a.do(ws, carol, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("someone else, the record gone: %d", rec.Code)
	}
	kept := decode[tasks.Task](t, a.do(ws, blake, http.MethodGet, path, ""))
	if kept.Record == nil || kept.Record.Name != "" {
		t.Errorf("the assignee, the record gone: %+v", kept.Record)
	}

	// Deleting is idempotent, and leaves a tombstone.
	for range 2 {
		if rec := a.do(ws, avery, http.MethodDelete, "/tasks/"+id.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("DELETE: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := a.do(ws, avery, http.MethodGet, "/tasks/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted task: %d", rec.Code)
	}
}

func TestTaskBatches(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	avery, blake := a.world.member(ws), a.world.member(ws)
	one := a.create(ws, avery, "/tasks", `{"title":"One"}`)
	two := a.create(ws, avery, "/tasks", `{"title":"Two"}`)
	theirs := a.create(other, uuid.Nil(), "/tasks", `{"title":"Theirs"}`)

	body := `{"task_ids":["` + one.ID.String() + `","` + theirs.ID.String() + `","` + two.ID.String() +
		`"],"status":"done","assignee_id":"` + typeid.UserID(blake).String() + `"}`
	rec := a.do(ws, avery, http.MethodPost, "/task-batches", body)
	out := decode[struct {
		Results []tasks.BatchResult `json:"results"`
	}](t, rec)
	if rec.Code != http.StatusOK || len(out.Results) != 3 {
		t.Fatalf("batch: %d %s", rec.Code, rec.Body)
	}
	if r := out.Results[0]; r.Status != http.StatusOK || r.Task == nil || r.Task.Status != "done" ||
		r.Task.AssigneeID == nil || r.Task.AssigneeID.UUID() != blake {
		t.Errorf("the first: %+v", r)
	}
	if r := out.Results[1]; r.Status != http.StatusNotFound || r.Task != nil {
		t.Errorf("another workspace's: %+v", r)
	}
	if r := out.Results[2]; r.Status != http.StatusOK || r.Task.Status != "done" {
		t.Errorf("the last: %+v", r)
	}
	// Another workspace's task is as it was.
	if got := decode[tasks.Task](t, a.do(other, uuid.Nil(), http.MethodGet, "/tasks/"+theirs.ID.String(), "")); got.Status != "todo" {
		t.Errorf("theirs: %+v", got)
	}
	// One member not the workspace's refuses each, alone.
	rec = a.do(ws, avery, http.MethodPost, "/task-batches", `{"task_ids":["`+one.ID.String()+`"],"assignee_id":"`+
		typeid.UserID(uuid.NewV7()).String()+`"}`)
	out = decode[struct {
		Results []tasks.BatchResult `json:"results"`
	}](t, rec)
	if len(out.Results) != 1 || out.Results[0].Status != http.StatusUnprocessableEntity {
		t.Errorf("a stranger: %s", rec.Body)
	}
	closed := decode[[]tasks.Task](t, a.do(ws, blake, http.MethodGet, "/tasks?assignee=me&status=closed", ""))
	if len(closed) != 2 {
		t.Errorf("Blake's closed: %+v", closed)
	}
}
