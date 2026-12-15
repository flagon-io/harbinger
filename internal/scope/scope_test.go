package scope

import (
	"regexp"
	"testing"

	"github.com/flagon-io/harbinger/internal/credential"
)

var name = regexp.MustCompile(`^[a-z][a-z0-9-]*:(read|write)$`)

// Every scope is named <resource>:<action>, once, says what it allows, and may be held by a session, which holds
// every scope.
func TestCatalog(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	all := All()
	for i, s := range all {
		if !name.MatchString(s.Name) {
			t.Errorf("%q isn't <resource>:<read|write>", s.Name)
		}
		if seen[s.Name] {
			t.Errorf("%q twice", s.Name)
		}
		seen[s.Name] = true
		if s.Description == "" || len(s.Kinds) == 0 {
			t.Errorf("%q needs a description and the kinds that may hold it", s.Name)
		}
		if !Holds(credential.Session, s.Name) {
			t.Errorf("%q: a session holds every scope", s.Name)
		}
		if s.Level != LevelUser && s.Level != LevelWorkspace {
			t.Errorf("%q: level %q, want user or workspace", s.Name, s.Level)
		}
		// An app acting as a person may be granted whatever the person may hand a token of their own.
		if Holds(credential.PersonalAccessToken, s.Name) != Holds(credential.OAuthAccessToken, s.Name) {
			t.Errorf("%q: a personal access token and an OAuth access token differ", s.Name)
		}
		// A workspace's own token acts in its workspace alone, with no person behind it: never a user scope.
		if Holds(credential.WorkspaceAccessToken, s.Name) && s.Level != LevelWorkspace {
			t.Errorf("%q: a workspace access token holds a %s scope", s.Name, s.Level)
		}
		// An installed app acts as itself, with no person behind it either: what a workspace's own token may hold.
		if Holds(credential.InstallationToken, s.Name) != Holds(credential.WorkspaceAccessToken, s.Name) {
			t.Errorf("%q: an installation token and a workspace access token differ", s.Name)
		}
		if i > 0 && all[i-1].Name > s.Name {
			t.Errorf("All isn't by name: %q before %q", all[i-1].Name, s.Name)
		}
	}
	if _, ok := Lookup("users:delete"); ok || Holds(credential.Session, "users:delete") {
		t.Error("a scope that isn't one: found")
	}
	if !Holds(credential.PersonalAccessToken, UserRead) {
		t.Errorf("a token may hold %s", UserRead)
	}
	// An invitation names who sent it, and a workspace's token is nobody to name.
	for name, want := range map[string]bool{MembersRead: true, MembersWrite: true, InvitationsRead: true,
		InvitationsWrite: false, UserRead: false, WorkspacesRead: false} {
		if Holds(credential.WorkspaceAccessToken, name) != want {
			t.Errorf("a workspace access token holds %s: %v, want %v", name, !want, want)
		}
	}
}
