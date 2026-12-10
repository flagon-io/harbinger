package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/services/identity"
)

// patchMe sends a merge patch to /users/me, and returns the status and the user it answers with.
func (a *api) patchMe(token, body string) (int, identity.User, string) {
	a.t.Helper()
	rec := a.doWith(http.Header{"Content-Type": {"application/merge-patch+json"}}, token, http.MethodPatch,
		"/users/me", body)
	var u identity.User
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec.Code, u, rec.Body.String()
}

// A person changes their own name, trimmed, or removes it; a field left out stays as it is; nobody else's changes.
func TestUpdateYourProfile(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")

	status, u, body := a.patchMe(ada.Token, `{"name":"  Ada Lovelace  "}`)
	if status != http.StatusOK || u.ID != ada.User.ID || u.Name == nil || *u.Name != "Ada Lovelace" ||
		u.Email != ada.User.Email || !strings.Contains(body, `"avatar_url":null`) {
		t.Fatalf("setting her name: %d %s", status, body)
	}
	if status, u, body = a.patchMe(ada.Token, `{}`); status != http.StatusOK || u.Name == nil ||
		*u.Name != "Ada Lovelace" {
		t.Errorf("an empty patch: %d %s, want her name kept", status, body)
	}
	if status, u, body = a.patchMe(ada.Token, `{"name":null}`); status != http.StatusOK || u.Name != nil {
		t.Errorf("removing her name: %d %s", status, body)
	}
	me := a.do(bob.Token, http.MethodGet, "/users/me", "")
	if strings.Contains(me.Body.String(), "Ada") {
		t.Errorf("bob's account after ada's change: %s", me.Body)
	}

	for _, bad := range []string{`{"name":"   "}`, `{"name":""}`, `{"name":"` + strings.Repeat("x", 101) + `"}`,
		`{"name":42}`, `{"email":"eve@example.test"}`} {
		if status, _, body := a.patchMe(ada.Token, bad); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", bad, status, body)
		}
	}
	if status, _, _ := a.patchMe("", `{"name":"Eve"}`); status != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", status)
	}
}

// A personal access token changes a profile only holding user:write.
func TestUpdateYourProfileByToken(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	reader, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	writer, _ := a.plantToken(ada.User.ID.String(), []string{"user:write"}, nil)
	rec := a.doWith(nil, reader, http.MethodPatch, "/users/me", `{"name":"Eve"}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "user:write") {
		t.Errorf("a token without user:write: %d %q, want 403 naming it", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if status, u, body := a.patchMe(writer, `{"name":"Ada"}`); status != http.StatusOK || u.Name == nil {
		t.Errorf("a token with user:write: %d %s", status, body)
	}
}
