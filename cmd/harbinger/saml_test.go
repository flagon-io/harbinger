package main

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
	"github.com/flagon-io/harbinger/services/tenants/samltest"
)

const samlURL = "https://app.test/sso/saml"

// samlSetup is a platform whose tenants verify domains by records, its SAML service providers under samlURL, with a
// provider of its own.
func samlSetup(t *testing.T) (*platformAPI, *samltest.IDP, published) {
	t.Helper()
	a := newPlatformAPI(t)
	records := published{}
	a.p.tenants.WithResolver(records).WithSAMLURL(samlURL).WithPublicURL("https://api.test")
	idp := samltest.New(t, "https://idp-"+strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")+".example")
	return a, idp, records
}

// verifyDomain adds domain to the workspace, as its owner, and verifies it.
func verifyDomain(t *testing.T, a *platformAPI, records published, token string, w seed.Workspace, domain string) {
	t.Helper()
	rec := a.from(newClient(), token, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains",
		`{"domain":"`+domain+`"}`)
	var d tenants.Domain
	if rec.Code != http.StatusCreated {
		t.Fatalf("adding %s: %d %s", domain, rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &d)
	records[d.Record.Name] = append(records[d.Record.Name], d.Record.Value)
	if rec := a.from(newClient(), token, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains/"+d.ID.String()+
		"/verifications", ""); rec.Code != http.StatusOK {
		t.Fatalf("verifying %s: %d %s", domain, rec.Code, rec.Body)
	}
}

func samlSettings(t *testing.T, idp *samltest.IDP) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"protocol": "saml", "issuer": idp.EntityID, "sso_url": idp.SSOURL,
		"certificates": idp.CertificatePEM()})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type samlStarted struct {
	AuthorizationURL string `json:"authorization_url"`
	Binding          string `json:"binding"`
}

type ssoCallback struct {
	Test          bool    `json:"test"`
	WorkspaceID   string  `json:"workspace_id"`
	WorkspaceSlug string  `json:"workspace_slug"`
	Token         *string `json:"token"`
	User          *struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"user"`
}

// samlStart starts a sign-in with body, as token, and reads the AuthnRequest it sends the browser to the provider with.
func samlStart(t *testing.T, a *platformAPI, idp *samltest.IDP, token, body string) (samlStarted, samltest.Request) {
	t.Helper()
	rec := a.from(newClient(), token, http.MethodPost, "/sso-sign-ins", body)
	var s samlStarted
	if rec.Code != http.StatusCreated {
		t.Fatalf("starting a sign-in with %s: %d %s", body, rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &s)
	return s, idp.Read(s.AuthorizationURL)
}

// samlFinish posts the provider's response back, with the sign-in's binding, as token.
func samlFinish(a *platformAPI, token string, s samlStarted, r samltest.Request, response string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]string{"state": r.RelayState, "saml_response": response, "binding": s.Binding})
	return a.from(newClient(), token, http.MethodPost, "/sso-callbacks", string(b))
}

// A workspace's owner connects a SAML provider, tests it, and its members sign in through it; each assertion is taken
// once, only for the sign-in it answers, and only in its own workspace. Another workspace sees none of it.
func TestSAMLSingleSignOn(t *testing.T) {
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
	verifyDomain(t, a, records, alice.Token, acme, domain)

	// Settings that aren't a provider's: refused, saying which.
	for _, body := range []string{
		`{"protocol":"saml","issuer":"` + idp.EntityID + `","sso_url":"` + idp.SSOURL + `"}`,
		`{"protocol":"saml","issuer":"` + idp.EntityID + `","sso_url":"` + idp.SSOURL + `","certificates":"nope"}`,
		`{"protocol":"saml","issuer":"` + idp.EntityID + `","sso_url":"http://idp.example/sso","certificates":` +
			mustJSON(t, idp.CertificatePEM()) + `}`,
		`{"protocol":"saml","issuer":"has spaces","sso_url":"` + idp.SSOURL + `","certificates":` +
			mustJSON(t, idp.CertificatePEM()) + `}`,
	} {
		if rec := a.from(newClient(), alice.Token, http.MethodPut, acmeSSO, body); rec.Code !=
			http.StatusUnprocessableEntity {
			t.Errorf("saving %s: %d %s, want 422", body, rec.Code, rec.Body)
		}
	}
	rec := a.from(newClient(), alice.Token, http.MethodPut, acmeSSO, samlSettings(t, idp))
	var conn tenants.SSOConnection
	if rec.Code != http.StatusOK {
		t.Fatalf("saving: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &conn)
	sp := samlURL + "/" + acme.ID.String()
	if conn.Protocol != "saml" || conn.Issuer != idp.EntityID || conn.ClientID != nil || conn.SAML == nil ||
		conn.SAML.SSOURL != idp.SSOURL || conn.SPEntityID != sp || conn.ACSURL != sp || conn.TestedAt != nil ||
		!conn.SAML.ExpiresAt.Equal(idp.Cert.NotAfter.UTC()) {
		t.Fatalf("saved: %+v %+v", conn, conn.SAML)
	}
	for _, tc := range []struct {
		who, token, method, body string
		want                     int
	}{
		{"Bob reading Acme's", bob.Token, http.MethodGet, "", http.StatusNotFound},
		{"Bob saving Acme's", bob.Token, http.MethodPut, samlSettings(t, idp), http.StatusNotFound},
		{"Mia saving it", mia.Token, http.MethodPut, samlSettings(t, idp), http.StatusForbidden},
	} {
		if rec := a.from(newClient(), tc.token, tc.method, acmeSSO, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.who, rec.Code, tc.want)
		}
	}

	// Alice tests it.
	s, r := samlStart(t, a, idp, alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
	if r.ACS != sp || r.Issuer != sp {
		t.Fatalf("AuthnRequest %+v, want the workspace's ACS and entity ID", r)
	}
	rec = samlFinish(a, alice.Token, s, r, idp.Encode(idp.Answer(r, "alice-sub", alice.Email)))
	var cb ssoCallback
	if rec.Code != http.StatusCreated {
		t.Fatalf("Alice's test: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if !cb.Test || cb.Token != nil || cb.WorkspaceID != acme.ID.String() {
		t.Fatalf("Alice's test: %+v", cb)
	}

	// Mia signs in.
	s, r = samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
	answered := idp.Answer(r, "mia-sub", mia.Email)
	response := idp.Encode(answered)
	rec = samlFinish(a, "", s, r, response)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Mia signing in: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if cb.Test || cb.Token == nil || cb.User == nil || cb.User.ID != mia.ID.String() {
		t.Fatalf("Mia's sign-in: %+v", cb)
	}
	if rec := a.from(newClient(), *cb.Token, http.MethodGet, "/workspaces/"+acme.ID.String(), ""); rec.Code !=
		http.StatusOK {
		t.Errorf("Mia's session in Acme: %d", rec.Code)
	}

	// The same response again: the sign-in's used. Its assertion, answering a new sign-in's request: seen before.
	if rec := samlFinish(a, "", s, r, response); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("the response again: %d %s, want 422", rec.Code, rec.Body)
	}
	s, r = samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
	replay := idp.Answer(r, "mia-sub", mia.Email)
	replay.AssertionID = answered.AssertionID
	if rec := samlFinish(a, "", s, r, idp.Encode(replay)); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "(assertion)") {
		t.Errorf("an assertion replayed: %d %s, want 422 (assertion)", rec.Code, rec.Body)
	}
	// Another sign-in's response, and one for no sign-in: refused.
	s1, r1 := samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
	_, r2 := samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
	if rec := samlFinish(a, "", s1, r1, idp.Encode(idp.Answer(r2, "mia-sub", mia.Email))); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("another sign-in's response: %d, want 422", rec.Code)
	}
	// An OpenID Connect callback to a SAML sign-in.
	s, r = samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
	if rec := a.from(newClient(), "", http.MethodPost, "/sso-callbacks", `{"state":"`+r.RelayState+
		`","code":"a-code","binding":"`+s.Binding+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a code for a SAML sign-in: %d, want 422", rec.Code)
	}
	// Neither, or both.
	for _, body := range []string{`{"state":"x","binding":"y"}`, `{"state":"x","binding":"y","code":"c","saml_response":"r"}`} {
		if rec := a.from(newClient(), "", http.MethodPost, "/sso-callbacks", body); rec.Code !=
			http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", body, rec.Code)
		}
	}

	// An address at another domain, or with no account, signs no one in.
	for _, tc := range []struct{ email, want string }{
		{"mia@elsewhere.example", "(domain)"},
		{"nobody-" + uuid.NewV7().String()[24:] + "@" + domain, "(account)"},
	} {
		s, r := samlStart(t, a, idp, "", `{"email":"`+mia.Email+`"}`)
		if rec := samlFinish(a, "", s, r, idp.Encode(idp.Answer(r, "x-sub", tc.email))); rec.Code !=
			http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s, want 422 %s", tc.email, rec.Code, rec.Body, tc.want)
		}
	}

	// Back to OpenID Connect needs a client and its secret.
	if rec := a.from(newClient(), alice.Token, http.MethodPut, acmeSSO, `{"protocol":"oidc","issuer":"https://`+
		domain+`","client_id":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("switching to OpenID Connect without a secret: %d %s, want 422", rec.Code, rec.Body)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
