package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// scimDo sends a SCIM request to the workspace's endpoint with the directory sync token, as a provider sends one.
func scimDo(a *platformAPI, token string, w seed.Workspace, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+w.ID.String()+"/scim/v2"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/scim+json")
	req.Header.Set("Accept", "application/scim+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

type scimResource struct {
	ID       string `json:"id"`
	UserName string `json:"userName"`
	Active   bool   `json:"active"`
	Emails   []struct {
		Value string `json:"value"`
	} `json:"emails"`
	Meta struct {
		Location string `json:"location"`
	} `json:"meta"`
}

type scimList struct {
	TotalResults int            `json:"totalResults"`
	Resources    []scimResource `json:"Resources"`
}

// scimUser is RFC 7643's minimal User, section 8.1, with the address at the workspace's domain.
func scimUser(userName, email string) string {
	return `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"` + userName + `",` +
		`"externalId":"` + uuid.NewV7().String() + `","name":{"givenName":"Nora","familyName":"Example"},` +
		`"emails":[{"value":"` + email + `","type":"work","primary":true}],"active":true}`
}

func isMember(t *testing.T, a *platformAPI, token string, w seed.Workspace, user typeid.UserID) bool {
	t.Helper()
	return slices.ContainsFunc(members(t, a, token, w), func(m tenants.Member) bool { return m.ID == user })
}

// A workspace's owners make a directory sync token, and its identity provider provisions and deprovisions its
// members by SCIM 2.0 with it (RFC 7644's requests): someone with an account becomes a member at once, someone
// without one when they first sign in through its single sign-on; deactivated or deleted, they're a member no more,
// unless they're its last owner. Another workspace's token works only there.
func TestDirectorySync(t *testing.T) {
	t.Parallel()
	a, idp, records := samlSetup(t)
	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedAt(t, domain, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Ada":   {{Workspace: acme, Role: auth.RoleAdmin}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
		"Paul":  {{Workspace: globex, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, ada, mia, paul, bob := ps["Alice"], ps["Ada"], ps["Mia"], ps["Paul"], ps["Bob"]
	verifyDomain(t, a, records, alice.Token, acme, domain)
	acmeTokens, globexTokens := "/workspaces/"+acme.ID.String()+"/scim-tokens", "/workspaces/"+globex.ID.String()+
		"/scim-tokens"

	// Only an owner makes a token; an admin sees them; another workspace's owner finds none.
	for _, tc := range []struct {
		who, token, method, path string
		want                     int
	}{
		{"Mia making one", mia.Token, http.MethodPost, acmeTokens, http.StatusForbidden},
		{"Ada making one", ada.Token, http.MethodPost, acmeTokens, http.StatusForbidden},
		{"Bob making one in Acme", bob.Token, http.MethodPost, acmeTokens, http.StatusNotFound},
		{"Bob listing Acme's", bob.Token, http.MethodGet, acmeTokens, http.StatusNotFound},
		{"Mia listing them", mia.Token, http.MethodGet, acmeTokens, http.StatusForbidden},
	} {
		if rec := a.from(newClient(), tc.token, tc.method, tc.path, `{"name":"Provider"}`); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.who, rec.Code, rec.Body, tc.want)
		}
	}
	type made struct {
		ID      string `json:"id"`
		Token   string `json:"token"`
		Hint    string `json:"hint"`
		BaseURL string `json:"base_url"`
	}
	rec := a.from(newClient(), alice.Token, http.MethodPost, acmeTokens, `{"name":"Provider"}`)
	var tok made
	if rec.Code != http.StatusCreated {
		t.Fatalf("Alice making a token: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &tok)
	if !strings.HasPrefix(tok.Token, "hbd_") || !strings.HasPrefix(tok.ID, "scimtoken_") ||
		tok.BaseURL != "https://api.test/workspaces/"+acme.ID.String()+"/scim/v2" ||
		!strings.HasSuffix(tok.Token, strings.TrimPrefix(tok.Hint, "hbd_…")) {
		t.Fatalf("made: %+v", tok)
	}
	rec = a.from(newClient(), ada.Token, http.MethodGet, acmeTokens, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), tok.Token) || !strings.Contains(rec.Body.String(),
		tok.ID) {
		t.Errorf("Ada listing them: %d %s", rec.Code, rec.Body)
	}
	rec = a.from(newClient(), bob.Token, http.MethodPost, globexTokens, `{"name":"Provider"}`)
	var globexTok made
	if rec.Code != http.StatusCreated {
		t.Fatalf("Bob making a token: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &globexTok)

	// The endpoint takes Acme's token alone.
	for _, tc := range []struct{ who, token string }{
		{"no token", ""},
		{"a made-up token", "hbd_made-up"},
		{"Globex's token", globexTok.Token},
		{"Alice's session", alice.Token},
	} {
		if rec := scimDo(a, tc.token, acme, http.MethodGet, "/Users", ""); rec.Code != http.StatusUnauthorized ||
			rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: %d %s, want 401", tc.who, rec.Code, rec.Body)
		}
	}
	if rec := scimDo(a, tok.Token, acme, http.MethodGet, "/ServiceProviderConfig", ""); rec.Code != http.StatusOK {
		t.Errorf("the service provider's configuration: %d %s", rec.Code, rec.Body)
	}

	// Paul, who has an account, is provisioned: a member at once.
	rec = scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(paul.Email, paul.Email))
	var paulRes scimResource
	if rec.Code != http.StatusCreated {
		t.Fatalf("provisioning Paul: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &paulRes)
	if !strings.HasPrefix(paulRes.ID, "scimuser_") || !paulRes.Active || paulRes.UserName != paul.Email ||
		!strings.HasSuffix(paulRes.Meta.Location, "/scim/v2/Users/"+paulRes.ID) {
		t.Fatalf("Paul: %+v", paulRes)
	}
	if !isMember(t, a, alice.Token, acme, paul.ID) || !isMember(t, a, bob.Token, globex, paul.ID) {
		t.Fatal("Paul isn't a member of Acme, and still of Globex")
	}
	// Again, by the same userName in another case: a conflict.
	if rec := scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(strings.ToUpper(paul.Email),
		paul.Email)); rec.Code != http.StatusConflict {
		t.Errorf("Paul again: %d %s, want 409", rec.Code, rec.Body)
	}
	// An address that isn't at the workspace's verified domain.
	if rec := scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser("x@elsewhere.example",
		"x@elsewhere.example")); rec.Code != http.StatusBadRequest {
		t.Errorf("an address elsewhere: %d %s, want 400", rec.Code, rec.Body)
	}

	// Filtered by userName, as providers look someone up before creating them.
	rec = scimDo(a, tok.Token, acme, http.MethodGet, "/Users?filter="+url.QueryEscape(`userName eq "`+paul.Email+`"`), "")
	var list scimList
	if rec.Code != http.StatusOK {
		t.Fatalf("filtering: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &list)
	if list.TotalResults != 1 || len(list.Resources) != 1 || list.Resources[0].ID != paulRes.ID {
		t.Errorf("filtered: %+v", list)
	}
	// Globex's endpoint doesn't have him.
	if rec := scimDo(a, globexTok.Token, globex, http.MethodGet, "/Users/"+paulRes.ID, ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("Paul at Globex's endpoint: %d, want 404", rec.Code)
	}
	decodeJSON(t, scimDo(a, globexTok.Token, globex, http.MethodGet, "/Users", ""), &list)
	if list.TotalResults != 0 {
		t.Errorf("Globex's users: %+v", list)
	}

	// Deactivated by PATCH (RFC 7644 section 3.5.2, as one provider sends it, its op capitalized, its value a
	// boolean): no longer a member. Reactivated by PATCH with no path: a member again.
	rec = scimDo(a, tok.Token, acme, http.MethodPatch, "/Users/"+paulRes.ID,
		`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","path":"active","value":false}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("deactivating Paul: %d %s", rec.Code, rec.Body)
	}
	if isMember(t, a, alice.Token, acme, paul.ID) {
		t.Error("Paul, deactivated, is still a member")
	}
	rec = scimDo(a, tok.Token, acme, http.MethodPatch, "/Users/"+paulRes.ID,
		`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"replace","value":{"active":true,"name.givenName":"Paulo"}}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("reactivating Paul: %d %s", rec.Code, rec.Body)
	}
	if !isMember(t, a, alice.Token, acme, paul.ID) {
		t.Error("Paul, reactivated, isn't a member")
	}
	// Replaced by PUT, inactive: no longer a member.
	body := strings.Replace(scimUser(paul.Email, paul.Email), `"active":true`, `"active":false`, 1)
	if rec := scimDo(a, tok.Token, acme, http.MethodPut, "/Users/"+paulRes.ID, body); rec.Code != http.StatusOK {
		t.Fatalf("replacing Paul: %d %s", rec.Code, rec.Body)
	}
	if isMember(t, a, alice.Token, acme, paul.ID) {
		t.Error("Paul, replaced inactive, is still a member")
	}

	// Mia, a member already, is provisioned and deleted: no longer a member.
	rec = scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(mia.Email, mia.Email))
	var miaRes scimResource
	if rec.Code != http.StatusCreated {
		t.Fatalf("provisioning Mia: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &miaRes)
	if rec := scimDo(a, tok.Token, acme, http.MethodDelete, "/Users/"+miaRes.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting Mia: %d %s", rec.Code, rec.Body)
	}
	if isMember(t, a, alice.Token, acme, mia.ID) {
		t.Error("Mia, deleted, is still a member")
	}
	if rec := scimDo(a, tok.Token, acme, http.MethodGet, "/Users/"+miaRes.ID, ""); rec.Code != http.StatusNotFound {
		t.Errorf("Mia, deleted: %d, want 404", rec.Code)
	}

	// Alice, the last owner, can't be deprovisioned.
	rec = scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(alice.Email, alice.Email))
	var aliceRes scimResource
	if rec.Code != http.StatusCreated {
		t.Fatalf("provisioning Alice: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &aliceRes)
	if rec := scimDo(a, tok.Token, acme, http.MethodDelete, "/Users/"+aliceRes.ID, ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting the last owner: %d %s, want 409", rec.Code, rec.Body)
	}
	if !isMember(t, a, alice.Token, acme, alice.ID) {
		t.Fatal("Alice, the last owner, was removed")
	}

	// Nora has no account: provisioned, she's a member once she first signs in through single sign-on, which makes
	// her account.
	if rec := a.from(newClient(), alice.Token, http.MethodPut, "/workspaces/"+acme.ID.String()+"/sso-connection",
		samlSettings(t, idp)); rec.Code != http.StatusOK {
		t.Fatalf("saving the connection: %d %s", rec.Code, rec.Body)
	}
	s, r := samlStart(t, a, idp, alice.Token, `{"test_workspace_id":"`+acme.ID.String()+`"}`)
	if rec := samlFinish(a, alice.Token, s, r, idp.Encode(idp.Answer(r, "alice-sub", alice.Email))); rec.Code !=
		http.StatusCreated {
		t.Fatalf("testing the connection: %d %s", rec.Code, rec.Body)
	}
	nora := "nora-" + uuid.NewV7().String()[24:] + "@" + domain
	s, r = samlStart(t, a, idp, "", `{"email":"`+nora+`"}`)
	if rec := samlFinish(a, "", s, r, idp.Encode(idp.Answer(r, "nora-sub", nora))); rec.Code !=
		http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "(account)") {
		t.Fatalf("Nora, not provisioned: %d %s, want 422 (account)", rec.Code, rec.Body)
	}
	if rec := scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(nora, nora)); rec.Code !=
		http.StatusCreated {
		t.Fatalf("provisioning Nora: %d %s", rec.Code, rec.Body)
	}
	s, r = samlStart(t, a, idp, "", `{"email":"`+nora+`"}`)
	rec = samlFinish(a, "", s, r, idp.Encode(idp.Answer(r, "nora-sub", nora)))
	var cb ssoCallback
	if rec.Code != http.StatusCreated {
		t.Fatalf("Nora's first sign-in: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &cb)
	if cb.Token == nil || cb.User == nil || cb.User.Email != nora || cb.User.Name != "Nora Example" {
		t.Fatalf("Nora's first sign-in: %+v %+v", cb, cb.User)
	}
	noraID, err := typeid.Parse[typeid.UserID](cb.User.ID)
	if err != nil || !isMember(t, a, alice.Token, acme, noraID) {
		t.Fatalf("Nora isn't a member: %v", err)
	}
	if rec := a.from(newClient(), *cb.Token, http.MethodGet, "/workspaces/"+acme.ID.String(), ""); rec.Code !=
		http.StatusOK {
		t.Errorf("Nora's session in Acme: %d", rec.Code)
	}

	// Revoked, the token works no more; the log says what happened, and Globex's holds none of Acme's.
	if rec := a.from(newClient(), bob.Token, http.MethodDelete, acmeTokens+"/"+tok.ID, ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("Bob revoking Acme's token: %d, want 404", rec.Code)
	}
	if rec := a.from(newClient(), alice.Token, http.MethodDelete, acmeTokens+"/"+tok.ID, ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("revoking it: %d %s", rec.Code, rec.Body)
	}
	if rec := scimDo(a, tok.Token, acme, http.MethodGet, "/Users", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a revoked token: %d, want 401", rec.Code)
	}
	acmeLog := strings.Join(actions(a.securityEvents(alice.Token, "/workspaces/"+acme.ID.String()+"/security-events")),
		" ")
	for _, want := range []string{securitylog.SCIMTokenCreated, securitylog.SCIMTokenRevoked,
		securitylog.SCIMMemberAdded, securitylog.SCIMMemberRemoved} {
		if !strings.Contains(acmeLog, want) {
			t.Errorf("Acme's log %q lacks %s", acmeLog, want)
		}
	}
	globexLog := strings.Join(actions(a.securityEvents(bob.Token, "/workspaces/"+globex.ID.String()+"/security-events")),
		" ")
	if strings.Contains(globexLog, securitylog.SCIMMemberAdded) {
		t.Errorf("Globex's log %q holds Acme's", globexLog)
	}
}
