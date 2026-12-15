package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/passkeytest"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/sudogate"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

func init() {
	httpapi.Resources = append(slices.Clone(httpapi.Resources),
		httpapi.Resource{Space: httpapi.Operator, Name: "echo", Service: "echo"})
}

// echo is an operator action for tests: support's, taking a confirmation, answering with what it was sent.
type echo struct{}

func (echo) Name() string      { return "echo" }
func (echo) Migrations() fs.FS { return nil }
func (echo) Register(api huma.API) {
	type in struct {
		Body struct {
			N int `json:"n" doc:"A number." example:"1"`
		}
	}
	type out struct {
		Body struct {
			N int `json:"n" doc:"The number." example:"1"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "echo", Method: http.MethodPost, Path: "/operator/echo",
		Security: auth.Operator(auth.OperatorSupport), Summary: "Echo", Description: "Echoes a number."},
		func(_ context.Context, i *in) (*out, error) {
			o := &out{}
			o.Body.N = i.Body.N
			return o, nil
		})
}

// newOperatorAPI is the API with passkeys, the console at its local origin behind gate, confirmations checked by
// identity, and echo beside it.
func newOperatorAPI(t *testing.T, gate config.Gate) *api {
	t.Helper()
	box := &inbox{}
	pool := databasetest.Open(t, securitylog.Source(),
		migrate.Source{Schema: identity.Name, FS: identity.New(nil, nil, identity.PwnedPasswords{}).Migrations()})
	fake, pwnedPasswords := newPwned(t, breachedPassword)
	svc := identity.New(pool, box, pwnedPasswords).WithLayout(mail.PreviewLayout).
		WithPasskeys(config.Passkeys{RPID: testRPID, App: testApp, Console: testConsole}).
		WithWorkspaces(tenantsclient.New(rpc.InProcess("tenants", memberships{}, servicetoken.Ephemeral())))
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: svc, Gate: sudogate.New(gate, nil), Confirmations: svc}, svc, echo{})
	return &api{t: t, h: h, pool: pool, inbox: box, pwned: fake, client: newClient(), svc: svc}
}

var noGate = config.Gate{Mode: config.GateNone}

// memberships stands in for tenants, saying everyone belongs to one workspace, Acme, as its owner.
type memberships struct{}

// acme is the workspace memberships puts everyone in.
var acme = uuid.NewV7()

func (memberships) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, tenantsclient.PersonExportsPath) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.PersonExport{Memberships: []tenantsclient.ExportedMembership{{
		Workspace: typeid.WorkspaceID(acme), Slug: "acme", Name: "Acme", Role: "owner", JoinedAt: time.Now()}},
		Invitations: []tenantsclient.ExportedInvitation{}})
}

// keyed is a person with a passkey on device.
func (a *api) keyed(name string) (session, *passkeytest.Authenticator) {
	a.t.Helper()
	s := a.person(name)
	device := &passkeytest.Authenticator{}
	if rec := a.addPasskey(s.Token, device, testApp, "Laptop"); rec.Code != http.StatusCreated {
		a.t.Fatalf("adding %s's key: %d %s", name, rec.Code, rec.Body)
	}
	return s, device
}

// consoleSignIn signs in to the console with device's key from origin, and answers as the API did.
func (a *api) consoleSignIn(device *passkeytest.Authenticator, origin string) (*httptest.ResponseRecorder, string) {
	a.t.Helper()
	rec := a.do("", http.MethodPost, "/operator-sessions/challenges", "")
	if rec.Code != http.StatusCreated {
		return rec, ""
	}
	var c struct {
		ID      string         `json:"id"`
		Options map[string]any `json:"options"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		a.t.Fatal(err)
	}
	answer, err := device.Get(c.Options, origin)
	if err != nil {
		a.t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"challenge_id": c.ID, "credential": answer})
	rec = a.do("", http.MethodPost, "/operator-sessions", string(body))
	var s struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	return rec, s.Token
}

// confirm asks for a confirmation of an action and signs it with device from origin: the header to send with it.
func (a *api) confirm(token string, device *passkeytest.Authenticator, origin, method, path, body string) string {
	a.t.Helper()
	req := `{"method":"` + method + `","path":"` + path + `"`
	if body != "" {
		req += `,"body":` + body
	}
	rec := a.do(token, http.MethodPost, "/operator/confirmations", req+"}")
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("asking for a confirmation: %d %s", rec.Code, rec.Body)
	}
	var c struct {
		ID      string         `json:"id"`
		Options map[string]any `json:"options"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		a.t.Fatal(err)
	}
	answer, err := device.Get(c.Options, origin)
	if err != nil {
		a.t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"id": c.ID, "credential": answer})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (a *api) grant(email string, roles ...auth.OperatorRole) {
	a.t.Helper()
	if _, err := a.svc.GrantOperator(a.t.Context(), email, roles, "running the install", nil, nil); err != nil {
		a.t.Fatal(err)
	}
}

// An operator signs in to the console with their key, from the console alone, and their session is taken by operator
// operations alone, within their roles; a person who isn't one, with a key or not, never signs in.
func TestOperatorsSignInWithAKey(t *testing.T) {
	t.Parallel()
	a := newOperatorAPI(t, noGate)
	ada, adaKey := a.keyed("ada")
	_, bobKey := a.keyed("bob")
	a.grant(ada.User.Email, auth.OperatorSupport)

	if rec, _ := a.consoleSignIn(bobKey, testConsole); rec.Code != http.StatusUnauthorized {
		t.Errorf("bob, no operator, signing in: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := a.consoleSignIn(adaKey, testApp); rec.Code != http.StatusUnauthorized {
		t.Errorf("signing in from the app's origin: %d %s", rec.Code, rec.Body)
	}
	rec, token := a.consoleSignIn(adaKey, testConsole)
	if rec.Code != http.StatusCreated || !strings.HasPrefix(token, identity.OperatorTokenPrefix) ||
		!strings.Contains(rec.Body.String(), `"roles":["support"]`) {
		t.Fatalf("ada signing in: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(token, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusOK {
		t.Errorf("her operator session: %d %s", rec.Code, rec.Body)
	}
	// The operator session is the console's alone, and the product's session never reaches the console.
	if rec := a.do(token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusForbidden {
		t.Errorf("an operator session at /users/me: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a product session at the console's: %d %s", rec.Code, rec.Body)
	}
	// Support isn't admin.
	if rec := a.do(token, http.MethodGet, "/operator/operators", ""); rec.Code != http.StatusForbidden {
		t.Errorf("support listing operators: %d %s", rec.Code, rec.Body)
	}
	a.grant(ada.User.Email, auth.OperatorAdmin)
	// Every page: other tests' operators share the install, so she may not be on the first.
	listed := false
	for path := "/operator/operators?limit=100"; path != "" && !listed; {
		rec := a.do(token, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("an admin listing operators: %d %s", rec.Code, rec.Body)
		}
		listed = strings.Contains(rec.Body.String(), ada.User.ID.String())
		path = ""
		if link, _, ok := strings.Cut(strings.TrimPrefix(rec.Header().Get("Link"), "<"), ">"); ok {
			if u, err := url.Parse(link); err == nil {
				path = u.RequestURI()
			}
		}
	}
	if !listed {
		t.Errorf("an admin listing operators: %s isn't listed", ada.User.Email)
	}

	// Revoking her ends her sessions at once.
	if _, err := a.svc.RevokeOperator(t.Context(), ada.User.Email, "left the team", nil); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(token, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a revoked operator's session: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := a.consoleSignIn(adaKey, testConsole); rec.Code != http.StatusUnauthorized {
		t.Errorf("a revoked operator signing in: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("her product session, after: %d %s", rec.Code, rec.Body)
	}
}

// A session ends 15 minutes idle and 8 hours after it started; an operator whose end has passed is no operator.
func TestOperatorSessionsEnd(t *testing.T) {
	t.Parallel()
	a := newOperatorAPI(t, noGate)
	ada, key := a.keyed("ada")
	a.grant(ada.User.Email, auth.OperatorSupport)
	session := func() string {
		_, token := a.consoleSignIn(key, testConsole)
		return token
	}
	set := func(token, assignment string) {
		sum := sha256.Sum256([]byte(token))
		if _, err := a.pool.Exec(t.Context(), `UPDATE identity.operator_sessions SET `+assignment+
			` WHERE token_hash = $1`, sum[:]); err != nil {
			t.Fatal(err)
		}
	}
	idle := session()
	set(idle, "last_seen_at = now() - interval '16 minutes'")
	if rec := a.do(idle, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("16 minutes idle: %d", rec.Code)
	}
	old := session()
	set(old, "expires_at = now() - interval '1 second'")
	if rec := a.do(old, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("past 8 hours: %d", rec.Code)
	}
	live := session()
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.operators SET expires_at = now() - interval '1 second'
		WHERE user_id = $1`, ada.User.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(live, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("an operator past their end: %d", rec.Code)
	}
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.operators SET expires_at = NULL WHERE user_id = $1`,
		ada.User.ID.UUID()); err != nil {
		t.Fatal(err)
	}
	signedOut := session()
	if rec := a.do(signedOut, http.MethodDelete, "/operator-sessions/current", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("signing out: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(signedOut, http.MethodGet, "/operator-sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("after signing out: %d", rec.Code)
	}
}

// Every action takes the operator's key again, over exactly that request: fresh, used once, their own.
func TestOperatorActionsAreConfirmed(t *testing.T) {
	t.Parallel()
	a := newOperatorAPI(t, noGate)
	ada, key := a.keyed("ada")
	bob, bobKey := a.keyed("bob")
	a.grant(ada.User.Email, auth.OperatorSupport)
	a.grant(bob.User.Email, auth.OperatorBilling)
	_, token := a.consoleSignIn(key, testConsole)
	_, bobToken := a.consoleSignIn(bobKey, testConsole)

	act := func(token, header, body string) *httptest.ResponseRecorder {
		h := http.Header{}
		if header != "" {
			h.Set(auth.ConfirmationHeader, header)
		}
		return a.doWith(h, token, http.MethodPost, "/operator/echo", body)
	}
	rec := act(token, "", `{"n":1}`)
	if rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Header().Get("WWW-Authenticate"), "insufficient_user_authentication") {
		t.Errorf("without a confirmation: %d %s", rec.Code, rec.Header())
	}
	good := a.confirm(token, key, testConsole, http.MethodPost, "/operator/echo", `{"n": 1}`)
	if rec := act(token, good, `{"n":1}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"n":1`) {
		t.Errorf("confirmed, spaced differently: %d %s", rec.Code, rec.Body)
	}
	if rec := act(token, good, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation used twice: %d %s", rec.Code, rec.Body)
	}
	other := a.confirm(token, key, testConsole, http.MethodPost, "/operator/echo", `{"n":1}`)
	if rec := act(token, other, `{"n":2}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation of another amount: %d %s", rec.Code, rec.Body)
	}
	anotherMethod := a.confirm(token, key, testConsole, http.MethodDelete, "/operator/echo", `{"n":1}`)
	if rec := act(token, anotherMethod, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation of another method: %d %s", rec.Code, rec.Body)
	}
	anotherPath := a.confirm(token, key, testConsole, http.MethodPost, "/operator/operators", `{"n":1}`)
	if rec := act(token, anotherPath, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation of another path: %d %s", rec.Code, rec.Body)
	}
	fromApp := a.confirm(token, key, testApp, http.MethodPost, "/operator/echo", `{"n":1}`)
	if rec := act(token, fromApp, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation signed on the app's origin: %d %s", rec.Code, rec.Body)
	}
	stale := a.confirm(token, key, testConsole, http.MethodPost, "/operator/echo", `{"n":1}`)
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.operator_confirmations
		SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if rec := act(token, stale, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a confirmation past two minutes: %d %s", rec.Code, rec.Body)
	}
	// Bob's confirmation is his session's alone, and billing isn't support.
	bobs := a.confirm(bobToken, bobKey, testConsole, http.MethodPost, "/operator/echo", `{"n":1}`)
	if rec := act(token, bobs, `{"n":1}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("ada with bob's confirmation: %d %s", rec.Code, rec.Body)
	}
	if rec := act(bobToken, a.confirm(bobToken, bobKey, testConsole, http.MethodPost, "/operator/echo", `{"n":1}`),
		`{"n":1}`); rec.Code != http.StatusForbidden {
		t.Errorf("billing at support's: %d %s", rec.Code, rec.Body)
	}
}

// The gate stands before every operator operation and the console's sign-in.
func TestTheGate(t *testing.T) {
	t.Parallel()
	inside := newClient()
	allowed := netip.PrefixFrom(netip.MustParseAddr(inside), 64).Masked()
	a := newOperatorAPI(t, config.Gate{Mode: config.GateNetworks, Networks: []netip.Prefix{allowed}})
	if rec := a.do("", http.MethodPost, "/operator-sessions/challenges", ""); rec.Code != http.StatusForbidden {
		t.Errorf("signing in from outside the allowed networks: %d %s", rec.Code, rec.Body)
	}
	a.client = inside
	if rec := a.do("", http.MethodPost, "/operator-sessions/challenges", ""); rec.Code != http.StatusCreated {
		t.Errorf("signing in from inside them: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("", http.MethodPost, "/sign-in-codes", `{"email":"`+address("ada")+`"}`); rec.Code !=
		http.StatusAccepted {
		t.Errorf("the product, from anywhere: %d %s", rec.Code, rec.Body)
	}
}
