package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
)

func (a *api) sessions(token string) []identity.Session {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/sessions", "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "[") {
		a.t.Fatalf("listing sessions: %d %s, want 200 and a bare list", rec.Code, rec.Body)
	}
	var list []identity.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		a.t.Fatal(err)
	}
	return list
}

func (a *api) currentSession(token string) identity.Session {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/sessions/current", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("the current session: %d %s", rec.Code, rec.Body)
	}
	var s identity.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		a.t.Fatal(err)
	}
	return s
}

// A person sees their own sessions, never another's, and never a token: the current one, and every live one, marked.
func TestSessionsAreTheirOwners(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	a.signUp(ada, "correct horse battery staple", "Ada")
	_, byCode := a.signIn(ada, a.inbox.code(t, ada))
	_, byPassword := a.passwordSignIn(ada, "correct horse battery staple")
	a.askCode(bob)
	_, bobs := a.signIn(bob, a.inbox.code(t, bob))

	rec := a.do(byCode.Token, http.MethodGet, "/sessions/current", "")
	if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "token") ||
		strings.Contains(rec.Body.String(), strings.TrimPrefix(byCode.Token, "hbs_")) {
		t.Errorf("the current session: Cache-Control %q, %s: want no-store, and no token",
			rec.Header().Get("Cache-Control"), rec.Body)
	}
	current := a.currentSession(byCode.Token)
	if current.ID.IsZero() || current.Method != "email_code" || !current.IsCurrent || current.CreatedAt.IsZero() ||
		!current.ExpiresAt.After(current.CreatedAt) {
		t.Errorf("the current session: %+v", current)
	}
	if m := a.currentSession(byPassword.Token).Method; m != "password" {
		t.Errorf("a session started by password: method %q", m)
	}

	list := a.sessions(byCode.Token)
	if len(list) != 2 || list[0].Method != "password" || list[1].ID != current.ID || list[0].IsCurrent ||
		!list[1].IsCurrent {
		t.Errorf("ada's sessions, by her code's: %+v; want her two, the newest first, the code's marked", list)
	}
	if bobsList := a.sessions(bobs.Token); len(bobsList) != 1 || !bobsList[0].IsCurrent {
		t.Errorf("bob's sessions: %+v, want his one", bobsList)
	}
	if rec := a.do("", http.MethodGet, "/sessions", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("listing sessions signed out: %d, want 401", rec.Code)
	}
}

// Ending a session by its ID ends it wherever it is, for its owner alone: another person's is left alone, with the
// answer the same as for one that never was, and ending one twice is 204 twice.
func TestEndASession(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	a.askCode(ada)
	_, here := a.signIn(ada, a.inbox.code(t, ada))
	a.askCode(ada)
	_, there := a.signIn(ada, a.inbox.code(t, ada))
	a.askCode(bob)
	_, bobs := a.signIn(bob, a.inbox.code(t, bob))
	thereID, bobsID := a.currentSession(there.Token).ID, a.currentSession(bobs.Token).ID

	if rec := a.do(here.Token, http.MethodDelete, "/sessions/"+bobsID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("ending bob's session as ada: %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := a.do(bobs.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob, after ada tried to end his session: %d, want 200", rec.Code)
	}
	for range 2 {
		if rec := a.do(here.Token, http.MethodDelete, "/sessions/"+thereID.String(), ""); rec.Code != http.StatusNoContent ||
			rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("ending ada's other session: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := a.do(there.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the session ended: %d, want 401", rec.Code)
	}
	if rec := a.do(here.Token, http.MethodDelete, "/sessions/"+typeid.SessionID(uuid.NewV7()).String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("ending a session that isn't one: %d %s, want 204", rec.Code, rec.Body)
	}
	if list := a.sessions(here.Token); len(list) != 1 || !list[0].IsCurrent {
		t.Errorf("ada's sessions after ending one: %+v", list)
	}
}

// Signing out everywhere else ends every other session of the caller's, keeps theirs, and touches nobody else's.
func TestSignOutEverywhereElse(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	var adas []session
	for range 3 {
		a.askCode(ada)
		_, s := a.signIn(ada, a.inbox.code(t, ada))
		adas = append(adas, s)
	}
	a.askCode(bob)
	_, bobs := a.signIn(bob, a.inbox.code(t, bob))

	if rec := a.do(adas[0].Token, http.MethodDelete, "/sessions", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("signing out everywhere else: %d %s", rec.Code, rec.Body)
	}
	for i, s := range adas {
		want := http.StatusUnauthorized
		if i == 0 {
			want = http.StatusOK
		}
		if rec := a.do(s.Token, http.MethodGet, "/users/me", ""); rec.Code != want {
			t.Errorf("ada's session %d: %d, want %d", i, rec.Code, want)
		}
	}
	if rec := a.do(bobs.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob, after ada signed out everywhere else: %d, want 200", rec.Code)
	}
	if list := a.sessions(adas[0].Token); len(list) != 1 || !list[0].IsCurrent {
		t.Errorf("ada's sessions: %+v, want the current one alone", list)
	}
}

// Someone's sessions come a page at a time, the newest first: following Link walks each once, and the last page has
// no Link. Past the maximum page is 422, never clamped.
func TestSessionsArePaged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := address("ada")
	a.signUp(ada, "correct horse battery staple", "Ada")
	_, first := a.signIn(ada, a.inbox.code(t, ada))
	var tokens []string
	for range 4 {
		_, s := a.passwordSignIn(ada, "correct horse battery staple")
		tokens = append(tokens, s.Token)
	}
	all := a.sessions(first.Token)
	if len(all) != 5 {
		t.Fatalf("ada has %d sessions, want 5", len(all))
	}

	var walked []string
	path := "/sessions?limit=2"
	for pages := 0; path != ""; pages++ {
		if pages > 3 {
			t.Fatalf("still paging after %d pages", pages)
		}
		rec := a.do(tokens[0], http.MethodGet, path, "")
		var page []identity.Session
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page) > 2 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
		for _, s := range page {
			walked = append(walked, s.ID.String())
		}
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			next, _ := strings.CutPrefix(link, "<")
			path, _, _ = strings.Cut(next, ">")
		}
	}
	if len(walked) != len(all) {
		t.Fatalf("walked %d sessions, want %d", len(walked), len(all))
	}
	for i, s := range all {
		if walked[i] != s.ID.String() {
			t.Errorf("session %d: %s, want %s, the newest first", i, walked[i], s.ID)
		}
	}
	if rec := a.do(first.Token, http.MethodGet, "/sessions?limit=101", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("limit=101: %d, want 422", rec.Code)
	}
}
