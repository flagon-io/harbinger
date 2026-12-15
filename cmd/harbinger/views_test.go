package main

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/search"
)

// A saved view's records (docs/engineering/filters.md#saved-views), through the API's edge: the view's filter and
// sort run through its object's own list, the reference service's notes, as the person opening it, never a copy. So
// one view shows each person their own records (is_me), a record written a moment ago is there, its pages follow
// the list's, a token that can't read the list can't read it through a view, and another workspace never sees it.

// viewNoteFields are the workspace's fields on notes here: who a note is for, and its stage.
var viewNoteFields = []fields.Field{
	{Key: "owner", Label: "Owner", Type: fields.Member, Filterable: true},
	{Key: "stage", Label: "Stage", Type: fields.Select, Filterable: true, Settings: fields.Settings{
		Options: []fields.Option{{Key: "open", Label: "Open"}, {Key: "done", Label: "Done"}}}},
}

// viewObjects answers as the objects service would: the note with the workspace's fields, and a thing that no
// operation lists.
type viewObjects struct{}

func (viewObjects) Schema(_ context.Context, _ uuid.UUID, object string) (objectsclient.Schema, error) {
	switch object {
	case exampleclient.Note.Key:
		n := exampleclient.Note
		n.Custom = viewNoteFields
		return objectsclient.Schema{Object: n}, nil
	case "test.thing":
		return objectsclient.Schema{Object: fields.Object{Key: "test.thing", Label: "Thing", Owner: "test",
			Fields: []fields.Field{{Key: "name", Label: "Name", Type: fields.Text, Filterable: true}}}}, nil
	}
	return objectsclient.Schema{}, objectsclient.ErrNoObject
}

// viewEveryone is in the workspace: what a member field's value points at.
type viewEveryone struct{}

func (viewEveryone) MissingRecords(context.Context, []fields.Ref) ([]fields.Ref, error) { return nil, nil }
func (viewEveryone) MissingMembers(context.Context, []uuid.UUID) ([]uuid.UUID, error)   { return nil, nil }
func (viewEveryone) MissingTeams(context.Context, []uuid.UUID) ([]uuid.UUID, error)     { return nil, nil }

// viewPeople are the edge's people: each signs in with a session named by their ID, or a personal access token
// ("pat-" and their ID) holding views:read alone; and belongs to one workspace, with a role.
type viewPeople map[uuid.UUID]auth.Membership

func (viewPeople) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if id, ok := strings.CutPrefix(token, "pat-"); ok {
		if u, err := uuid.Parse(id); err == nil {
			return auth.Principal{User: u, Kind: credential.PersonalAccessToken, Scopes: []string{scope.ViewsRead}}, nil
		}
	}
	if u, err := uuid.Parse(token); err == nil {
		return auth.Principal{User: u, Kind: credential.Session}, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

func (p viewPeople) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	if m, ok := p[user]; ok && m.Workspace == workspace {
		return m, nil
	}
	return auth.Membership{}, auth.ErrNoWorkspace
}

type viewsAPI struct {
	t      *testing.T
	h      *server.Handler
	people viewPeople
}

func newViewsAPI(t *testing.T, people viewPeople) *viewsAPI {
	t.Helper()
	notes, views := example.New(nil), search.New(nil)
	var sources []migrate.Source
	for _, s := range []interface {
		Name() string
		Components() []migrate.Source
	}{notes, views} {
		sources = append(sources, s.Components()...)
	}
	sources = append(sources, migrate.Source{Schema: notes.Name(), FS: notes.Migrations()},
		migrate.Source{Schema: views.Name(), FS: views.Migrations()})
	pool := databasetest.Open(t, sources...)
	views = search.New(pool).WithObjects(viewObjects{})
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: people, Workspaces: people},
		example.New(pool).WithObjects(viewObjects{}, viewEveryone{}), views)
	views.WithLists(h)
	return &viewsAPI{t: t, h: h, people: people}
}

// send sends a request with token: path is within the token's person's workspace, unless it's whole already.
func (a *viewsAPI) send(token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") && !strings.HasPrefix(path, "http") {
		user, _ := uuid.Parse(strings.TrimPrefix(token, "pat-"))
		path = "/workspaces/" + typeid.WorkspaceID(a.people[user].Workspace).String() + path
	}
	path = strings.TrimPrefix(path, "http://example.com") // a Link's, in a test's public URL
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

func (a *viewsAPI) note(user uuid.UUID, body, owner, stage string) {
	a.t.Helper()
	rec := a.send(user.String(), http.MethodPost, "/notes", `{"body": "`+body+`", "custom_fields": {"owner": "`+
		owner+`", "stage": "`+stage+`"}}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("a note: %d %s", rec.Code, rec.Body)
	}
}

// records walks a view's records from its first page, by its Link, as token: each note's body, in order.
func (a *viewsAPI) records(token, path string) ([]string, *httptest.ResponseRecorder) {
	a.t.Helper()
	var bodies []string
	var first *httptest.ResponseRecorder
	for page := 0; path != ""; page++ {
		if page > 20 {
			a.t.Fatalf("still paging %s", path)
		}
		rec := a.send(token, http.MethodGet, path, "")
		if first == nil {
			first = rec
		}
		if rec.Code != http.StatusOK {
			return nil, rec
		}
		var notes []example.Note
		if err := json.Unmarshal(rec.Body.Bytes(), &notes); err != nil {
			a.t.Fatal(err)
		}
		for _, n := range notes {
			bodies = append(bodies, n.Body)
		}
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			path, _, _ = strings.Cut(strings.TrimPrefix(link, "<"), ">")
			if !strings.Contains(path, "/views/") {
				a.t.Fatalf("a view's next page is the list's, not the view's: %s", link)
			}
		}
	}
	return bodies, first
}

func TestViewsRunAsTheViewer(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	alice, bob, carol := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	a := newViewsAPI(t, viewPeople{
		alice: {Workspace: acme, Role: auth.RoleAdmin},
		bob:   {Workspace: acme, Role: auth.RoleMember},
		carol: {Workspace: globex, Role: auth.RoleOwner},
	})
	for _, n := range []struct {
		body  string
		owner uuid.UUID
		stage string
	}{{"a1", alice, "open"}, {"a2", alice, "open"}, {"a3", alice, "done"}, {"b1", bob, "open"}, {"b2", bob, "open"},
		{"b3", bob, "open"}} {
		a.note(alice, n.body, typeid.UserID(n.owner).String(), n.stage)
	}
	// Carol's workspace has open notes of its own, for her.
	a.note(carol, "c1", typeid.UserID(carol).String(), "open")

	// Alice shares "my open notes" with the workspace: each person's, whoever opens it.
	rec := a.send(alice.String(), http.MethodPost, "/views", `{"object": "example.note", "name": "My open notes",
		"owner_kind": "workspace", "definition": {"filter": {"and": [{"field": "owner", "op": "is_me"},
		{"field": "stage", "op": "eq", "value": "open"}]}, "sort": "created_at", "columns": [{"field": "body"}]}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("saving the view: %d %s", rec.Code, rec.Body)
	}
	var v search.View
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	path := "/views/" + v.ID.String() + "/records?limit=2&count=true"

	got, first := a.records(alice.String(), path)
	if !slices.Equal(got, []string{"a1", "a2"}) || first.Header().Get("Total-Count") != "2" {
		t.Errorf("alice's: %v, Total-Count %q", got, first.Header().Get("Total-Count"))
	}
	got, first = a.records(bob.String(), path)
	if !slices.Equal(got, []string{"b1", "b2", "b3"}) || first.Header().Get("Total-Count") != "3" {
		t.Errorf("bob's, two pages: %v, Total-Count %q", got, first.Header().Get("Total-Count"))
	}

	// Fresh: a note written now is there, and one changed now is as it is.
	a.note(bob, "b0", typeid.UserID(bob).String(), "open")
	if got, _ := a.records(bob.String(), path); !slices.Equal(got, []string{"b1", "b2", "b3", "b0"}) {
		t.Errorf("after a new note: %v", got)
	}

	// Another workspace's view is 404, by its own path or with its ID under hers.
	if _, rec := a.records(carol.String(), "/workspaces/"+typeid.WorkspaceID(acme).String()+path); rec.Code !=
		http.StatusNotFound {
		t.Errorf("acme's view, by carol in acme's path: %d", rec.Code)
	}
	if _, rec := a.records(carol.String(), path); rec.Code != http.StatusNotFound {
		t.Errorf("acme's view, in globex: %d", rec.Code)
	}

	// A token that may read views but not the list (notes' list takes a signed-in person) gets the list's refusal.
	if _, rec := a.records("pat-"+bob.String(), path); rec.Code != http.StatusForbidden {
		t.Errorf("a token that can't read notes, through a view: %d %s", rec.Code, rec.Body)
	}
	if rec := a.send("pat-"+bob.String(), http.MethodGet, "/views/"+v.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the same token reading the view itself: %d %s", rec.Code, rec.Body)
	}

	// A view of an object nothing lists yet is saved, and running it says so.
	rec = a.send(bob.String(), http.MethodPost, "/views", `{"object": "test.thing", "name": "Things",
		"definition": {}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a view of things: %d %s", rec.Code, rec.Body)
	}
	var things search.View
	if err := json.Unmarshal(rec.Body.Bytes(), &things); err != nil {
		t.Fatal(err)
	}
	if _, rec := a.records(bob.String(), "/views/"+things.ID.String()+"/records"); rec.Code != http.StatusConflict {
		t.Errorf("a view of an object with no list: %d %s", rec.Code, rec.Body)
	}
}

// ListAs reaches an object's list and nothing else, as whoever the request is from: no one is ErrNoPrincipal.
func TestListAsNeedsSomeone(t *testing.T) {
	t.Parallel()
	a := newViewsAPI(t, viewPeople{})
	if _, err := a.h.ListAs(t.Context(), exampleclient.Note.Key, uuid.NewV7(), nil, nil); err == nil {
		t.Error("listing as nobody: no error")
	}
}
