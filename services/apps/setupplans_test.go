package apps

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
)

// A workspace's setup plan: its owners and admins save it, any member reads it, another workspace's people never see
// it; one the catalog can't have is 422; each save is in the workspace's log.
func TestSetupPlans(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, carol, bob := session(d.alice, time.Hour), session(d.carol, time.Hour), session(d.bob, time.Hour)
	plan := ws(d.acme) + "/setup-plan"

	if rec := d.do(alice, http.MethodGet, plan, nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("before one's saved: %d, want 404", rec.Code)
	}
	fieldService := map[string]any{"start": "bundles", "bundles": []string{"field-service"},
		"apps": []string{"connectors"}, "source": "form",
		"answers": map[string]any{"activities": []string{"on-site"}, "size": "small", "today": "spreadsheets",
			"keeps": []string{"accounting"}, "description": "We install and service heat pumps."}}
	var saved SetupPlan
	if rec := d.do(alice, http.MethodPut, plan, fieldService, &saved); rec.Code != http.StatusOK ||
		saved.Start != "bundles" || !slices.Equal(saved.Bundles, []string{"field-service"}) ||
		saved.Answers.Description == "" || saved.SavedBy.UUID() != d.alice || saved.Source != "form" {
		t.Fatalf("an owner saving it: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(carol, http.MethodPut, plan, fieldService, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a member saving it: %d, want 403", rec.Code)
	}
	var read SetupPlan
	if rec := d.do(carol, http.MethodGet, plan, nil, &read); rec.Code != http.StatusOK ||
		!slices.Equal(read.Apps, []string{"connectors"}) {
		t.Errorf("a member reading it: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(bob, http.MethodGet, plan, nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's owner: %d, want 404", rec.Code)
	}
	if rec := d.do(bob, http.MethodGet, ws(d.globex)+"/setup-plan", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("globex, which saved none: %d, want 404", rec.Code)
	}

	core := map[string]any{"start": "core", "bundles": []string{}, "apps": []string{}, "source": "form",
		"answers": map[string]any{}}
	if rec := d.do(alice, http.MethodPut, plan, core, &saved); rec.Code != http.StatusOK || saved.Start != "core" {
		t.Errorf("replacing it with the core: %d %s", rec.Code, rec.Body)
	}
	for name, body := range map[string]map[string]any{
		"core, with a bundle": {"start": "core", "bundles": []string{"crm"}, "apps": []string{}, "source": "form",
			"answers": map[string]any{}},
		"bundles, with none": {"start": "bundles", "bundles": []string{}, "apps": []string{}, "source": "form",
			"answers": map[string]any{}},
		"a bundle there isn't": {"start": "bundles", "bundles": []string{"mining"}, "apps": []string{},
			"source": "form", "answers": map[string]any{}},
		"an app there isn't": {"start": "bundles", "bundles": []string{}, "apps": []string{"teleporter"},
			"source": "form", "answers": map[string]any{}},
		"an answer there isn't": {"start": "core", "bundles": []string{}, "apps": []string{}, "source": "form",
			"answers": map[string]any{"size": "galactic"}},
	} {
		if rec := d.do(alice, http.MethodPut, plan, body, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", name, rec.Code)
		}
	}
	if n := d.logged(d.acme, securitylog.SetupPlanSaved); n != 2 {
		t.Errorf("acme's log: %d saves, want 2", n)
	}
	if n := d.logged(d.globex, securitylog.SetupPlanSaved); n != 0 {
		t.Errorf("globex's log: %d saves, want none", n)
	}
}

// The recommendation is the catalog's, for any member; an answer it doesn't offer is 422; outside the workspace, 404.
func TestSetupRecommendations(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	path := ws(d.acme) + "/setup-recommendations"
	answers := map[string]any{"activities": []string{"support"}, "size": "small", "today": "other-software",
		"keeps": []string{}, "description": ""}
	var got Recommendation
	if rec := d.do(session(d.carol, time.Hour), http.MethodPost, path, answers, &got); rec.Code != http.StatusOK ||
		len(got.Bundles) != 1 || got.Bundles[0].Slug != "service-desk" || len(got.Apps) != 1 ||
		got.Apps[0].Slug != "import-export" {
		t.Errorf("a member asking: %d %s", rec.Code, rec.Body)
	}
	answers["activities"] = []string{"mining"}
	if rec := d.do(session(d.alice, time.Hour), http.MethodPost, path, answers, nil); rec.Code != 422 {
		t.Errorf("an activity there isn't: %d, want 422", rec.Code)
	}
	if rec := d.do(session(d.bob, time.Hour), http.MethodPost, path, answers, nil); rec.Code != 404 {
		t.Errorf("another workspace's owner: %d, want 404", rec.Code)
	}
}

// Through the client, as the assistant calls it: the catalog, its recommendation, and the plan, read and saved as a
// person by the role the service finds them in, never one the caller says.
func TestSetupThroughTheClient(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	svc := New(d.pool).WithPeople(d.roster, &letters{})
	c := appsclient.New(rpc.InProcess("apps", svc.Internal(), servicetoken.Ephemeral()))
	ctx := t.Context()

	raw, err := c.Catalog(ctx)
	var catalog Catalog
	if err != nil || json.Unmarshal(raw, &catalog) != nil || len(catalog.Bundles) != len(Official.Bundles) {
		t.Fatalf("the catalog: %v", err)
	}
	raw, err = c.Recommend(ctx, jsontext.Value(`{"activities":["bookings"],"size":"solo","today":"paper","keeps":[],"description":""}`))
	var rec Recommendation
	if err != nil || json.Unmarshal(raw, &rec) != nil || len(rec.Bundles) != 1 || rec.Bundles[0].Slug != "appointments" {
		t.Errorf("a recommendation: %s, %v", raw, err)
	}
	var refused *appsclient.RefusedError
	if _, err := c.Recommend(ctx, jsontext.Value(`{"activities":["mining"]}`)); !errors.As(err, &refused) ||
		refused.Status != 422 {
		t.Errorf("an activity there isn't: %v", err)
	}

	if _, err := c.SetupPlan(ctx, d.acme); !errors.Is(err, appsclient.ErrNoPlan) {
		t.Errorf("before one's saved: %v", err)
	}
	plan := jsontext.Value(`{"start":"bundles","bundles":["appointments"],"apps":[],"source":"assistant",` +
		`"answers":{"activities":["bookings"],"size":"solo","today":"paper","keeps":[],"description":""}}`)
	if _, err := c.SaveSetupPlan(ctx, d.carol, d.acme, plan); !errors.As(err, &refused) || refused.Status != 403 {
		t.Errorf("a member saving it: %v, want 403", err)
	}
	if _, err := c.SaveSetupPlan(ctx, d.bob, d.acme, plan); !errors.Is(err, auth.ErrNoWorkspace) {
		t.Errorf("another workspace's owner saving it: %v", err)
	}
	if _, err := c.SaveSetupPlan(ctx, d.alice, d.acme, jsontext.Value(`{"start":"core","bundles":["crm"]}`)); !errors.As(err, &refused) ||
		refused.Status != 422 {
		t.Errorf("a plan the catalog can't have: %v", err)
	}
	raw, err = c.SaveSetupPlan(ctx, d.alice, d.acme, plan)
	var saved SetupPlan
	if err != nil || json.Unmarshal(raw, &saved) != nil || saved.Source != "assistant" || saved.SavedBy.UUID() != d.alice {
		t.Fatalf("the owner saving it: %s, %v", raw, err)
	}
	if raw, err = c.SetupPlan(ctx, d.acme); err != nil || json.Unmarshal(raw, &saved) != nil ||
		!slices.Equal(saved.Bundles, []string{"appointments"}) {
		t.Errorf("reading it: %s, %v", raw, err)
	}
	if _, err := c.SetupPlan(ctx, d.globex); !errors.Is(err, appsclient.ErrNoPlan) {
		t.Errorf("globex's: %v, want none", err)
	}
	if n := d.logged(d.acme, securitylog.SetupPlanSavedWithAssistant); n != 1 {
		t.Errorf("acme's log: %d saves with the assistant, want 1", n)
	}
}
