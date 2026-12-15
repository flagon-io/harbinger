package ai_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// api is the service's routes against the test database, each request acting as a member of a workspace, as the
// edge makes it from the caller's session and membership, with tenants and identity as stand-ins.
type api struct {
	t          *testing.T
	mux        *http.ServeMux
	svc        *ai.Service
	pool       *pgxpool.Pool
	workspaces *workspaces
	outbox     *outbox
}

// newAPI is the service answering with provider as the registry's Anthropic defaults would, or with no models at all
// for nil.
func newAPI(t *testing.T, provider ai.Provider) *api {
	t.Helper()
	var m *ai.Models
	if provider != nil {
		m = ai.StandIn(provider, "anthropic")
	}
	return newAPIWith(t, m)
}

func newAPIWith(t *testing.T, m *ai.Models) *api {
	t.Helper()
	svc := ai.New(nil)
	pool := databasetest.Open(t, append(append([]migrate.Source{securitylog.Source()}, svc.Components()...),
		migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})...)
	a := &api{t: t, mux: http.NewServeMux(), pool: pool,
		workspaces: &workspaces{roles: map[uuid.UUID]string{}, owners: map[uuid.UUID][]uuid.UUID{},
			names: map[uuid.UUID]string{}},
		outbox: &outbox{sent: map[uuid.UUID][]mail.Message{}}}
	a.svc = ai.New(pool).WithModels(m).WithWorkspaces(a.workspaces, a.outbox).WithLayout(mail.PreviewLayout)
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

// workspaces is tenants as the service asks it: each workspace's plan's default model role (fast, as Free's, unless
// a test says otherwise) and its owners.
type workspaces struct {
	mu     sync.Mutex
	roles  map[uuid.UUID]string
	owners map[uuid.UUID][]uuid.UUID
	names  map[uuid.UUID]string
}

func (w *workspaces) Entitlements(_ context.Context, workspace uuid.UUID) (tenantsclient.Entitlements, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	role, ok := w.roles[workspace]
	if !ok {
		role = "fast"
	}
	return tenantsclient.Entitlements{AIDefaultModelRole: role}, nil
}

func (w *workspaces) Roster(_ context.Context, workspace uuid.UUID) (tenantsclient.Roster, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := tenantsclient.Roster{Name: "Acme Supply", Slug: "acme"}
	for _, o := range w.owners[workspace] {
		r.Owners = append(r.Owners, typeid.UserID(o))
	}
	return r, nil
}

// WorkspaceName is the workspace's name, for one named; any other doesn't exist.
func (w *workspaces) WorkspaceName(_ context.Context, workspace uuid.UUID) (name, slug string, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	name, ok := w.names[workspace]
	if !ok {
		return "", "", auth.ErrNoWorkspace
	}
	return name, "slug", nil
}

func (w *workspaces) WorkspaceNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if name, ok := w.names[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

// name makes the workspace exist, named.
func (w *workspaces) name(workspace uuid.UUID, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.names[workspace] = name
}

// plan sets the default model role the workspace's plan gives it.
func (w *workspaces) plan(workspace uuid.UUID, role string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.roles[workspace] = role
}

// owner makes m one of its workspace's owners, to be told about its model.
func (w *workspaces) owner(m member) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.owners[m.workspace] = append(w.owners[m.workspace], m.user)
}

// outbox is identity as the service tells people: what each was sent.
type outbox struct {
	mu   sync.Mutex
	sent map[uuid.UUID][]mail.Message
}

func (o *outbox) Tell(_ context.Context, user uuid.UUID, m mail.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sent[user] = append(o.sent[user], m)
	return nil
}

func (o *outbox) to(user uuid.UUID) []mail.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.sent[user]
}

// member is someone in a workspace, with a role.
type member struct {
	user, workspace uuid.UUID
	role            auth.Role
}

func newMember(workspace uuid.UUID, role auth.Role) member {
	return member{user: uuid.NewV7(), workspace: workspace, role: role}
}

func (m member) context(ctx context.Context) context.Context {
	ctx = auth.WithUser(ctx, m.user)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: m.workspace, Role: m.role})
	// The access the edge would compile from the membership.
	ctx = access.WithAccess(ctx, access.Builtin(m.role))
	return tenancy.WithTenant(ctx, m.workspace)
}

// do sends a request to m's workspace's AI policy, as m.
func (a *api) do(m member, method, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	path := "/workspaces/" + typeid.WorkspaceID(m.workspace).String() + "/ai-policy"
	req := httptest.NewRequestWithContext(m.context(a.t.Context()), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a *api) policy(m member) ai.Policy {
	a.t.Helper()
	rec := a.do(m, http.MethodGet, "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET /ai-policy: %d %s", rec.Code, rec.Body)
	}
	var p ai.Policy
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		a.t.Fatal(err)
	}
	return p
}

// A workspace has the assistant until its owners turn it off; only they may, and turning one workspace's off leaves
// every other's on.
func TestPolicy(t *testing.T) {
	t.Parallel()
	a := newAPI(t, ai.NewScripted())
	first, second := databasetest.NewTenant(), databasetest.NewTenant()
	owner, admin, plain := newMember(first, auth.RoleOwner), newMember(first, auth.RoleAdmin),
		newMember(first, auth.RoleMember)
	other := newMember(second, auth.RoleOwner)

	if p := a.policy(plain); !p.AssistantEnabled || !p.ProviderConfigured || !p.AssistantAvailable ||
		p.UpdatedAt != nil || p.UpdatedBy != nil {
		t.Errorf("a new workspace's policy: %+v, want the assistant on, never changed", p)
	}
	for _, m := range []member{admin, plain} {
		if rec := a.do(m, http.MethodPut, `{"assistant_enabled":false}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s turning it off: %d, want 403", m.role, rec.Code)
		}
	}
	rec := a.do(owner, http.MethodPut, `{"assistant_enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the owner turning it off: %d %s", rec.Code, rec.Body)
	}
	p := a.policy(plain)
	if p.AssistantEnabled || p.AssistantAvailable || p.UpdatedBy == nil || p.UpdatedBy.UUID() != owner.user {
		t.Errorf("after the owner turned it off: %+v", p)
	}
	if p := a.policy(other); !p.AssistantEnabled || p.UpdatedAt != nil {
		t.Errorf("another workspace's policy changed with it: %+v", p)
	}
	if rec := a.do(owner, http.MethodPut, `{"assistant_enabled":true}`); rec.Code != http.StatusOK {
		t.Errorf("the owner turning it on again: %d", rec.Code)
	}
	if p := a.policy(admin); !p.AssistantAvailable {
		t.Errorf("turned on again: %+v", p)
	}
}

// Without a provider there's no assistant, whatever the workspace's switch says.
func TestPolicyWithoutAProvider(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	m := newMember(databasetest.NewTenant(), auth.RoleOwner)
	if p := a.policy(m); !p.AssistantEnabled || p.ProviderConfigured || p.AssistantAvailable {
		t.Errorf("with no provider: %+v, want the switch on and nothing available", p)
	}
}
