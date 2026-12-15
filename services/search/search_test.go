package search_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/search"
)

// Saved views' storage and rules, against real Postgres, each test with two workspaces: who sees which view, who may
// change it, a view that can't run refused when it's saved, and offline-ready writes. Running a view through its
// object's list, as the person opening it, is cmd/harbinger's views test, through the whole API.

// widget is the object these tests' views list.
var widget = fields.Object{Key: "test.widget", Label: "Widget", PluralLabel: "Widgets", Owner: "test",
	Prefix: "widget", Fields: []fields.Field{
		{Key: "name", Label: "Name", Type: fields.Text, Filterable: true},
		{Key: "stage", Label: "Stage", Type: fields.Select, Filterable: true, Settings: fields.Settings{
			Options: []fields.Option{{Key: "open", Label: "Open"}, {Key: "done", Label: "Done"}}}},
		{Key: "starts_on", Label: "Starts", Type: fields.Date, Filterable: true},
		{Key: "ends_on", Label: "Ends", Type: fields.Date, Filterable: true},
		{Key: "owner", Label: "Owner", Type: fields.Member, Filterable: true},
		{Key: "notes", Label: "Notes", Type: fields.LongText},
		{Key: "old", Label: "Old", Type: fields.Text, Filterable: true, Archived: true},
	}}

// definitions answers as the objects service would: the widget, and no other object.
type definitions struct{}

func (definitions) Schema(_ context.Context, _ uuid.UUID, object string) (objectsclient.Schema, error) {
	if object != widget.Key {
		return objectsclient.Schema{}, objectsclient.ErrNoObject
	}
	return objectsclient.Schema{Object: widget}, nil
}

type world struct {
	t   *testing.T
	mux *http.ServeMux
}

func newWorld(t *testing.T) *world {
	t.Helper()
	svc := search.New(nil)
	pool := databasetest.Open(t, append(svc.Components(), migrate.Source{Schema: svc.Name(),
		FS: svc.Migrations()})...)
	w := &world{t: t, mux: http.NewServeMux()}
	search.New(pool).WithObjects(definitions{}).Register(httpapi.New(w.mux, "", config.Sites{}))
	return w
}

// caller is who a request is made as: a member of a workspace, with a role and their teams.
type caller struct {
	workspace, user uuid.UUID
	role            auth.Role
	teams           []uuid.UUID
}

func (w *world) do(c caller, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	w.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = "/workspaces/" + typeid.WorkspaceID(c.workspace).String() + path
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	ctx := tenancy.WithTenant(req.Context(), c.workspace)
	ctx = auth.WithUser(ctx, c.user)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: c.workspace, Role: c.role})
	// What the edge would compile from the membership, here without the edge.
	a := access.Builtin(c.role)
	a.User, a.Teams = c.user, c.teams
	ctx = access.WithAccess(ctx, a)
	rec := httptest.NewRecorder()
	w.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

// create saves a view as c, wanting status, and answers it.
func (w *world) create(c caller, body string, status int) search.View {
	w.t.Helper()
	rec := w.do(c, http.MethodPost, "/views", body)
	if rec.Code != status {
		w.t.Fatalf("POST /views %s: %d %s, want %d", body, rec.Code, rec.Body, status)
	}
	if status >= 300 {
		return search.View{}
	}
	return decode[search.View](w.t, rec)
}

func names(views []search.View) []string {
	out := []string{}
	for _, v := range views {
		out = append(out, v.Name)
	}
	slices.Sort(out)
	return out
}

const mine = `{"object": "test.widget", "name": "Open, mine", "definition": {
	"filter": {"and": [{"field": "stage", "op": "eq", "value": "open"}, {"field": "owner", "op": "is_me"}]},
	"sort": "-starts_on,name", "time_zone": "America/Chicago",
	"columns": [{"field": "name", "width": 240}, {"field": "stage"}, {"field": "created_at"}],
	"group_by": {"field": "starts_on", "by": "week"}, "layout": {"type": "board", "field": "stage"}}}`

// A view of one's own is its maker's alone, whatever anyone's role, and another workspace's is never seen: Postgres
// says so, beside the tenant. A view sent again with its client's ID is the one it made; another body under it is 409.
func TestPersonalViews(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice := caller{acme, uuid.NewV7(), auth.RoleMember, nil}
	owner := caller{acme, uuid.NewV7(), auth.RoleOwner, nil}
	other := caller{globex, uuid.NewV7(), auth.RoleOwner, nil}

	v := w.create(alice, mine, http.StatusCreated)
	if v.OwnerKind != "member" || v.MemberID == nil || v.MemberID.UUID() != alice.user || v.Version != 1 ||
		v.Definition.Layout.Type != "board" || len(v.Definition.Columns) != 3 || v.Definition.GroupBy.By != "week" {
		t.Fatalf("made %+v", v)
	}
	path := "/views/" + v.ID.String()
	if rec := w.do(alice, http.MethodGet, path, ""); rec.Code != http.StatusOK || rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("her own: %d %s", rec.Code, rec.Header())
	}
	for _, c := range []caller{owner, other} {
		if rec := w.do(c, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("someone else's own view, to %s: %d", c.role, rec.Code)
		}
		if got := decode[[]search.View](t, w.do(c, http.MethodGet, "/views", "")); len(got) != 0 {
			t.Errorf("listed to someone else: %+v", got)
		}
		if rec := w.do(c, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
			t.Errorf("deleting someone else's: %d", rec.Code)
		}
	}
	// Another workspace's path, with her ID: still nothing.
	if rec := w.do(other, http.MethodGet, "/workspaces/"+typeid.WorkspaceID(globex).String()+path, ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("by another workspace's path: %d", rec.Code)
	}
	if got := decode[[]search.View](t, w.do(alice, http.MethodGet, "/views?object=test.widget", "")); len(got) != 1 {
		t.Errorf("her widgets' views: %+v", got)
	}
	if got := decode[[]search.View](t, w.do(alice, http.MethodGet, "/views?object=test.other", "")); len(got) != 0 {
		t.Errorf("another object's views: %+v", got)
	}

	// Offline: the client's ID, sent twice, makes one view; another body under it is 409, and so is an ID another
	// member's view has, which she can't see.
	id := typeid.ViewID(uuid.NewV7()).String()
	withID := strings.Replace(mine, `"object"`, `"id": "`+id+`", "object"`, 1)
	first := w.create(alice, withID, http.StatusCreated)
	if again := w.create(alice, withID, http.StatusOK); again.ID != first.ID {
		t.Errorf("a replay made %s, want %s", again.ID, first.ID)
	}
	w.create(alice, strings.Replace(withID, "Open, mine", "Another", 1), http.StatusConflict)
	w.create(owner, withID, http.StatusConflict)
	w.create(alice, strings.Replace(mine, `"object"`, `"id": "view_00000000000000000000000000", "object"`, 1),
		http.StatusUnprocessableEntity)
}

// A view that can't run is refused when it's saved, each problem where it is: a field the object hasn't, an operator
// its type doesn't take, a sort it can't sort by, an object that isn't one, and a layout or a grouping by a field that
// can't lay it out.
func TestViewsAreChecked(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	alice := caller{databasetest.NewTenant(), uuid.NewV7(), auth.RoleMember, nil}
	for _, tc := range []struct{ name, definition, object, at string }{
		{"a field it hasn't", `{"filter": {"field": "colour", "op": "eq", "value": "red"}}`, "",
			"definition.filter"},
		{"an operator its type doesn't take", `{"filter": {"and": [{"field": "stage", "op": "contains", "value": "o"}]}}`,
			"", "definition.filter/and/0"},
		{"an archived field", `{"filter": {"field": "old", "op": "eq", "value": "x"}}`, "", "definition.filter"},
		{"a sort it can't sort by", `{"sort": "notes"}`, "", "definition.sort"},
		{"a time zone that isn't one", `{"time_zone": "Mars/Olympus"}`, "", "definition.time_zone"},
		{"an object that isn't one", `{}`, "test.nothing", "object"},
		{"a board by text", `{"layout": {"type": "board", "field": "name"}}`, "", "definition.layout.field"},
		{"a timeline with no end", `{"layout": {"type": "timeline", "field": "starts_on"}}`, "",
			"definition.layout.end_field"},
		{"a column it hasn't", `{"columns": [{"field": "colour"}]}`, "", "definition.columns.0.field"},
		{"a column twice", `{"columns": [{"field": "name"}, {"field": "name"}]}`, "", "definition.columns.1.field"},
		{"grouped by text", `{"group_by": {"field": "name"}}`, "", "definition.group_by.field"},
		{"a week of a select", `{"group_by": {"field": "stage", "by": "week"}}`, "", "definition.group_by.by"},
	} {
		object := "test.widget"
		if tc.object != "" {
			object = tc.object
		}
		rec := w.do(alice, http.MethodPost, "/views", `{"object": "`+object+`", "name": "Bad", "definition": `+
			tc.definition+`}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", tc.name, rec.Code, rec.Body)
			continue
		}
		got := decode[httpapi.Error](t, rec)
		found := false
		for field := range got.Errors {
			found = found || strings.HasPrefix(field, tc.at)
		}
		if !found {
			t.Errorf("%s: %+v, want a problem at %s", tc.name, got.Errors, tc.at)
		}
	}
	// Every part, rightly: a calendar from a start to an end, and no filter at all, which is every record.
	v := w.create(alice, `{"object": "test.widget", "name": "Calendar", "definition": {"layout": {"type":
		"calendar", "field": "starts_on", "end_field": "ends_on"}}}`, http.StatusCreated)
	if string(v.Definition.Filter.Raw) != `{"and":[]}` || v.Definition.Columns == nil {
		t.Errorf("an empty filter is every record: %s, %v", v.Definition.Filter.Raw, v.Definition.Columns)
	}
}

// A shared view is made by whoever may share views: the workspace's, which every member sees, or a team's, which its
// members see. It's changed by its maker or by whoever may share views; anyone who sees it may copy it into their own.
func TestSharedViews(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	ops, sales := uuid.NewV7(), uuid.NewV7()
	admin := caller{acme, uuid.NewV7(), auth.RoleAdmin, []uuid.UUID{ops}}
	owner := caller{acme, uuid.NewV7(), auth.RoleOwner, nil}
	member := caller{acme, uuid.NewV7(), auth.RoleMember, []uuid.UUID{ops}}
	outsider := caller{acme, uuid.NewV7(), auth.RoleMember, []uuid.UUID{sales}}
	other := caller{globex, uuid.NewV7(), auth.RoleOwner, []uuid.UUID{ops}}

	shared := strings.Replace(mine, `"name": "Open, mine"`, `"name": "Everyone's", "owner_kind": "workspace"`, 1)
	w.create(member, shared, http.StatusForbidden) // a member doesn't share views
	everyone := w.create(admin, shared, http.StatusCreated)
	team := strings.Replace(mine, `"name": "Open, mine"`, `"name": "Ops'", "owner_kind": "team", "team_id": "`+
		typeid.TeamID(ops).String()+`"`, 1)
	w.create(owner, team, http.StatusUnprocessableEntity) // not a team he's in
	w.create(admin, strings.Replace(team, `, "team_id": "`+typeid.TeamID(ops).String()+`"`, "", 1),
		http.StatusUnprocessableEntity)
	opsView := w.create(admin, team, http.StatusCreated)
	if opsView.TeamID == nil || opsView.TeamID.UUID() != ops || opsView.MemberID != nil {
		t.Fatalf("the team's view: %+v", opsView)
	}

	for c, want := range map[*caller][]string{
		&admin: {"Everyone's", "Ops'"}, &member: {"Everyone's", "Ops'"}, &owner: {"Everyone's"},
		&outsider: {"Everyone's"}, &other: {},
	} {
		if got := names(decode[[]search.View](t, w.do(*c, http.MethodGet, "/views", ""))); !slices.Equal(got, want) {
			t.Errorf("%s in %v sees %v, want %v", c.role, c.teams, got, want)
		}
	}

	// A member who didn't make it can't change it, nor delete it; its maker can, and so can an owner.
	path := "/views/" + everyone.ID.String()
	if rec := w.do(member, http.MethodPatch, path, `{"name": "Mine now"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a member renaming the workspace's view: %d", rec.Code)
	}
	if rec := w.do(member, http.MethodDelete, path, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a member deleting the workspace's view: %d", rec.Code)
	}
	rec := w.do(owner, http.MethodPatch, path, `{"name": "Everyone's, renamed"}`, "If-Match", `"1"`)
	if rec.Code != http.StatusOK || decode[search.View](t, rec).Version != 2 {
		t.Fatalf("the owner renaming it: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(admin, http.MethodPatch, path, `{"name": "Stale"}`, "If-Match", `"1"`); rec.Code !=
		http.StatusPreconditionFailed {
		t.Errorf("a change made against version 1: %d", rec.Code)
	}
	if rec := w.do(admin, http.MethodPatch, path, `{"definition": {"sort": "notes"}}`); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a definition that can't run: %d %s", rec.Code, rec.Body)
	}

	// The member copies it into a view of their own: theirs to change, the original untouched.
	rec = w.do(member, http.MethodPost, path+"/copies", `{"name": "My copy"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("copying: %d %s", rec.Code, rec.Body)
	}
	cp := decode[search.View](t, rec)
	if cp.OwnerKind != "member" || cp.MemberID.UUID() != member.user || cp.ID == everyone.ID ||
		cp.Definition.Sort != everyone.Definition.Sort {
		t.Errorf("the copy: %+v", cp)
	}
	if rec := w.do(member, http.MethodPatch, "/views/"+cp.ID.String(), `{"name": "Mine, changed"}`); rec.Code !=
		http.StatusOK {
		t.Errorf("changing the copy: %d %s", rec.Code, rec.Body)
	}
	// Sharing one's own needs views:share too; an admin may.
	if rec := w.do(member, http.MethodPatch, "/views/"+cp.ID.String(), `{"owner_kind": "workspace"}`); rec.Code !=
		http.StatusForbidden {
		t.Errorf("a member sharing their own: %d", rec.Code)
	}
	own := w.create(admin, mine, http.StatusCreated)
	rec = w.do(admin, http.MethodPatch, "/views/"+own.ID.String(), `{"owner_kind": "team", "team_id": "`+
		typeid.TeamID(ops).String()+`"}`)
	if rec.Code != http.StatusOK || decode[search.View](t, rec).TeamID == nil {
		t.Errorf("an admin sharing their own with their team: %d %s", rec.Code, rec.Body)
	}
	// Ops' view isn't the outsider's to copy: they don't see it.
	if rec := w.do(outsider, http.MethodPost, "/views/"+opsView.ID.String()+"/copies", `{}`); rec.Code !=
		http.StatusNotFound {
		t.Errorf("copying a team's view from outside it: %d", rec.Code)
	}
}

// A deleted view is gone, kept as a tombstone in the changes feed of those who saw it, and deleting it again is 204.
func TestViewChanges(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	alice := caller{databasetest.NewTenant(), uuid.NewV7(), auth.RoleMember, nil}
	bob := caller{alice.workspace, uuid.NewV7(), auth.RoleMember, nil}
	v := w.create(alice, mine, http.StatusCreated)
	w.create(bob, mine, http.StatusCreated)
	path := "/views/" + v.ID.String()
	for range 2 {
		if rec := w.do(alice, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("deleting: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := w.do(alice, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted view: %d", rec.Code)
	}
	if rec := w.do(alice, http.MethodPost, path+"/copies", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("copying a deleted view: %d", rec.Code)
	}
	// The feed is read only below the oldest transaction running, which a parallel test may hold: wait it out.
	var changes []search.View
	for range 200 {
		rec := w.do(alice, http.MethodGet, "/views/changes", "")
		if rec.Code != http.StatusOK || rec.Header().Get("Link") == "" {
			t.Fatalf("changes: %d %s", rec.Code, rec.Header())
		}
		if changes = decode[[]search.View](t, rec); len(changes) > 0 {
			break
		}
	}
	if len(changes) != 1 || changes[0].ID != v.ID || changes[0].DeletedAt == nil || changes[0].Version != 2 {
		t.Errorf("alice's changes: %+v, want her view's tombstone alone", changes)
	}
}
