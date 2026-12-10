package main

import (
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/go-jose/go-jose/v4"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/tenants"
)

// ssoWorld is two workspaces, Acme and Globex, each with its owner, Alice and Bob; Acme with a verified domain and
// Globex with one of its own, and a fake identity provider for either to connect.
type ssoWorld struct {
	a                     *platformAPI
	idp                   *fakeIDP
	logs                  *lockedBuffer
	acme, globex          seed.Workspace
	domain, globexDomain  string
	alice, bob            person
	acmeDomain, globexDom tenants.Domain
	people                map[string]person
}

// newSSOWorld seeds the world, with others by name at Acme's domain, in the workspaces they're given (none, for
// someone in no workspace yet).
func newSSOWorld(t *testing.T, others func(acme seed.Workspace) map[string][]seed.Membership) *ssoWorld {
	t.Helper()
	a := newPlatformAPI(t)
	w := &ssoWorld{a: a, logs: &lockedBuffer{}, idp: newFakeIDP(t)}
	edge := a.p.edge()
	edge.Credentials, edge.Limits = withApps{identity: a.p.identityClient, apps: a.p.appsClient,
		tenants: a.p.tenantsClient}, nil
	a.h = server.New(slog.New(slog.NewJSONHandler(w.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		config.Config{Env: config.EnvTest}, edge, a.p.hosts()...)
	const redirect = "https://app.test/sso/callback"
	records := published{}
	a.p.tenants.WithResolver(records).WithFetcher(w.idp).WithRedirectURI(redirect)
	a.p.identity.WithRedirectURI(redirect)

	suffix := strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	w.domain, w.globexDomain = "acme-"+suffix+".example", "globex-"+suffix+".example"
	w.acme, w.globex = workspace("Acme"), workspace("Globex")
	accounts := map[string][]seed.Membership{"Alice": {{Workspace: w.acme, Role: auth.RoleOwner}}}
	if others != nil {
		maps.Copy(accounts, others(w.acme))
	}
	w.people = a.seedAt(t, w.domain, accounts)
	maps.Copy(w.people, a.seedAt(t, w.globexDomain, map[string][]seed.Membership{
		"Bob": {{Workspace: w.globex, Role: auth.RoleOwner}},
	}))
	w.alice, w.bob = w.people["Alice"], w.people["Bob"]

	verify := func(owner person, ws seed.Workspace, domain string) tenants.Domain {
		t.Helper()
		rec := a.do(owner.Token, http.MethodPost, "/workspaces/"+ws.ID.String()+"/domains", `{"domain":"`+domain+`"}`)
		var d tenants.Domain
		if rec.Code != http.StatusCreated {
			t.Fatalf("adding %s: %d %s", domain, rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &d)
		records[d.Record.Name] = append(records[d.Record.Name], d.Record.Value)
		rec = a.do(owner.Token, http.MethodPost, "/workspaces/"+ws.ID.String()+"/domains/"+d.ID.String()+
			"/verifications", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("verifying %s: %d %s", domain, rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &d)
		return d
	}
	w.acmeDomain = verify(w.alice, w.acme, w.domain)
	w.globexDom = verify(w.bob, w.globex, w.globexDomain)
	return w
}

// do sends a request, failing the test should its answer hold the client secret.
func (w *ssoWorld) do(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := w.a.from(newClient(), token, method, path, body)
	if strings.Contains(rec.Body.String(), w.idp.secret) {
		t.Fatalf("%s %s answered the client secret", method, path)
	}
	return rec
}

// connect saves Acme's connection with settings, as Alice, and tests it: she signs in at the provider as herself.
func (w *ssoWorld) connect(t *testing.T, settings string) tenants.SSOConnection {
	t.Helper()
	path := "/workspaces/" + w.acme.ID.String() + "/sso-connection"
	rec := w.do(t, w.alice.Token, http.MethodPut, path, settings)
	var conn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("saving Acme's connection: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	if rec := w.signIn(t, w.alice.Token, `{"test_workspace_id":"`+w.acme.ID.String()+`"}`, w.alice.Email,
		"alice-sub"); rec.Code != http.StatusCreated {
		t.Fatalf("Alice testing Acme's connection: %d %s", rec.Code, rec.Body)
	}
	return conn
}

// signIn starts a sign-in with body, as token, signs in at the provider as email, and finishes it.
func (w *ssoWorld) signIn(t *testing.T, token, body, email, subject string) *httptest.ResponseRecorder {
	t.Helper()
	rec := w.do(t, token, http.MethodPost, "/sso-sign-ins", body)
	var s struct {
		AuthorizationURL string `json:"authorization_url"`
		Binding          string `json:"binding"`
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("starting a sign-in with %s: %d %s", body, rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &s)
	state, code := w.idp.authorize(s.AuthorizationURL, email, subject)
	return w.do(t, token, http.MethodPost, "/sso-callbacks",
		`{"state":"`+state+`","code":"`+code+`","binding":"`+s.Binding+`"}`)
}

// setJoining opens Acme's domain to joining, or closes it, as token.
func (w *ssoWorld) setJoining(t *testing.T, token, workspace, domain string, on bool) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"joining_enabled":false}`
	if on {
		body = `{"joining_enabled":true}`
	}
	return w.do(t, token, http.MethodPatch, "/workspaces/"+workspace+"/domains/"+domain, body)
}

// An owner opens a verified domain to joining: then, and only then, someone with a verified address at it finds the
// workspace and joins it as a member, without an invitation. Off by default; owners alone change it, each change
// logged and told to every owner; another workspace's people find nothing.
func TestJoiningAtAVerifiedDomain(t *testing.T) {
	t.Parallel()
	w := newSSOWorld(t, func(acme seed.Workspace) map[string][]seed.Membership {
		return map[string][]seed.Membership{"Mia": nil, "Lin": nil, "Max": {{Workspace: acme, Role: auth.RoleMember}}}
	})
	a, mia, maxP, alice, bob := w.a, w.people["Mia"], w.people["Max"], w.alice, w.bob
	acmeID, globexID := w.acme.ID.String(), w.globex.ID.String()
	domainID := w.acmeDomain.ID.String()
	if w.acmeDomain.JoiningEnabled {
		t.Fatal("a domain was open to joining as soon as it was verified")
	}
	joinable := func(token string) []tenants.JoinableWorkspace {
		t.Helper()
		rec := w.do(t, token, http.MethodGet, "/joinable-workspaces", "")
		var out []tenants.JoinableWorkspace
		if rec.Code != http.StatusOK {
			t.Fatalf("listing joinable workspaces: %d %s", rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &out)
		return out
	}
	join := func(token, workspace string) *httptest.ResponseRecorder {
		t.Helper()
		return w.do(t, token, http.MethodPost, "/workspace-joins", `{"workspace_id":"`+workspace+`"}`)
	}

	// Off by default: nothing to join.
	if got := joinable(mia.Token); len(got) != 0 {
		t.Fatalf("Mia's joinable workspaces before it's on: %+v", got)
	}
	if rec := join(mia.Token, acmeID); rec.Code != http.StatusNotFound {
		t.Fatalf("Mia joining Acme before it's on: %d %s, want 404", rec.Code, rec.Body)
	}

	// Owners alone turn it on: a member is 403, another workspace's owner 404, an unverified domain 422.
	for _, tc := range []struct {
		who, token, workspace string
		want                  int
	}{
		{"Max, a member", maxP.Token, acmeID, http.StatusForbidden},
		{"Bob, Globex's owner", bob.Token, acmeID, http.StatusNotFound},
		{"Bob, in Globex, naming Acme's domain", bob.Token, globexID, http.StatusNotFound},
		{"Mia, in no workspace", mia.Token, acmeID, http.StatusNotFound},
	} {
		if rec := w.setJoining(t, tc.token, tc.workspace, domainID, true); rec.Code != tc.want {
			t.Errorf("%s turning it on: %d %s, want %d", tc.who, rec.Code, rec.Body, tc.want)
		}
	}
	rec := w.do(t, alice.Token, http.MethodPost, "/workspaces/"+acmeID+"/domains", `{"domain":"unverified.`+w.domain+`"}`)
	var unverified tenants.Domain
	if rec.Code != http.StatusCreated {
		t.Fatalf("adding an unverified domain: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &unverified)
	if rec := w.setJoining(t, alice.Token, acmeID, unverified.ID.String(), true); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("opening an unverified domain: %d %s, want 422", rec.Code, rec.Body)
	}

	// Alice turns it on: logged, and every owner told.
	before := len(a.inbox.to(alice.Email))
	rec = w.setJoining(t, alice.Token, acmeID, domainID, true)
	var d tenants.Domain
	if rec.Code != http.StatusOK {
		t.Fatalf("Alice turning it on: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &d)
	if !d.JoiningEnabled {
		t.Fatalf("turned on: %+v", d)
	}
	sent := a.inbox.to(alice.Email)
	if len(sent) != before+1 || !strings.Contains(sent[len(sent)-1].Subject, "can now join Acme") {
		t.Errorf("Alice, told it's on: %d emails, %+v", len(sent)-before, sent)
	}
	// Again, as it is: nothing more is logged or sent.
	if rec := w.setJoining(t, alice.Token, acmeID, domainID, true); rec.Code != http.StatusOK ||
		len(a.inbox.to(alice.Email)) != before+1 {
		t.Errorf("turning it on again: %d, %d emails", rec.Code, len(a.inbox.to(alice.Email))-before)
	}

	// Mia, at the domain, finds Acme and joins it as a member; Bob, at another, finds nothing and can't join it.
	got := joinable(mia.Token)
	if len(got) != 1 || got[0].ID != w.acme.ID || got[0].Domain != w.domain || got[0].Name != "Acme" {
		t.Fatalf("Mia's joinable workspaces: %+v", got)
	}
	if got := joinable(bob.Token); len(got) != 0 {
		t.Errorf("Bob's joinable workspaces: %+v", got)
	}
	if got := joinable(maxP.Token); len(got) != 0 {
		t.Errorf("Max, in Acme already, finds it to join: %+v", got)
	}
	if rec := join(bob.Token, acmeID); rec.Code != http.StatusNotFound {
		t.Errorf("Bob joining Acme: %d %s, want 404", rec.Code, rec.Body)
	}
	rec = join(mia.Token, acmeID)
	var joined tenants.Workspace
	if rec.Code != http.StatusCreated {
		t.Fatalf("Mia joining Acme: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &joined)
	if joined.ID != w.acme.ID || joined.Role != auth.RoleMember {
		t.Fatalf("Mia joined: %+v", joined)
	}
	if rec := w.do(t, mia.Token, http.MethodGet, "/workspaces/"+acmeID, ""); rec.Code != http.StatusOK {
		t.Errorf("Mia in Acme: %d", rec.Code)
	}
	if rec := join(mia.Token, acmeID); rec.Code != http.StatusCreated {
		t.Errorf("Mia joining again: %d %s", rec.Code, rec.Body)
	}
	if rec := join(mia.Token, globexID); rec.Code != http.StatusNotFound {
		t.Errorf("Mia joining Globex: %d %s, want 404", rec.Code, rec.Body)
	}

	// Off again: Mia stays; nobody else joins.
	if rec := w.setJoining(t, alice.Token, acmeID, domainID, false); rec.Code != http.StatusOK {
		t.Fatalf("Alice turning it off: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(t, mia.Token, http.MethodGet, "/workspaces/"+acmeID, ""); rec.Code != http.StatusOK {
		t.Errorf("Mia, once it's off: %d", rec.Code)
	}
	sent = a.inbox.to(alice.Email)
	if !strings.Contains(sent[len(sent)-1].Subject, "no longer join Acme") {
		t.Errorf("Alice, told it's off: %+v", sent[len(sent)-1].Subject)
	}

	// The logs: Acme's says what happened, Mia's that she joined, Globex's nothing of it.
	acmeLog := strings.Join(actions(a.securityEvents(alice.Token, "/workspaces/"+acmeID+"/security-events")), " ")
	for _, want := range []string{securitylog.DomainJoiningEnabled, securitylog.DomainJoiningDisabled,
		securitylog.MemberJoined, securitylog.MemberAdded} {
		if !strings.Contains(acmeLog, want) {
			t.Errorf("Acme's log %q lacks %s", acmeLog, want)
		}
	}
	if strings.Count(acmeLog, securitylog.DomainJoiningEnabled) != 1 {
		t.Errorf("Acme's log %q: turning it on twice logged twice", acmeLog)
	}
	if miaLog := actions(a.securityEvents(mia.Token, "/users/me/security-events")); !strings.Contains(
		strings.Join(miaLog, " "), securitylog.MemberJoined) {
		t.Errorf("Mia's log %v lacks her joining", miaLog)
	}
	globexLog := strings.Join(actions(a.securityEvents(bob.Token, "/workspaces/"+globexID+"/security-events")), " ")
	if strings.Contains(globexLog, "joining") || strings.Contains(globexLog, securitylog.MemberJoined) {
		t.Errorf("Globex's log %q holds Acme's joining", globexLog)
	}

	// A domain that stops being verified closes with it: removed, it's gone, and nobody finds Acme.
	if rec := w.setJoining(t, alice.Token, acmeID, domainID, true); rec.Code != http.StatusOK {
		t.Fatalf("turning it on again: %d %s", rec.Code, rec.Body)
	}
	if got := joinable(w.people["Lin"].Token); len(got) != 1 {
		t.Fatalf("Lin, with it on: %+v", got)
	}
	if rec := w.do(t, alice.Token, http.MethodDelete, "/workspaces/"+acmeID+"/domains/"+domainID, ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("removing the domain: %d %s", rec.Code, rec.Body)
	}
	if got := joinable(w.people["Lin"].Token); len(got) != 0 {
		t.Errorf("Lin, after the domain's removed: %+v", got)
	}
}

// An address with no account, at a verified domain open to joining, signing in through the workspace's single
// sign-on, has an account made on the provider's word and joins the workspace; with joining off it's refused, as it is
// at another workspace's domain.
func TestAccountsOnTheProvidersWord(t *testing.T) {
	t.Parallel()
	w := newSSOWorld(t, nil)
	acmeID := w.acme.ID.String()
	w.connect(t, `{"issuer":"`+w.idp.issuer+`","client_id":"`+w.idp.clientID+`","client_secret":"`+w.idp.secret+`"}`)

	newcomer := "newcomer-" + uuid.NewV7().String()[24:] + "@" + w.domain
	signIn := func(email, subject string) *httptest.ResponseRecorder {
		t.Helper()
		return w.signIn(t, "", `{"email":"`+email+`"}`, email, subject)
	}

	// Joining off: refused, and no account made.
	if rec := signIn(newcomer, "newcomer-sub"); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "(account)") {
		t.Fatalf("a newcomer, joining off: %d %s, want 422 (account)", rec.Code, rec.Body)
	}

	// Joining on: the account is made, linked, and in Acme as a member, its session through Acme's single sign-on.
	if rec := w.setJoining(t, w.alice.Token, acmeID, w.acmeDomain.ID.String(), true); rec.Code != http.StatusOK {
		t.Fatalf("turning joining on: %d %s", rec.Code, rec.Body)
	}
	rec := signIn(newcomer, "newcomer-sub")
	var cb struct {
		WorkspaceSlug string  `json:"workspace_slug"`
		Token         *string `json:"token"`
		User          *struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("a newcomer, joining on: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if cb.Token == nil || cb.User == nil || !strings.EqualFold(cb.User.Email, newcomer) || cb.WorkspaceSlug != w.acme.Slug {
		t.Fatalf("the newcomer's sign-in: %s", rec.Body)
	}
	var ws tenants.Workspace
	rec = w.do(t, *cb.Token, http.MethodGet, "/workspaces/"+acmeID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the newcomer in Acme: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &ws)
	if ws.Role != auth.RoleMember {
		t.Errorf("the newcomer's role: %s, want member", ws.Role)
	}
	log := strings.Join(actions(w.a.securityEvents(*cb.Token, "/users/me/security-events")), " ")
	for _, want := range []string{securitylog.SSOAccountCreated, securitylog.MemberJoined, securitylog.SSOSignedIn} {
		if !strings.Contains(log, want) {
			t.Errorf("the newcomer's log %q lacks %s", log, want)
		}
	}
	// Signing in again is the same account, not another.
	rec = signIn(newcomer, "newcomer-sub")
	var again struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("the newcomer again: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &again)
	if again.User.ID != cb.User.ID {
		t.Errorf("signing in again made another account: %s, then %s", cb.User.ID, again.User.ID)
	}

	// Acme's provider can't make an account at Globex's domain, which isn't Acme's.
	if rec := w.signIn(t, "", `{"workspace_slug":"`+w.acme.Slug+`"}`, "stranger@"+w.globexDomain,
		"stranger-sub"); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "(domain)") {
		t.Errorf("an address at Globex's domain: %d %s, want 422 (domain)", rec.Code, rec.Body)
	}
	// Nor for an address the provider doesn't say it verified.
	w.idp.mu.Lock()
	w.idp.tamper = func(c map[string]any) (jose.SignatureAlgorithm, any) {
		c["email_verified"] = false
		return "", nil
	}
	w.idp.mu.Unlock()
	if rec := signIn("unverified-"+uuid.NewV7().String()[24:]+"@"+w.domain, "unverified-sub"); rec.Code !=
		http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "(email)") {
		t.Errorf("an address the provider didn't verify: %d %s, want 422 (email)", rec.Code, rec.Body)
	}
}

// A connection proving itself by its own key (private_key_jwt): no client secret is asked for or kept, its public key
// is published at its JWKS address for the provider, and a sign-in goes through with an assertion signed by it.
// Another workspace's connection, or one proving itself by a secret, has no key published.
func TestSingleSignOnByPrivateKeyJWT(t *testing.T) {
	t.Parallel()
	w := newSSOWorld(t, nil)
	acmeSSO := "/workspaces/" + w.acme.ID.String() + "/sso-connection"
	settings := `{"issuer":"` + w.idp.issuer + `","client_id":"` + w.idp.clientID +
		`","client_authentication":"private_key_jwt"}`

	// A secret beside a key is refused.
	if rec := w.do(t, w.alice.Token, http.MethodPut, acmeSSO, `{"issuer":"`+w.idp.issuer+`","client_id":"`+
		w.idp.clientID+`","client_authentication":"private_key_jwt","client_secret":"`+w.idp.secret+`"}`); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Fatalf("a key and a secret: %d %s, want 422", rec.Code, rec.Body)
	}
	rec := w.do(t, w.alice.Token, http.MethodPut, acmeSSO, settings)
	var conn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("saving with a key: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	if conn.ClientAuthentication != "private_key_jwt" || conn.JWKSURI == nil ||
		!strings.HasSuffix(*conn.JWKSURI, "/sso-connections/"+conn.ID.String()+"/keys") {
		t.Fatalf("saved with a key: %+v", conn)
	}

	// Its public key, for anyone: what the provider fetches.
	keysPath := "/sso-connections/" + conn.ID.String() + "/keys"
	fetchKeys := func() jose.JSONWebKeySet {
		rec := w.do(t, "", http.MethodGet, keysPath, "")
		var set jose.JSONWebKeySet
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "public") {
			t.Fatalf("fetching the keys: %d %s", rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &set)
		return set
	}
	set := fetchKeys()
	if len(set.Keys) != 1 || !set.Keys[0].IsPublic() || set.Keys[0].Algorithm != "RS256" || set.Keys[0].KeyID == "" {
		t.Fatalf("the published keys: %+v", set)
	}
	if strings.Contains(w.do(t, "", http.MethodGet, keysPath, "").Body.String(), `"d"`) {
		t.Fatal("the published key holds its private half")
	}
	w.idp.clientKeys = fetchKeys

	// Tested and signed in through, by an assertion its key signed: no secret anywhere.
	if rec := w.signIn(t, w.alice.Token, `{"test_workspace_id":"`+w.acme.ID.String()+`"}`, w.alice.Email,
		"alice-sub"); rec.Code != http.StatusCreated {
		t.Fatalf("Alice testing it: %d %s", rec.Code, rec.Body)
	}
	if rec := w.signIn(t, "", `{"email":"`+w.alice.Email+`"}`, w.alice.Email, "alice-sub"); rec.Code !=
		http.StatusCreated {
		t.Fatalf("Alice signing in through it: %d %s", rec.Code, rec.Body)
	}

	// Globex's connection proves itself by a secret: nothing published, as for a connection that isn't.
	globexSSO := "/workspaces/" + w.globex.ID.String() + "/sso-connection"
	rec = w.do(t, w.bob.Token, http.MethodPut, globexSSO, `{"issuer":"`+w.idp.issuer+`","client_id":"`+
		w.idp.clientID+`","client_secret":"`+w.idp.secret+`"}`)
	var globexConn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("saving Globex's: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &globexConn)
	if globexConn.JWKSURI != nil || globexConn.ClientAuthentication != "client_secret" {
		t.Errorf("Globex's, by a secret: %+v", globexConn)
	}
	for _, path := range []string{"/sso-connections/" + globexConn.ID.String() + "/keys",
		"/sso-connections/sso_01kc54x3swfmn9p7jcbnq7z2mv/keys"} {
		if rec := w.do(t, "", http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, rec.Code)
		}
	}
	// Bob can't read Acme's.
	if rec := w.do(t, w.bob.Token, http.MethodGet, acmeSSO, ""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob reading Acme's: %d, want 404", rec.Code)
	}

	// Back to a secret: one is asked for, since none is kept; given, the key's no longer published.
	if rec := w.do(t, w.alice.Token, http.MethodPut, acmeSSO, `{"issuer":"`+w.idp.issuer+`","client_id":"`+
		w.idp.clientID+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a secret, with none kept: %d %s, want 422", rec.Code, rec.Body)
	}
	if rec := w.do(t, w.alice.Token, http.MethodPut, acmeSSO, `{"issuer":"`+w.idp.issuer+`","client_id":"`+
		w.idp.clientID+`","client_secret":"`+w.idp.secret+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("back to a secret: %d %s", rec.Code, rec.Body)
	}
	if rec := w.do(t, "", http.MethodGet, keysPath, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the key, once it's a secret again: %d, want 404", rec.Code)
	}
	// And to the key again: the same key, so the provider needn't be told again.
	rec = w.do(t, w.alice.Token, http.MethodPut, acmeSSO, settings)
	if rec.Code != http.StatusOK {
		t.Fatalf("the key again: %d %s", rec.Code, rec.Body)
	}
	if again := fetchKeys(); len(again.Keys) != 1 || again.Keys[0].KeyID != set.Keys[0].KeyID {
		t.Errorf("the key changed: %+v, was %+v", again, set)
	}
	if strings.Contains(w.logs.String(), w.idp.secret) {
		t.Error("the client secret was logged")
	}
}
