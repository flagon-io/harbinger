package apps

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// A client secret asks for a recent sign-in, is shown once and kept only as its hash, two work at most, and revoking
// one is idempotent; each is written to the owning workspace's log.
func TestClientSecrets(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	app := d.register(session(d.alice, time.Hour), d.acme, nil)
	path := "/apps/" + app.ID.String() + "/client-secrets"
	if rec := d.do(session(d.alice, time.Hour), http.MethodPost, path, nil, nil); rec.Code != 401 ||
		!strings.Contains(rec.Header().Get("WWW-Authenticate"), "insufficient_user_authentication") {
		t.Errorf("from an old session: %d %v, want 401 asking to sign in again", rec.Code, rec.Header())
	}
	alice := session(d.alice, time.Minute)
	var made struct {
		ClientSecret
		Secret string `json:"secret"`
	}
	rec := d.do(alice, http.MethodPost, path, nil, &made, "Idempotency-Key", uuid.NewV7().String())
	if rec.Code != http.StatusCreated || !strings.HasPrefix(made.Secret, "hbk_") ||
		!strings.HasSuffix(made.Secret, strings.TrimPrefix(made.Hint, "hbk_…")) {
		t.Fatalf("making a secret: %d %s", rec.Code, rec.Body)
	}
	sum := sha256.Sum256([]byte(made.Secret))
	var stored int
	if err := d.pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.client_secrets WHERE secret_hash = $1
		AND secret_hint <> $2`, sum[:], made.Secret).Scan(&stored); err != nil || stored != 1 {
		t.Errorf("kept as its hash: %d, %v", stored, err)
	}
	var listed []jsontext.Value
	d.do(alice, http.MethodGet, path, nil, &listed)
	if len(listed) != 1 || bytes.Contains(listed[0], []byte(made.Secret)) || bytes.Contains(listed[0], []byte(`"secret"`)) {
		t.Errorf("listed: %s", listed)
	}
	if rec := d.do(alice, http.MethodPost, path, nil, nil); rec.Code != http.StatusCreated {
		t.Fatalf("a second: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(alice, http.MethodPost, path, nil, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a third: %d, want 422", rec.Code)
	}
	for range 2 {
		if rec := d.do(alice, http.MethodDelete, path+"/"+made.ID.String(), nil, nil); rec.Code != http.StatusNoContent {
			t.Errorf("revoking: %d", rec.Code)
		}
	}
	if rec := d.do(alice, http.MethodPost, path, nil, nil); rec.Code != http.StatusCreated {
		t.Errorf("after revoking one: %d, want 201", rec.Code)
	}
	if n, m := d.logged(d.acme, securitylog.AppClientSecretCreated), d.logged(d.acme,
		securitylog.AppClientSecretRevoked); n != 3 || m != 1 {
		t.Errorf("acme's log: %d created, %d revoked, want 3 and 1", n, m)
	}
	if rec := d.do(session(d.bob, time.Minute), http.MethodPost, path, nil, nil); rec.Code != 404 {
		t.Errorf("another workspace's owner: %d, want 404", rec.Code)
	}
	// Each secret made is told to acme's owners and admins, and to nobody else.
	if a, c, b := d.told(d.alice, "A new client secret for"), d.told(d.carol, "client secret"),
		d.told(d.bob, "client secret"); a != 3 || c != 0 || b != 0 {
		t.Errorf("told of a new secret: alice %d, carol %d, bob %d, want 3, 0 and 0", a, c, b)
	}
}

// A registered app's client runs the whole loop: consent asks only for what its published version lists, and the
// token endpoint takes a code only with one of its live secrets, by HTTP Basic.
func TestRegisteredClientLoop(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice := session(d.alice, time.Minute)
	app := d.register(alice, d.acme, nil)
	d.publish(alice, app)
	var made struct {
		Secret string `json:"secret"`
	}
	d.do(alice, http.MethodPost, "/apps/"+app.ID.String()+"/client-secrets", nil, &made)
	params := map[string]any{"response_type": "code", "client_id": app.ClientID,
		"redirect_uri": "https://planner.example/callback", "state": "s", "code_challenge": testChallenge,
		"code_challenge_method": "S256"}

	beyond := map[string]any{"scope": "user:read workspaces:read"}
	maps.Copy(beyond, params)
	var refused AuthorizationRequest
	d.do(alice, http.MethodPost, "/authorization-requests", beyond, &refused)
	if refused.RedirectTo == nil || !strings.Contains(*refused.RedirectTo, "error=invalid_scope") {
		t.Errorf("asking beyond its manifest: %+v", refused)
	}

	var req AuthorizationRequest
	if rec := d.do(alice, http.MethodPost, "/authorization-requests", params, &req); rec.Code != 201 {
		t.Fatalf("an authorization request: %d %s", rec.Code, rec.Body)
	}
	var decision Decision
	d.do(alice, http.MethodPost, "/authorization-requests/"+req.ID.String()+"/decisions", map[string]any{
		"decision": "approve", "workspace_mode": "selected", "workspaces": []string{typeid.WorkspaceID(d.acme).String()}}, &decision)
	u, _ := url.Parse(decision.RedirectTo)
	code := u.Query().Get("code")
	if code == "" {
		t.Fatalf("approving: %s", decision.RedirectTo)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"redirect_uri": {"https://planner.example/callback"}}
	basic := func(secret string) string {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(app.ClientID)+":"+
			url.QueryEscape(secret)))
	}
	post := func(authorization string, f url.Values) (int, map[string]any) {
		r := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		d.mux.ServeHTTP(rec, r)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	withID := url.Values{"client_id": {app.ClientID}}
	maps.Copy(withID, form)
	for _, tc := range []struct {
		name, authorization string
		form                url.Values
	}{
		{"no secret", "", withID},
		{"a wrong secret", basic("hbk_" + strings.Repeat("A", 36)), form},
		{"the secret in the body", "", func() url.Values {
			f := url.Values{"client_secret": {made.Secret}}
			maps.Copy(f, withID)
			return f
		}()},
	} {
		if status, out := post(tc.authorization, tc.form); status != 401 || out["error"] != "invalid_client" {
			t.Errorf("%s: %d %v, want 401 invalid_client", tc.name, status, out)
		}
	}
	status, out := post(basic(made.Secret), form)
	access, _ := out["access_token"].(string)
	refreshToken, _ := out["refresh_token"].(string)
	if status != 200 || !strings.HasPrefix(access, "hba_") || refreshToken == "" || out["scope"] != "user:read" {
		t.Fatalf("exchanging with its secret: %d %v", status, out)
	}
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}
	if status, _ := post("", url.Values{"grant_type": {"refresh_token"}, "client_id": {app.ClientID},
		"refresh_token": {refreshToken}}); status != 401 {
		t.Errorf("refreshing without its secret: %d, want 401", status)
	}
	if status, _ := post(basic(made.Secret), refresh); status != 200 {
		t.Errorf("refreshing with its secret: %d", status)
	}
}

// installsAsks is a publishable change to what an app asks of a workspace.
func asksFor(scopes ...string) map[string]any {
	out := []map[string]string{}
	for _, s := range scopes {
		out = append(out, map[string]string{"name": s, "reason": "Needs " + s + "."})
	}
	return map[string]any{"installation_scopes": out}
}

// Installing is a workspace's owners' and admins': globex installs acme's public app after reviewing its version,
// and each workspace sees only its own installations, by row-level security too. A private app is acme's alone.
func TestInstalling(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob, dave := session(d.alice, time.Minute), session(d.bob, time.Minute), session(d.dave, time.Minute)
	app := d.register(alice, d.acme, map[string]any{"visibility": "public"})
	v1 := d.publish(alice, app)
	private := d.register(alice, d.acme, nil)
	d.publish(alice, private)

	var found []InstallableApp
	d.do(bob, http.MethodGet, "/installable-apps?slug="+app.Slug, nil, &found)
	if len(found) != 1 || found[0].Version.ID != v1.ID || len(found[0].Scopes) != 1 ||
		found[0].Scopes[0].Reason != "Assigns visits." || found[0].Scopes[0].Description == "" ||
		found[0].WorkspaceName != "Acme Supply" {
		t.Fatalf("finding it: %+v", found)
	}
	var listed []InstallableApp
	d.do(bob, http.MethodGet, "/installable-apps", nil, &listed)
	if i := slices.IndexFunc(listed, func(a InstallableApp) bool { return a.ID == app.ID }); i < 0 ||
		listed[i].WorkspaceName != "Acme Supply" {
		t.Errorf("listing public apps, with who owns each: %+v", listed)
	}
	d.do(bob, http.MethodGet, "/installable-apps?slug="+private.Slug, nil, &found)
	if len(found) != 0 {
		t.Errorf("globex sees acme's private app: %+v", found)
	}
	install := func(p auth.Principal, workspace uuid.UUID, appID, version string) (*httptest.ResponseRecorder,
		Installation) {
		var i Installation
		rec := d.do(p, http.MethodPost, ws(workspace)+"/installations", map[string]string{"app_id": appID,
			"app_version_id": version}, &i)
		return rec, i
	}
	var privateApp App
	d.do(alice, http.MethodGet, "/apps/"+private.ID.String(), nil, &privateApp)
	if rec, _ := install(bob, d.globex, private.ID.String(), privateApp.CurrentVersion.ID.String()); rec.Code != 404 {
		t.Errorf("globex installing acme's private app: %d, want 404", rec.Code)
	}
	if rec, _ := install(dave, d.globex, app.ID.String(), v1.ID.String()); rec.Code != 403 {
		t.Errorf("a member installing: %d, want 403", rec.Code)
	}
	if rec, _ := install(bob, d.globex, app.ID.String(), typeid.AppVersionID(uuid.NewV7()).String()); rec.Code != 409 {
		t.Errorf("installing a version not reviewed: %d, want 409", rec.Code)
	}
	rec, i := install(bob, d.globex, app.ID.String(), v1.ID.String())
	if rec.Code != 201 || i.Version.ID != v1.ID || i.InstalledBy != typeid.UserID(d.bob) || i.Status != "active" ||
		len(i.Scopes) != 1 || i.Scopes[0].Name != "members:read" {
		t.Fatalf("installing: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := install(bob, d.globex, app.ID.String(), v1.ID.String()); rec.Code != 409 {
		t.Errorf("installing twice: %d, want 409", rec.Code)
	}
	if rec, _ := install(alice, d.acme, private.ID.String(), privateApp.CurrentVersion.ID.String()); rec.Code != 201 {
		t.Errorf("acme installing its own private app: %d %s", rec.Code, rec.Body)
	}

	var theirs, ours []Installation
	d.do(dave, http.MethodGet, ws(d.globex)+"/installations", nil, &theirs)
	d.do(alice, http.MethodGet, ws(d.acme)+"/installations", nil, &ours)
	if len(theirs) != 1 || len(ours) != 1 || ours[0].App.ID != private.ID {
		t.Errorf("globex lists %d, acme %d, want 1 each, its own", len(theirs), len(ours))
	}
	if rec := d.do(alice, http.MethodGet, ws(d.acme)+"/installations/"+i.ID.String(), nil, nil); rec.Code != 404 {
		t.Errorf("acme getting globex's installation: %d, want 404", rec.Code)
	}
	if rec := d.do(alice, http.MethodGet, ws(d.globex)+"/installations/"+i.ID.String(), nil, nil); rec.Code != 404 {
		t.Errorf("acme's owner in globex: %d, want 404", rec.Code)
	}
	count := func(tenant uuid.UUID) (int, error) {
		var n int
		err := database.InTenant(t.Context(), d.pool, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM apps.installations`).Scan(&n)
		})
		return n, err
	}
	if n, err := count(d.globex); n != 1 || err != nil {
		t.Errorf("globex's rows: %d %v", n, err)
	}
	if n, err := count(d.acme); n != 1 || err != nil {
		t.Errorf("acme's rows: %d %v", n, err)
	}
	if err := pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `SELECT count(*) FROM apps.installations`)
		return err
	}); err == nil {
		t.Error("installations read with no tenant set")
	}
	if n := d.logged(d.globex, securitylog.InstallationCreated); n != 1 {
		t.Errorf("globex's log has %d installation.created, want 1", n)
	}
	// Each install is told to its workspace's owners and admins, never its members, nor another workspace's.
	if b, v, a := d.told(d.bob, "An app was installed on Globex"), d.told(d.dave, "installed"),
		d.told(d.alice, "An app was installed on Acme Supply"); b != 1 || v != 0 || a != 1 {
		t.Errorf("told of installs: bob %d, dave %d, alice %d, want 1, 0 and 1", b, v, a)
	}

	if rec := d.do(bob, http.MethodGet, ws(d.globex)+"/installations/"+i.ID.String(), nil, nil); rec.Code != 200 {
		t.Errorf("getting: %d %s", rec.Code, rec.Body)
	}

	// Suspended, resumed and uninstalled by an owner or admin, never a member; each logged.
	if rec := d.do(dave, http.MethodPatch, ws(d.globex)+"/installations/"+i.ID.String(), map[string]string{
		"status": "suspended"}, nil); rec.Code != 403 {
		t.Errorf("a member suspending: %d, want 403", rec.Code)
	}
	var got Installation
	if rec := d.do(bob, http.MethodPatch, ws(d.globex)+"/installations/"+i.ID.String(), map[string]string{"status": "suspended"}, &got); rec.Code != 200 {
		t.Fatalf("suspending: %d %s", rec.Code, rec.Body)
	}
	if got.Status != "suspended" || got.SuspendedAt == nil {
		t.Errorf("suspended: %+v", got)
	}
	d.do(bob, http.MethodPatch, ws(d.globex)+"/installations/"+i.ID.String(), map[string]string{"status": "active"}, &got)
	if got.Status != "active" || got.SuspendedAt != nil {
		t.Errorf("resumed: %+v", got)
	}
	if rec := d.do(alice, http.MethodDelete, ws(d.acme)+"/installations/"+i.ID.String(), nil, nil); rec.Code != 204 {
		t.Errorf("acme uninstalling globex's: %d", rec.Code)
	}
	if n, _ := count(d.globex); n != 1 {
		t.Error("acme uninstalled globex's installation")
	}
	for range 2 {
		if rec := d.do(bob, http.MethodDelete, ws(d.globex)+"/installations/"+i.ID.String(), nil, nil); rec.Code != 204 {
			t.Errorf("uninstalling: %d", rec.Code)
		}
	}
	if a, b, c := d.logged(d.globex, securitylog.InstallationSuspended), d.logged(d.globex,
		securitylog.InstallationResumed), d.logged(d.globex, securitylog.InstallationRemoved); a != 1 || b != 1 ||
		c != 1 {
		t.Errorf("globex's log: %d suspended, %d resumed, %d removed, want 1 each", a, b, c)
	}
}

// A newer version asking for more waits for an owner or admin, and the installation keeps what it accepted till
// then; one asking no more applies at once. A member asks for an app, and an owner's approval installs it.
func TestRequests(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob, dave := session(d.alice, time.Minute), session(d.bob, time.Minute), session(d.dave, time.Minute)
	app := d.register(alice, d.acme, map[string]any{"visibility": "public"})
	v1 := d.publish(alice, app)

	// dave, a member of globex, asks; asking again finds the same request.
	var asked, again InstallationRequest
	if rec := d.do(dave, http.MethodPost, ws(d.globex)+"/installation-requests", map[string]string{
		"app_id": app.ID.String()}, &asked); rec.Code != 201 || asked.Kind != "install" || asked.RequestedBy == nil ||
		*asked.RequestedBy != typeid.UserID(d.dave) || len(asked.AddedScopes) != 1 {
		t.Fatalf("asking: %d %s", rec.Code, rec.Body)
	}
	d.do(dave, http.MethodPost, ws(d.globex)+"/installation-requests", map[string]string{"app_id": app.ID.String()}, &again)
	if again.ID != asked.ID {
		t.Errorf("asking again made another request")
	}
	if b, v := d.told(d.bob, "Someone asked for an app on Globex"), d.told(d.dave, "asked"); b != 1 || v != 0 {
		t.Errorf("told of the request: bob %d, dave %d, want 1 (asking again tells nobody twice) and 0", b, v)
	}
	var pending []InstallationRequest
	d.do(alice, http.MethodGet, ws(d.acme)+"/installation-requests", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("acme sees globex's requests: %+v", pending)
	}
	decide := func(p auth.Principal, id, status string) *httptest.ResponseRecorder {
		return d.do(p, http.MethodPatch, ws(d.globex)+"/installation-requests/"+id, map[string]string{
			"status": status}, nil)
	}
	if rec := decide(dave, asked.ID.String(), "approved"); rec.Code != 403 {
		t.Errorf("a member approving: %d, want 403", rec.Code)
	}
	if rec := d.do(alice, http.MethodPatch, ws(d.acme)+"/installation-requests/"+asked.ID.String(), map[string]string{
		"status": "approved"}, nil); rec.Code != 404 {
		t.Errorf("acme approving globex's request: %d, want 404", rec.Code)
	}
	if rec := decide(bob, asked.ID.String(), "approved"); rec.Code != 200 {
		t.Fatalf("approving: %d %s", rec.Code, rec.Body)
	}
	if rec := decide(bob, asked.ID.String(), "approved"); rec.Code != 404 {
		t.Errorf("approving twice: %d, want 404", rec.Code)
	}
	var installed []Installation
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installed)
	if len(installed) != 1 || installed[0].Version.ID != v1.ID {
		t.Fatalf("installed by approving: %+v", installed)
	}

	// Version 2 asks for more: globex is asked, and keeps version 1 till it accepts.
	d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), asksFor("members:read", "invitations:read"), nil)
	v2 := d.publish(alice, app)
	d.do(dave, http.MethodGet, ws(d.globex)+"/installation-requests", nil, &pending)
	if len(pending) != 1 || pending[0].Kind != "upgrade" || pending[0].Version.ID != v2.ID ||
		strings.Join(pending[0].AddedScopes, " ") != "invitations:read" {
		t.Fatalf("the upgrade asked: %+v", pending)
	}
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installed)
	if installed[0].Version.ID != v1.ID || len(installed[0].Scopes) != 1 {
		t.Errorf("before accepting: %+v", installed[0])
	}
	if n := d.logged(d.globex, securitylog.InstallationUpgradeRequested); n != 1 {
		t.Errorf("globex's log has %d upgrade_requested, want 1", n)
	}
	if i, u, a := d.told(d.bob, "An app was installed on Globex"), d.told(d.bob, "An installed app asks Globex for more"),
		d.told(d.alice, "asks"); i != 1 || u != 1 || a != 0 {
		t.Errorf("bob told of %d installs and %d asks for more, alice of %d, want 1, 1 and 0", i, u, a)
	}
	if rec := decide(bob, pending[0].ID.String(), "approved"); rec.Code != 200 {
		t.Fatalf("accepting: %d %s", rec.Code, rec.Body)
	}
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installed)
	if installed[0].Version.ID != v2.ID || len(installed[0].Scopes) != 2 {
		t.Errorf("after accepting: %+v", installed[0])
	}

	// Version 3 asks for less: it applies at once, with no request.
	d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), asksFor("members:read"), nil)
	v3 := d.publish(alice, app)
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installed)
	d.do(bob, http.MethodGet, ws(d.globex)+"/installation-requests", nil, &pending)
	if installed[0].Version.ID != v3.ID || len(installed[0].Scopes) != 1 || len(pending) != 0 {
		t.Errorf("a version asking less: %+v, %d pending", installed[0], len(pending))
	}

	// Deleting the app: its installations see it deleted, and it can't be found or installed.
	if rec := d.do(alice, http.MethodDelete, "/apps/"+app.ID.String(), nil, nil); rec.Code != 204 {
		t.Fatalf("deleting: %d %s", rec.Code, rec.Body)
	}
	d.do(bob, http.MethodGet, ws(d.globex)+"/installations", nil, &installed)
	if installed[0].App.Status != "deleted" {
		t.Errorf("a deleted app's installation: %+v", installed[0].App)
	}
	var found []InstallableApp
	d.do(bob, http.MethodGet, "/installable-apps?slug="+app.Slug, nil, &found)
	if rec := d.do(alice, http.MethodGet, "/apps/"+app.ID.String(), nil, nil); rec.Code != 404 || len(found) != 0 {
		t.Errorf("a deleted app is still found: %d, %d", rec.Code, len(found))
	}
}
