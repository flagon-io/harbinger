package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-jose/go-jose/v4"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
	"github.com/flagon-io/harbinger/services/tenants/samltest"
)

// lastTest reads the workspace's connection's last test, as token: nil when there's none.
func lastTest(t *testing.T, a *platformAPI, token, path string) *tenants.SSOTestResult {
	t.Helper()
	rec := a.from(newClient(), token, http.MethodGet, path, "")
	var conn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("reading %s: %d %s", path, rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	return conn.LastTest
}

// checkStatuses is a test's checks, as check:status, in order.
func checkStatuses(r *tenants.SSOTestResult) string {
	var out []string
	for _, c := range r.Checks {
		out = append(out, c.Check+":"+c.Status)
	}
	return strings.Join(out, " ")
}

// failedAt asserts the test failed at check, every check before it passed and every one after it skipped, with a
// reason and something to fix, and answers the failed check.
func failedAt(t *testing.T, name string, r *tenants.SSOTestResult, check string, unchecked ...string) tenants.SSOCheck {
	t.Helper()
	if r == nil {
		t.Fatalf("%s: no test kept", name)
	}
	if r.Passed {
		t.Fatalf("%s: passed, want failed at %s", name, check)
	}
	var failed tenants.SSOCheck
	seen := false
	for _, c := range r.Checks {
		want := "passed"
		switch {
		case c.Check == check:
			want, seen, failed = "failed", true, c
		case seen, slices.Contains(unchecked, c.Check):
			want = "skipped"
		}
		if c.Status != want || c.Title == "" || c.Message == "" {
			t.Errorf("%s: %s %q %q, want %s: %s", name, c.Check, c.Status, c.Message, want, checkStatuses(r))
		}
	}
	if !seen || failed.Fix == "" {
		t.Errorf("%s: %s, want %s failed with something to fix", name, checkStatuses(r), check)
	}
	return failed
}

// An owner's test of an OpenID Connect connection says, check by check, which passed, which failed and what to fix,
// for each way it can fail: kept on the connection for its owners and admins, another workspace seeing none of it, and
// never a secret or anything the provider sent. Passing records it tested; changing the settings clears it.
func TestSingleSignOnTestDiagnosis(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	idp := newFakeIDP(t)
	const redirect = "https://app.test/sso/callback"
	records := published{}
	a.p.tenants.WithResolver(records).WithFetcher(idp).WithRedirectURI(redirect)
	a.p.identity.WithRedirectURI(redirect)

	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedAt(t, domain, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Ann":   {{Workspace: acme, Role: auth.RoleAdmin}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, ann, mia, bob := ps["Alice"], ps["Ann"], ps["Mia"], ps["Bob"]
	acmeSSO := "/workspaces/" + acme.ID.String() + "/sso-connection"
	verifyDomain(t, a, records, alice.Token, acme, domain)
	save := func(body string) {
		t.Helper()
		if rec := a.from(newClient(), alice.Token, http.MethodPut, acmeSSO, body); rec.Code != http.StatusOK {
			t.Fatalf("saving %s: %d %s", body, rec.Code, rec.Body)
		}
	}
	settings := func(issuer, secret string) string {
		return `{"issuer":"` + issuer + `","client_id":"` + idp.clientID + `","client_secret":"` + secret + `"}`
	}
	save(settings(idp.issuer, idp.secret))
	if got := lastTest(t, a, alice.Token, acmeSSO); got != nil {
		t.Fatalf("a connection never tested: %+v, want no test", got)
	}

	// test runs Alice's test: started, signed in at the provider as email, and finished. It answers the callback.
	type started struct {
		AuthorizationURL string `json:"authorization_url"`
		Binding          string `json:"binding"`
	}
	test := func(email string, tamper func(map[string]any) (jose.SignatureAlgorithm, any)) int {
		t.Helper()
		rec := a.from(newClient(), alice.Token, http.MethodPost, "/sso-sign-ins",
			`{"test_workspace_id":"`+acme.ID.String()+`"}`)
		if rec.Code != http.StatusCreated {
			return rec.Code
		}
		var s started
		decodeJSON(t, rec, &s)
		idp.mu.Lock()
		idp.tamper = tamper
		idp.mu.Unlock()
		state, code := idp.authorize(s.AuthorizationURL, email, "alice-sub")
		rec = a.from(newClient(), alice.Token, http.MethodPost, "/sso-callbacks",
			`{"state":"`+state+`","code":"`+code+`","binding":"`+s.Binding+`"}`)
		if strings.Contains(rec.Body.String(), idp.secret) {
			t.Fatal("a test answered the client secret")
		}
		return rec.Code
	}
	claim := func(change func(c map[string]any)) func(map[string]any) (jose.SignatureAlgorithm, any) {
		return func(c map[string]any) (jose.SignatureAlgorithm, any) {
			change(c)
			return "", nil
		}
	}
	other := newFakeIDP(t)

	for _, tc := range []struct {
		name, check, fix string
		email            string
		unchecked        []string
		before           func()
		tamper           func(map[string]any) (jose.SignatureAlgorithm, any)
	}{
		{name: "the issuer mistyped", check: "discovery", before: func() { save(settings(idp.issuer+"/x", idp.secret)) }},
		{name: "the secret wrong", check: "exchange", fix: redirect, email: alice.Email,
			before: func() { save(settings(idp.issuer, "not-the-secret")) }},
		{name: "signed by another key", check: "signature", email: alice.Email,
			before: func() { save(settings(idp.issuer, idp.secret)) },
			tamper: func(map[string]any) (jose.SignatureAlgorithm, any) { return jose.ES256, other.key }},
		{name: "another issuer", check: "issuer", email: alice.Email,
			tamper: claim(func(c map[string]any) { c["iss"] = "https://elsewhere.example" })},
		{name: "another audience", check: "audience", email: alice.Email,
			tamper: claim(func(c map[string]any) { c["aud"] = "someone-else" })},
		{name: "clocks apart", check: "clock", email: alice.Email,
			tamper: claim(func(c map[string]any) { c["iat"] = time.Now().Add(-time.Hour).Unix() })},
		{name: "expired", check: "clock", email: alice.Email,
			tamper: claim(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() })},
		{name: "no address", check: "email", email: alice.Email,
			tamper: claim(func(c map[string]any) { delete(c, "email") })},
		{name: "the address unverified", check: "email", email: alice.Email,
			tamper: claim(func(c map[string]any) { c["email_verified"] = false })},
		{name: "an address at a domain not verified", check: "domain", email: "alice@elsewhere.example"},
		{name: "another account's address", check: "account", email: mia.Email},
	} {
		if tc.before != nil {
			tc.before()
		}
		if code := test(tc.email, tc.tamper); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", tc.name, code)
			continue
		}
		r := lastTest(t, a, alice.Token, acmeSSO)
		failed := failedAt(t, tc.name, r, tc.check)
		if tc.fix != "" && !strings.Contains(failed.Fix, tc.fix) {
			t.Errorf("%s: fix %q, want it to say %s", tc.name, failed.Fix, tc.fix)
		}
		if r.By != alice.ID || r.At.IsZero() || time.Since(r.At) > time.Minute {
			t.Errorf("%s: kept as by %s at %s, want Alice's, just now", tc.name, r.By, r.At)
		}
		// Nothing the provider sent, and no secret: not the address it signed in, nor the subject, nor the secret.
		body := a.from(newClient(), alice.Token, http.MethodGet, acmeSSO, "").Body.String()
		for _, leak := range []string{"not-the-secret", idp.secret, "alice-sub", "elsewhere.example", mia.Email} {
			if strings.Contains(body, leak) {
				t.Errorf("%s: the connection answers %q", tc.name, leak)
			}
		}
	}
	// Untested still: none of those records it tested.
	rec := a.from(newClient(), alice.Token, http.MethodGet, acmeSSO, "")
	var conn tenants.SSOConnection
	decodeJSON(t, rec, &conn)
	if conn.TestedAt != nil {
		t.Fatalf("a failed test recorded it tested: %+v", conn)
	}

	// Passing, every check passes and it's tested. Admins read it; a member and another workspace's owner don't.
	if code := test(alice.Email, nil); code != http.StatusCreated {
		t.Fatalf("a test that works: %d", code)
	}
	r := lastTest(t, a, ann.Token, acmeSSO)
	if r == nil || !r.Passed || r.Pending || len(r.Checks) != 11 {
		t.Fatalf("a test that works: %+v", r)
	}
	for _, c := range r.Checks {
		if c.Status != "passed" || c.Fix != "" {
			t.Errorf("a test that works: %s %s %q", c.Check, c.Status, c.Fix)
		}
	}
	for _, tc := range []struct {
		who, token, path string
		want             int
	}{
		{"Mia, a member", mia.Token, acmeSSO, http.StatusForbidden},
		{"Bob, in Acme", bob.Token, acmeSSO, http.StatusNotFound},
		{"Bob, in Globex", bob.Token, "/workspaces/" + globex.ID.String() + "/sso-connection", http.StatusNotFound},
	} {
		if rec := a.from(newClient(), tc.token, http.MethodGet, tc.path, ""); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.who, rec.Code, tc.want)
		}
	}

	// New settings clear it: it says nothing about settings it didn't test.
	save(`{"issuer":"` + idp.issuer + `","client_id":"another-client"}`)
	if got := lastTest(t, a, alice.Token, acmeSSO); got != nil {
		t.Errorf("after new settings: %+v, want no test", got)
	}
}

// An owner's test of a SAML connection says, check by check, which passed, which failed and what to fix: the
// certificate before the provider is reached, then the response's every check, the ACS URL and the entity ID to
// register said where they're wrong. Another workspace sees none of it, and nothing of the assertion is kept.
func TestSAMLTestDiagnosis(t *testing.T) {
	t.Parallel()
	a, idp, records := samlSetup(t)
	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedAt(t, domain, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, mia, bob := ps["Alice"], ps["Mia"], ps["Bob"]
	acmeSSO := "/workspaces/" + acme.ID.String() + "/sso-connection"
	sp := samlURL + "/" + acme.ID.String()
	verifyDomain(t, a, records, alice.Token, acme, domain)
	save := func(body string) {
		t.Helper()
		if rec := a.from(newClient(), alice.Token, http.MethodPut, acmeSSO, body); rec.Code != http.StatusOK {
			t.Fatalf("saving: %d %s", rec.Code, rec.Body)
		}
	}

	// An expired certificate fails before the provider is reached.
	_, expired := samltest.KeyPairFor(t, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	save(mustJSON(t, map[string]string{"protocol": "saml", "issuer": idp.EntityID, "sso_url": idp.SSOURL,
		"certificates": samltest.PEM(expired)}))
	if rec := a.from(newClient(), alice.Token, http.MethodPost, "/sso-sign-ins",
		`{"test_workspace_id":"`+acme.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "(certificate)") {
		t.Fatalf("testing with an expired certificate: %d %s, want 422 (certificate)", rec.Code, rec.Body)
	}
	failedAt(t, "an expired certificate", lastTest(t, a, alice.Token, acmeSSO), "certificate")

	save(samlSettings(t, idp))
	otherKey, otherCert := samltest.KeyPair(t)
	for _, tc := range []struct {
		name, check, fix string
		email            string
		unchecked        []string
		change           func(res *samltest.Response)
	}{
		{name: "signed by a certificate not entered", check: "signature",
			change: func(res *samltest.Response) { res.Key, res.Cert = otherKey, otherCert }},
		{name: "issued by another entity ID", check: "issuer",
			change: func(res *samltest.Response) { res.Issuer = "https://elsewhere.example" }},
		{name: "a refusal", check: "status",
			change: func(res *samltest.Response) { res.Status = samltest.StatusRequester }},
		{name: "addressed to another ACS URL", check: "destination", fix: sp, unchecked: []string{"issuer", "status"},
			change: func(res *samltest.Response) { res.Destination = samlURL + "/" + globex.ID.String() }},
		{name: "for another audience", check: "audience", fix: sp,
			change: func(res *samltest.Response) { res.Audiences = []string{"https://elsewhere.example/sp"} }},
		{name: "clocks apart", check: "clock",
			change: func(res *samltest.Response) { res.IssueInstant = time.Now().Add(-time.Hour) }},
		{name: "no address", check: "email", change: func(res *samltest.Response) { res.Email = "" }},
		{name: "an address at a domain not verified", check: "domain", email: "alice@elsewhere.example"},
		{name: "another account's address", check: "account", email: mia.Email},
	} {
		s, r := samlStart(t, a, idp, alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
		email := alice.Email
		if tc.email != "" {
			email = tc.email
		}
		res := idp.Answer(r, "alice-sub", email)
		if tc.change != nil {
			tc.change(res)
		}
		if rec := samlFinish(a, alice.Token, s, r, idp.Encode(res)); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", tc.name, rec.Code, rec.Body)
			continue
		}
		failed := failedAt(t, tc.name, lastTest(t, a, alice.Token, acmeSSO), tc.check, tc.unchecked...)
		if tc.fix != "" && !strings.Contains(failed.Fix, tc.fix) {
			t.Errorf("%s: fix %q, want it to say %s", tc.name, failed.Fix, tc.fix)
		}
		body := a.from(newClient(), alice.Token, http.MethodGet, acmeSSO, "").Body.String()
		for _, leak := range []string{"alice-sub", "elsewhere.example", mia.Email, res.AssertionID} {
			if strings.Contains(body, leak) {
				t.Errorf("%s: the connection answers %q", tc.name, leak)
			}
		}
	}

	s, r := samlStart(t, a, idp, alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
	if rec := samlFinish(a, alice.Token, s, r, idp.Encode(idp.Answer(r, "alice-sub", alice.Email))); rec.Code !=
		http.StatusCreated {
		t.Fatalf("a test that works: %d %s", rec.Code, rec.Body)
	}
	got := lastTest(t, a, alice.Token, acmeSSO)
	if got == nil || !got.Passed || len(got.Checks) != 13 {
		t.Fatalf("a test that works: %+v", got)
	}
	if rec := a.from(newClient(), bob.Token, http.MethodGet, acmeSSO, ""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob reading Acme's: %d, want 404", rec.Code)
	}
}
