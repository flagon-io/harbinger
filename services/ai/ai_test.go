package ai_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai"
)

// api is the service's routes against the test database, each request acting as a member of a workspace, as the
// edge makes it from the caller's session and membership.
type api struct {
	t   *testing.T
	mux *http.ServeMux
}

func newAPI(t *testing.T, provider ai.Provider) *api {
	t.Helper()
	svc := ai.New(nil)
	pool := databasetest.Open(t, securitylog.Source(), migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	mux := http.NewServeMux()
	ai.New(pool).WithProvider(provider).Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux}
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
