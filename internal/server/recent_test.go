package server

import (
	"context"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// sensitiveService's one operation asks for a recent sign-in.
type sensitiveService struct{ ran *int }

func (sensitiveService) Name() string      { return "sensitive" }
func (sensitiveService) Migrations() fs.FS { return nil }
func (s sensitiveService) Register(api huma.API) {
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{OperationID: "create-secret", Method: http.MethodPost,
		Path: "/secrets", Security: auth.SessionOnly(), Summary: "Sensitive", Description: "For a test."}),
		func(context.Context, *struct{}) (*struct{}, error) { *s.ran++; return nil, nil })
}

func send(h http.Handler, method, path string, header http.Header) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	maps.Copy(req.Header, header)
	h.ServeHTTP(rec, req)
	return rec
}

// sessionsAt stands in for identity: each token a session of alice's that started at its time.
type sessionsAt map[string]time.Time

func (f sessionsAt) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if at, ok := f[token]; ok {
		return auth.Principal{User: alice, Kind: credential.Session, SignedInAt: at}, nil
	}
	if p, ok := fakeTokens[token]; ok {
		return p, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

// An operation asking for a recent sign-in runs for a session started in the last ten minutes, and answers an older
// one 401 with the step-up challenge, without running; a token never gets that far.
func TestRecentSignIn(t *testing.T) {
	t.Parallel()
	ran := 0
	h := New(discard(), testConfig, Edge{Credentials: sessionsAt{
		"fresh": time.Now().Add(-time.Minute),
		"stale": time.Now().Add(-httpapi.RecentSignInAge - time.Second),
	}}, sensitiveService{ran: &ran})
	challenge := `Bearer realm="harbinger", error="insufficient_user_authentication", ` +
		`error_description="Sign in again to continue.", max_age=600`
	for _, tc := range []struct {
		token     string
		status    int
		challenge string
		runs      int
	}{
		{"fresh", 204, "", 1},
		{"stale", 401, challenge, 1},
		{"hbp_reader", 403, httpapi.ScopeChallenge("https://api.example.test/.well-known/oauth-protected-resource", "This takes a signed-in session: a token can't do it."), 1},
		{"", 401, `Bearer realm="harbinger", resource_metadata="https://api.example.test/.well-known/oauth-protected-resource"`, 1},
	} {
		header := http.Header{}
		if tc.token != "" {
			header.Set("Authorization", "Bearer "+tc.token)
		}
		rec := send(h, http.MethodPost, "/secrets", header)
		if rec.Code != tc.status || rec.Header().Get("WWW-Authenticate") != tc.challenge || ran != tc.runs {
			t.Errorf("by %q: %d %q, ran %d times; want %d %q, %d", tc.token, rec.Code,
				rec.Header().Get("WWW-Authenticate"), ran, tc.status, tc.challenge, tc.runs)
		}
		if tc.token == "stale" && !strings.Contains(rec.Body.String(), "Confirm it's you to continue.") {
			t.Errorf("a stale session's answer: %s", rec.Body)
		}
	}
	doc := h.OpenAPI().Paths["/secrets"].Post
	if !strings.Contains(doc.Description, "recent sign-in") {
		t.Errorf("the document doesn't say it asks for a recent sign-in: %q", doc.Description)
	}
}

// Asking for a recent sign-in on an operation a token may call stops the API from starting: a token never signs in.
func TestRecentSignInIsForSessions(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("an operation taking tokens asked for a recent sign-in")
		}
	}()
	httpapi.RecentSignIn(nil, huma.Operation{OperationID: "x", Security: auth.User(scope.UserRead)})
}
