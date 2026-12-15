package apps

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// A workspace's setup plan (docs/engineering/assistant.md#the-plan): what it chose to start with, the bundles and
// apps of the official catalog or the core alone, the answers it came from, who saved it and how. Kept and shown;
// installing comes through installations once Harbinger's own apps exist, and nothing here pretends to install.

const (
	recommendationsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/setup-recommendations"
	setupPlanPath       = "/workspaces/{" + httpapi.WorkspaceParam + "}/setup-plan"
)

// SetupPlan is a workspace's setup plan.
type SetupPlan struct {
	Start   string        `json:"start" enum:"bundles,core" doc:"What it starts with: bundles and apps of the official catalog, or the core alone." example:"bundles"`
	Bundles []string      `json:"bundles" nullable:"false" doc:"The bundles chosen, by slug: none when it starts from the core." example:"[\"field-service\"]"`
	Apps    []string      `json:"apps" nullable:"false" doc:"Apps chosen beside them, by slug." example:"[\"connectors\"]"`
	Answers Answers       `json:"answers" doc:"The answers it came from."`
	Source  string        `json:"source" enum:"assistant,form" doc:"How it was made: through the assistant's interview, or the form." example:"form"`
	SavedBy typeid.UserID `json:"saved_by" doc:"Who saved it: the person, also when the assistant proposed it."`
	SavedAt time.Time     `json:"saved_at" doc:"When, in UTC." example:"2026-12-10T10:00:00Z"`
}

// PlanInput is a plan as it's saved.
type PlanInput struct {
	Start   string   `json:"start" enum:"bundles,core" doc:"bundles, with at least one bundle or app chosen; or core, with none." example:"bundles"`
	Bundles []string `json:"bundles" maxItems:"20" uniqueItems:"true" nullable:"false" doc:"The bundles chosen, by slug." example:"[\"field-service\"]"`
	Apps    []string `json:"apps" maxItems:"50" uniqueItems:"true" nullable:"false" doc:"Apps chosen beside them, by slug." example:"[\"connectors\"]"`
	Answers Answers  `json:"answers" doc:"The answers it came from."`
	Source  string   `json:"source" enum:"assistant,form" doc:"How it was made. Through the assistant, it's saved when the person confirms the assistant's proposal." example:"form"`
}

func (s *Service) registerSetup(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Setup", Description: "The official catalog of " +
		"Harbinger's apps and bundles, what it recommends for a business, and the plan a workspace starts with."})
	tags := []string{"Setup"}
	huma.Register(api, huma.Operation{
		OperationID: "create-setup-recommendation", Method: http.MethodPost, Path: recommendationsPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "Recommend a setup",
		Description: "The official catalog's recommendation for the interview's answers: the bundles that fit, best " +
			"first, at most three, and apps beside them, each with a one-line reason. Deterministic, from the " +
			"catalog's own data: the same answers get the same recommendation, with the assistant or without it. " +
			"Starting from the core is always an equal choice. Changes nothing; any member may ask. An answer the " +
			"catalog doesn't offer is 422.",
	}, s.recommend)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-setup-plan", Method: http.MethodGet, Path: setupPlanPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary:     "Get the workspace's setup plan",
		Description: "What the workspace chose to start with. Any member may read it. 404 until one is saved.",
	}, s.getPlan)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-setup-plan", Method: http.MethodPut, Path: setupPlanPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.Permission("apps:manage"),
		Summary: "Save the workspace's setup plan",
		Description: "Saves what the workspace starts with, replacing any plan it had: its owners and admins only " +
			"(403 for anyone else). Bundles and apps are the official catalog's, by slug; one it doesn't have is " +
			"422. Nothing is installed: the plan is kept, and shown on the workspace's overview. Recorded in the " +
			"workspace's security log.",
	}, s.putPlan)
}

type recommendInput struct {
	httpapi.InWorkspace
	Body Answers
}

type recommendOutput struct{ Body Recommendation }

func (s *Service) recommend(ctx context.Context, in *recommendInput) (*recommendOutput, error) {
	if _, ok := auth.MembershipFrom(ctx); !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	if field, problem := Official.CheckAnswers(in.Body); field != "" {
		return nil, invalid("body."+field, problem)
	}
	return &recommendOutput{Body: Official.Recommend(in.Body)}, nil
}

type planInput struct{ httpapi.InWorkspace }

type planOutput struct{ Body SetupPlan }

type putPlanInput struct {
	httpapi.InWorkspace
	Body PlanInput
}

func (s *Service) getPlan(ctx context.Context, _ *planInput) (*planOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	plan, err := s.plan(ctx, m.Workspace)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("The workspace has no setup plan yet.")
	}
	if err != nil {
		return nil, err
	}
	return &planOutput{Body: plan}, nil
}

func (s *Service) putPlan(ctx context.Context, in *putPlanInput) (*planOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	user, signedIn := auth.UserFrom(ctx)
	if !ok || !signedIn {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	plan, err := s.savePlan(ctx, m.Workspace, user, access.Can(ctx, tenantsclient.ManageApps), in.Body)
	if err != nil {
		return nil, err
	}
	return &planOutput{Body: plan}, nil
}

// savePlan checks a plan and saves it for the workspace, as user, who must manage its apps (apps:manage).
func (s *Service) savePlan(ctx context.Context, workspace, user uuid.UUID, manages bool, in PlanInput) (SetupPlan,
	error) {
	if !manages {
		return SetupPlan{}, huma.Error403Forbidden("Only the workspace's owners and admins save its setup plan.")
	}
	if err := checkPlan(in); err != nil {
		return SetupPlan{}, err
	}
	answers, err := json.Marshal(in.Answers.normal())
	if err != nil {
		return SetupPlan{}, err
	}
	action := securitylog.SetupPlanSaved
	if in.Source == "assistant" {
		action = securitylog.SetupPlanSavedWithAssistant
	}
	var row store.AppsSetupPlan
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).PutSetupPlan(ctx, store.PutSetupPlanParams{Start: in.Start, Bundles: nonNil(in.Bundles),
			Apps: nonNil(in.Apps), Answers: answers, Source: in.Source, SavedBy: user})
		if err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{Action: action, User: user})
	})
	if err != nil {
		return SetupPlan{}, err
	}
	return toPlan(row)
}

// checkPlan refuses a plan the catalog can't have: 422, naming the field.
func checkPlan(in PlanInput) error {
	if field, problem := Official.CheckAnswers(in.Answers); field != "" {
		return invalid("body.answers."+field, problem)
	}
	for _, b := range in.Bundles {
		if !slices.ContainsFunc(Official.Bundles, func(x Bundle) bool { return x.Slug == b }) {
			return invalid("body.bundles", "\""+b+"\" isn't one of the official catalog's bundles")
		}
	}
	for _, a := range in.Apps {
		if !slices.ContainsFunc(Official.Apps, func(x CatalogApp) bool { return x.Slug == a }) {
			return invalid("body.apps", "\""+a+"\" isn't one of the official catalog's apps")
		}
	}
	chose := len(in.Bundles)+len(in.Apps) > 0
	switch {
	case in.Start == "core" && chose:
		return invalid("body.start", "is core: choose no bundles or apps with it")
	case in.Start == "bundles" && !chose:
		return invalid("body.start", "is bundles: choose at least one bundle or app, or start from the core")
	}
	return nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// plan is the workspace's setup plan, or pgx.ErrNoRows for none.
func (s *Service) plan(ctx context.Context, workspace uuid.UUID) (SetupPlan, error) {
	var row store.AppsSetupPlan
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).SetupPlan(ctx)
		return err
	})
	if err != nil {
		return SetupPlan{}, err
	}
	return toPlan(row)
}

func toPlan(row store.AppsSetupPlan) (SetupPlan, error) {
	p := SetupPlan{Start: row.Start, Bundles: nonNil(row.Bundles), Apps: nonNil(row.Apps), Source: row.Source,
		SavedBy: typeid.UserID(row.SavedBy), SavedAt: row.SavedAt.UTC()}
	if err := json.Unmarshal(row.Answers, &p.Answers); err != nil {
		return SetupPlan{}, err
	}
	p.Answers = p.Answers.normal()
	return p, nil
}

// normal is a with its lists empty rather than missing.
func (a Answers) normal() Answers {
	a.Activities, a.Keeps = nonNil(a.Activities), nonNil(a.Keeps)
	return a
}

// The internal endpoints for the assistant (services/ai), through the client: the catalog, its recommendation, and
// the plan, read and saved as a person, whose role is found here, never taken from the caller.

func (s *Service) catalogEndpoint(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, Official)
}

func (s *Service) recommendationsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in Answers
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 8<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if field, _ := Official.CheckAnswers(in); field != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, Official.Recommend(in))
}

func (s *Service) setupPlanLookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.SetupPlanLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	plan, err := s.plan(r.Context(), in.Workspace.UUID())
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		slog.ErrorContext(r.Context(), "reading a setup plan", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		writeJSON(w, http.StatusOK, plan)
	}
}

func (s *Service) setupPlansEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.SetupPlanSave
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil ||
		in.User.IsZero() || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var plan PlanInput
	if err := json.Unmarshal(in.Plan, &plan); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	ctx := r.Context()
	if s.members == nil {
		slog.ErrorContext(ctx, "saving a setup plan", "error", errNoPeople.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	m, err := s.members.Membership(ctx, in.User.UUID(), in.Workspace.UUID())
	if errors.Is(err, auth.ErrNoWorkspace) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err == nil {
		var saved SetupPlan
		// No edge compiled this request's access: compile the membership's here, as the edge would.
		manages := access.Builtin(m.Role).Holds(tenantsclient.ManageApps)
		if saved, err = s.savePlan(ctx, in.Workspace.UUID(), in.User.UUID(), manages, plan); err == nil {
			writeJSON(w, http.StatusOK, saved)
			return
		}
	}
	if se, ok := errors.AsType[huma.StatusError](err); ok {
		w.WriteHeader(se.GetStatus())
		return
	}
	slog.ErrorContext(ctx, "saving a setup plan", "error", err.Error())
	w.WriteHeader(http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}
