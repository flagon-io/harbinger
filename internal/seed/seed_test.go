package seed_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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
		if a.ID.String()[14] != '7' || ids[a.ID.String()] {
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
