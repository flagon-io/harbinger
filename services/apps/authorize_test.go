package apps

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

const (
	testAPI       = "https://api.example.test"
	testMCP       = "https://mcp.example.test"
	verifier      = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	testChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" // S256 of verifier (RFC 7636's example)
)

// consent is the service's consent operations against the test database, with the documents' fixtures, called as
// whichever session a test names.
type consent struct {
	t        *testing.T
	pool     *pgxpool.Pool
	mux      *http.ServeMux
	svc      *Service
	outsider uuid.UUID // a workspace no one is a member of
	docs     *documents
	letters  *letters
}

// testSites is the rest of the test's install: its app, whose consent page authorizes, and its docs.
var testSites = config.Sites{App: "https://app.example.test", Docs: "https://docs.example.test"}

func newConsent(t *testing.T) *consent {
	t.Helper()
	outsider := uuid.NewV7()
	c := newConsentWith(t, directory{outsider: outsider})
	c.outsider = outsider
	return c
}

// newConsentWith is newConsent asking members, in tenants' place, who belongs where.
func newConsentWith(t *testing.T, members Members) *consent {
	t.Helper()
	pool := databasetest.Open(t, migrate.Source{Schema: Name, FS: New(nil).Migrations()}, securitylog.Source())
	mux := http.NewServeMux()
	box, docs := &letters{}, newDocuments(t)
	svc := New(pool).WithFetcher(docs).WithPublicURL(testAPI, testMCP, testSites).
		WithPeople(members, box).WithLayout(mail.PreviewLayout)
	svc.Register(httpapi.New(mux, testAPI, testSites))
	svc.Routes(mux)
	return &consent{t: t, pool: pool, mux: mux, svc: svc, docs: docs, letters: box}
}

// directory stands in for tenants: everyone belongs to every workspace but outsider, and no workspace lists its
// members.
type directory struct{ outsider uuid.UUID }

func (d directory) Membership(_ context.Context, _, workspace uuid.UUID) (auth.Membership, error) {
	if workspace == d.outsider {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return auth.Membership{Workspace: workspace, Role: auth.RoleMember}, nil
}

func (directory) Roster(context.Context, uuid.UUID) (tenantsclient.Roster, error) {
	return tenantsclient.Roster{Name: "A workspace", Members: []typeid.UserID{}}, nil
}

func (directory) UserWorkspaces(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return []uuid.UUID{}, nil
}

func (directory) WorkspaceNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		out[id] = "A workspace"
	}
	return out, nil
}

// letters stands in for identity's messages: the subjects each person was told, in order.
type letters struct {
	mu   sync.Mutex
	sent map[uuid.UUID][]string
}

func (l *letters) Tell(_ context.Context, user uuid.UUID, m mail.Message) error {
	subject, text := m.Subject, m.Text
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sent == nil {
		l.sent = map[uuid.UUID][]string{}
	}
	if !strings.Contains(text, "A coding agent") && !strings.Contains(text, "A hosted agent") {
		subject = "without the app's name: " + subject
	}
	l.sent[user] = append(l.sent[user], subject)
	return nil
}

// People names each person by their ID: their address is it, at example.test.
func (l *letters) People(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	out := map[uuid.UUID]Person{}
	for _, id := range ids {
		out[id] = Person{Email: id.String() + "@example.test"}
	}
	return out, nil
}

func (l *letters) to(user uuid.UUID) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.sent[user]...)
}

// inWorkspace counts the entries for action in a workspace's security log.
func (c *consent) inWorkspace(workspace uuid.UUID, action string) int {
	c.t.Helper()
	var n int
	if err := database.InTenant(c.t.Context(), c.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(c.t.Context(), `SELECT count(*) FROM securitylog.workspace_events WHERE action = $1`,
			action).Scan(&n)
	}); err != nil {
		c.t.Fatal(err)
	}
	return n
}

// session is a person's session, started ago.
func session(user uuid.UUID, ago time.Duration) auth.Principal {
	return auth.Principal{User: user, Kind: credential.Session, CredentialID: uuid.NewV7(),
		SignedInAt: time.Now().Add(-ago)}
}

func (c *consent) post(p auth.Principal, path string, body, out any) *httptest.ResponseRecorder {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithPrincipal(req.Context(), p))
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	if out != nil {
		_ = json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec
}

// params is an authorization request from the coding agent, on a free loopback port, with PKCE, changed by with.
func params(with map[string]any) map[string]any {
	p := map[string]any{"response_type": "code", "client_id": agentCLI, "redirect_uri": "http://127.0.0.1:53682/callback",
		"state": "xyz", "code_challenge": testChallenge, "code_challenge_method": "S256"}
	for k, v := range with {
		if v == nil {
			delete(p, k)
		} else {
			p[k] = v
		}
	}
	return p
}

// Until the client and redirect URI check out, a request is 422, to show; after, each refusal is the client's, by
// redirect, with state and iss.
func TestAuthorizationRequestChecks(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	alice := session(uuid.NewV7(), time.Hour)
	for _, tc := range []struct {
		name  string
		with  map[string]any
		field string // a 422's
		error string // a redirect's
	}{
		{"an unknown client", map[string]any{"client_id": "https://nobody.example/client.json"}, "client_id", ""},
		{"a redirect URI the client doesn't have", map[string]any{"redirect_uri": "http://127.0.0.1:53682/other"},
			"redirect_uri", ""},
		{"a host posing as loopback", map[string]any{"redirect_uri": "http://localhost.example:80/callback"},
			"redirect_uri", ""},
		{"https at a loopback address", map[string]any{"redirect_uri": "https://127.0.0.1:53682/callback"},
			"redirect_uri", ""},
		{"a hosted callback with more path", map[string]any{"client_id": hostedAgent,
			"redirect_uri": "https://chat.example/api/mcp/auth_callback/x"}, "redirect_uri", ""},
		{"a hosted callback on another port", map[string]any{"client_id": hostedAgent,
			"redirect_uri": "https://chat.example:8443/api/mcp/auth_callback"}, "redirect_uri", ""},
		{"no PKCE", map[string]any{"code_challenge": nil}, "", "invalid_request"},
		{"plain PKCE", map[string]any{"code_challenge_method": "plain"}, "", "invalid_request"},
		{"a token response", map[string]any{"response_type": "token"}, "", "unsupported_response_type"},
		{"an unknown scope", map[string]any{"scope": "user:read everything"}, "", "invalid_scope"},
		{"another server's resource", map[string]any{"resource": []string{"https://other.example"}}, "",
			"invalid_target"},
		{"two resources", map[string]any{"resource": []string{testAPI, testMCP}}, "", "invalid_target"},
	} {
		var out struct {
			Errors     map[string][]string `json:"errors"`
			ID         *string             `json:"id"`
			RedirectTo *string             `json:"redirect_to"`
		}
		rec := c.post(alice, "/authorization-requests", params(tc.with), &out)
		if tc.field != "" {
			if rec.Code != http.StatusUnprocessableEntity || out.Errors[tc.field] == nil || out.RedirectTo != nil {
				t.Errorf("%s: %d %s, want 422 on %s", tc.name, rec.Code, rec.Body, tc.field)
			}
			continue
		}
		if rec.Code != http.StatusOK || out.RedirectTo == nil || out.ID != nil {
			t.Errorf("%s: %d %s, want a redirect", tc.name, rec.Code, rec.Body)
			continue
		}
		u, _ := url.Parse(*out.RedirectTo)
		q := u.Query()
		if u.Host != "127.0.0.1:53682" || q.Get("error") != tc.error || q.Get("state") != "xyz" || q.Get("iss") != testAPI {
			t.Errorf("%s: redirected to %s, want error=%s, state and iss", tc.name, *out.RedirectTo, tc.error)
		}
	}

	// Loopback matches on any port; https matches exactly; no resource is the API's, and the MCP server's is its.
	for _, tc := range []struct {
		with           map[string]any
		resource, host string
	}{
		{map[string]any{"redirect_uri": "http://localhost:1/callback"}, testAPI, "agent.example"},
		{map[string]any{"redirect_uri": "http://127.0.0.1/callback", "resource": []string{testMCP}},
			testMCP, "agent.example"},
		{map[string]any{"client_id": hostedAgent, "redirect_uri": "https://chat.example/api/mcp/auth_callback"},
			testAPI, "chat.example"},
	} {
		var out AuthorizationRequest
		rec := c.post(alice, "/authorization-requests", params(tc.with), &out)
		if rec.Code != http.StatusCreated || out.ID == nil || out.Resource == nil || *out.Resource != tc.resource ||
			len(out.Scopes) != 2 || out.Client == nil || out.Client.Host != tc.host || out.Client.Verified {
			t.Errorf("%v: %d %s, want kept for %s, with the default scopes", tc.with, rec.Code, rec.Body, tc.resource)
		}
	}
}

// A decision, start to finish, by two people across two workspaces: alice grants acme, then, asking again, a write
// scope and globex, which a stale session can't approve until she signs in again; bob can't decide hers.
func TestDecisions(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	aliceID, bobID := uuid.NewV7(), uuid.NewV7()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	stale, fresh, bob := session(aliceID, time.Hour), session(aliceID, time.Minute), session(bobID, time.Minute)

	request := func(with map[string]any) AuthorizationRequest {
		t.Helper()
		var out AuthorizationRequest
		if rec := c.post(stale, "/authorization-requests", params(with), &out); rec.Code != http.StatusCreated {
			t.Fatalf("POST /authorization-requests: %d %s", rec.Code, rec.Body)
		}
		return out
	}
	decide := func(p auth.Principal, id string, body map[string]any) (int, string) {
		t.Helper()
		var out struct {
			RedirectTo string `json:"redirect_to"`
		}
		rec := c.post(p, "/authorization-requests/"+id+"/decisions", body, &out)
		if rec.Code == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != httpapi.RecentSignInChallenge {
			t.Errorf("401 without the step-up challenge: %v", rec.Header())
		}
		return rec.Code, out.RedirectTo
	}
	logged := func(action string) int {
		t.Helper()
		var n int
		if err := database.AsUser(t.Context(), c.pool, aliceID, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.user_events WHERE action = $1`,
				action).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}

	first := request(nil)
	if code, _ := decide(bob, first.ID.String(), map[string]any{"decision": "approve", "workspace_mode": "selected",
		"workspaces": []string{typeid.WorkspaceID(globex).String()}}); code != http.StatusNotFound {
		t.Errorf("bob deciding alice's request: %d, want 404", code)
	}
	if code, _ := decide(stale, first.ID.String(), map[string]any{"decision": "approve", "workspace_mode": "selected"}); code !=
		http.StatusUnprocessableEntity {
		t.Errorf("approving no workspace: %d, want 422", code)
	}
	if code, _ := decide(stale, first.ID.String(), map[string]any{"decision": "approve", "workspace_mode": "selected",
		"workspaces": []string{typeid.WorkspaceID(acme).String(), typeid.WorkspaceID(c.outsider).String()}}); code != http.StatusUnprocessableEntity {
		t.Errorf("approving a workspace alice isn't in: %d, want 422", code)
	}
	code, to := decide(stale, first.ID.String(), map[string]any{"decision": "approve", "workspace_mode": "selected",
		"workspaces": []string{typeid.WorkspaceID(acme).String()}})
	u, _ := url.Parse(to)
	if code != http.StatusCreated || !strings.HasPrefix(u.Query().Get("code"), credential.CodePrefix) ||
		u.Query().Get("state") != "xyz" || u.Query().Get("iss") != testAPI || u.Host != "127.0.0.1:53682" {
		t.Fatalf("approving read scopes from a stale session: %d %s", code, to)
	}
	var n int
	if err := c.pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.authorization_codes WHERE code_hash = $1
		AND resource = 'api' AND used_at IS NULL`, hash(u.Query().Get("code"))).Scan(&n); err != nil || n != 1 {
		t.Errorf("the code, kept by its hash: %d (%v)", n, err)
	}
	if code, _ := decide(stale, first.ID.String(), map[string]any{"decision": "deny"}); code != http.StatusNotFound {
		t.Errorf("deciding a request twice: %d, want 404", code)
	}
	if logged(securitylog.AuthorizationCreated) != 1 {
		t.Errorf("the grant isn't in alice's security log")
	}

	// Asking again shows what's held; the write scope from a stale session asks her to sign in again, and keeps
	// the request for her to retry.
	again := request(map[string]any{"scope": "workspaces:read workspaces:write"})
	if again.Grant == nil || len(again.Grant.Workspaces) != 1 || again.Grant.Workspaces[0] != typeid.WorkspaceID(acme) ||
		len(again.Scopes) != 2 || !again.Scopes[0].Granted || again.Scopes[1].Granted {
		t.Errorf("asking again: %+v %+v", again.Grant, again.Scopes)
	}
	more := map[string]any{"decision": "approve", "workspace_mode": "selected", "workspaces": []string{typeid.WorkspaceID(globex).String()}}
	if code, _ := decide(stale, again.ID.String(), more); code != http.StatusUnauthorized {
		t.Errorf("a write scope from a stale session: %d, want 401", code)
	}
	if code, _ := decide(fresh, again.ID.String(), more); code != http.StatusCreated {
		t.Errorf("a write scope after signing in again: %d", code)
	}
	var scopes []string
	var workspaces int
	if err := database.AsUser(t.Context(), c.pool, aliceID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), `SELECT scopes FROM apps.authorizations WHERE revoked_at IS NULL`).
			Scan(&scopes); err != nil {
			return err
		}
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM apps.authorization_workspaces`).Scan(&workspaces)
	}); err != nil || strings.Join(scopes, " ") != "user:read workspaces:read workspaces:write" || workspaces != 2 {
		t.Errorf("the grant grown: %v, %d workspaces (%v)", scopes, workspaces, err)
	}
	if logged(securitylog.AuthorizationExpanded) != 1 {
		t.Errorf("the grant's growth isn't in alice's security log")
	}
	for _, tc := range []struct {
		workspace         uuid.UUID
		created, expanded int
	}{{acme, 1, 0}, {globex, 0, 1}} {
		if c.inWorkspace(tc.workspace, securitylog.AuthorizationCreated) != tc.created ||
			c.inWorkspace(tc.workspace, securitylog.AuthorizationExpanded) != tc.expanded {
			t.Errorf("%v's security log: want %d created, %d expanded", tc.workspace, tc.created, tc.expanded)
		}
	}
	if got := strings.Join(c.letters.to(aliceID), "; "); got != "An app can now act as you in Harbinger; "+
		"An app's access to your Harbinger account grew" {
		t.Errorf("alice was told: %s", got)
	}
	if len(c.letters.to(bobID)) != 0 {
		t.Errorf("bob was told of alice's grant")
	}

	// Every workspace asks for a recent sign-in too; denying tells the client.
	all := request(nil)
	if code, _ := decide(stale, all.ID.String(), map[string]any{"decision": "approve", "workspace_mode": "all"}); code !=
		http.StatusUnauthorized {
		t.Errorf("every workspace from a stale session: %d, want 401", code)
	}
	code, to = decide(stale, all.ID.String(), map[string]any{"decision": "deny"})
	if u, _ := url.Parse(to); code != http.StatusCreated || u.Query().Get("error") != "access_denied" ||
		u.Query().Get("code") != "" {
		t.Errorf("denying: %d %s", code, to)
	}
}
