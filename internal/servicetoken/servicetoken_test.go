package servicetoken

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/tenancy"
)

func member() Assertion {
	return Assertion{
		Principal: auth.Principal{User: uuid.NewV7(), Kind: credential.Session, CredentialID: uuid.NewV7(),
			SignedInAt: time.Unix(time.Now().Unix()-60, 0), SignInMethod: "password"},
		Membership: auth.Membership{Workspace: uuid.NewV7(), Role: auth.RoleAdmin},
		ClientIP:   netip.MustParseAddr("2001:db8::7"),
	}
}

func pair(tb testing.TB) (*Signer, *Verifier) {
	tb.Helper()
	k := Ephemeral()
	return k.Signer, k.Verifier
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	s, v := pair(t)
	want := member()
	token, err := s.Sign("tenants", want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := v.Verify(token, "tenants")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("verified %+v, want %+v", got, want)
	}
	// What a member's teams grant, and the teams they reach, travel too.
	teamed := member()
	teamed.Membership.TeamGrants = map[string]string{"teams:manage": "all"}
	teamed.Membership.Teams = []uuid.UUID{uuid.NewV7(), uuid.NewV7()}
	token, err = s.Sign("tenants", teamed)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v.Verify(token, "tenants"); err != nil || !reflect.DeepEqual(got, teamed) {
		t.Errorf("a member's teams: verified %+v %v, want %+v", got, err, teamed)
	}
	if _, err := s.Sign("tenants", Assertion{}); err != nil {
		t.Errorf("proving no one, as a sign-in does: %v", err)
	}
	if _, err := s.Sign("", want); err == nil {
		t.Error("a token for no service: want an error")
	}
}

// Every field of auth.Principal crosses the wire: a field added there without a claim here fails this, rather than
// reaching a split service as its zero value. Each is set by reflection, so the test needs no change to catch one.
func TestEveryPrincipalFieldTravels(t *testing.T) {
	t.Parallel()
	s, v := pair(t)
	var p auth.Principal
	rv := reflect.ValueOf(&p).Elem()
	for i := range rv.NumField() {
		f := rv.Field(i)
		switch f.Interface().(type) {
		case uuid.UUID:
			f.Set(reflect.ValueOf(uuid.NewV7()))
		case credential.Kind:
			f.Set(reflect.ValueOf(credential.OAuthAccessToken))
		case auth.Resource:
			f.Set(reflect.ValueOf(auth.ResourceAPI))
		case auth.Via:
			f.Set(reflect.ValueOf(auth.ViaAssistant))
		case auth.Role:
			f.Set(reflect.ValueOf(auth.RoleAdmin))
		case string:
			f.SetString("value")
		case bool:
			f.SetBool(true)
		case []string:
			f.Set(reflect.ValueOf([]string{"workspaces:read"}))
		case []uuid.UUID:
			f.Set(reflect.ValueOf([]uuid.UUID{uuid.NewV7()}))
		case []auth.OperatorRole:
			f.Set(reflect.ValueOf([]auth.OperatorRole{auth.OperatorSupport, auth.OperatorBilling}))
		case time.Time:
			f.Set(reflect.ValueOf(time.Unix(1_800_000_000, 0)))
		case time.Duration:
			f.Set(reflect.ValueOf(90 * 24 * time.Hour))
		case auth.WorkflowActor:
			w := auth.WorkflowActor{ID: uuid.NewV7(), Owner: uuid.NewV7(), Run: uuid.NewV7()}
			w.Chain = []uuid.UUID{uuid.NewV7(), w.ID}
			if n := reflect.TypeFor[auth.WorkflowActor]().NumField(); n != 4 {
				t.Fatalf("auth.WorkflowActor has %d fields, which this test doesn't all set: carry each in claims, "+
					"and set it here", n)
			}
			f.Set(reflect.ValueOf(w))
		default:
			t.Fatalf("auth.Principal.%s is a %s, which this test doesn't set: carry it in claims, and set it here",
				rv.Type().Field(i).Name, f.Type())
		}
	}
	token, err := s.Sign("apps", Assertion{Principal: p})
	if err != nil {
		t.Fatal(err)
	}
	got, err := v.Verify(token, "apps")
	if err != nil {
		t.Fatal(err)
	}
	gv := reflect.ValueOf(got.Principal)
	for i := range rv.NumField() {
		if !reflect.DeepEqual(gv.Field(i).Interface(), rv.Field(i).Interface()) {
			t.Errorf("auth.Principal.%s arrived as %v, sent as %v", rv.Type().Field(i).Name, gv.Field(i),
				rv.Field(i))
		}
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()
	s, v := pair(t)

	if wrongAudience, _ := s.Sign("billing", member()); verifies(v, wrongAudience, "tenants") {
		t.Error("a token for another service")
	}

	expiredSigner, _ := NewSigner(s.key.Seed())
	expiredSigner.now = func() time.Time { return time.Now().Add(-TTL - leeway - time.Second) }
	if expired, _ := expiredSigner.Sign("tenants", member()); verifies(v, expired, "tenants") {
		t.Error("an expired token")
	}

	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	unknown, _ := NewSigner(otherKey.Seed())
	if token, _ := unknown.Sign("tenants", member()); verifies(v, token, "tenants") {
		t.Error("a token from an untrusted key")
	}
	impostor, _ := NewSigner(otherKey.Seed())
	impostor.kid = s.kid // claims to be the trusted key
	impostor.signer, _ = jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA,
		Key: jose.JSONWebKey{Key: otherKey, KeyID: s.kid}}, (&jose.SignerOptions{}).WithType("JWT"))
	if token, _ := impostor.Sign("tenants", member()); verifies(v, token, "tenants") {
		t.Error("a token from another key under a trusted kid")
	}

	// Tampered: the claims changed after signing, the signature kept.
	token, _ := s.Sign("tenants", member())
	parts := strings.Split(token, ".")
	other, _ := s.Sign("tenants", member())
	tampered := parts[0] + "." + strings.Split(other, ".")[1] + "." + parts[2]
	if verifies(v, tampered, "tenants") {
		t.Error("a token whose claims were changed")
	}
	if verifies(v, strings.Join(parts[:2], ".")+".", "tenants") {
		t.Error("a token without its signature")
	}
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"` + s.kid + `"}`))
	if verifies(v, none+"."+parts[1]+".", "tenants") {
		t.Error(`a token with "alg": "none"`)
	}

	// Signed with the trusted key, but living longer than any signer makes them, or from another issuer.
	for name, c := range map[string]jwt.Claims{
		"a long-lived token":     {Issuer: Issuer, Audience: jwt.Audience{"tenants"}, ID: "x", IssuedAt: jwt.NewNumericDate(time.Now()), Expiry: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		"another issuer's token": {Issuer: "someone", Audience: jwt.Audience{"tenants"}, ID: "x", IssuedAt: jwt.NewNumericDate(time.Now()), Expiry: jwt.NewNumericDate(time.Now().Add(TTL))},
		"a token without an ID":  {Issuer: Issuer, Audience: jwt.Audience{"tenants"}, IssuedAt: jwt.NewNumericDate(time.Now()), Expiry: jwt.NewNumericDate(time.Now().Add(TTL))},
		"a token for two":        {Issuer: Issuer, Audience: jwt.Audience{"tenants", "apps"}, ID: "x", IssuedAt: jwt.NewNumericDate(time.Now()), Expiry: jwt.NewNumericDate(time.Now().Add(TTL))},
	} {
		raw, err := jwt.Signed(s.signer).Claims(c).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if verifies(v, raw, "tenants") {
			t.Error(name)
		}
	}

	// Signed with the trusted key, asserting what no edge does.
	for name, a := range map[string]Assertion{
		"a membership proving no one": {Membership: auth.Membership{Workspace: uuid.NewV7(), Role: auth.RoleOwner}},
		"an unknown kind":             {Principal: auth.Principal{User: uuid.NewV7(), Kind: "skeleton_key", CredentialID: uuid.NewV7()}},
		"an unknown role": {Principal: member().Principal,
			Membership: auth.Membership{Workspace: uuid.NewV7(), Role: "superuser"}},
	} {
		c := toClaims(a)
		c.Issuer, c.Audience, c.ID = Issuer, jwt.Audience{"tenants"}, "x"
		c.IssuedAt, c.Expiry = jwt.NewNumericDate(time.Now()), jwt.NewNumericDate(time.Now().Add(TTL))
		raw, _ := jwt.Signed(s.signer).Claims(c).Serialize()
		if verifies(v, raw, "tenants") {
			t.Error(name)
		}
		if _, err := s.Sign("tenants", a); err == nil {
			t.Errorf("signing %s: want an error", name)
		}
	}
}

func verifies(v *Verifier, token string, audiences ...string) bool {
	_, err := v.Verify(token, audiences...)
	return err == nil
}

// A split service's clock may run behind the API's: a token issued "in the future" by its clock still verifies.
func TestToleratesASlowClock(t *testing.T) {
	t.Parallel()
	s, v := pair(t)
	v.now = func() time.Time { return time.Now().Add(-20 * time.Second) }
	if token, _ := s.Sign("tenants", member()); !verifies(v, token, "tenants") {
		t.Error("a verifier 20s behind refused a fresh token")
	}
}

// During a rotation a verifier trusts both keys; once the old one is dropped, its tokens are refused.
func TestRotation(t *testing.T) {
	t.Parallel()
	oldSeed, oldPublic := NewKey()
	newSeed, newPublic := NewKey()
	get := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	oldKeys, err := Load(get(map[string]string{SigningKeySetting: oldSeed}), config.EnvStaging, Need{Sign: true})
	if err != nil {
		t.Fatal(err)
	}
	newKeys, _ := Load(get(map[string]string{SigningKeySetting: newSeed}), config.EnvStaging, Need{Sign: true})
	both, err := Load(get(map[string]string{PublicKeysSetting: oldPublic + ", " + newPublic}), config.EnvStaging,
		Need{Verify: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, k := range map[string]Keys{"old": oldKeys, "new": newKeys} {
		if token, _ := k.Signer.Sign("tenants", member()); !verifies(both.Verifier, token, "tenants") {
			t.Errorf("during the rotation, the %s key's token was refused", name)
		}
	}
	onlyNew, _ := Load(get(map[string]string{PublicKeysSetting: newPublic}), config.EnvStaging, Need{Verify: true})
	if token, _ := oldKeys.Signer.Sign("tenants", member()); verifies(onlyNew.Verifier, token, "tenants") {
		t.Error("after the rotation, the old key's token was accepted")
	}
}

// Outside local, a key the process needs is required, and the development key is refused wherever it's given. Errors
// never show a key.
func TestKeysFailClosed(t *testing.T) {
	t.Parallel()
	get := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	devSeedB64 := base64.StdEncoding.EncodeToString(devSeed)
	devPublicB64 := base64.StdEncoding.EncodeToString(publicOf(ed25519.NewKeyFromSeed(devSeed)))
	seed, public := NewKey()
	for name, c := range map[string]struct {
		vars map[string]string
		need Need
	}{
		"no signing key where one's needed":   {nil, Need{Sign: true}},
		"no public keys where they're needed": {nil, Need{Verify: true}},
		"the development signing key":         {map[string]string{SigningKeySetting: devSeedB64}, Need{}},
		"the development public key":          {map[string]string{PublicKeysSetting: public + "," + devPublicB64}, Need{}},
		"a key with a line break":             {map[string]string{SigningKeySetting: seed[:10] + "\n" + seed[10:]}, Need{}},
		"a key of the wrong size":             {map[string]string{PublicKeysSetting: seed + "AAAA"}, Need{}},
		"an empty key in the list":            {map[string]string{PublicKeysSetting: public + ",,"}, Need{}},
	} {
		_, err := Load(get(c.vars), config.EnvProduction, c.need)
		if err == nil {
			t.Errorf("%s: want an error", name)
			continue
		}
		if strings.Contains(err.Error(), seed[:10]) || strings.Contains(err.Error(), public[:10]) {
			t.Errorf("%s: the error shows a key: %v", name, err)
		}
	}
	if k, err := Load(get(nil), config.EnvProduction, Need{}); err != nil || k.Signer == nil {
		t.Errorf("a process calling no other and called by none: %v, want a key of its own", err)
	}
	local, err := Load(get(nil), config.EnvLocal, Need{Sign: true, Verify: true})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := Load(get(nil), config.EnvLocal, Need{})
	if token, _ := other.Signer.Sign("tenants", member()); !verifies(local.Verifier, token, "tenants") {
		t.Error("locally, two processes with nothing set don't trust each other")
	}
}

// The same assertion at the same service gets the same token for half its life; anything else gets another. One
// verified once is accepted again from memory, without sharing its slices.
func TestReuse(t *testing.T) {
	t.Parallel()
	s, v := pair(t)
	a := member()
	a.Principal.Kind, a.Principal.Scopes = credential.PersonalAccessToken, []string{"workspaces:read"}
	a.Principal.SignedInAt, a.Principal.SignInMethod = time.Time{}, ""
	first, _ := s.Sign("tenants", a)
	if again, _ := s.Sign("tenants", a); again != first {
		t.Error("a second call for the same assertion signed a new token")
	}
	for name, change := range map[string]func(*Assertion){
		"other scopes":       func(a *Assertion) { a.Principal.Scopes = []string{"workspaces:write"} },
		"another workspace":  func(a *Assertion) { a.Membership.Workspace = uuid.NewV7() },
		"another role":       func(a *Assertion) { a.Membership.Role = auth.RoleOwner },
		"another client":     func(a *Assertion) { a.ClientIP = netip.MustParseAddr("203.0.113.9") },
		"another credential": func(a *Assertion) { a.Principal.CredentialID = uuid.NewV7() },
	} {
		b := a
		b.Principal.Scopes = append([]string{}, a.Principal.Scopes...)
		change(&b)
		if token, _ := s.Sign("tenants", b); token == first {
			t.Errorf("%s got the same token", name)
		}
	}
	if token, _ := s.Sign("apps", a); token == first {
		t.Error("another service got the same token")
	}
	got, err := v.Verify(first, "tenants")
	if err != nil {
		t.Fatal(err)
	}
	got.Principal.Scopes[0] = "tampered"
	again, err := v.Verify(first, "tenants")
	if err != nil || again.Principal.Scopes[0] != "workspaces:read" {
		t.Errorf("a remembered token shares its slices: %+v %v", again.Principal.Scopes, err)
	}
	if verifies(v, first, "apps") {
		t.Error("a remembered token was accepted for another service")
	}
}

// An assertion's claims, the key a signed token is reused by, are the same bytes every time they're written.
func TestClaimsMarshalStably(t *testing.T) {
	t.Parallel()
	a := member()
	first, err := json.Marshal(toClaims(a), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if again, _ := json.Marshal(toClaims(a), json.Deterministic(true)); !bytes.Equal(again, first) {
			t.Fatalf("claims changed: %s, then %s", first, again)
		}
	}
}

// The guard serves only a request with a valid token, in a context as the edge would have left it, carrying the
// API's request ID; anything else is 403, before the handler, and the token never reaches it.
func TestGuard(t *testing.T) {
	t.Parallel()
	s, v := pair(t)
	a := member()
	reached := 0
	h := Guard(v, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		reached++
		ctx := r.Context()
		p, _ := auth.PrincipalFrom(ctx)
		m, _ := auth.MembershipFrom(ctx)
		tenant, _ := tenancy.FromContext(ctx)
		ip, _ := auth.ClientIPFrom(ctx)
		_, asserted := Asserted(ctx)
		if p.User != a.Principal.User || !reflect.DeepEqual(m, a.Membership) || tenant != a.Membership.Workspace || ip != a.ClientIP ||
			!asserted || requestid.From(ctx) != "0190a6f0-0000-7000-8000-000000000003" || r.Header.Get(Header) != "" {
			t.Errorf("the handler saw %+v %+v %v %v %v %q", p, m, tenant, ip, asserted, requestid.From(ctx))
		}
	}), "tenants")
	token, _ := s.Sign("tenants", a)
	for name, c := range map[string]struct {
		tokens []string
		want   int
	}{
		"a valid token": {[]string{token}, http.StatusOK},
		"no token":      {nil, http.StatusForbidden},
		"two tokens":    {[]string{token, token}, http.StatusForbidden},
		"garbage":       {[]string{"not-a-token"}, http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodPost, "/x", nil)
		req.Header.Set(requestid.Header, "0190a6f0-0000-7000-8000-000000000003")
		for _, tok := range c.tokens {
			req.Header.Add(Header, tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.want)
		}
	}
	if reached != 1 {
		t.Errorf("the handler ran %d times, want once", reached)
	}
}

// In a service's process, the edge's question about a workspace is answered from the token alone: its membership, for
// its user in its workspace, and no other.
func TestMemberships(t *testing.T) {
	t.Parallel()
	a := member()
	ctx := a.Context(t.Context())
	if m, err := (Memberships{}).Membership(ctx, a.Principal.User, a.Membership.Workspace); err != nil ||
		!reflect.DeepEqual(m, a.Membership) {
		t.Errorf("the asserted membership: %+v %v", m, err)
	}
	for name, ids := range map[string][2]uuid.UUID{
		"another workspace": {a.Principal.User, uuid.NewV7()},
		"another user":      {uuid.NewV7(), a.Membership.Workspace},
	} {
		if _, err := (Memberships{}).Membership(ctx, ids[0], ids[1]); err == nil {
			t.Errorf("%s: want auth.ErrNoWorkspace", name)
		}
	}
	if _, err := (Memberships{}).Membership(auth.WithMembership(t.Context(), a.Membership), a.Principal.User,
		a.Membership.Workspace); err == nil {
		t.Error("a membership no token asserted: want auth.ErrNoWorkspace")
	}
	// A workflow acting: the membership the API gave it, asked after its owner, and nobody else.
	owner, ws := uuid.NewV7(), uuid.NewV7()
	flow := Assertion{Principal: auth.Principal{Kind: credential.WorkspaceAccessToken, CredentialID: uuid.NewV7(),
		Workspace: ws, Role: auth.RoleAdmin, Workflow: auth.WorkflowActor{ID: uuid.NewV7(), Owner: owner,
			Run: uuid.NewV7()}}, Membership: auth.Membership{Workspace: ws, Role: auth.RoleMember}}
	ctx = flow.Context(t.Context())
	if m, err := (Memberships{}).Membership(ctx, owner, ws); err != nil || !reflect.DeepEqual(m, flow.Membership) {
		t.Errorf("the workflow's owner: %+v %v", m, err)
	}
	for name, user := range map[string]uuid.UUID{"another user": uuid.NewV7(), "no user": uuid.Nil()} {
		if _, err := (Memberships{}).Membership(ctx, user, ws); err == nil {
			t.Errorf("a workflow, %s: want auth.ErrNoWorkspace", name)
		}
	}
}
