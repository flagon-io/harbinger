package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// fakeIDP is an OpenID Connect provider in the test, reached through tenants' Fetcher, never the network: its
// discovery document, its keys and its token endpoint, and an authorize that stands in for the person signing in at it.
type fakeIDP struct {
	t                        *testing.T
	issuer, clientID, secret string
	key                      *ecdsa.PrivateKey

	mu     sync.Mutex
	grants map[string]grant
	// tamper, when set, changes the next ID token's claims, or signs it otherwise, before it's answered.
	tamper func(claims map[string]any) (alg jose.SignatureAlgorithm, key any)
	// clientKeys, when set, are the client's public keys as the provider fetches them from its JWKS URL: the token
	// endpoint then takes only a client assertion signed by one of them (private_key_jwt), and never a secret.
	clientKeys func() jose.JSONWebKeySet
	// assertions are the client assertions' IDs it has taken, each once.
	assertions map[string]bool
}

type grant struct {
	nonce, challenge, redirect, email, subject string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	host := "idp-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	return &fakeIDP{t: t, issuer: "https://" + host, clientID: "harbinger-test",
		secret: "the-client-secret-" + uuid.NewV7().String(), key: key, grants: map[string]grant{},
		assertions: map[string]bool{}}
}

// clientAuthenticated reports whether the token endpoint's request proves the client: by its secret, in HTTP Basic,
// or, where the provider takes only private_key_jwt, by an assertion its key signed, for this endpoint, current, and
// never seen before.
func (f *fakeIDP) clientAuthenticated(header http.Header, form url.Values) bool {
	if f.clientKeys == nil {
		want := base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(f.clientID) + ":" + url.QueryEscape(f.secret)))
		return header.Get("Authorization") == "Basic "+want
	}
	if header.Get("Authorization") != "" || form.Get("client_secret") != "" || form.Get("client_id") != f.clientID ||
		form.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" {
		return false
	}
	tok, err := jwt.ParseSigned(form.Get("client_assertion"), []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(tok.Headers) != 1 {
		return false
	}
	set := f.clientKeys()
	keys := set.Key(tok.Headers[0].KeyID)
	if len(keys) != 1 {
		return false
	}
	var c jwt.Claims
	if err := tok.Claims(keys[0].Key, &c); err != nil {
		return false
	}
	if err := c.ValidateWithLeeway(jwt.Expected{Issuer: f.clientID, Subject: f.clientID,
		AnyAudience: jwt.Audience{f.issuer + "/token"}, Time: time.Now()}, 0); err != nil || c.ID == "" ||
		c.Expiry == nil || c.Expiry.Time().After(time.Now().Add(5*time.Minute)) {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.assertions[c.ID] {
		return false
	}
	f.assertions[c.ID] = true
	return true
}

func (f *fakeIDP) answer(status int, v any) *fetch.Response {
	b, err := json.Marshal(v)
	if err != nil {
		f.t.Fatal(err)
	}
	return &fetch.Response{Status: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: b}
}

func (f *fakeIDP) Get(_ context.Context, rawURL string) (*fetch.Response, error) {
	switch rawURL {
	case f.issuer + "/.well-known/openid-configuration":
		methods := []string{"client_secret_basic"}
		if f.clientKeys != nil {
			methods = []string{"private_key_jwt"}
		}
		return f.answer(http.StatusOK, map[string]any{"issuer": f.issuer,
			"authorization_endpoint": f.issuer + "/authorize", "token_endpoint": f.issuer + "/token",
			"jwks_uri": f.issuer + "/keys", "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported":            methods,
			"token_endpoint_auth_signing_alg_values_supported": []string{"RS256", "ES256"}}), nil
	case f.issuer + "/keys":
		return f.answer(http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &f.key.PublicKey,
			KeyID: "k1", Algorithm: string(jose.ES256), Use: "sig"}}}), nil
	}
	return &fetch.Response{Status: http.StatusNotFound}, nil
}

func (f *fakeIDP) Post(_ context.Context, rawURL string, header http.Header, body []byte) (*fetch.Response, error) {
	if rawURL != f.issuer+"/token" {
		return &fetch.Response{Status: http.StatusNotFound}, nil
	}
	form, _ := url.ParseQuery(string(body)) // a form that doesn't parse has no code, so no grant: invalid_grant
	if !f.clientAuthenticated(header, form) {
		return f.answer(http.StatusUnauthorized, map[string]string{"error": "invalid_client"}), nil
	}
	f.mu.Lock()
	g, ok := f.grants[form.Get("code")]
	delete(f.grants, form.Get("code"))
	tamper := f.tamper
	f.tamper = nil
	f.mu.Unlock()
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if !ok || form.Get("grant_type") != "authorization_code" || form.Get("redirect_uri") != g.redirect ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		return f.answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
	}
	now := time.Now()
	claims := map[string]any{"iss": f.issuer, "aud": f.clientID, "sub": g.subject, "email": g.email,
		"email_verified": true, "nonce": g.nonce, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}
	alg, key := jose.ES256, any(f.key)
	if tamper != nil {
		if a, k := tamper(claims); a != "" {
			alg, key = a, k
		}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		f.t.Fatal(err)
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return f.answer(http.StatusOK, map[string]string{"access_token": "unused", "token_type": "Bearer",
		"id_token": raw}), nil
}

// authorize is the person signing in at the provider as email (subject its ID for them), from the authorization URL
// Harbinger sent the browser to: it answers the state and code the provider sends back.
func (f *fakeIDP) authorize(authorizationURL, email, subject string) (state, code string) {
	f.t.Helper()
	u, err := url.Parse(authorizationURL)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != f.issuer+"/authorize" {
		f.t.Fatalf("authorization URL %q isn't the provider's", authorizationURL)
	}
	q := u.Query()
	if q.Get("client_id") != f.clientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") !=
		"S256" || !strings.Contains(q.Get("scope"), "openid") || q.Get("nonce") == "" || q.Get("state") == "" {
		f.t.Fatalf("authorization URL %q: missing or wrong parameters", authorizationURL)
	}
	code = "code-" + uuid.NewV7().String()
	f.mu.Lock()
	f.grants[code] = grant{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"),
		redirect: q.Get("redirect_uri"), email: email, subject: subject}
	f.mu.Unlock()
	return q.Get("state"), code
}

// lockedBuffer is a log written from many requests at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// seedAt seeds accounts by name into their workspaces, as seedPeople does, each with an address at domain.
func (a *platformAPI) seedAt(t *testing.T, domain string, accounts map[string][]seed.Membership) map[string]person {
	t.Helper()
	var list []seed.Account
	for name, memberships := range accounts {
		list = append(list, seed.Account{ID: typeid.UserID(uuid.NewV7()), Name: name, Password: "a-test-password-of-length",
			Email: strings.ToLower(name) + "-" + uuid.NewV7().String()[24:] + "@" + domain, Memberships: memberships})
	}
	if err := a.p.identity.Seed(t.Context(), seed.Reset, list); err != nil {
		t.Fatal(err)
	}
	if err := a.p.tenants.Seed(t.Context(), seed.Reset, list); err != nil {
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

// A workspace's owner connects its identity provider, tests it and requires it: its members then reach it only from a
// session signed in through it, their tokens only while they have one, and an owner locked out spends a recovery code.
// Another workspace sees none of it, and the client secret is never answered or logged.
func TestSingleSignOn(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	logs := &lockedBuffer{}
	edge := a.p.edge()
	edge.Credentials, edge.Limits = withApps{identity: a.p.identityClient, apps: a.p.appsClient,
		tenants: a.p.tenantsClient}, nil
	a.h = server.New(slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		config.Config{Env: config.EnvTest}, edge, a.p.hosts()...)

	idp := newFakeIDP(t)
	const redirect = "https://app.test/sso/callback"
	records := published{}
	a.p.tenants.WithResolver(records).WithFetcher(idp).WithRedirectURI(redirect)
	a.p.identity.WithRedirectURI(redirect)

	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedAt(t, domain, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
	})
	maps.Copy(ps, a.seedPeople(t, map[string][]seed.Membership{
		"Bob": {{Workspace: globex, Role: auth.RoleOwner}},
	}))
	alice, mia, bob := ps["Alice"], ps["Mia"], ps["Bob"]
	acmeSSO, globexSSO := "/workspaces/"+acme.ID.String()+"/sso-connection", "/workspaces/"+globex.ID.String()+
		"/sso-connection"

	// Every answer is checked for the secret.
	do := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		rec := a.from(newClient(), token, method, path, body)
		if strings.Contains(rec.Body.String(), idp.secret) {
			t.Fatalf("%s %s answered the client secret", method, path)
		}
		return rec
	}
	settings := `{"issuer":"` + idp.issuer + `","client_id":"` + idp.clientID + `","client_secret":"` + idp.secret + `"}`

	// No verified domain: refused.
	if rec := do(alice.Token, http.MethodPut, acmeSSO, settings); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("saving without a verified domain: %d %s, want 422", rec.Code, rec.Body)
	}
	rec := do(alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/domains", `{"domain":"`+domain+`"}`)
	var d tenants.Domain
	if rec.Code != http.StatusCreated {
		t.Fatalf("adding %s: %d %s", domain, rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &d)
	records[d.Record.Name] = append(records[d.Record.Name], d.Record.Value)
	if rec := do(alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/domains/"+d.ID.String()+"/verifications",
		""); rec.Code != http.StatusOK {
		t.Fatalf("verifying %s: %d %s", domain, rec.Code, rec.Body)
	}

	// The secret is required the first time, then kept as it is.
	if rec := do(alice.Token, http.MethodPut, acmeSSO, `{"issuer":"`+idp.issuer+`","client_id":"`+idp.clientID+
		`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("saving without a secret: %d %s, want 422", rec.Code, rec.Body)
	}
	rec = do(alice.Token, http.MethodPut, acmeSSO, settings)
	var conn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("saving: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	if conn.Issuer != idp.issuer || (conn.ClientID == nil || *conn.ClientID != idp.clientID) || conn.RedirectURI != redirect ||
		conn.TestedAt != nil || conn.Required {
		t.Fatalf("saved: %+v", conn)
	}

	// Another workspace's owner finds nothing, and their own workspace has none; a member may not change it.
	for _, tc := range []struct {
		who, token, method, path, body string
		want                           int
	}{
		{"Bob reading Acme's", bob.Token, http.MethodGet, acmeSSO, "", http.StatusNotFound},
		{"Bob saving Acme's", bob.Token, http.MethodPut, acmeSSO, settings, http.StatusNotFound},
		{"Bob removing Acme's", bob.Token, http.MethodDelete, acmeSSO, "", http.StatusNotFound},
		{"Bob reading Globex's", bob.Token, http.MethodGet, globexSSO, "", http.StatusNotFound},
		{"Mia saving Acme's", mia.Token, http.MethodPut, acmeSSO, settings, http.StatusForbidden},
		{"no one", "", http.MethodGet, acmeSSO, "", http.StatusUnauthorized},
	} {
		if rec := do(tc.token, tc.method, tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.who, rec.Code, tc.want)
		}
	}

	// offered is whether the sign-in page offers single sign-on as email is typed: the domain's answer alone.
	offered := func(email string) bool {
		t.Helper()
		rec := do("", http.MethodPost, "/sso-discoveries", `{"email":"`+email+`"}`)
		var d struct {
			SingleSignOn bool `json:"single_sign_on"`
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("asking about %s: %d %s", email, rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &d)
		if strings.Contains(rec.Body.String(), acme.ID.String()) || strings.Contains(rec.Body.String(), acme.Slug) {
			t.Fatalf("asking about %s named the workspace: %s", email, rec.Body)
		}
		return d.SingleSignOn
	}

	// Untested, it isn't offered to members, and can't be required.
	if rec := do("", http.MethodPost, "/sso-sign-ins", `{"email":"`+mia.Email+`"}`); rec.Code !=
		http.StatusNotFound {
		t.Fatalf("signing in through an untested connection: %d %s, want 404", rec.Code, rec.Body)
	}
	if offered(mia.Email) {
		t.Error("an untested connection was offered as Mia's address was typed")
	}
	if rec := do(alice.Token, http.MethodPatch, acmeSSO, `{"required":true}`); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Fatalf("requiring it untested: %d %s, want 422", rec.Code, rec.Body)
	}

	// signIn starts a sign-in with body, as token, signs in at the provider as email, and finishes it.
	type started struct {
		AuthorizationURL string `json:"authorization_url"`
		Binding          string `json:"binding"`
	}
	start := func(token, body string) started {
		t.Helper()
		rec := do(token, http.MethodPost, "/sso-sign-ins", body)
		var s started
		if rec.Code != http.StatusCreated {
			t.Fatalf("starting a sign-in with %s: %d %s", body, rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &s)
		return s
	}
	finish := func(token string, s started, email, subject string) *httptest.ResponseRecorder {
		t.Helper()
		state, code := idp.authorize(s.AuthorizationURL, email, subject)
		return do(token, http.MethodPost, "/sso-callbacks",
			`{"state":"`+state+`","code":"`+code+`","binding":"`+s.Binding+`"}`)
	}
	type callback struct {
		Test          bool    `json:"test"`
		WorkspaceID   string  `json:"workspace_id"`
		WorkspaceSlug string  `json:"workspace_slug"`
		Token         *string `json:"token"`
	}

	// Bob can't test Acme's; Alice tests it, which starts no session.
	if rec := do(bob.Token, http.MethodPost, "/sso-sign-ins", `{"test_workspace_id":"`+acme.ID.String()+`"}`); rec.Code !=
		http.StatusNotFound {
		t.Fatalf("Bob testing Acme's: %d, want 404", rec.Code)
	}
	test := start(alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
	if rec := finish(bob.Token, test, alice.Email, "alice-sub"); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("finishing Alice's test in Bob's session: %d, want 422", rec.Code)
	}
	test = start(alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
	rec = finish(alice.Token, test, alice.Email, "alice-sub")
	var cb callback
	if rec.Code != http.StatusCreated {
		t.Fatalf("Alice's test: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if !cb.Test || cb.Token != nil || cb.WorkspaceID != acme.ID.String() || cb.WorkspaceSlug != acme.Slug {
		t.Fatalf("Alice's test: %+v", cb)
	}
	decodeJSON(t, do(alice.Token, http.MethodGet, acmeSSO, ""), &conn)
	if conn.TestedAt == nil || conn.TestedBy == nil || *conn.TestedBy != alice.ID {
		t.Fatalf("tested: %+v", conn)
	}
	if len(conn.MembersNotSignedIn) != 1 || conn.MembersNotSignedIn[0] != mia.ID {
		t.Errorf("members not signed in through it: %v, want Mia's alone", conn.MembersNotSignedIn)
	}

	// Tested, it's offered as an address at the domain is typed, an account's or not, under it too; nowhere else.
	for email, want := range map[string]bool{
		mia.Email: true, "nobody-yet@" + domain: true, "ada@mail." + strings.ToUpper(domain): true,
		bob.Email: false, "mia@elsewhere.example": false, "not-an-address": false,
	} {
		if got := offered(email); got != want {
			t.Errorf("offered as %s is typed: %v, want %v", email, got, want)
		}
	}

	// The ID token's checks: each refused, saying which step.
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		email  string
		tamper func(map[string]any) (jose.SignatureAlgorithm, any)
		want   string
	}{
		{"another nonce", mia.Email, func(c map[string]any) (jose.SignatureAlgorithm, any) {
			c["nonce"] = "not-this-sign-ins"
			return "", nil
		}, "(id_token)"},
		{"another audience", mia.Email, func(c map[string]any) (jose.SignatureAlgorithm, any) {
			c["aud"] = "someone-else"
			return "", nil
		}, "(id_token)"},
		{"another issuer", mia.Email, func(c map[string]any) (jose.SignatureAlgorithm, any) {
			c["iss"] = "https://elsewhere.example"
			return "", nil
		}, "(id_token)"},
		{"expired", mia.Email, func(c map[string]any) (jose.SignatureAlgorithm, any) {
			c["exp"] = time.Now().Add(-time.Hour).Unix()
			return "", nil
		}, "(id_token)"},
		{"signed with the client secret", mia.Email, func(map[string]any) (jose.SignatureAlgorithm, any) {
			return jose.HS256, []byte(idp.secret)
		}, "(id_token)"},
		{"signed by another key", mia.Email, func(map[string]any) (jose.SignatureAlgorithm, any) {
			return jose.ES256, other
		}, "(id_token)"},
		{"the address unverified", mia.Email, func(c map[string]any) (jose.SignatureAlgorithm, any) {
			c["email_verified"] = false
			return "", nil
		}, "(email)"},
		{"an address at another domain", "mia@elsewhere.example", nil, "(domain)"},
		{"an address with no account", "nobody-" + uuid.NewV7().String()[24:] + "@" + domain, nil, "(account)"},
	} {
		idp.mu.Lock()
		idp.tamper = tc.tamper
		idp.mu.Unlock()
		rec := finish("", start("", `{"email":"`+mia.Email+`"}`), tc.email, "mia-sub")
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s, want 422 %s", tc.name, rec.Code, rec.Body, tc.want)
		}
	}

	// A sign-in completes once, only with its binding.
	s := start("", `{"email":"`+mia.Email+`"}`)
	state, code := idp.authorize(s.AuthorizationURL, mia.Email, "mia-sub")
	if rec := do("", http.MethodPost, "/sso-callbacks", `{"state":"`+state+`","code":"`+code+
		`","binding":"another-browsers"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("another browser's callback: %d, want 422", rec.Code)
	}
	if rec := do("", http.MethodPost, "/sso-callbacks", `{"state":"`+state+`","code":"`+code+`","binding":"`+
		s.Binding+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a used state: %d, want 422", rec.Code)
	}

	// Mia signs in through it, by her address, and again by the workspace's slug.
	rec = finish("", start("", `{"email":"`+strings.ToUpper(mia.Email)+`"}`), mia.Email, "mia-sub")
	if rec.Code != http.StatusCreated {
		t.Fatalf("Mia signing in: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if cb.Test || cb.Token == nil || cb.WorkspaceSlug != acme.Slug {
		t.Fatalf("Mia's sign-in: %+v", cb)
	}
	miaSSO := *cb.Token
	rec = finish("", start("", `{"workspace_slug":"`+acme.Slug+`"}`), mia.Email, "mia-sub")
	if rec.Code != http.StatusCreated {
		t.Fatalf("Mia signing in by the slug: %d %s", rec.Code, rec.Body)
	}
	if rec := do("", http.MethodPost, "/sso-sign-ins", `{"workspace_slug":"`+globex.Slug+`"}`); rec.Code !=
		http.StatusNotFound {
		t.Errorf("signing in to Globex, which has none: %d, want 404", rec.Code)
	}
	// Linked, she's who the provider's identity is, whatever address it gives later; another account's identity
	// can't be hers.
	if rec := finish("", start("", `{"email":"`+mia.Email+`"}`), alice.Email, "mia-sub"); rec.Code != http.StatusCreated {
		t.Errorf("Mia, her linked identity giving another address: %d %s", rec.Code, rec.Body)
	}

	// Mia's token for her account, made from her password session.
	rec = do(mia.Token, http.MethodPost, "/personal-access-tokens",
		`{"name":"Script","scopes":["workspaces:read"],"expires_at":null}`)
	var pat struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &pat) != nil {
		t.Fatalf("making Mia's token: %d %s", rec.Code, rec.Body)
	}
	rec = do(alice.Token, http.MethodPost, "/personal-access-tokens",
		`{"name":"Script","scopes":["workspaces:read"],"expires_at":null}`)
	var alicePAT struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &alicePAT) != nil {
		t.Fatalf("making Alice's token: %d %s", rec.Code, rec.Body)
	}

	// Required, by Alice: her recovery codes, shown once.
	rec = do(alice.Token, http.MethodPatch, acmeSSO, `{"required":true}`)
	var required struct {
		Required      bool     `json:"required"`
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("requiring it: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &required)
	if !required.Required || len(required.RecoveryCodes) != 10 {
		t.Fatalf("required: %+v", required)
	}

	acmePath := "/workspaces/" + acme.ID.String()
	for _, tc := range []struct {
		who, token, path string
		want             int
	}{
		{"Mia, by password", mia.Token, acmePath, http.StatusForbidden},
		{"Alice, by password", alice.Token, acmePath, http.StatusForbidden},
		{"Mia, through single sign-on", miaSSO, acmePath, http.StatusOK},
		{"Mia's token, with her single sign-on session", pat.Token, acmePath, http.StatusOK},
		{"Alice's token, with no single sign-on session", alicePAT.Token, acmePath, http.StatusForbidden},
		{"Bob, in Globex", bob.Token, "/workspaces/" + globex.ID.String(), http.StatusOK},
		{"Bob, in Acme", bob.Token, acmePath, http.StatusNotFound},
		{"Mia's single sign-on session, in Globex", miaSSO, "/workspaces/" + globex.ID.String(),
			http.StatusNotFound},
	} {
		if rec := do(tc.token, http.MethodGet, tc.path, ""); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.who, rec.Code, rec.Body, tc.want)
		}
	}
	// The workspace list still shows it, saying it's required.
	var list []tenants.Workspace
	decodeJSON(t, do(mia.Token, http.MethodGet, "/workspaces", ""), &list)
	if len(list) != 1 || list[0].ID != acme.ID || !list[0].SSORequired {
		t.Errorf("Mia's workspaces: %+v", list)
	}

	// Alice, locked out by password, spends a recovery code for an hour's session; the code is good once, and only
	// hers, and only in Acme.
	spend := func(token, workspace, code string) *httptest.ResponseRecorder {
		t.Helper()
		return do(token, http.MethodPost, "/sso-recovery-sessions",
			`{"workspace_id":"`+workspace+`","code":"`+code+`"}`)
	}
	if rec := spend(miaSSO, acme.ID.String(), required.RecoveryCodes[0]); rec.Code != http.StatusForbidden {
		t.Errorf("recovering from a single sign-on session: %d, want 403", rec.Code)
	}
	if rec := spend(bob.Token, acme.ID.String(), required.RecoveryCodes[0]); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("Bob spending Alice's code: %d, want 422", rec.Code)
	}
	if rec := spend(alice.Token, globex.ID.String(), required.RecoveryCodes[0]); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("Alice spending her code in Globex: %d, want 422", rec.Code)
	}
	rec = spend(alice.Token, acme.ID.String(), strings.ToUpper(required.RecoveryCodes[0]))
	var recovered struct {
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &recovered) != nil {
		t.Fatalf("Alice recovering: %d %s", rec.Code, rec.Body)
	}
	if rec := spend(alice.Token, acme.ID.String(), required.RecoveryCodes[0]); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a used code: %d, want 422", rec.Code)
	}
	if rec := do(recovered.Token, http.MethodGet, acmePath, ""); rec.Code != http.StatusOK {
		t.Errorf("Alice's recovery session: %d, want 200", rec.Code)
	}
	if len(a.inbox.to(alice.Email)) == 0 {
		t.Error("the owners weren't told a recovery code was used")
	}
	decodeJSON(t, do(recovered.Token, http.MethodGet, acmeSSO, ""), &conn)
	if conn.RecoveryCodesLeft != 9 || len(conn.MembersNotSignedIn) != 0 {
		t.Errorf("after recovering: %d codes left, %v not signed in", conn.RecoveryCodesLeft, conn.MembersNotSignedIn)
	}

	// Ten new codes replace hers.
	rec = do(recovered.Token, http.MethodPost, acmeSSO+"/recovery-codes", "")
	var codes struct {
		Codes []string `json:"codes"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &codes) != nil || len(codes.Codes) != 10 {
		t.Fatalf("making new recovery codes: %d %s", rec.Code, rec.Body)
	}
	if rec := spend(alice.Token, acme.ID.String(), required.RecoveryCodes[1]); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("a replaced code: %d, want 422", rec.Code)
	}

	// New settings on a required connection wait for a test; the secret's kept.
	rec = do(recovered.Token, http.MethodPut, acmeSSO, `{"issuer":"`+idp.issuer+`","client_id":"another-client"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("saving again: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	if conn.Pending == nil || conn.Pending.ClientID == nil || *conn.Pending.ClientID != "another-client" || (conn.ClientID == nil || *conn.ClientID != idp.clientID) ||
		conn.TestedAt == nil || !conn.Required {
		t.Errorf("saved on a required connection: %+v", conn)
	}
	// Mia still signs in, by the settings tested.
	if rec := finish("", start("", `{"email":"`+mia.Email+`"}`), mia.Email, "mia-sub"); rec.Code != http.StatusCreated {
		t.Errorf("Mia, with settings pending: %d %s", rec.Code, rec.Body)
	}

	// The log says what happened, in Acme's and in Mia's; Globex's holds none of it.
	acmeLog := strings.Join(actions(a.securityEvents(recovered.Token, acmePath+"/security-events")), " ")
	for _, want := range []string{securitylog.SSOConnectionSaved, securitylog.SSOConnectionTested,
		securitylog.SSORequired, securitylog.SSORecoveryCodesGenerated, securitylog.SSORecoveryCodeUsed} {
		if !strings.Contains(acmeLog, want) {
			t.Errorf("Acme's log %q lacks %s", acmeLog, want)
		}
	}
	if got := actions(a.securityEvents(bob.Token, "/workspaces/"+globex.ID.String()+"/security-events")); len(got) !=
		0 {
		t.Errorf("Globex's log: %v, want nothing", got)
	}
	miaLog := strings.Join(actions(a.securityEvents(miaSSO, "/users/me/security-events")), " ")
	if !strings.Contains(miaLog, securitylog.SSOSignedIn) || !strings.Contains(miaLog, securitylog.SSORefused) {
		t.Errorf("Mia's log %q lacks her sign-ins and refusals", miaLog)
	}

	// Removed, members sign in as before.
	if rec := do(recovered.Token, http.MethodDelete, acmeSSO, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing it: %d %s", rec.Code, rec.Body)
	}
	if rec := do(mia.Token, http.MethodGet, acmePath, ""); rec.Code != http.StatusOK {
		t.Errorf("Mia, by password, once it's removed: %d", rec.Code)
	}

	if strings.Contains(logs.String(), idp.secret) {
		t.Error("the client secret was logged")
	}
	for _, m := range a.inbox.to(alice.Email) {
		if strings.Contains(m.Text+m.HTML, idp.secret) {
			t.Error("the client secret was emailed")
		}
	}
}
