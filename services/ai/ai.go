// Package ai is the ai service: the models Harbinger calls, the assistant's conversations, what they use, and each
// workspace's AI policy (docs/engineering/assistant.md).
//
// Every model is reached through a Provider, the seam the rest of the service speaks to: Anthropic's through its
// official SDK where the installation brings a key (AI_PROVIDER=anthropic), none where it doesn't, and a scripted
// stand-in in tests. Nothing above the seam names a provider, so another is added without changing it.
package ai

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
)

// Name is the service's name and its schema's.
const Name = "ai"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the ai service.
type Service struct {
	pool     *pgxpool.Pool
	provider Provider
	setups   Setups
	plans    SetupPlans
	keys     *idempotency.Keys
}

// New returns the service, querying through pool as the app role, with no provider until WithProvider gives it one.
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

// WithProvider sets who runs the models, or nil for none: the installation has no assistant, and says so.
func (s *Service) WithProvider(p Provider) *Service {
	s.provider = p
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
		Security: auth.SessionOnly(),
		Summary:  "Get the workspace's AI policy",
		Description: "Whether the workspace's members have the assistant: the workspace's own switch, which its " +
			"owners turn off, and whether it's available now, which also needs the installation to have a model " +
			"provider. Any member may read it.",
	}, s.getPolicy)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-ai-policy", Method: http.MethodPut, Path: policyPath, Tags: tags,
		Security: auth.SessionOnly(),
		Summary:  "Set the workspace's AI policy",
		Description: "Turns the assistant on or off for every member of the workspace. Only its owners may: anyone " +
			"else is 403. Turned off, nothing of the workspace is sent to a model provider. Recorded in the " +
			"workspace's security log.",
	}, s.setPolicy)
	s.registerConversations(api, tags)
	s.registerProposals(api, tags)
}

// policyPath is a workspace's one AI policy.
const policyPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/ai-policy"

// Policy is a workspace's AI policy, as its members see it.
type Policy struct {
	AssistantEnabled   bool           `json:"assistant_enabled" doc:"The workspace's own switch: off when its owners turned the assistant off." example:"true"`
	ProviderConfigured bool           `json:"provider_configured" doc:"Whether the installation has a model provider at all. Without one there's no assistant, whatever the switch says, and onboarding asks its questions as a form." example:"true"`
	AssistantAvailable bool           `json:"assistant_available" doc:"Whether the workspace's members have the assistant now: a provider, and the switch on." example:"true"`
	UpdatedAt          *time.Time     `json:"updated_at" doc:"When an owner last changed it, in UTC, or null for never." example:"2026-12-09T10:00:00Z"`
	UpdatedBy          *typeid.UserID `json:"updated_by" doc:"The owner who last changed it, or null for never."`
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
		AssistantEnabled bool `json:"assistant_enabled" doc:"Whether the workspace's members have the assistant." example:"false"`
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
	if m.Role != auth.RoleOwner {
		return nil, huma.Error403Forbidden("Only the workspace's owners can turn the assistant on or off.")
	}
	var row store.AiPolicy
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).SetPolicy(ctx, store.SetPolicyParams{AssistantEnabled: in.Body.AssistantEnabled,
			UpdatedBy: user})
		return err
	})
	if err != nil {
		return nil, err
	}
	action := securitylog.AssistantTurnedOff
	if row.AssistantEnabled {
		action = securitylog.AssistantTurnedOn
	}
	if err := securitylog.ForWorkspace(ctx, s.pool, m.Workspace, securitylog.Event{Action: action}.By(principal(ctx))); err != nil {
		return nil, err
	}
	return &policyOutput{Body: s.toPolicy(&row)}, nil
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
	return s.toPolicy(row), nil
}

func (s *Service) toPolicy(row *store.AiPolicy) Policy {
	p := Policy{AssistantEnabled: true, ProviderConfigured: s.provider != nil}
	if row != nil {
		at, by := row.UpdatedAt.UTC(), typeid.UserID(row.UpdatedBy)
		p.AssistantEnabled, p.UpdatedAt, p.UpdatedBy = row.AssistantEnabled, &at, &by
	}
	p.AssistantAvailable = p.ProviderConfigured && p.AssistantEnabled
	return p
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
