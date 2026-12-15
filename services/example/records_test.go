package example_test

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	"uuid"
)

// roster stands in for identity and tenants with a membership each: a token is its user's ID.
type roster map[uuid.UUID]auth.Membership

func (roster) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if id, err := uuid.Parse(token); err == nil {
		return auth.Principal{User: id, Kind: credential.Session}, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

func (r roster) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	m, ok := r[user]
	if !ok || m.Workspace != workspace {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return m, nil
}

// Notes have the record level: a workspace's own role that reaches its holder's own notes lists, reads, changes and
// deletes those alone; another's is 404 to them, as one that isn't there is, and 403 to someone who may read it but
// not change it. A share reaches a note beyond the role, to read or to edit, until it's removed; and another
// workspace's notes and shares stay 404 whatever is shared. Deleting one out of reach is 204, as deleting one that
// isn't there is, and leaves it be.
func TestTheNotesRecordLevel(t *testing.T) {
	t.Parallel()
	svc := example.New(nil)
	pool := databasetest.Open(t, sources(svc)...)
	acme, glob := databasetest.NewTenant(), databasetest.NewTenant()
	alice, carol, dan, bob := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	grants := func(read, write string) map[string]string {
		return map[string]string{exampleclient.ReadNotes: read, exampleclient.CreateNotes: write,
			exampleclient.EditNotes: write, exampleclient.DeleteNotes: write, exampleclient.ShareNotes: write}
	}
	edge := roster{
		alice: {Workspace: acme, Role: auth.RoleMember},
		// carol's role reaches her own notes alone; dan's reads every note and changes his own.
		carol: {Workspace: acme, Role: "own-notes", Grants: grants("own", "own")},
		dan:   {Workspace: acme, Role: "reader", Grants: grants("all", "own")},
		bob:   {Workspace: glob, Role: auth.RoleMember},
	}
	l := &lists{t: t, pool: pool, alice: alice, bob: bob, acme: acme, glob: glob}
	l.h = server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: edge, Workspaces: edge}, example.New(pool).WithObjects(definitions{}, everyone{}))
	as := func(user uuid.UUID, method, path, body string) int {
		t.Helper()
		ws := acme
		if user == bob {
			ws = glob
		}
		return l.send(user, method, workspace(ws)+path, body).Code
	}
	listed := func(user uuid.UUID) []typeid.NoteID {
		t.Helper()
		ws := acme
		if user == bob {
			ws = glob
		}
		var notes []example.Note
		decode(t, l.send(user, http.MethodGet, workspace(ws)+"/notes", ""), &notes)
		ids := make([]typeid.NoteID, 0, len(notes))
		for _, n := range notes {
			ids = append(ids, n.ID)
		}
		return ids
	}

	alices := l.create(alice, "alice's", "")
	carols := createAs(t, l, carol, acme, "carol's")
	danMine := createAs(t, l, dan, acme, "dan's")
	note := func(n example.Note) string { return "/notes/" + n.ID.String() }

	// carol reaches her own note alone: alice's is 404, to read, change or delete, as a note that isn't there is.
	if got := listed(carol); !slices.Equal(got, []typeid.NoteID{carols.ID}) {
		t.Errorf("carol's list: %v, want her own", got)
	}
	for _, c := range []struct{ method, body string }{
		{http.MethodGet, ""}, {http.MethodPatch, `{"body": "mine now"}`},
	} {
		if code := as(carol, c.method, note(alices), c.body); code != http.StatusNotFound {
			t.Errorf("carol's %s of alice's note: %d, want 404", c.method, code)
		}
	}
	// Deleting it is 204, as deleting a note that isn't there is, and it stays.
	if code := as(carol, http.MethodDelete, note(alices), ""); code != http.StatusNoContent {
		t.Errorf("carol deleting alice's note: %d, want 204", code)
	}
	if code := as(alice, http.MethodGet, note(alices), ""); code != http.StatusOK {
		t.Errorf("alice's note after carol's delete: %d", code)
	}
	if code := as(carol, http.MethodPatch, note(carols), `{"body": "edited"}`); code != http.StatusOK {
		t.Errorf("carol changing her own: %d", code)
	}
	if code := as(carol, http.MethodGet, note(alices)+"/shares", ""); code != http.StatusNotFound {
		t.Errorf("carol listing the shares of alice's note: %d, want 404", code)
	}

	// dan reads every note but changes his own: alice's is 403 to change or delete, and stays.
	if got := listed(dan); len(got) != 3 {
		t.Errorf("dan's list: %v, want all three", got)
	}
	if code := as(dan, http.MethodPatch, note(alices), `{"body": "dan's now"}`); code != http.StatusForbidden {
		t.Errorf("dan changing alice's note: %d, want 403", code)
	}
	if code := as(dan, http.MethodDelete, note(alices), ""); code != http.StatusForbidden {
		t.Errorf("dan deleting alice's note: %d, want 403", code)
	}
	if code := as(alice, http.MethodGet, note(alices), ""); code != http.StatusOK {
		t.Errorf("alice's note after dan's delete: %d", code)
	}
	if code := as(dan, http.MethodDelete, note(danMine), ""); code != http.StatusNoContent {
		t.Errorf("dan deleting his own: %d", code)
	}

	// Shared with carol to read: she reads it, and changing it is 403. To edit: she changes it.
	carolID := typeid.UserID(carol).String()
	rec := l.send(alice, http.MethodPost, workspace(acme)+note(alices)+"/shares",
		`{"user_id": "`+carolID+`", "access": "read"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sharing with carol: %d %s", rec.Code, rec.Body)
	}
	location := rec.Header().Get("Location")
	if code := as(carol, http.MethodGet, note(alices), ""); code != http.StatusOK {
		t.Errorf("carol reading a note shared with her: %d", code)
	}
	if got := listed(carol); len(got) != 2 {
		t.Errorf("carol's list with a share: %v, want two", got)
	}
	if code := as(carol, http.MethodPatch, note(alices), `{"body": "carol's edit"}`); code != http.StatusForbidden {
		t.Errorf("carol changing a note shared to read: %d, want 403", code)
	}
	rec = l.send(alice, http.MethodPost, workspace(acme)+note(alices)+"/shares",
		`{"user_id": "`+carolID+`", "access": "edit"}`)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("sharing with carol to edit: %d %s", rec.Code, rec.Body)
	}
	if code := as(carol, http.MethodPatch, note(alices), `{"body": "carol's edit"}`); code != http.StatusOK {
		t.Errorf("carol changing a note shared to edit: %d", code)
	}
	var shares []struct {
		ID     string `json:"id"`
		UserID string `json:"user_id"`
		Access string `json:"access"`
	}
	decode(t, l.send(alice, http.MethodGet, workspace(acme)+note(alices)+"/shares", ""), &shares)
	if len(shares) != 1 || shares[0].UserID != carolID || shares[0].Access != "edit" {
		t.Errorf("the note's shares: %+v, want carol's, to edit", shares)
	}

	// Another workspace's note and its shares are 404 to bob, whatever's shared.
	for _, path := range []string{note(alices), note(alices) + "/shares"} {
		if code := as(bob, http.MethodGet, path, ""); code != http.StatusNotFound {
			t.Errorf("bob's GET %s: %d, want 404", path, code)
		}
	}
	if rec := l.send(bob, http.MethodDelete, location, ""); rec.Code != http.StatusNotFound {
		t.Errorf("bob removing acme's share: %d, want 404", rec.Code)
	}

	// Removed, the share reaches nothing: alice's note is 404 to carol again.
	if rec := l.send(alice, http.MethodDelete, workspace(acme)+note(alices)+"/shares/"+shares[0].ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing carol's share: %d %s", rec.Code, rec.Body)
	}
	if code := as(carol, http.MethodGet, note(alices), ""); code != http.StatusNotFound {
		t.Errorf("carol reading alice's note, unshared: %d, want 404", code)
	}
}

// createAs makes a note as user in workspace ws.
func createAs(t *testing.T, l *lists, user, ws uuid.UUID, body string) example.Note {
	t.Helper()
	rec := l.send(user, http.MethodPost, workspace(ws)+"/notes", `{"body": `+quote(body)+`}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("creating %q: %d %s", body, rec.Code, rec.Body)
	}
	var n example.Note
	decode(t, rec, &n)
	return n
}
