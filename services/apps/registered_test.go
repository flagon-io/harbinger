package apps

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/signing"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// devRoster stands in for tenants: each person's role in each workspace, and no membership anywhere else.
type devRoster struct {
	mu    sync.Mutex
	roles map[[2]uuid.UUID]auth.Role
	names map[uuid.UUID]string
}

func (r *devRoster) set(user, workspace uuid.UUID, role auth.Role) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.roles[[2]uuid.UUID{user, workspace}] = role
}

func (r *devRoster) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	role, ok := r.roles[[2]uuid.UUID{user, workspace}]
	if !ok {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return auth.Membership{Workspace: workspace, Role: role}, nil
}

// Roster is a workspace's name and members, its owners and admins among them.
func (r *devRoster) Roster(_ context.Context, workspace uuid.UUID) (tenantsclient.Roster, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := tenantsclient.Roster{Name: r.names[workspace], Members: []typeid.UserID{}, Managers: []typeid.UserID{}}
	for k, role := range r.roles {
		if k[1] == workspace {
			out.Members = append(out.Members, typeid.UserID(k[0]))
			if role == auth.RoleOwner || role == auth.RoleAdmin {
				out.Managers = append(out.Managers, typeid.UserID(k[0]))
			}
		}
	}
	return out, nil
}

// WorkspaceNames is each named workspace's name.
func (r *devRoster) WorkspaceNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if name, ok := r.names[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

// UserWorkspaces is every workspace a person is in.
func (r *devRoster) UserWorkspaces(_ context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []uuid.UUID{}
	for k := range r.roles {
		if k[0] == user {
			out = append(out, k[1])
		}
	}
	return out, nil
}

// devs is the service's operations against the test database, called as whichever session a test names, with the
// edge's part played: a path under /workspaces/{id} acts in that workspace as the caller's membership, or is 404.
type devs struct {
	t      *testing.T
	mux    *http.ServeMux
	pool   *pgxpool.Pool
	roster *devRoster
	svc    *Service
	// apps answers calls to apps' tools, as the apps registered would (tools_test.go).
	apps *toolApps
	// letters is what each person was emailed.
	letters *letters
	// Two workspaces: alice owns acme, carol is a member there; bob owns globex, dave is a member there.
	acme, globex            uuid.UUID
	alice, bob, carol, dave uuid.UUID
}

func newDevs(t *testing.T) *devs {
	t.Helper()
	pool := databasetest.Open(t, migrate.Source{Schema: Name, FS: New(nil).Migrations()}, securitylog.Source())
	r := &devRoster{roles: map[[2]uuid.UUID]auth.Role{}}
	d := &devs{t: t, mux: http.NewServeMux(), pool: pool, roster: r, letters: &letters{}, apps: &toolApps{},
		acme: databasetest.NewTenant(), globex: databasetest.NewTenant(), alice: uuid.NewV7(), bob: uuid.NewV7(),
		carol: uuid.NewV7(), dave: uuid.NewV7()}
	r.names = map[uuid.UUID]string{d.acme: "Acme Supply", d.globex: "Globex"}
	r.set(d.alice, d.acme, auth.RoleOwner)
	r.set(d.carol, d.acme, auth.RoleMember)
	r.set(d.bob, d.globex, auth.RoleOwner)
	r.set(d.dave, d.globex, auth.RoleMember)
	svc := New(pool).WithFetcher(newDocuments(t)).WithPublicURL(testAPI, testMCP, testSites).
		WithPeople(r, d.letters).WithLayout(mail.PreviewLayout).WithSigner(signing.New(secretbox.Ephemeral())).
		WithPoster(d.apps)
	svc.Register(httpapi.New(d.mux, testAPI, testSites))
	svc.Routes(d.mux)
	d.svc = svc
	return d
}

// do sends method path with body (JSON, unless it's url.Values), as p, decoding the answer into out.
// told counts the emails to user whose subject has this in it.
func (d *devs) told(user uuid.UUID, subject string) int {
	n := 0
	for _, s := range d.letters.to(user) {
		if strings.Contains(s, subject) {
			n++
		}
	}
	return n
}

func (d *devs) do(p auth.Principal, method, path string, body, out any, headers ...string) *httptest.ResponseRecorder {
	d.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if method == http.MethodPatch {
		req.Header.Set("Content-Type", httpapi.MergePatch)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	ctx := auth.WithPrincipal(req.Context(), p)
	if rest, ok := strings.CutPrefix(path, "/workspaces/"); ok {
		ws, _ := typeid.Parse[typeid.WorkspaceID](strings.SplitN(rest, "/", 2)[0])
		id := ws.UUID()
		m, err := d.roster.Membership(ctx, p.User, id)
		if err != nil {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusNotFound)
			return rec
		}
		ctx = tenancy.WithTenant(auth.WithMembership(ctx, m), id)
		// The access the edge would compile from the membership.
		ctx = access.WithAccess(ctx, access.Builtin(m.Role))
	}
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req.WithContext(ctx))
	if out != nil {
		_ = json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec
}

func ws(id uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(id).String() }

// slug is one no other test run uses: the test database is shared.
func slug(name string) string {
	return name + "-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
}

// register registers an app in workspace as its owner, changed by with, failing the test unless it's 201.
func (d *devs) register(owner auth.Principal, workspace uuid.UUID, with map[string]any) App {
	d.t.Helper()
	body := map[string]any{"slug": slug("planner"), "name": "Field Planner", "description": "Plans visits.",
		"homepage_url": "https://planner.example", "redirect_uris": []string{"https://planner.example/callback"},
		"oauth_scopes":        []map[string]string{{"name": "user:read", "reason": "Shows your name."}},
		"installation_scopes": []map[string]string{{"name": "members:read", "reason": "Assigns visits."}}}
	for k, v := range with {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	var app App
	if rec := d.do(owner, http.MethodPost, ws(workspace)+"/apps", body, &app); rec.Code != http.StatusCreated {
		d.t.Fatalf("registering: %d %s", rec.Code, rec.Body)
	}
	return app
}

// A person's token with apps:write and installations:write does what their session would: registers, publishes and
// installs. An app's token reaches an app only in a workspace its grant does: another workspace's app is 404, as if
// it weren't there, though its person owns that workspace.
func TestTokensRegisterAndInstall(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	pat := auth.Principal{User: d.alice, Kind: credential.PersonalAccessToken, CredentialID: uuid.NewV7(),
		Scopes: []string{scope.AppsRead, scope.AppsWrite, scope.InstallationsRead, scope.InstallationsWrite}}
	app := d.register(pat, d.acme, nil)
	v := d.publish(pat, app)
	if rec := d.do(pat, http.MethodPost, ws(d.acme)+"/installations", map[string]string{"app_id": app.ID.String(),
		"app_version_id": v.ID.String()}, nil); rec.Code != http.StatusCreated {
		t.Errorf("installing by a token: %d %s", rec.Code, rec.Body)
	}
	elsewhere := auth.Principal{User: d.alice, Kind: credential.OAuthAccessToken, CredentialID: uuid.NewV7(),
		Scopes: []string{scope.AppsRead}, Resource: auth.ResourceAPI, Workspaces: []uuid.UUID{d.globex}}
	if rec := d.do(elsewhere, http.MethodGet, "/apps/"+app.ID.String(), nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("an app's token whose grant doesn't reach acme: %d, want 404", rec.Code)
	}
	within := elsewhere
	within.Workspaces = []uuid.UUID{d.acme}
	if rec := d.do(within, http.MethodGet, "/apps/"+app.ID.String(), nil, nil); rec.Code != http.StatusOK {
		t.Errorf("an app's token whose grant reaches acme: %d %s", rec.Code, rec.Body)
	}
}

// publish publishes the app's draft, failing the test unless it's 200.
func (d *devs) publish(owner auth.Principal, app App) AppVersion {
	d.t.Helper()
	var got App
	d.do(owner, http.MethodGet, "/apps/"+app.ID.String(), nil, &got)
	if got.Draft == nil {
		d.t.Fatalf("%s has no draft", app.Slug)
	}
	var v AppVersion
	rec := d.do(owner, http.MethodPatch, "/apps/"+app.ID.String()+"/versions/"+got.Draft.ID.String(),
		map[string]string{"state": "published"}, &v)
	if rec.Code != http.StatusOK {
		d.t.Fatalf("publishing: %d %s", rec.Code, rec.Body)
	}
	return v
}

// logged counts action's entries in the workspace's security log.
func (d *devs) logged(workspace uuid.UUID, action string) int {
	d.t.Helper()
	var n int
	if err := database.InTenant(d.t.Context(), d.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(d.t.Context(), `SELECT count(*) FROM securitylog.workspace_events WHERE action = $1`,
			action).Scan(&n)
	}); err != nil {
		d.t.Fatal(err)
	}
	return n
}

// A workspace's owners and admins register its apps and see them; its members, and every other workspace, see
// nothing of them: another workspace's app is 404, as one that isn't there.
func TestRegisteringIsAWorkspaces(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob, carol := session(d.alice, time.Hour), session(d.bob, time.Hour), session(d.carol, time.Hour)
	app := d.register(alice, d.acme, nil)
	if app.WorkspaceID != typeid.WorkspaceID(d.acme) || app.Draft == nil || app.Draft.Version != "1" ||
		app.CurrentVersion != nil || app.ClientID == "" || app.Visibility != "private" || app.Name != "Field Planner" {
		t.Errorf("registered: %+v", app)
	}
	if n := d.logged(d.acme, securitylog.AppRegistered); n != 1 {
		t.Errorf("acme's log has %d app.registered, want 1", n)
	}
	if n := d.logged(d.globex, securitylog.AppRegistered); n != 0 {
		t.Errorf("globex's log has %d app.registered, want 0", n)
	}
	if rec := d.do(carol, http.MethodPost, ws(d.acme)+"/apps", map[string]any{"slug": slug("x"), "name": "X",
		"installation_scopes": []map[string]string{{"name": "members:read", "reason": "r"}}}, nil); rec.Code != 403 {
		t.Errorf("a member registering: %d, want 403", rec.Code)
	}
	if rec := d.do(carol, http.MethodGet, ws(d.acme)+"/apps", nil, nil); rec.Code != 403 {
		t.Errorf("a member listing: %d, want 403", rec.Code)
	}
	for _, path := range []string{"/apps/" + app.ID.String(), "/apps/" + app.ID.String() + "/versions",
		"/apps/" + app.ID.String() + "/client-secrets"} {
		for name, p := range map[string]auth.Principal{"globex's owner": bob, "acme's member": carol} {
			if rec := d.do(p, http.MethodGet, path, nil, nil); rec.Code != 404 {
				t.Errorf("%s getting %s: %d, want 404", name, path, rec.Code)
			}
		}
	}
	if rec := d.do(bob, http.MethodPatch, "/apps/"+app.ID.String(), map[string]any{"name": "Mine"}, nil); rec.Code != 404 {
		t.Errorf("globex's owner changing it: %d, want 404", rec.Code)
	}
	if rec := d.do(bob, http.MethodGet, ws(d.acme)+"/apps", nil, nil); rec.Code != 404 {
		t.Errorf("globex's owner listing acme's apps: %d, want 404", rec.Code)
	}
	var mine, theirs []App
	d.do(alice, http.MethodGet, ws(d.acme)+"/apps", nil, &mine)
	d.do(bob, http.MethodGet, ws(d.globex)+"/apps", nil, &theirs)
	if len(mine) != 1 || mine[0].ID != app.ID || len(theirs) != 0 {
		t.Errorf("acme lists %d, globex %d, want 1 and 0", len(mine), len(theirs))
	}
}

// What an app asks for is checked as it's saved: exact redirect URIs, https but for loopback, at most 10, no
// wildcard; scopes from the catalog, each with a reason, a workspace's alone for an installation; and nothing of ours.
func TestRegisteringChecks(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice := session(d.alice, time.Hour)
	taken := d.register(alice, d.acme, nil).Slug
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = "https://planner.example/cb" + string(rune('a'+i))
	}
	for _, tc := range []struct {
		name  string
		with  map[string]any
		field string
	}{
		{"a wildcard redirect", map[string]any{"redirect_uris": []string{"https://*.planner.example/cb"}},
			"redirect_uris.0"},
		{"http off loopback", map[string]any{"redirect_uris": []string{"http://planner.example/cb"}},
			"redirect_uris.0"},
		{"a fragment", map[string]any{"redirect_uris": []string{"https://planner.example/cb#x"}},
			"redirect_uris.0"},
		{"eleven redirects", map[string]any{"redirect_uris": eleven}, "redirect_uris"},
		{"redirects with no scope", map[string]any{"oauth_scopes": nil}, "oauth_scopes"},
		{"a person's scope for an installation", map[string]any{"installation_scopes": []map[string]string{
			{"name": "user:read", "reason": "r"}}}, "installation_scopes.0.name"},
		{"a scope that isn't", map[string]any{"installation_scopes": []map[string]string{
			{"name": "nothing:read", "reason": "r"}}}, "installation_scopes.0.name"},
		{"no reason", map[string]any{"installation_scopes": []map[string]string{
			{"name": "members:read", "reason": " "}}}, "installation_scopes.0.reason"},
		{"a webhook on an address", map[string]any{"webhook_url": "https://10.0.0.1/hooks"}, "webhook_url"},
		{"a webhook over http", map[string]any{"webhook_url": "http://planner.example/hooks"}, "webhook_url"},
		{"asking for nothing", map[string]any{"redirect_uris": nil, "oauth_scopes": nil,
			"installation_scopes": nil}, ""},
		{"our name", map[string]any{"name": "Harbinger Helper"}, "name"},
		{"our slug", map[string]any{"slug": slug("harbinger")}, "slug"},
		{"a slug taken", map[string]any{"slug": taken}, "slug"},
	} {
		body := map[string]any{"slug": slug("checks"), "name": "Checks",
			"installation_scopes": []map[string]string{{"name": "members:read", "reason": "r"}},
			"redirect_uris":       []string{"https://planner.example/callback"},
			"oauth_scopes":        []map[string]string{{"name": "user:read", "reason": "r"}}}
		for k, v := range tc.with {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		var out struct {
			Errors map[string][]string `json:"errors"`
		}
		rec := d.do(alice, http.MethodPost, ws(d.acme)+"/apps", body, &out)
		if rec.Code != http.StatusUnprocessableEntity || (tc.field != "" && out.Errors[tc.field] == nil) {
			t.Errorf("%s: %d %s, want 422 on %s", tc.name, rec.Code, rec.Body, tc.field)
		}
	}
	// Loopback on any port is fine, as for a tool on someone's own computer.
	d.register(alice, d.acme, map[string]any{"redirect_uris": []string{"http://127.0.0.1/callback"}})
}

// A published version never changes: changing the app makes a new draft, the next version, and publishing makes it
// current, its redirect URIs the client's. Publishing one published already is 409, and the database refuses any
// change to one.
func TestPublishing(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice := session(d.alice, time.Hour)
	app := d.register(alice, d.acme, nil)
	v1 := d.publish(alice, app)
	if v1.Version != "1" || v1.State != "published" || v1.PublishedAt == nil {
		t.Errorf("published: %+v", v1)
	}
	var got App
	rec := d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), map[string]any{"name": "Field Planner 2",
		"redirect_uris": []string{"https://planner.example/v2"}}, &got)
	if rec.Code != 200 || got.Draft == nil || got.Draft.Version != "2" || got.CurrentVersion == nil ||
		got.CurrentVersion.Version != "1" || got.Name != "Field Planner 2" {
		t.Fatalf("changing a published app: %d %s", rec.Code, rec.Body)
	}
	// Nothing in use changed: the client's redirect URIs are still version 1's.
	uris := func() string {
		rows, err := d.pool.Query(t.Context(), `SELECT r.uri FROM apps.redirect_uris r JOIN apps.clients c ON c.id = r.client_id
			WHERE c.client_id = $1 ORDER BY r.uri`, app.ClientID)
		if err != nil {
			t.Fatal(err)
		}
		all, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(all, " ")
	}
	if got := uris(); got != "https://planner.example/callback" {
		t.Errorf("the client's redirect URIs before publishing: %s", got)
	}
	if rec := d.do(alice, http.MethodPatch, "/apps/"+app.ID.String()+"/versions/"+v1.ID.String(),
		map[string]string{"state": "published"}, nil); rec.Code != http.StatusConflict {
		t.Errorf("publishing a published version: %d, want 409", rec.Code)
	}
	d.publish(alice, app)
	if got := uris(); got != "https://planner.example/v2" {
		t.Errorf("the client's redirect URIs after publishing: %s", got)
	}
	if _, err := d.pool.Exec(t.Context(), `UPDATE apps.app_versions SET manifest = manifest || '{"name": "Other"}'
		WHERE id = $1`, v1.ID); err == nil {
		t.Error("a published version changed")
	}
	var versions []AppVersion
	d.do(alice, http.MethodGet, "/apps/"+app.ID.String()+"/versions", nil, &versions)
	if len(versions) != 2 || versions[0].Version != "2" || versions[1].Name != "Field Planner" {
		t.Errorf("versions: %+v", versions)
	}
	if n := d.logged(d.acme, securitylog.AppVersionPublished); n != 2 {
		t.Errorf("acme's log has %d app.version.published, want 2", n)
	}
}

// available is every app workspace's members may install, every page of it, as p: other tests publish public apps
// beside these, so one page may not hold the ones a test looks for.
func (d *devs) available(p auth.Principal, workspace uuid.UUID) []InstallableApp {
	d.t.Helper()
	var all []InstallableApp
	for path := ws(workspace) + "/available-apps?limit=100"; path != ""; {
		var page []InstallableApp
		rec := d.do(p, http.MethodGet, path, nil, &page)
		if rec.Code != http.StatusOK {
			d.t.Fatalf("listing available apps: %d %s", rec.Code, rec.Body)
		}
		all = append(all, page...)
		link := rec.Header().Get("Link")
		path, _, _ = strings.Cut(strings.TrimPrefix(link, "<"+testAPI), ">")
	}
	return all
}
