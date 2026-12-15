package main

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
	"github.com/flagon-io/harbinger/services/tenants"
)

// The tests here run the platform as the API does, every service wired as main wires them: tenants asks identity
// through its client, over HTTP in process, against real Postgres. They're here because only cmd/ may import more than
// one service.

// inbox keeps what's sent, standing in for the mail provider.
type inbox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (i *inbox) Send(_ context.Context, m mail.Message) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.sent = append(i.sent, m)
	return nil
}

// withApps proves sessions and personal access tokens by identity, workspace access tokens by tenants, and real
// OAuth access tokens and installation tokens by apps, and stands in for apps for brevity: hba_<user> is an app's OAuth access token acting
// as the user, granted every scope a token may hold in every workspace they're in, now or later.
type withApps struct{ identity, apps, tenants auth.Credentials }

func (c withApps) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	if strings.HasPrefix(secret, credential.WorkspaceTokenPrefix) {
		return c.tenants.Authenticate(ctx, secret)
	}
	if strings.HasPrefix(secret, credential.InstallationTokenPrefix) {
		return c.apps.Authenticate(ctx, secret)
	}
	user, ok := strings.CutPrefix(secret, credential.AccessTokenPrefix)
	if !ok {
		return c.identity.Authenticate(ctx, secret)
	}
	id, err := typeid.Parse[typeid.UserID](user)
	if err != nil {
		return c.apps.Authenticate(ctx, secret)
	}
	var scopes []string
	for _, s := range scope.All() {
		if scope.Holds(credential.OAuthAccessToken, s.Name) {
			scopes = append(scopes, s.Name)
		}
	}
	return auth.Principal{User: id.UUID(), Kind: credential.OAuthAccessToken, CredentialID: uuid.NewV7(), Scopes: scopes,
		Resource: auth.ResourceAPI, AllWorkspaces: true}, nil
}

// testAPIURL is the API's public URL in tests: the resource its OAuth access tokens are for.
const testAPIURL = "https://api.test"

type platformAPI struct {
	t      *testing.T
	client string // the address its requests come from: a network of its own, as the limits count by network
	h      http.Handler
	p      platform
	db     database.Beginner
	inbox  *inbox
	// processes are the servers of the services split out into processes of their own, by name (splitOut).
	processes map[string]*httptest.Server
}

func newPlatformAPI(t *testing.T) *platformAPI {
	t.Helper()
	return newPlatformAPIWith(t, remoteServices(t))
}

// newPlatformAPIWith is newPlatformAPI with the services remote names, each in a process of its own (split).
func newPlatformAPIWith(t *testing.T, remote []string) *platformAPI {
	t.Helper()
	return newPlatformAPIOn(t, databasetest.Open(t, sources()...), remote, config.MultiWorkspace)
}

// newPlatformAPIOn is newPlatformAPIWith on pool, running as many workspaces as mode says.
func newPlatformAPIOn(t *testing.T, pool *pgxpool.Pool, remote []string, mode config.WorkspaceMode) *platformAPI {
	t.Helper()
	box := &inbox{}
	p := newPlatform(pool, box, identity.PwnedPasswords{URL: "http://127.0.0.1:1"})
	p.identity.WithLayout(mail.PreviewLayout).WithWorkspaceMode(mode)
	p.tenants.WithMail(box).WithLayout(mail.PreviewLayout).WithWorkspaceMode(mode)
	p.apps.WithPublicURL(testAPIURL, "https://mcp.test", config.Sites{App: "https://app.test", Docs: "https://docs.test"}).WithLayout(mail.PreviewLayout)
	p.exports.WithLayout(mail.PreviewLayout).WithTempDir(t.TempDir())
	p, servers := splitOut(t, p, remote)
	log := slog.New(slog.DiscardHandler)
	edge := p.edge()
	edge.Credentials, edge.Limits = withApps{identity: p.identityClient, apps: p.appsClient,
		tenants: p.tenantsClient}, nil
	h := server.New(log, config.Config{Env: config.EnvTest}, edge, p.hosts()...)
	p.ai.WithActions(h)
	p.workflows.WithDispatcher(h)
	p.search.WithLists(h)
	return &platformAPI{t: t, client: newClient(), h: h, p: p, db: pool, inbox: box, processes: servers}
}

// person is someone seeded as identity and tenants seed accounts, signed in by their password.
type person struct {
	ID    typeid.UserID
	Email string
	Token string
}

// workspace is a fresh workspace to seed people into, its slug unused by any other test or run.
func workspace(name string) seed.Workspace {
	id := uuid.NewV7()
	return seed.Workspace{ID: typeid.WorkspaceID(id), Name: name, Slug: strings.ToLower(name) + "-" + strings.ReplaceAll(id.String()[24:], "-", "")}
}

// seedPeople seeds accounts by name into their workspaces, as `harbinger seed` would, and signs each in.
func (a *platformAPI) seedPeople(t *testing.T, accounts map[string][]seed.Membership) map[string]person {
	t.Helper()
	p := a.p
	var list []seed.Account
	for name, memberships := range accounts {
		list = append(list, seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: name, Password: "a-test-password-of-length",
			Email: strings.ToLower(name) + "-" + uuid.NewV7().String() + "@example.test", Memberships: memberships})
	}
	if err := p.identity.Seed(t.Context(), seed.Reset, list); err != nil {
		t.Fatal(err)
	}
	if err := p.tenants.Seed(t.Context(), seed.Reset, list); err != nil {
		t.Fatal(err)
	}
	out := map[string]person{}
	for _, acc := range list {
		rec := a.from(newClient(), "", http.MethodPost, "/sessions",
			`{"email":"`+acc.Email+`","password":"`+acc.Password+`"}`)
		var s struct {
			Token string `json:"token"`
		}
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
			t.Fatalf("signing in %s: %d %s", acc.Name, rec.Code, rec.Body)
		}
		out[acc.Name] = person{ID: acc.ID, Email: acc.Email, Token: s.Token}
	}
	return out
}

// newClient is an address in IPv6's documentation range, in a /64 no other test or run uses: the limits on signing in
// count by client, in the shared test database.
func newClient() string {
	id := uuid.NewV7()
	return netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, id[10], id[11], id[12], id[13], id[14], id[15], 0, 0, 0, 0,
		0, 2}).String()
}

// do sends a request with token, or none, from the API's own client.
func (a *platformAPI) do(token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.from(a.client, token, method, path, body)
}

// doWith sends a request as do does, with headers too.
func (a *platformAPI) doWith(token, method, path, body string, headers http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.fromWith(a.client, token, method, path, body, headers)
}

func (a *platformAPI) from(client, token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.fromWith(client, token, method, path, body, nil)
}

func (a *platformAPI) fromWith(client, token, method, path, body string,
	headers http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(client), 40000).String()
	req.Header.Set("Content-Type", "application/json")
	maps.Copy(req.Header, headers)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	a.p.settle()
	return rec
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
}

func members(t *testing.T, a *platformAPI, token string, w seed.Workspace) []tenants.Member {
	t.Helper()
	rec := a.do(token, http.MethodGet, "/workspaces/"+w.ID.String()+"/members", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("listing %s's members: %d %s", w.Name, rec.Code, rec.Body)
	}
	var list []tenants.Member
	decodeJSON(t, rec, &list)
	return list
}

// seedAccount seeds someone with this verified address and no workspace, as signing up with it would leave them,
// and signs them in.
func (a *platformAPI) seedAccount(t *testing.T, name, email string) person {
	t.Helper()
	acc := seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: name, Email: email, Password: "a-test-password-of-length"}
	if err := a.p.identity.Seed(t.Context(), seed.Reset, []seed.Account{acc}); err != nil {
		t.Fatal(err)
	}
	return person{ID: acc.ID, Email: email, Token: a.signIn(t, email)}
}

// signIn starts a new session for a seeded account, by its password, and returns its token.
func (a *platformAPI) signIn(t *testing.T, email string) string {
	t.Helper()
	rec := a.from(newClient(), "", http.MethodPost, "/sessions", `{"email":"`+email+`","password":"a-test-password-of-length"}`)
	var s struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
		t.Fatalf("signing in %s: %d %s", email, rec.Code, rec.Body)
	}
	return s.Token
}
