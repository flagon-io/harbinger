package main

import (
	"crypto/sha256"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

func (a *platformAPI) patchWorkspace(token string, w seed.Workspace, body string) (int, tenants.Workspace) {
	a.t.Helper()
	rec := a.do(token, http.MethodPatch, "/workspaces/"+w.ID.String(), body)
	var out tenants.Workspace
	if rec.Code == http.StatusOK {
		decodeJSON(a.t, rec, &out)
	}
	return rec.Code, out
}

// bySlug is the workspaces the caller finds by slug, as www finds one from its address.
func (a *platformAPI) bySlug(token, slug string) []tenants.Workspace {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces?slug="+slug, "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("finding %s: %d %s", slug, rec.Code, rec.Body)
	}
	var out []tenants.Workspace
	decodeJSON(a.t, rec, &out)
	return out
}

// stale makes a session's sign-in an hour old: past what deleting a workspace takes.
func (a *platformAPI) stale(token string) {
	a.t.Helper()
	sum := sha256.Sum256([]byte(token))
	tx, err := a.db.Begin(a.t.Context())
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := tx.Exec(a.t.Context(), `UPDATE identity.sessions SET created_at = now() - interval '1 hour'
		WHERE token_hash = $1`, sum[:]); err != nil {
		a.t.Fatal(err)
	}
	if err := tx.Commit(a.t.Context()); err != nil {
		a.t.Fatal(err)
	}
}

// Owners and admins rename a workspace and only owners change its slug; the old slug still finds it for its members,
// and nobody else, and no other workspace may take it meanwhile; someone in another workspace changes nothing of it.
func TestRenamingAndReslugging(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	if code, _ := a.patchWorkspace(ps["Dan"].Token, acme, `{"name":"Dan's"}`); code != 403 {
		t.Errorf("a member renaming: %d, want 403", code)
	}
	if code, _ := a.patchWorkspace(ps["Bob"].Token, acme, `{"name":"Bob's"}`); code != 404 {
		t.Errorf("another workspace's owner renaming: %d, want 404", code)
	}
	if code, w := a.patchWorkspace(ps["Carol"].Token, acme, `{"name":"  Acme Supply "}`); code != 200 ||
		w.Name != "Acme Supply" || w.Slug != acme.Slug || w.Role != auth.RoleAdmin {
		t.Errorf("an admin renaming: %d %+v", code, w)
	}
	if code, _ := a.patchWorkspace(ps["Carol"].Token, acme, `{"slug":"`+acme.Slug+`-new"}`); code != 403 {
		t.Errorf("an admin changing the slug: %d, want 403", code)
	}
	for _, slug := range []string{globex.Slug, "settings", "app", "mcp", "www", "a--b", "Nope"} {
		if code, _ := a.patchWorkspace(ps["Alice"].Token, acme, `{"slug":"`+slug+`"}`); code != 422 {
			t.Errorf("the slug %q: %d, want 422", slug, code)
		}
	}
	if code, _ := a.patchWorkspace(ps["Alice"].Token, acme, `{"name":null}`); code != 422 {
		t.Errorf("no name: %d, want 422", code)
	}
	renamed := acme.Slug + "-new"
	if code, w := a.patchWorkspace(ps["Alice"].Token, acme, `{"slug":"`+renamed+`"}`); code != 200 ||
		w.Slug != renamed || w.Name != "Acme Supply" {
		t.Fatalf("an owner changing the slug: %d %+v", code, w)
	}
	if got := a.bySlug(ps["Dan"].Token, acme.Slug); len(got) != 1 || got[0].Slug != renamed {
		t.Errorf("a member, by the old slug: %+v, want Acme at its new slug", got)
	}
	if got := a.bySlug(ps["Bob"].Token, acme.Slug); len(got) != 0 {
		t.Errorf("an outsider, by the old slug: %+v, want none", got)
	}
	// The old slug is held while it redirects: no other workspace takes it, renamed or new, so none gets its traffic.
	if code, _ := a.patchWorkspace(ps["Bob"].Token, globex, `{"slug":"`+acme.Slug+`"}`); code != 422 {
		t.Errorf("another workspace taking a held slug: %d, want 422", code)
	}
	rec := a.do(ps["Bob"].Token, http.MethodPost, "/workspaces", `{"name":"Squatter","slug":"`+acme.Slug+`"}`)
	if rec.Code != 422 {
		t.Errorf("a new workspace taking a held slug: %d, want 422", rec.Code)
	}
	// A second change holds that slug too, and the one before still finds it.
	if code, _ := a.patchWorkspace(ps["Alice"].Token, acme, `{"slug":"`+acme.Slug+`-back"}`); code != 200 {
		t.Fatalf("a second change: %d", code)
	}
	if got := a.bySlug(ps["Dan"].Token, renamed); len(got) != 1 || got[0].Slug != acme.Slug+"-back" {
		t.Errorf("by the slug before: %+v", got)
	}
	// The workspace that had a slug takes it back: it's held from others, never from it.
	if code, w := a.patchWorkspace(ps["Alice"].Token, acme, `{"slug":"`+acme.Slug+`"}`); code != 200 || w.Slug != acme.Slug {
		t.Fatalf("taking its own old slug back: %d %+v", code, w)
	}
}

// Only an owner deletes a workspace, with its slug typed out and a recent sign-in; then it's gone for everyone in
// it, and other workspaces are untouched.
func TestDeletingAWorkspace(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: globex, Role: auth.RoleMember}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	path := "/workspaces/" + acme.ID.String() + "?confirm="
	if code := a.do(ps["Carol"].Token, http.MethodDelete, path+acme.Slug, "").Code; code != 403 {
		t.Errorf("an admin deleting: %d, want 403", code)
	}
	if code := a.do(ps["Bob"].Token, http.MethodDelete, path+acme.Slug, "").Code; code != 404 {
		t.Errorf("another workspace's owner deleting: %d, want 404", code)
	}
	if code := a.do(ps["Alice"].Token, http.MethodDelete, path+"acme", "").Code; code != 422 {
		t.Errorf("the wrong slug typed: %d, want 422", code)
	}
	if code := a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String(), "").Code; code != 422 {
		t.Errorf("no slug typed: %d, want 422", code)
	}
	if code := a.do("hba_"+ps["Alice"].ID.String(), http.MethodDelete, path+acme.Slug, "").Code; code != 403 {
		t.Errorf("an app deleting: %d, want 403", code)
	}
	a.stale(ps["Alice"].Token)
	rec := a.do(ps["Alice"].Token, http.MethodDelete, path+acme.Slug, "")
	if rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("an old sign-in deleting: %d, want 401 asking to sign in again", rec.Code)
	}
	fresh := a.signIn(t, ps["Alice"].Email)
	if code := a.do(fresh, http.MethodDelete, path+acme.Slug, "").Code; code != 204 {
		t.Fatalf("the owner deleting: %d, want 204", code)
	}
	for _, who := range []string{"Alice", "Carol"} {
		if code := a.do(ps[who].Token, http.MethodGet, "/workspaces/"+acme.ID.String(), "").Code; code != 404 {
			t.Errorf("%s, after: %d, want 404", who, code)
		}
	}
	if got := a.bySlug(ps["Alice"].Token, acme.Slug); len(got) != 0 {
		t.Errorf("by its slug, after: %+v", got)
	}
	if got := members(t, a, ps["Bob"].Token, globex); len(got) != 2 {
		t.Errorf("Globex's members, after: %+v, want 2", got)
	}
}

// A deleted workspace's slug, and the old ones it held, are free at once: nothing is left to redirect to.
func TestADeletedWorkspacesSlugsAreFree(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	moved := acme.Slug + "-new"
	if code, _ := a.patchWorkspace(ps["Alice"].Token, acme, `{"slug":"`+moved+`"}`); code != 200 {
		t.Fatalf("moving Acme: %d", code)
	}
	if code := a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"?confirm="+moved, "").Code; code != 204 {
		t.Fatalf("deleting Acme: %d", code)
	}
	for _, slug := range []string{acme.Slug, moved} {
		if code, _ := a.patchWorkspace(ps["Bob"].Token, globex, `{"slug":"`+slug+`"}`); code != 200 {
			t.Errorf("taking %s after Acme's gone: %d, want 200", slug, code)
		}
	}
}
