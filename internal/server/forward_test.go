package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// seenService answers with what reached it: the headers a forward must drop or keep, the query, the body, the
// request's ID and client, and who the edge said the caller is. Its answer carries a Link and a status of its own, for
// the API to pass back as they are.
type seenService struct{}

type seenInput struct {
	Authorization string `header:"Authorization"`
	Cookie        string `header:"Cookie"`
	ForwardedFor  string `header:"X-Forwarded-For"`
	ClientIP      string `header:"Harbinger-Client-IP"`
	ServiceToken  string `header:"Harbinger-Service-Token"`
	Custom        string `header:"X-Custom"`
	Q             string `query:"q"`
	Body          struct {
		X int `json:"x" example:"1"`
	}
}

type seenOutput struct {
	Link string `header:"Link"`
	Body struct {
		Headers   []string `json:"headers" example:"X-Custom"`
		Q         string   `json:"q" example:"a b"`
		X         int      `json:"x" example:"1"`
		RequestID string   `json:"request_id" example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
		Client    string   `json:"client" example:"192.0.2.7"`
		User      string   `json:"user" example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c"`
	}
}

func (seenService) Name() string      { return "seen" }
func (seenService) Migrations() fs.FS { return nil }
func (seenService) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "post-seen", Method: http.MethodPost, Path: "/seen",
		DefaultStatus: http.StatusCreated, Security: auth.User(scope.UserRead), Summary: "Seen",
		Description: "For a test."},
		func(ctx context.Context, in *seenInput) (*seenOutput, error) {
			out := &seenOutput{Link: `</seen?page=2>; rel="next"`}
			for name, v := range map[string]string{"Authorization": in.Authorization, "Cookie": in.Cookie,
				"X-Forwarded-For": in.ForwardedFor, "Harbinger-Client-IP": in.ClientIP,
				"Harbinger-Service-Token": in.ServiceToken, "X-Custom": in.Custom} {
				if v != "" {
					out.Body.Headers = append(out.Body.Headers, name)
				}
			}
			out.Body.Q, out.Body.X, out.Body.RequestID = in.Q, in.Body.X, requestid.From(ctx)
			if addr, ok := auth.ClientIPFrom(ctx); ok {
				out.Body.Client = addr.String()
			}
			if user, ok := auth.UserFrom(ctx); ok {
				out.Body.User = user.String()
			}
			return out, nil
		})
}

// Routes is a plain route, outside the edge, which proves its caller itself: it says whether Authorization reached
// it.
func (seenService) Routes(m service.Mux) {
	m.HandleFunc("GET /seen/plain", func(w http.ResponseWriter, r *http.Request) {
		_ = json.MarshalWrite(w, map[string]bool{"authorization": r.Header.Get("Authorization") != ""})
	})
}

// split serves services in a process of their own, behind its internal listener, and returns the API forwarding
// them there.
func split(t *testing.T, services ...service.Service) (*Handler, *httptest.Server) {
	t.Helper()
	keys := servicetoken.Ephemeral()
	var names []string
	for _, svc := range services {
		names = append(names, svc.Name())
	}
	process := rpctest.H2C(t, NewInternal(keys.Verifier, nil, NewService(discard(), testConfig, services...), names))
	remotes := map[string]Remote{}
	for _, name := range names {
		remotes[name] = Remote{Origin: process.URL, Signer: keys.Signer}
	}
	api := New(discard(), testConfig, Edge{Credentials: fakeSessions{"alice-token": alice, "bob-token": bob},
		Workspaces: fakeWorkspaces{}, Remotes: remotes}, services...)
	return api, process
}

// The API forwards a remote service's operation once its edge has passed: the method, path, query and body as they
// came, the headers but the caller's credentials and what only the API may say, and a service token saying who the
// caller is, from where, under the request's ID. The answer comes back as the service gave it.
func TestForwarding(t *testing.T) {
	t.Parallel()
	api, _ := split(t, seenService{}, whoService{})
	req := httptest.NewRequest(http.MethodPost, "/seen?q=a%20b", strings.NewReader(`{"x":1}`))
	req.RemoteAddr = "192.0.2.7:40000"
	for name, v := range map[string]string{"Authorization": "Bearer alice-token", "Cookie": "session=s",
		"X-Forwarded-For": "198.51.100.1", "Harbinger-Client-IP": "198.51.100.2", "X-Custom": "kept",
		"Harbinger-Service-Token": "forged", "Content-Type": "application/json"} {
		req.Header.Set(name, v)
	}
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	var seen struct {
		Headers   []string `json:"headers"`
		Q         string   `json:"q"`
		X         int      `json:"x"`
		RequestID string   `json:"request_id"`
		Client    string   `json:"client"`
		User      string   `json:"user"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &seen) != nil {
		t.Fatalf("forwarded: %d %s", rec.Code, rec.Body)
	}
	// The service token, the API's and never the forged one, is checked and taken off before the operation runs.
	if !reflect.DeepEqual(seen.Headers, []string{"X-Custom"}) {
		t.Errorf("headers reaching the operation: %v, want X-Custom alone", seen.Headers)
	}
	if seen.Q != "a b" || seen.X != 1 {
		t.Errorf("query %q, body's x %d", seen.Q, seen.X)
	}
	if seen.User != alice.String() || seen.Client != "192.0.2.7" {
		t.Errorf("the caller: %q from %q, want alice from 192.0.2.7", seen.User, seen.Client)
	}
	if id := rec.Header().Get(requestid.Header); id == "" || seen.RequestID != id {
		t.Errorf("request ID: the service's %q, the API's %q", seen.RequestID, id)
	}
	if got := rec.Header().Values(requestid.Header); len(got) != 1 {
		t.Errorf("Request-Id: %v, want one", got)
	}
	if rec.Header().Get("Link") != `</seen?page=2>; rel="next"` {
		t.Errorf("Link: %q", rec.Header().Get("Link"))
	}

	// A plain route proves its own caller: Authorization reaches it.
	req = httptest.NewRequest(http.MethodGet, "/seen/plain", nil)
	req.Header.Set("Authorization", "Bearer anything")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"authorization":true}` {
		t.Errorf("plain route: %d %s", rec.Code, rec.Body)
	}
}

// The edge runs at the API, before anything is forwarded: no caller is 401 with the challenge, another workspace is
// 404. In the service's process the membership is the one the token asserts, and a GET's ETag revalidates as it does
// in the API's own process.
func TestForwardingKeepsTheEdge(t *testing.T) {
	t.Parallel()
	api, _ := split(t, whoService{})
	get := func(token, path string, header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		maps.Copy(req.Header, header)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	if rec := get("", "/me/who", nil); rec.Code != http.StatusUnauthorized ||
		!strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("no caller: %d %q, want 401 with a challenge", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if rec := get("bob-token", ws(acme), nil); rec.Code != http.StatusNotFound {
		t.Errorf("bob, acme: %d, want 404", rec.Code)
	}
	rec := get("alice-token", ws(acme), nil)
	var who struct {
		User   string `json:"user"`
		Tenant string `json:"tenant"`
		Role   string `json:"role"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &who) != nil {
		t.Fatalf("alice, acme: %d %s", rec.Code, rec.Body)
	}
	if who.User != alice.String() || who.Tenant != acme.String() || who.Role != string(auth.RoleOwner) {
		t.Errorf("alice, acme: %+v", who)
	}
	etag := rec.Header().Get("ETag")
	if rec := get("alice-token", ws(acme), http.Header{"If-None-Match": {etag}}); etag == "" ||
		rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Errorf("revalidating %q: %d %q, want 304 with no body", etag, rec.Code, rec.Body)
	}
}

// A service's process that can't be reached is 503 with Retry-After, in the error shape: never a 401 or 404 the
// client would act on.
func TestForwardingToNoOne(t *testing.T) {
	t.Parallel()
	api, process := split(t, whoService{})
	process.Close()
	req := httptest.NewRequest(http.MethodGet, "/me/who", nil)
	req.Header.Set("Authorization", "Bearer alice-token")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	var body struct {
		Message string `json:"message"`
	}
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" ||
		json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Message == "" {
		t.Errorf("unreachable: %d %v %s, want 503 with Retry-After, in the error shape", rec.Code, rec.Header(),
			rec.Body)
	}
}

// The document is the same whether a service runs here or elsewhere: its operations are registered either way.
func TestForwardingKeepsTheDocument(t *testing.T) {
	t.Parallel()
	here := New(discard(), testConfig, Edge{}, whoService{}, seenService{})
	there, _ := split(t, whoService{}, seenService{})
	a, _ := json.Marshal(here.OpenAPI())
	b, _ := json.Marshal(there.OpenAPI())
	if !bytes.Equal(a, b) {
		t.Error("the document differs with the services forwarded")
	}
}

// A service's process serves nothing public without the API's service token, however good the caller's credential,
// and answers a path it doesn't have with a bare 404. Its probes answer anyone.
func TestServiceProcessRefusesPublicTraffic(t *testing.T) {
	t.Parallel()
	_, process := split(t, whoService{})
	for _, tc := range []struct {
		path   string
		header http.Header
		status int
	}{
		{PublicPrefix + "/me/who", http.Header{"Authorization": {"Bearer alice-token"}}, http.StatusForbidden},
		{PublicPrefix + "/me/who", http.Header{servicetoken.Header: {"not-a-token"}}, http.StatusForbidden},
		{"/me/who", http.Header{"Authorization": {"Bearer alice-token"}}, http.StatusNotFound},
		{LivePath, nil, http.StatusOK},
		{ReadyPath, nil, http.StatusOK},
	} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, process.URL+tc.path, nil)
		maps.Copy(req.Header, tc.header)
		res, err := process.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.status {
			t.Errorf("%s %v: %d, want %d", tc.path, tc.header, res.StatusCode, tc.status)
		}
	}
}
