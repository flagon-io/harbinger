package ai_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// aging is a model the installation adds to the registry (as AI_MODELS_FILE would), at each point in its life.
func aging(t *testing.T, status, retiresOn string) *ai.Models {
	t.Helper()
	date := ""
	if retiresOn != "" {
		date = `, "retires_on": "` + retiresOn + `"`
	}
	registry, err := models.Load([]byte(`{"provider": "anthropic", "models": [{"id": "house-aging",
		"name": "House Aging", "roles": ["standard"], "capabilities": {"streaming": true, "strict_tools": true,
		"thinking": "none", "effort": false, "prompt_caching": false, "server_fallback": false},
		"context_tokens": 100000, "max_output_tokens": 10000,
		"price": {"input": "1", "output": "2", "cache_read": "0.1", "cache_write": "1"},
		"status": "` + status + `"` + date + `}]}`))
	if err != nil {
		t.Fatal(err)
	}
	m, err := ai.NewModels(t.Context(), config.AI{Provider: config.AIAnthropic, SetupRole: "fast"}, registry,
		map[string]ai.Provider{"anthropic": ai.NewScripted()})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// logged counts action's entries in the workspace's security log.
func (a *api) logged(workspace uuid.UUID, action string) int {
	a.t.Helper()
	var n int
	if err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(a.t.Context(), `SELECT count(*) FROM securitylog.workspace_events WHERE action = $1`,
			action).Scan(&n)
	}); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// on is the service, on the same database and stand-ins, with other models: the registry a later deploy carries.
func (a *api) on(m *ai.Models) *api {
	b := *a
	b.mux = http.NewServeMux()
	b.svc = ai.New(a.pool).WithModels(m).WithWorkspaces(a.workspaces, a.outbox).WithLayout(mail.PreviewLayout)
	b.svc.Register(httpapi.New(b.mux, "", config.Sites{}))
	return &b
}

// Metered AI work runs on the plan's default role, read through the workspace's entitlements, until its owners
// choose a role or a model the installation offers; only they may, a choice outside what's offered is 422, and one
// workspace's choice is never another's. Setup and help stay on the installation's setup role whatever's chosen.
func TestModelChoice(t *testing.T) {
	t.Parallel()
	a := newAPIWith(t, aging(t, "available", ""))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	owner, admin := newMember(acme, auth.RoleOwner), newMember(acme, auth.RoleAdmin)
	other := newMember(globex, auth.RoleOwner)
	a.workspaces.plan(globex, "standard") // Pay as you go's default; acme is on Free's, fast

	fast, standard := a.policy(owner).Model, a.policy(other).Model
	if fast == nil || fast.Choice != "" || fast.DefaultRole != "fast" || fast.Effective.ID != fast.Options[0].Model.ID {
		t.Fatalf("a workspace on fast's default: %+v", fast)
	}
	if standard.DefaultRole != "standard" || standard.Effective.ID != standard.Options[1].Model.ID ||
		standard.Setup.ID != fast.Setup.ID {
		t.Errorf("a workspace on standard's default: %+v; setup is the installation's, the same for both", standard)
	}
	deep := fast.Options[2].Model.ID
	var offered bool
	for _, o := range fast.Options {
		offered = offered || o.Value == "anthropic:house-aging" && o.Kind == "model"
	}
	if !offered {
		t.Errorf("the installation's own model isn't offered: %+v", fast.Options)
	}

	for _, body := range []string{`{"model_choice":"smart"}`, `{"model_choice":"anthropic:nowhere"}`,
		`{"model_choice":"elsewhere:house-aging"}`, `{}`} {
		if rec := a.do(owner, http.MethodPut, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", body, rec.Code)
		}
	}
	if rec := a.do(admin, http.MethodPut, `{"model_choice":"deep"}`); rec.Code != http.StatusForbidden {
		t.Errorf("an admin choosing: %d, want 403", rec.Code)
	}
	if rec := a.do(owner, http.MethodPut, `{"model_choice":"deep"}`); rec.Code != http.StatusOK {
		t.Fatalf("choosing a role: %d %s", rec.Code, rec.Body)
	}
	if p := a.policy(admin); p.Model.Choice != "deep" || p.Model.Effective.ID != deep || !p.AssistantEnabled {
		t.Errorf("after choosing deep: %+v; the switch is untouched", p.Model)
	}
	if rec := a.do(owner, http.MethodPut, `{"model_choice":"anthropic:house-aging"}`); rec.Code != http.StatusOK {
		t.Fatalf("choosing a model: %d %s", rec.Code, rec.Body)
	}
	if p := a.policy(owner); p.Model.Effective.ID != "anthropic:house-aging" {
		t.Errorf("after choosing a model: %+v", p.Model)
	}
	if p := a.policy(other); p.Model.Choice != "" || p.Model.Effective.ID != standard.Effective.ID {
		t.Errorf("the other workspace's choice changed with it: %+v", p.Model)
	}
	if n := a.logged(acme, securitylog.AIModelChosen); n != 2 {
		t.Errorf("%d choices logged, want 2", n)
	}
	if n := a.logged(globex, securitylog.AIModelChosen); n != 0 {
		t.Errorf("%d choices logged in the other workspace", n)
	}
	// Empty goes back to the plan's default, which follows the plan: moved to standard's, it runs there.
	if rec := a.do(owner, http.MethodPut, `{"model_choice":""}`); rec.Code != http.StatusOK {
		t.Fatalf("back to the default: %d", rec.Code)
	}
	a.workspaces.plan(acme, "standard")
	if p := a.policy(owner); p.Model.Choice != "" || p.Model.Effective.ID != standard.Effective.ID {
		t.Errorf("on the default, after the plan changed: %+v", p.Model)
	}
}

// A chosen model's life: deprecated, the owners are told once, with its date; retired, the choice is cleared so the
// plan's default applies, the owners are told, and it's in the security log. A workspace that chose a role is never
// touched.
func TestModelLifecycle(t *testing.T) {
	t.Parallel()
	a := newAPIWith(t, aging(t, "available", ""))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	owner, admin := newMember(acme, auth.RoleOwner), newMember(acme, auth.RoleAdmin)
	other := newMember(globex, auth.RoleOwner)
	a.workspaces.owner(owner)
	a.workspaces.owner(other)
	if rec := a.do(owner, http.MethodPut, `{"model_choice":"anthropic:house-aging"}`); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := a.do(other, http.MethodPut, `{"model_choice":"standard"}`); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	now := time.Date(2027, time.January, 4, 9, 0, 0, 0, time.UTC)

	if got, err := a.svc.CheckModel(t.Context(), acme, now); err != nil || got != ai.ModelCurrent {
		t.Errorf("an available model: %s %v", got, err)
	}
	deprecated := a.on(aging(t, "deprecated", "2027-06-30"))
	for i, want := range []ai.ModelCheck{ai.ModelNoticed, ai.ModelCurrent} {
		if got, err := deprecated.svc.CheckModel(t.Context(), acme, now); err != nil || got != want {
			t.Errorf("deprecated, check %d: %s %v, want %s", i, got, err, want)
		}
	}
	sent := a.outbox.to(owner.user)
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "2027-06-30") || !strings.Contains(sent[0].Text, "House Aging") {
		t.Fatalf("told of the deprecation: %+v", sent)
	}
	if p := deprecated.policy(admin); p.Model.Effective.ID != "anthropic:house-aging" ||
		p.Model.Effective.Status != "deprecated" || p.Model.Effective.RetiresOn == nil {
		t.Errorf("still running on it until it retires: %+v", p.Model.Effective)
	}

	retired := a.on(aging(t, "retired", "2027-06-30"))
	if got, err := retired.svc.CheckModel(t.Context(), acme, now); err != nil || got != ai.ModelFellBack {
		t.Errorf("retired: %s %v", got, err)
	}
	p := retired.policy(owner)
	if p.Model.Choice != "" || p.Model.Effective.ID != p.Model.Options[0].Model.ID {
		t.Errorf("after it retired: %+v, want the plan's default", p.Model)
	}
	if n := retired.logged(acme, securitylog.AIModelRetired); n != 1 {
		t.Errorf("%d retirements logged", n)
	}
	if sent := a.outbox.to(owner.user); len(sent) != 2 || !strings.Contains(sent[1].Subject, "retired") {
		t.Errorf("told of the retirement: %+v", sent)
	}
	if _, err := retired.svc.CheckModel(t.Context(), globex, now); err == nil {
		t.Error("a workspace that chose a role had a model looked over")
	}
	if len(a.outbox.to(other.user)) != 0 || retired.logged(globex, securitylog.AIModelRetired) != 0 {
		t.Error("the other workspace's owner was told, or its log written")
	}
	if p := retired.policy(other); p.Model.Choice != "standard" {
		t.Errorf("the other workspace's choice: %+v", p.Model)
	}
}
