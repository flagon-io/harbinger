package activity_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/activity"
)

// world is the workspaces' members, teams and records, for the tests.
type world struct {
	mu      sync.Mutex
	members map[uuid.UUID][]uuid.UUID
	teams   map[uuid.UUID][]uuid.UUID
	recs    map[uuid.UUID]map[uuid.UUID]string
}

func (w *world) Absent(_ context.Context, ws uuid.UUID, users, teams []uuid.UUID) (missingUsers, missingTeams []uuid.UUID,
	err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var u, t []uuid.UUID
	for _, id := range users {
		if !slices.Contains(w.members[ws], id) {
			u = append(u, id)
		}
	}
	for _, id := range teams {
		if !slices.Contains(w.teams[ws], id) {
			t = append(t, id)
		}
	}
	return u, t, nil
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

func (w *world) team(ws uuid.UUID) uuid.UUID {
	w.mu.Lock()
	defer w.mu.Unlock()
	t := uuid.NewV7()
	w.teams[ws] = append(w.teams[ws], t)
	return t
}

type api struct {
	t     *testing.T
	mux   *http.ServeMux
	world *world
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := activity.New(nil)
	sources := append(svc.Components(), migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	pool := databasetest.Open(t, sources...)
	w := &world{members: map[uuid.UUID][]uuid.UUID{}, teams: map[uuid.UUID][]uuid.UUID{},
		recs: map[uuid.UUID]map[uuid.UUID]string{}}
	dir := recordref.NewDirectory(recordref.Object{Key: "customers.customer", Prefix: "customer", Owner: w})
	mux := http.NewServeMux()
	activity.New(pool).WithDirectory(dir).WithMembers(w).Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, world: w}
}

func (a *api) do(ws, user uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(ws).String()+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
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

func (a *api) comment(ws, user uuid.UUID, path, body string) activity.Comment {
	a.t.Helper()
	rec := a.do(ws, user, http.MethodPost, path, body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
	return decode[activity.Comment](a.t, rec)
}

func customer(id uuid.UUID) string {
	return "/objects/customers.customer/records/" + typeid.CustomerID(id).String()
}

func mention(name, id string) string { return "[@" + name + "](mention:" + id + ")" }

// next is a Link header's next page, as a path under the workspace.
func next(ws uuid.UUID, link string) string {
	return strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`),
		"/workspaces/"+typeid.WorkspaceID(ws).String())
}

func TestComments(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	avery, blake := a.world.member(ws), a.world.member(ws)
	crew := a.world.team(ws)
	stranger := a.world.member(other)
	home := a.world.record(ws, "Avery Home")
	path := customer(home) + "/comments"

	// A comment mentioning a member and a team.
	first := a.comment(ws, avery, path, `{"body":"`+mention("Blake", typeid.UserID(blake).String())+` and `+
		mention("Crew", typeid.TeamID(crew).String())+` the dog stays inside."}`)
	if first.Record.Name != "Avery Home" || first.AuthorID == nil || first.AuthorID.UUID() != avery ||
		first.Revision != 1 || first.Version != 1 || first.ThreadID != nil || len(first.Mentions) != 2 ||
		first.Mentions[0].ID != typeid.UserID(blake).String() || first.Mentions[1].Kind != "team" {
		t.Errorf("made %+v", first)
	}

	// Mentioning someone not the workspace's, a team not its, or something not a person, is refused, naming them.
	for _, id := range []string{typeid.UserID(stranger).String(), typeid.TeamID(uuid.NewV7()).String(),
		typeid.CustomerID(home).String()} {
		rec := a.do(ws, avery, http.MethodPost, path, `{"body":"`+mention("x", id)+`"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), id) {
			t.Errorf("mentioning %s: %d %s", id, rec.Code, rec.Body)
		}
	}

	// Another workspace's record, and its comments, are 404 there.
	if rec := a.do(other, stranger, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's record: %d", rec.Code)
	}
	if rec := a.do(other, stranger, http.MethodGet, "/comments/"+first.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's comment: %d", rec.Code)
	}

	// The client's ID: sent again, the same comment; with another body, a conflict.
	id := typeid.CommentID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","body":"Gate code changed."}`
	if one, again := a.do(ws, blake, http.MethodPost, path, body), a.do(ws, blake, http.MethodPost, path, body); one.Code != http.StatusCreated || again.Code != http.StatusOK {
		t.Errorf("sent again: %d, %d %s", one.Code, again.Code, again.Body)
	}
	if rec := a.do(ws, blake, http.MethodPost, path, `{"id":"`+id.String()+`","body":"Else"}`); rec.Code != http.StatusConflict {
		t.Errorf("a taken ID: %d", rec.Code)
	}

	// A reply to a reply joins the thread.
	reply := a.comment(ws, blake, "/comments/"+first.ID.String()+"/replies", `{"body":"Noted."}`)
	again := a.comment(ws, avery, "/comments/"+reply.ID.String()+"/replies", `{"body":"Thanks."}`)
	if reply.ThreadID == nil || *reply.ThreadID != first.ID || again.ThreadID == nil || *again.ThreadID != first.ID {
		t.Errorf("replies: %+v, %+v", reply.ThreadID, again.ThreadID)
	}

	// Editing: the author's alone, honoring If-Match; a new revision.
	revise := "/comments/" + first.ID.String() + "/revisions"
	if rec := a.do(ws, blake, http.MethodPost, revise, `{"body":"Mine now."}`); rec.Code != http.StatusForbidden {
		t.Errorf("someone else editing: %d", rec.Code)
	}
	if rec := a.do(ws, avery, http.MethodPost, revise, `{"body":"Later."}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("stale If-Match: %d", rec.Code)
	}
	edited := decode[activity.Comment](t, a.do(ws, avery, http.MethodPost, revise,
		`{"body":"The dog stays inside; the side gate sticks."}`, "If-Match", `"1"`))
	if edited.Revision != 2 || edited.EditedAt == nil || edited.Version != 2 || len(edited.Mentions) != 0 {
		t.Errorf("edited %+v", edited)
	}

	// Oldest first, a page at a time.
	var all []activity.Comment
	page := path + "?limit=2"
	for range 10 {
		rec := a.do(ws, avery, http.MethodGet, page, "")
		all = append(all, decode[[]activity.Comment](t, rec)...)
		if rec.Header().Get("Link") == "" {
			break
		}
		page = next(ws, rec.Header().Get("Link"))
	}
	if len(all) != 4 || all[0].ID != first.ID || all[1].ID != id || all[3].ID != again.ID {
		t.Errorf("listed %d: %+v", len(all), all)
	}

	// Blake's mentions: the first comment, as it was when it mentioned him, no longer.
	mine := decode[[]activity.Comment](t, a.do(ws, blake, http.MethodGet, "/comments?mentions=me", ""))
	if len(mine) != 0 {
		t.Errorf("Blake's mentions after the edit: %+v", mine)
	}
	a.comment(ws, avery, path, `{"body":"`+mention("Blake", typeid.UserID(blake).String())+` call them."}`)
	if mine := decode[[]activity.Comment](t, a.do(ws, blake, http.MethodGet, "/comments?mentions=me", "")); len(mine) != 1 {
		t.Errorf("Blake's mentions: %+v", mine)
	}

	// Deleting: the author's alone; it stays, empty; idempotent; then it can't be edited.
	del := "/comments/" + reply.ID.String()
	if rec := a.do(ws, avery, http.MethodDelete, del, ""); rec.Code != http.StatusForbidden {
		t.Errorf("someone else deleting: %d", rec.Code)
	}
	for range 2 {
		if rec := a.do(ws, blake, http.MethodDelete, del, ""); rec.Code != http.StatusNoContent {
			t.Errorf("DELETE: %d %s", rec.Code, rec.Body)
		}
	}
	gone := decode[activity.Comment](t, a.do(ws, blake, http.MethodGet, del, ""))
	if gone.DeletedAt == nil || gone.Body != "" {
		t.Errorf("deleted %+v", gone)
	}
	if rec := a.do(ws, blake, http.MethodPost, del+"/revisions", `{"body":"Back."}`); rec.Code != http.StatusConflict {
		t.Errorf("editing a deleted one: %d", rec.Code)
	}

	// The changes feed carries each, the deleted one as deleted.
	var changes []activity.Comment
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		changes = decode[[]activity.Comment](t, a.do(ws, avery, http.MethodGet, "/comments/changes?limit=100", ""))
		if len(changes) == 5 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !slices.ContainsFunc(changes, func(c activity.Comment) bool { return c.ID == reply.ID && c.DeletedAt != nil }) {
		t.Errorf("changes: %+v", changes)
	}

	// A record no longer readable: its comments are 404.
	a.world.forget(ws, home)
	if rec := a.do(ws, avery, http.MethodGet, "/comments/"+first.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("the record gone: %d", rec.Code)
	}
}

func TestTimeline(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	avery := a.world.member(ws)
	home := a.world.record(ws, "Avery Home")
	var made []activity.Comment
	for _, body := range []string{"one", "two", "three"} {
		made = append(made, a.comment(ws, avery, customer(home)+"/comments", `{"body":"`+body+`"}`))
	}

	// Newest first, a page at a time.
	var items []activity.TimelineItem
	page := customer(home) + "/timeline-entries?limit=2"
	for range 10 {
		rec := a.do(ws, avery, http.MethodGet, page, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("timeline: %d %s", rec.Code, rec.Body)
		}
		items = append(items, decode[[]activity.TimelineItem](t, rec)...)
		if rec.Header().Get("Link") == "" {
			break
		}
		page = next(ws, rec.Header().Get("Link"))
	}
	if len(items) != 3 || items[0].ID != made[2].ID.String() || items[2].ID != made[0].ID.String() ||
		items[0].Kind != "comment" || items[0].Comment == nil || items[0].Comment.Body != "three" ||
		items[0].ActorID == nil || items[0].ActorID.UUID() != avery {
		t.Errorf("timeline: %+v", items)
	}

	// Entries alone: none yet. An unknown kind is refused.
	if got := decode[[]activity.TimelineItem](t, a.do(ws, avery, http.MethodGet, customer(home)+"/timeline-entries?kind=entries", "")); len(got) != 0 {
		t.Errorf("entries: %+v", got)
	}
	if rec := a.do(ws, avery, http.MethodGet, customer(home)+"/timeline-entries?kind=else", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown kind: %d", rec.Code)
	}

	// Another workspace sees no such record.
	if rec := a.do(other, uuid.Nil(), http.MethodGet, customer(home)+"/timeline-entries", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's: %d", rec.Code)
	}
}
