package objects_test

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

type api struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *objects.Service
	mux  *http.ServeMux
	user uuid.UUID
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := objects.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	a := &api{t: t, pool: pool, mux: http.NewServeMux(), user: uuid.NewV7()}
	var err error
	if a.svc, err = objects.New(pool).WithCatalog(exampleclient.App, exampleclient.Objects()...); err != nil {
		t.Fatal(err)
	}
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

// do sends a request in workspace as a member with role; path is within the workspace unless it starts elsewhere.
func (a *api) do(ws uuid.UUID, role auth.Role, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") && !strings.HasPrefix(path, "/field-types") {
		path = "/workspaces/" + typeid.WorkspaceID(ws).String() + path
	}
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	ctx := tenancy.WithTenant(auth.WithUser(req.Context(), a.user), ws)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: ws, Role: role})
	// The access the edge would compile from the membership.
	ctx = access.WithAccess(ctx, access.Builtin(role))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	return v
}

func (a *api) must(rec *httptest.ResponseRecorder, status int, what string) {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("%s: %d %s, want %d", what, rec.Code, rec.Body, status)
	}
}

const project = `{"key": "custom.project", "label": "Project", "plural_label": "Projects", "display_field": "name",
	"numbering": {"format": "PRJ-{n:4}"},
	"fields": [
		{"key": "name", "label": "Name", "type": "text", "required": true, "unique": true},
		{"key": "budget", "label": "Budget", "type": "money", "filterable": true, "settings": {"currency": "USD"}},
		{"key": "stage", "label": "Stage", "type": "select", "settings": {"options": [{"key": "open", "label": "Open"}]}}
	]}`

func TestCustomObjects(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()

	a.must(a.do(ws, auth.RoleMember, http.MethodPost, "/objects", project), http.StatusForbidden, "a member")
	rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects", project)
	a.must(rec, http.StatusCreated, "create")
	got := decode[objects.ObjectOut](t, rec)
	if got.Key != "custom.project" || got.Owner != fields.Workspace || got.Prefix != "rec" || got.Revision != 1 ||
		len(got.Fields) != 3 || got.Schema == nil {
		t.Errorf("created %+v", got)
	}
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects", project), http.StatusUnprocessableEntity, "again")

	// The other workspace sees none of it, and can make its own of the same key.
	a.must(a.do(other, auth.RoleAdmin, http.MethodGet, "/objects/custom.project", ""), http.StatusNotFound, "other")
	list := decode[[]objects.ObjectOut](t, a.do(other, auth.RoleMember, http.MethodGet, "/objects", ""))
	if len(list) != 1 || list[0].Key != "example.note" {
		t.Errorf("the other workspace's objects: %+v", list)
	}
	a.must(a.do(other, auth.RoleOwner, http.MethodPost, "/objects", project), http.StatusCreated, "other's own")

	// A field on an app's object, and on the custom one.
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/example.note/fields",
		`{"key": "gate_code", "label": "Gate code", "type": "text"}`), http.StatusCreated, "on a note")
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/example.note/fields",
		`{"key": "body", "label": "Body", "type": "text"}`), http.StatusUnprocessableEntity, "a built-in's key")
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/custom.project/fields",
		`{"key": "x__y", "label": "X", "type": "text"}`), http.StatusUnprocessableEntity, "an app's key")
	rec = a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/custom.project/fields",
		`{"key": "client", "label": "Client", "type": "reference", "settings": {"targets": ["custom.nothing"]}}`)
	a.must(rec, http.StatusUnprocessableEntity, "a reference to nothing")

	// Changing a field keeps its key, type and flags; options are archived, never removed.
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPatch, "/objects/custom.project/fields/stage",
		`{"settings": {"options": [{"key": "won", "label": "Won"}]}}`), http.StatusUnprocessableEntity, "drop")
	rec = a.do(ws, auth.RoleAdmin, http.MethodPatch, "/objects/custom.project/fields/stage",
		`{"label": "Phase", "settings": {"options": [{"key": "open", "label": "Open", "archived": true},
		{"key": "won", "label": "Won"}]}}`)
	a.must(rec, http.StatusOK, "relabel")
	if f := decode[objects.FieldOut](t, rec); f.Label != "Phase" || len(f.Settings.Options) != 2 {
		t.Errorf("changed field %+v", f)
	}

	// Archive, idempotently; it's still there, archived, and its key isn't used again.
	a.must(a.do(ws, auth.RoleAdmin, http.MethodDelete, "/objects/custom.project/fields/stage", ""),
		http.StatusNoContent, "archive")
	a.must(a.do(ws, auth.RoleAdmin, http.MethodDelete, "/objects/custom.project/fields/stage", ""),
		http.StatusNoContent, "archive again")
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/custom.project/fields",
		`{"key": "stage", "label": "Stage", "type": "text"}`), http.StatusUnprocessableEntity, "a key again")
	obj := decode[objects.ObjectOut](t, a.do(ws, auth.RoleMember, http.MethodGet, "/objects/custom.project", ""))
	i := slices.IndexFunc(obj.Fields, func(f objects.FieldOut) bool { return f.Key == "stage" })
	if i < 0 || !obj.Fields[i].Archived || obj.Revision != 4 {
		t.Errorf("after archiving: %+v", obj)
	}
	a.must(a.do(ws, auth.RoleAdmin, http.MethodDelete, "/objects/example.note", ""), http.StatusForbidden, "app's")
}

func TestFieldTypes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	var all []objects.FieldType
	path := "/field-types?limit=10"
	for path != "" {
		rec := a.do(uuid.Nil(), "", http.MethodGet, path, "")
		a.must(rec, http.StatusOK, path)
		all = append(all, decode[[]objects.FieldType](t, rec)...)
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			path = strings.TrimSuffix(strings.TrimPrefix(strings.Split(link, ";")[0], "<"), ">")
		}
	}
	if len(all) != len(fields.Types()) || all[0].Type != "text" {
		t.Errorf("%d types, want %d", len(all), len(fields.Types()))
	}
}

// The workspace's configuration is versioned data: a change set applies whole or not at all, versions are never
// changed, the set as of any revision is readable, an import with prune makes the workspace match, and a revert is a
// new revision.
func TestVersionedConfiguration(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects", project), http.StatusCreated, "create")

	// One bad change refuses the lot.
	rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/configuration-revisions", `{"changes": [
		{"action": "create", "kind": "field", "key": "custom.project.notes", "field": {"key": "notes", "label": "Notes", "type": "long_text"}},
		{"action": "create", "kind": "field", "key": "custom.project.bad", "field": {"key": "bad", "label": "Bad", "type": "formula"}}
	]}`)
	a.must(rec, http.StatusUnprocessableEntity, "a bad set")
	if !strings.Contains(rec.Body.String(), "changes.1") {
		t.Errorf("names the change at fault: %s", rec.Body)
	}
	obj := decode[objects.ObjectOut](t, a.do(ws, auth.RoleMember, http.MethodGet, "/objects/custom.project", ""))
	if obj.Revision != 1 || len(obj.Fields) != 3 {
		t.Errorf("a refused set changed something: %+v", obj)
	}

	// A dry run says what would change, and writes nothing.
	set := `{"changes": [
		{"action": "create", "kind": "field", "key": "custom.project.notes", "field": {"key": "notes", "label": "Notes", "type": "long_text"}},
		{"action": "update", "kind": "field", "key": "custom.project.name", "field": {"key": "name", "label": "Title", "type": "text", "required": true, "unique": true}}
	]`
	rec = a.do(ws, auth.RoleAdmin, http.MethodPost, "/configuration-revisions", set+`, "dry_run": true}`)
	a.must(rec, http.StatusOK, "dry run")
	if r := decode[objects.RevisionResult](t, rec); r.Revision != nil || len(r.Changes) != 2 {
		t.Errorf("dry run: %+v", r)
	}
	rec = a.do(ws, auth.RoleAdmin, http.MethodPost, "/configuration-revisions", set+`, "message": "Notes"}`)
	a.must(rec, http.StatusCreated, "apply")
	applied := decode[objects.RevisionResult](t, rec)
	if applied.Revision == nil || applied.Revision.Number != 2 || applied.Revision.Message != "Notes" {
		t.Fatalf("applied: %+v", applied)
	}

	// Versions are history: never changed, even by the owner's own SQL as the app role.
	err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE objects.definition_versions SET spec = '{}'`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "never changed") {
		t.Errorf("changing a version: %v", err)
	}

	// The set as of revision 1 is what it was then.
	first := decode[[]objects.Revision](t, a.do(ws, auth.RoleMember, http.MethodGet, "/configuration-revisions", ""))
	if len(first) != 2 || first[0].Number != 2 || first[1].Number != 1 {
		t.Fatalf("revisions %+v", first)
	}
	defs := decode[[]objects.Definition](t, a.do(ws, auth.RoleMember, http.MethodGet,
		"/configuration-revisions/"+first[1].ID.String()+"/definitions", ""))
	if len(defs) != 4 || slices.ContainsFunc(defs, func(d objects.Definition) bool { return d.Key == "custom.project.notes" }) {
		t.Errorf("as of 1: %+v", defs)
	}

	// Revert to 1: notes archived, name's label back, as a third revision; then nothing left to revert.
	rec = a.do(ws, auth.RoleAdmin, http.MethodPost, "/configuration-revisions",
		`{"revert_to": "`+first[1].ID.String()+`"}`)
	a.must(rec, http.StatusCreated, "revert")
	reverted := decode[objects.RevisionResult](t, rec)
	if reverted.Revision.Number != 3 || reverted.Revision.Source != "revert" || len(reverted.Changes) != 2 {
		t.Errorf("reverted %+v", reverted)
	}
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/configuration-revisions",
		`{"revert_to": "`+first[1].ID.String()+`"}`), http.StatusOK, "revert again")

	// Export from one workspace, import into another: the same objects and fields.
	rec = a.do(ws, auth.RoleMember, http.MethodGet, "/configuration-revisions/"+reverted.Revision.ID.String()+
		"/definitions", "")
	export := rec.Body.String()
	rec = a.do(other, auth.RoleAdmin, http.MethodPost, "/configuration-revisions",
		`{"definitions": `+export+`, "prune": true}`)
	a.must(rec, http.StatusCreated, "import")
	theirs := decode[objects.ObjectOut](t, a.do(other, auth.RoleMember, http.MethodGet, "/objects/custom.project", ""))
	mine := decode[objects.ObjectOut](t, a.do(ws, auth.RoleMember, http.MethodGet, "/objects/custom.project", ""))
	if len(theirs.Fields) != len(mine.Fields) || theirs.Label != mine.Label {
		t.Errorf("imported %+v, from %+v", theirs, mine)
	}
	a.must(a.do(other, auth.RoleAdmin, http.MethodPost, "/configuration-revisions",
		`{"definitions": `+export+`, "prune": true}`), http.StatusOK, "import again: nothing differs")

	// Another workspace's revision is no revision of this one.
	a.must(a.do(other, auth.RoleMember, http.MethodGet, "/configuration-revisions/"+first[1].ID.String(), ""),
		http.StatusNotFound, "another's revision")
}

// An owner of records gets an object's definitions through the client, and asks again only for what moved.
func TestSchemas(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	c := objectsclient.New(rpc.InProcess("objects", a.svc.Internal(), servicetoken.Ephemeral()))
	note, err := c.Schema(t.Context(), ws, "example.note")
	if err != nil || note.Object.Key != "example.note" || len(note.Object.Custom) != 0 {
		t.Fatalf("a note: %+v %v", note, err)
	}
	a.must(a.do(ws, auth.RoleAdmin, http.MethodPost, "/objects/example.note/fields",
		`{"key": "gate_code", "label": "Gate code", "type": "text"}`), http.StatusCreated, "a field")
	note, err = c.Schema(t.Context(), ws, "example.note")
	if err != nil || len(note.Object.Custom) != 1 || note.Revision != 1 {
		t.Errorf("after a field: %+v %v", note, err)
	}
	theirs, err := c.Schema(t.Context(), other, "example.note")
	if err != nil || len(theirs.Object.Custom) != 0 {
		t.Errorf("another workspace's: %+v %v", theirs, err)
	}
	if _, err := c.Schema(t.Context(), ws, "custom.nothing"); err != objectsclient.ErrNoObject { //nolint:errorlint // sentinel
		t.Errorf("no object: %v", err)
	}
}

// Every app's objects pass the same conformance, the core's own included: the catalog refuses what doesn't.
func TestCatalogConforms(t *testing.T) {
	t.Parallel()
	bad := exampleclient.Note
	bad.Key = "custom.note"
	if _, err := objects.New(nil).WithCatalog(exampleclient.App, bad); err == nil {
		t.Error("an app's object in custom.")
	}
	twice := objects.New(nil)
	if _, err := twice.WithCatalog(exampleclient.App, exampleclient.Objects()...); err != nil {
		t.Fatal(err)
	}
	if _, err := twice.WithCatalog(exampleclient.App, exampleclient.Objects()...); err == nil {
		t.Error("an object declared twice")
	}
}
