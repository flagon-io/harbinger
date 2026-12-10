package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// remoteSetting names the services the platform's tests run in processes of their own (split): a comma-separated
// list, or "all". Unset, every service runs in the API's process, as by default. `make test-split` runs every test
// here with all of them split out.
const remoteSetting = "HARBINGER_TEST_REMOTE"

func remoteServices(tb testing.TB) []string {
	tb.Helper()
	v := os.Getenv(remoteSetting)
	if v == "" {
		return nil
	}
	sel, err := config.LoadSelection(func(string) string { return "" }, config.EnvTest, v, names())
	if err != nil {
		tb.Fatalf("%s: %v", remoteSetting, err)
	}
	return sel.Services
}

// split is p with each service of names in a process of its own, as `harbinger serve --services=<name>` runs it: its
// internal listener, an in-test server speaking HTTP/2 without TLS, serves its internal endpoints and its public
// operations, each behind a service token. Every client, the edge's and the services' own, calls it there, and the
// API forwards its operations there. The services stay the same values, so a test still configures them directly.
// settle waits for what the services' outboxes are delivering after a request: tenants' first, whose deliveries call
// identity, then identity's, whose email they enqueued. A test reads what a request sent as soon as it's answered.
func (p platform) settle() {
	p.tenants.Outbox().Wait()
	p.identity.Outbox().Wait()
}

func (p platform) split(tb testing.TB, names []string) platform {
	tb.Helper()
	p, _ = splitOut(tb, p, names)
	return p
}

// splitOut is split, with each process's server by its service's name.
func splitOut(tb testing.TB, p platform, names []string) (platform, map[string]*httptest.Server) {
	tb.Helper()
	if len(names) == 0 {
		return p, nil
	}
	log := slog.New(slog.DiscardHandler)
	in := config.Internal{URLs: map[string]string{}}
	servers := map[string]*httptest.Server{}
	for _, name := range names {
		public := server.NewService(log, config.Config{Env: config.EnvTest}, p.hosting([]string{name})...)
		servers[name] = rpctest.H2C(tb, server.NewInternal(p.keys.Verifier, p.internal([]string{name}), public,
			[]string{name}))
		in.URLs[name] = servers[name].URL
	}
	return p.connect(in), servers
}

// With identity and tenants each in a process of its own, the API answers as it does with them in its own: signing
// in, each workspace's members to its own members alone, another workspace's 404, and signing out cutting the session
// off at once, as nothing about a credential or a membership is kept at the edge. Every answer is the remote
// process's, passed back as it was.
func TestSplitServices(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIWith(t, []string{"identity", "tenants"})
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	if list := members(t, a, ps["Dan"].Token, acme); len(list) != 2 {
		t.Errorf("Acme's members: %+v, want 2", list)
	}
	if list := members(t, a, ps["Bob"].Token, globex); len(list) != 1 || list[0].ID != ps["Bob"].ID {
		t.Errorf("Globex's members: %+v, want Bob alone", list)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/members", ""); rec.Code != 404 {
		t.Errorf("Bob, Acme's members: %d, want 404", rec.Code)
	}
	rec := a.do("", http.MethodGet, "/workspaces/"+acme.ID.String()+"/members", "")
	if rec.Code != http.StatusUnauthorized || !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("no credential: %d %q, want 401 with a challenge", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if !requestid.Valid(rec.Header().Get(requestid.Header)) {
		t.Errorf("no request ID: %q", rec.Header().Get(requestid.Header))
	}
	if rec := a.do(ps["Dan"].Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), ps["Dan"].Email) {
		t.Errorf("Dan's account: %d %s", rec.Code, rec.Body)
	}
	// With tenants' process gone, its operations are unavailable for now, and nothing else is.
	a.processes["tenants"].Close()
	rec = a.do(ps["Alice"].Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/members", "")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Errorf("tenants gone: %d %q, want 503 with Retry-After", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := a.do(ps["Dan"].Token, http.MethodDelete, "/sessions/current", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("signing out: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Dan"].Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a signed-out session: %d, want 401", rec.Code)
	}
}

// A service's process answers its public operations only for the API: a request without the API's service token, or
// with one for another service, or one the process can't trust, is refused before any operation runs, however good
// the caller's own credential. Only its probes answer anyone.
func TestSplitServiceRefusesPublicTraffic(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIWith(t, []string{"identity", "tenants"})
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	origin := a.p.remote["tenants"]
	alice := servicetoken.Assertion{Principal: auth.Principal{User: ps["Alice"].ID.UUID(), Kind: credential.Session,
		CredentialID: uuid.NewV7()}, Membership: auth.Membership{Workspace: acme.ID.UUID(), Role: auth.RoleOwner}}
	ours := func(audience string) string {
		token, err := a.p.keys.Signer.Sign(audience, alice)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	stranger, _ := servicetoken.NewSigner(make([]byte, 32))
	theirs, err := stranger.Sign("tenants", alice)
	if err != nil {
		t.Fatal(err)
	}
	path := origin + server.PublicPrefix + "/workspaces/" + acme.ID.String() + "/members"
	client := &http.Client{Transport: rpc.H2C()}
	for _, tc := range []struct {
		name, token, bearer string
		status              int
	}{
		{"no token, the caller's credential", "", ps["Alice"].Token, http.StatusForbidden},
		{"another service's token", ours("identity"), "", http.StatusForbidden},
		{"an untrusted key's token", theirs, "", http.StatusForbidden},
		{"a tampered token", ours("tenants") + "x", "", http.StatusForbidden},
		{"the API's token", ours("tenants"), "", http.StatusOK},
	} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		if tc.token != "" {
			req.Header.Set(servicetoken.Header, tc.token)
		}
		if tc.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.status {
			t.Errorf("%s: %d, want %d", tc.name, res.StatusCode, tc.status)
		}
	}
	for _, p := range []string{server.LivePath, server.ReadyPath} {
		res, err := client.Get(origin + p) //nolint:noctx // a probe, as the platform's checks send it
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%s: %d, want 200", p, res.StatusCode)
		}
	}
}
