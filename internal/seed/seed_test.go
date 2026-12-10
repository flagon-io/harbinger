package seed_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/seed"
)

// www's copy of the accounts is this list's: regenerate it when they differ.
func TestJSONIsCurrent(t *testing.T) {
	t.Parallel()
	got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(seed.JSONPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), seed.JSON(seed.Accounts)) {
		t.Errorf("%s is out of date: run go generate ./internal/seed (make generate)", seed.JSONPath)
	}
}

// Each account is one of its own, and could have signed up: a password the API would take, on a domain nobody can
// receive mail at, two workspaces between them.
func TestAccounts(t *testing.T) {
	t.Parallel()
	ids, emails, workspaces := map[string]bool{}, map[string]bool{}, map[string]seed.Workspace{}
	for _, a := range seed.Accounts {
		if a.ID.UUID().String()[14] != '7' || ids[a.ID.String()] {
			t.Errorf("%s: ID %s is not a UUIDv7 of its own", a.Name, a.ID)
		}
		ids[a.ID.String()] = true
		if emails[a.Email] || filepath.Ext(a.Email) != ".test" {
			t.Errorf("%s: %s is not an address of its own on .test", a.Name, a.Email)
		}
		emails[a.Email] = true
		if n := utf8.RuneCountInString(a.Password); n < 15 {
			t.Errorf("%s: a password of %d characters, under the API's 15", a.Name, n)
		}
		if a.Name == "" || a.Kind == "" {
			t.Errorf("%+v: no name or kind", a)
		}
		for _, m := range a.Memberships {
			if w, ok := workspaces[m.Workspace.Slug]; ok && w != m.Workspace {
				t.Errorf("two workspaces with the slug %s", w.Slug)
			}
			workspaces[m.Workspace.Slug] = m.Workspace
			if d := m.Workspace.VerifiedDomain; d != "" && filepath.Ext(d) != ".test" {
				t.Errorf("%s: its verified domain %s is not on .test, where nobody's record could be", m.Workspace.Slug, d)
			}
		}
	}
	if len(workspaces) < 2 {
		t.Errorf("%d seeded workspaces: want two at least, so tenants are tried apart", len(workspaces))
	}
}

// Each app is one of its own, and could have been made through the API by the people it names: registered by an
// owner or admin of its workspace, installed by one of the workspace it's on, asked for by a member, never both
// installed and asked for on one workspace. Between them, one is another workspace's to install.
func TestApps(t *testing.T) {
	t.Parallel()
	roles := map[[2]string]auth.Role{}
	accounts := map[string]bool{}
	for _, a := range seed.Accounts {
		accounts[a.ID.String()] = true
		for _, m := range a.Memberships {
			roles[[2]string{a.ID.String(), m.Workspace.ID.String()}] = m.Role
		}
	}
	administers := func(who seed.Account, w seed.Workspace) bool {
		r := roles[[2]string{who.ID.String(), w.ID.String()}]
		return accounts[who.ID.String()] && (r == auth.RoleOwner || r == auth.RoleAdmin)
	}
	ids, slugs, elsewhere := map[string]bool{}, map[string]bool{}, false
	own := func(name string, id uuid.UUID) {
		if id.String()[14] != '7' || ids[id.String()] {
			t.Errorf("%s: ID %s is not a UUIDv7 of its own", name, id)
		}
		ids[id.String()] = true
	}
	for _, app := range seed.Apps {
		own(app.Slug, app.ID.UUID())
		own(app.Slug+"'s client", app.ClientID.UUID())
		own(app.Slug+"'s version", app.VersionID.UUID())
		if slugs[app.Slug] || app.ClientIdentifier != app.ClientID.String() {
			t.Errorf("%s: a slug that isn't its own, or a client_id that isn't its client's ID", app.Slug)
		}
		slugs[app.Slug] = true
		if !administers(app.RegisteredBy, app.Owner) {
			t.Errorf("%s: registered by %s, who doesn't administer %s", app.Slug, app.RegisteredBy.Name, app.Owner.Slug)
		}
		for _, u := range append([]string{app.HomepageURL}, app.RedirectURIs...) {
			if host, _, _ := strings.Cut(strings.TrimPrefix(u, "https://"), "/"); !strings.HasPrefix(u, "https://") ||
				filepath.Ext(host) != ".test" {
				t.Errorf("%s: %s is not an https address on .test", app.Slug, u)
			}
		}
		on := map[uuid.UUID]bool{}
		for _, i := range app.Installations {
			own(app.Slug+"'s installation", i.ID.UUID())
			if !administers(i.By, i.Workspace) {
				t.Errorf("%s: installed on %s by %s, who doesn't administer it", app.Slug, i.Workspace.Slug, i.By.Name)
			}
			if on[i.Workspace.ID.UUID()] || len(app.InstallationScopes) == 0 {
				t.Errorf("%s: installed on %s twice, or asking a workspace for nothing", app.Slug, i.Workspace.Slug)
			}
			on[i.Workspace.ID.UUID()] = true
			elsewhere = elsewhere || (app.Public && i.Workspace.ID != app.Owner.ID)
		}
		for _, r := range app.Requests {
			own(app.Slug+"'s request", r.ID.UUID())
			if roles[[2]string{r.By.ID.String(), r.Workspace.ID.String()}] != auth.RoleMember {
				t.Errorf("%s: asked for on %s by %s, who isn't a member there", app.Slug, r.Workspace.Slug, r.By.Name)
			}
			if on[r.Workspace.ID.UUID()] || len(app.InstallationScopes) == 0 {
				t.Errorf("%s: asked for on %s, where it's installed or asks for nothing", app.Slug, r.Workspace.Slug)
			}
			on[r.Workspace.ID.UUID()] = true
		}
	}
	if !elsewhere {
		t.Error("no seeded app is public and installed on a workspace that doesn't own it")
	}
}

// Production never has them, nor an environment nobody named.
func TestRefusesProduction(t *testing.T) {
	t.Parallel()
	for _, env := range []config.Env{config.EnvProduction, "", "prod", "preview"} {
		if seed.Allowed(env) {
			t.Errorf("%q allowed", env)
		}
		if err := seed.Run(t.Context(), env, seed.Missing, seed.Accounts); err == nil {
			t.Errorf("seeding %q: want a refusal", env)
		}
	}
	for _, env := range []config.Env{config.EnvLocal, config.EnvTest, config.EnvStaging} {
		if !seed.Allowed(env) {
			t.Errorf("%q refused", env)
		}
	}
	if err := seed.Run(t.Context(), config.EnvLocal, "wipe", seed.Accounts); err == nil {
		t.Error("an unknown mode: want a refusal")
	}
}

func TestHolds(t *testing.T) {
	t.Parallel()
	for _, a := range seed.Accounts {
		if got := seed.Holds(a); len(a.Memberships) == 0 && got != "No workspace" ||
			len(a.Memberships) > 0 && !strings.Contains(got, a.Memberships[0].Workspace.Name) {
			t.Errorf("%s holds %q", a.Name, got)
		}
	}
}
