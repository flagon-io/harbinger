// Package ai is the ai service: the models Harbinger calls, the assistant's conversations, what they use, and each
// workspace's AI policy (docs/engineering/assistant.md).
//
// The service asks for a model role (fast, standard, deep), never a model: settings map each role to a provider and
// model from the model registry (services/ai/models), and every model is reached through a Provider, the seam the
// rest of the service speaks to. Anthropic's protocol through its official SDK, the OpenAI-compatible protocol that
// self-hosted model servers and AI gateways speak, or none; a scripted stand-in in tests. Nothing above the seam names
// a provider or a model, so either is swapped, or another added, without changing it.
package ai

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Name is the service's name and its schema's.
const Name = "ai"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the ai service.
type Service struct {
	pool      *pgxpool.Pool
	models    *Models
	setups    Setups
	plans     SetupPlans
	workspace Workspaces
	teller    Teller
	layout    mail.Layout
	keys      *idempotency.Keys
	actions   Actions
	billing   Billing
}

// Workspaces is what the service asks tenants about a workspace: its entitlements (its plan's default model role,
// never which plan it's on); its owners, to tell them when their chosen model is deprecated or retires; and, for the
// operators' console, whether it exists and what it's called. The tenants client, wired in cmd/harbinger.
type Workspaces interface {
	Entitlements(ctx context.Context, workspace uuid.UUID) (tenantsclient.Entitlements, error)
	Roster(ctx context.Context, workspace uuid.UUID) (tenantsclient.Roster, error)
	WorkspaceName(ctx context.Context, workspace uuid.UUID) (name, slug string, err error)
	WorkspaceNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Teller emails a person at their primary address, which the service never learns: identity's client. A message's To
// is left empty, for identity to fill.
type Teller interface {
	Tell(ctx context.Context, user uuid.UUID, m mail.Message) error
}

// New returns the service, querying through pool as the app role, with no models until WithModels gives it some.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool, keys: idempotency.New(pool, Name)} }

// WithSetups sets where the assistant reads what's set up in a workspace: the tenants service's client.
func (s *Service) WithSetups(setups Setups) *Service {
	s.setups = setups
	return s
}

// WithSetupPlans sets where the assistant reads the official catalog and a workspace's setup plan, and saves one a
// person confirmed: the apps service's client.
func (s *Service) WithSetupPlans(plans SetupPlans) *Service {
	s.plans = plans
	return s
}

// WithWorkspaces sets where the service reads a workspace's entitlements and owners (the tenants client), and how it
// tells its owners (the identity client).
func (s *Service) WithWorkspaces(w Workspaces, t Teller) *Service {
	s.workspace, s.teller = w, t
	return s
}

// WithLayout sets where the service's emails link to.
func (s *Service) WithLayout(l mail.Layout) *Service {
	s.layout = l
	return s
}

// WithModels sets the installation's models (NewModels), or nil for none: the installation has no AI, and says so.
func (s *Service) WithModels(m *Models) *Service {
	s.models = m
	return s
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// tag is the service's operations' tag in the reference.
const tag = "Assistant"

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: tag, Description: "The assistant a workspace's " +
		"members ask for help, and the workspace's AI policy."})
	tags := []string{tag}
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-ai-policy", Method: http.MethodGet, Path: policyPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "Get the workspace's AI policy",
		Description: "Whether the workspace's members have the assistant (the workspace's own switch, which its " +
			"owners turn off, and whether it's available now, which also needs the installation to have a model " +
			"provider), and the model its metered AI work runs on: its owners' choice, or its plan's default, with " +
			"the choices the installation offers. The onboarding interview runs on the installation's setup " +
			"model, the same for every workspace; the assistant's conversations on the workspace's, each keeping " +
			"the model it started on. Any member may read it.",
	}, s.getPolicy)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-ai-policy", Method: http.MethodPut, Path: policyPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.Permission("ai-policy:manage"),
		Summary: "Set the workspace's AI policy",
		Description: "Turns the assistant on or off for every member of the workspace, chooses the model its " +
			"metered AI work runs on, or both; a field left out keeps its value. Only its owners may: anyone else " +
			"is 403. Turned off, nothing of the workspace is sent to a model provider. The model is a role (fast, " +
			"standard or deep), a model the installation offers as provider:id, or empty for the plan's default, " +
			"which follows the plan when it changes; anything else is 422. Each change is recorded in the " +
			"workspace's security log.",
	}, s.setPolicy)
	s.registerConversations(api, tags)
	s.registerProposals(api, tags)
	s.registerUsage(api, tags)
}

// policyPath is a workspace's one AI policy.
const policyPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/ai-policy"

// Policy is a workspace's AI policy, as its members see it.
type Policy struct {
	AssistantEnabled   bool           `json:"assistant_enabled" doc:"The workspace's own switch: off when its owners turned the assistant off." example:"true"`
	ProviderConfigured bool           `json:"provider_configured" doc:"Whether the installation has a model provider at all. Without one there's no assistant, whatever the switch says, and onboarding asks its questions as a form." example:"true"`
	AssistantAvailable bool           `json:"assistant_available" doc:"Whether the workspace's members have the assistant now: a provider, and the switch on." example:"true"`
	Model              *ModelPolicy   `json:"model" doc:"The models the workspace's AI runs on, and its owners' choice: null where the installation has no model provider."`
	UpdatedAt          *time.Time     `json:"updated_at" doc:"When an owner last changed it, in UTC, or null for never." example:"2026-12-09T10:00:00Z"`
	UpdatedBy          *typeid.UserID `json:"updated_by" doc:"The owner who last changed it, or null for never."`
}

// ModelPolicy is which models a workspace's AI runs on.
type ModelPolicy struct {
	Choice      string        `json:"choice" doc:"The owners' choice for the workspace's metered AI work: a role (fast, standard or deep), a model as provider:id, or empty for the plan's default." example:"standard"`
	DefaultRole string        `json:"default_role" enum:"fast,standard,deep" doc:"The role the workspace's plan defaults to, which metered AI work runs on while the choice is empty." example:"fast"`
	Effective   ModelInfo     `json:"effective" doc:"The model the workspace's AI work runs on now: a new assistant conversation starts on it, and keeps it."`
	Setup       ModelInfo     `json:"setup" doc:"The model the onboarding interview runs on: the installation's, the same for every workspace, free to it."`
	Options     []ModelOption `json:"options" nullable:"false" doc:"What the owners may choose: each role, then each model the installation offers."`
}

// ModelInfo is one model, as the policy shows it.
type ModelInfo struct {
	ID        string  `json:"id" doc:"The model, as provider:id." example:"anthropic:claude-example"`
	Name      string  `json:"name" doc:"Its name." example:"Claude Example"`
	Status    string  `json:"status" enum:"available,deprecated" doc:"Where it is in its life: available, or deprecated, retiring on retires_on." example:"available"`
	RetiresOn *string `json:"retires_on" doc:"The date its provider retires it, as YYYY-MM-DD, or null while it's available." example:"2027-06-30"`
	Priced    bool    `json:"priced" doc:"Whether it has a price, so its use can be billed: false for a model the installation serves itself without one." example:"true"`
}

// ModelOption is one choice.
type ModelOption struct {
	Value string    `json:"value" doc:"What to send as model_choice: a role, or a model as provider:id." example:"standard"`
	Kind  string    `json:"kind" enum:"role,model" doc:"A role, which follows the installation's mapping, or one model." example:"role"`
	Name  string    `json:"name" doc:"Its name." example:"Standard"`
	Model ModelInfo `json:"model" doc:"The model it runs on now."`
}

type policyInput struct {
	httpapi.InWorkspace
}

type policyOutput struct {
	Body Policy
}

type setPolicyInput struct {
	httpapi.InWorkspace
	Body struct {
		AssistantEnabled *bool   `json:"assistant_enabled,omitempty" required:"false" doc:"Whether the workspace's members have the assistant." example:"false"`
		ModelChoice      *string `json:"model_choice,omitempty" required:"false" maxLength:"200" doc:"The model the workspace's metered AI work runs on: a role (fast, standard or deep), a model the installation offers as provider:id, or empty for the plan's default." example:"standard"`
	}
}

func (s *Service) getPolicy(ctx context.Context, _ *policyInput) (*policyOutput, error) {
	p, err := s.policy(ctx)
	if err != nil {
		return nil, err
	}
	return &policyOutput{Body: p}, nil
}

func (s *Service) setPolicy(ctx context.Context, in *setPolicyInput) (*policyOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	user, signedIn := auth.UserFrom(ctx)
	if !ok || !signedIn {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	if !access.Can(ctx, aiclient.ManageAIPolicy) {
		return nil, huma.Error403Forbidden("Only the workspace's owners can change its AI policy.")
	}
	if in.Body.AssistantEnabled == nil && in.Body.ModelChoice == nil {
		return nil, huma.Error422UnprocessableEntity("Say what to change: assistant_enabled, model_choice, or both.")
	}
	if c := in.Body.ModelChoice; c != nil {
		if err := s.checkChoice(*c); err != nil {
			return nil, err
		}
	}
	var events []string
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		if on := in.Body.AssistantEnabled; on != nil {
			if _, err := q.SetPolicy(ctx, store.SetPolicyParams{AssistantEnabled: *on, UpdatedBy: user}); err != nil {
				return err
			}
			events = append(events, map[bool]string{true: securitylog.AssistantTurnedOn,
				false: securitylog.AssistantTurnedOff}[*on])
		}
		if c := in.Body.ModelChoice; c != nil {
			if _, err := q.SetModelChoice(ctx, store.SetModelChoiceParams{ModelChoice: *c,
				UpdatedBy: user}); err != nil {
				return err
			}
			events = append(events, securitylog.AIModelChosen)
			if _, ref, ok := roleOrModel(*c); ok && !ref.IsZero() {
				// A model of its own may be deprecated or retire: its owners are told, and a retired one stops.
				return scheduleLifecycle(ctx, tx, m.Workspace)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, action := range events {
		if err := securitylog.ForWorkspace(ctx, s.pool, m.Workspace,
			securitylog.Event{Action: action}.By(principal(ctx))); err != nil {
			return nil, err
		}
	}
	p, err := s.policy(ctx)
	if err != nil {
		return nil, err
	}
	return &policyOutput{Body: p}, nil
}

// checkChoice refuses a choice the installation doesn't offer: 422, on model_choice.
func (s *Service) checkChoice(choice string) error {
	if choice == "" {
		return nil
	}
	refuse := func(msg string) error {
		return httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.",
			&huma.ErrorDetail{Location: "body.model_choice", Message: msg})
	}
	if s.models == nil {
		return refuse("This installation has no model provider, so there's no model to choose.")
	}
	role, ref, ok := roleOrModel(choice)
	switch {
	case !ok:
		return refuse("Choose a role (fast, standard or deep), or a model as provider:id.")
	case role != "":
		return nil
	}
	if _, offered := s.models.offers(ref); !offered {
		return refuse("This installation doesn't offer " + choice + ".")
	}
	return nil
}

// policy is the context's workspace's policy, its default where its owners never set one.
func (s *Service) policy(ctx context.Context) (Policy, error) {
	var row *store.AiPolicy
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		r, err := store.New(tx).GetPolicy(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		row = &r
		return err
	})
	if err != nil {
		return Policy{}, err
	}
	p := Policy{AssistantEnabled: true, ProviderConfigured: s.models != nil}
	choice := ""
	if row != nil {
		at, by := row.UpdatedAt.UTC(), typeid.UserID(row.UpdatedBy)
		p.AssistantEnabled, p.UpdatedAt, p.UpdatedBy, choice = row.AssistantEnabled, &at, &by, row.ModelChoice
	}
	p.AssistantAvailable = p.ProviderConfigured && p.AssistantEnabled
	if s.models != nil {
		m, _ := auth.MembershipFrom(ctx)
		mp, err := s.modelPolicy(ctx, m.Workspace, choice)
		if err != nil {
			return Policy{}, err
		}
		p.Model = &mp
	}
	return p, nil
}

// modelPolicy is the models a workspace's AI runs on, given its owners' choice.
func (s *Service) modelPolicy(ctx context.Context, workspace uuid.UUID, choice string) (ModelPolicy, error) {
	defaultRole, err := s.defaultRole(ctx, workspace)
	if err != nil {
		return ModelPolicy{}, err
	}
	mp := ModelPolicy{Choice: choice, DefaultRole: string(defaultRole),
		Effective: info(s.models.metered(choice, defaultRole)), Setup: info(s.models.Setup())}
	for _, role := range models.Roles {
		mp.Options = append(mp.Options, ModelOption{Value: string(role), Kind: "role", Name: roleNames[role],
			Model: info(s.models.For(role))})
	}
	for _, m := range s.models.Offered() {
		mp.Options = append(mp.Options, ModelOption{Value: m.Ref().String(), Kind: "model", Name: m.Name,
			Model: info(m)})
	}
	return mp, nil
}

// roleNames are the roles as people read them.
var roleNames = map[models.Role]string{models.Fast: "Fast", models.Standard: "Standard", models.Deep: "Deep"}

// defaultRole is the role the workspace's plan defaults to, read through its entitlements, never its plan; standard
// where tenants doesn't say one there is.
func (s *Service) defaultRole(ctx context.Context, workspace uuid.UUID) (models.Role, error) {
	if s.workspace == nil {
		return "", errors.New("ai: no entitlements to read a workspace's default model role from (WithWorkspaces)")
	}
	e, err := s.workspace.Entitlements(ctx, workspace)
	if err != nil {
		return "", err
	}
	if role := models.Role(e.AIDefaultModelRole); role.Valid() {
		return role, nil
	}
	return models.Standard, nil
}

// metered is the model a workspace's metered AI work runs on: its owners' choice, a role or one model, while the
// installation offers it; otherwise its plan's default role's.
func (m *Models) metered(choice string, defaultRole models.Role) models.Model {
	role, ref, ok := roleOrModel(choice)
	switch {
	case ok && role != "":
		return m.For(role)
	case ok:
		if model, offered := m.offers(ref); offered {
			return model
		}
	}
	return m.For(defaultRole)
}

// info is a model as the policy shows it.
func info(m models.Model) ModelInfo {
	out := ModelInfo{ID: m.Ref().String(), Name: m.Name, Status: string(m.Status), Priced: m.Price != nil}
	if m.RetiresOn != "" {
		out.RetiresOn = new(m.RetiresOn)
	}
	return out
}

// inTenant runs fn in the context's tenant's transaction, and refuses a request acting for none: the tenant is never
// guessed.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// principal is who the request acts for, for the security log.
func principal(ctx context.Context) auth.Principal {
	p, _ := auth.PrincipalFrom(ctx)
	return p
}
