package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// route is a model and the provider that calls it.
type route struct {
	model    models.Model
	provider Provider
}

// Models is how the installation reaches its models (docs/engineering/assistant.md#models-by-role): each role's model
// and provider, the role setup and help run on, and the fallback, every one checked against the model registry when
// the API starts.
type Models struct {
	registry  *models.Registry
	roles     map[models.Role]route
	setup     models.Role
	fallback  *route
	providers map[string]Provider
}

// NewModels resolves the settings against the registry, calling each model through its provider in providers (one
// for each provider a setting names). It fails closed, naming the setting: a role whose model isn't in the registry,
// is retired, doesn't suit the role, or has no provider stops the API from starting; a role left unset takes its
// provider's default, and one with no default is an error too. A deprecated model only warns, with its retirement
// date.
func NewModels(ctx context.Context, cfg config.AI, registry *models.Registry, providers map[string]Provider) (*Models,
	error) {
	m := &Models{registry: registry, roles: map[models.Role]route{}, setup: models.Role(cfg.SetupRole),
		providers: providers}
	if !m.setup.Valid() {
		return nil, fmt.Errorf("AI_SETUP_ROLE %q is not one of %v", cfg.SetupRole, models.Roles)
	}
	for _, role := range models.Roles {
		value, setting := cfg.Model(string(role))
		var model models.Model
		if value == "" {
			d, ok := registry.Default(string(cfg.Provider), role)
			if !ok {
				return nil, fmt.Errorf("%s is not set, and the model registry has no default for %s at %s: set it to "+
					"<provider>:<model>", setting, role, cfg.Provider)
			}
			model = d
		} else {
			found, err := m.lookup(ctx, setting, value)
			if err != nil {
				return nil, err
			}
			if !found.Suits(role) {
				return nil, fmt.Errorf("%s %s doesn't suit the %s role in the model registry (it suits %v)", setting,
					value, role, found.Roles)
			}
			model = found
		}
		r, err := m.route(setting, model)
		if err != nil {
			return nil, err
		}
		m.roles[role] = r
	}
	if cfg.Fallback != "" {
		model, err := m.lookup(ctx, "AI_FALLBACK", cfg.Fallback)
		if err != nil {
			return nil, err
		}
		r, err := m.route("AI_FALLBACK", model)
		if err != nil {
			return nil, err
		}
		m.fallback = &r
	}
	return m, nil
}

// lookup is the registry's model value names, refused if it isn't there or is retired, warned of if it's deprecated.
func (m *Models) lookup(ctx context.Context, setting, value string) (models.Model, error) {
	ref, err := models.ParseRef(value)
	if err != nil {
		return models.Model{}, fmt.Errorf("%s: %w", setting, err)
	}
	model, ok := m.registry.Lookup(ref)
	if !ok {
		return models.Model{}, fmt.Errorf("%s %s is not in the model registry: add it to %s, or to the "+
			"installation's own AI_MODELS_FILE", setting, value, models.FileOf(ref.Provider))
	}
	switch model.Status {
	case models.Retired:
		return models.Model{}, fmt.Errorf("%s %s was retired on %s: choose another model", setting, value,
			model.RetiresOn)
	case models.Deprecated:
		slog.WarnContext(ctx, "a configured model is deprecated: choose another before it retires", "setting",
			setting, "model", value, "retires_on", model.RetiresOn)
	case models.Available:
	}
	return model, nil
}

func (m *Models) route(setting string, model models.Model) (route, error) {
	p, ok := m.providers[model.Provider]
	if !ok {
		return route{}, fmt.Errorf("%s names a model at %s, which has no provider configured", setting,
			model.Provider)
	}
	return route{model: model, provider: p}, nil
}

// StandIn is every role answered by p as though it were the registry's default for that role at provider: for the
// tests and the conformance suite, whose providers are stand-ins.
func StandIn(p Provider, provider string) *Models {
	registry := models.Official()
	m := &Models{registry: registry, roles: map[models.Role]route{}, setup: models.Fast,
		providers: map[string]Provider{provider: p}}
	for _, role := range models.Roles {
		d, ok := registry.Default(provider, role)
		if !ok {
			panic("ai: no default for " + string(role) + " at " + provider)
		}
		m.roles[role] = route{model: d, provider: p}
	}
	return m
}

// WithFallback is m with the fallback model ref, called through p: for tests.
func (m *Models) WithFallback(ref models.Ref, p Provider) *Models {
	model, ok := m.registry.Lookup(ref)
	if !ok {
		panic("ai: no model " + ref.String())
	}
	m.providers[ref.Provider] = p
	m.fallback = &route{model: model, provider: p}
	return m
}

// Setup is the model setup and help conversations run on: the installation's setup role, the same for every
// workspace, whatever its plan, since the installation pays for them.
func (m *Models) Setup() models.Model { return m.roles[m.setup].model }

// For is the model role maps to.
func (m *Models) For(role models.Role) models.Model { return m.roles[role].model }

// callable is the route to the model ref names (<provider>:<model>), if the installation can still call it: in the
// registry, not retired, its provider configured. A conversation's own model is called this way, every turn.
func (m *Models) callable(ref string) (route, bool) {
	parsed, err := models.ParseRef(ref)
	if err != nil {
		return route{}, false
	}
	model, ok := m.registry.Lookup(parsed)
	if !ok || model.Status == models.Retired {
		return route{}, false
	}
	p, ok := m.providers[model.Provider]
	if !ok {
		return route{}, false
	}
	return route{model: model, provider: p}, true
}

// Offered are the models a workspace's owners may choose for its metered AI work: every model of a provider the
// installation calls that isn't retired, by provider, then as the registry lists them.
func (m *Models) Offered() []models.Model {
	var out []models.Model
	for _, model := range m.registry.All() {
		if _, ok := m.providers[model.Provider]; ok && model.Status != models.Retired {
			out = append(out, model)
		}
	}
	return out
}

// Registry is the model registry the installation reads.
func (m *Models) Registry() *models.Registry { return m.registry }

// converse runs one turn on r, and on the fallback if r is unavailable before it said anything: logged with the
// models' names alone, never what was asked. A model that doesn't stream has its text emitted once it's done.
func (s *Service) converse(ctx context.Context, r route, req Request, emit func(string)) (Turn, route, error) {
	turn, emitted, err := callModel(ctx, r, req, emit)
	fb := s.models.fallback
	if errors.Is(err, ErrUnavailable) && !emitted && fb != nil && fb.model.Ref() != r.model.Ref() {
		slog.WarnContext(ctx, "a model is unavailable: trying the fallback", "model", r.model.Ref().String(),
			"fallback", fb.model.Ref().String())
		turn, _, err = callModel(ctx, *fb, req, emit)
		return turn, *fb, err
	}
	return turn, r, err
}

// callModel asks r's provider for a turn with what r's model and its provider both support, and says whether any text was
// emitted.
func callModel(ctx context.Context, r route, req Request, emit func(string)) (Turn, bool, error) {
	req.Model = r.model.ID
	req.Capabilities = r.model.Capabilities.Intersect(r.provider.Supports())
	req.MaxOutputTokens = r.model.MaxOutputTokens
	emitted := false
	turn, err := r.provider.Converse(ctx, req, func(text string) {
		emitted = true
		emit(text)
	})
	if err == nil && !emitted {
		// Not streamed: the reply's text, whole, as it arrived.
		for _, b := range turn.Blocks {
			if b.Text != "" {
				emit(b.Text)
				emitted = true
			}
		}
	}
	return turn, emitted, err
}

// priced is what a turn on r used, costed from the registry's prices for the model that answered (which a provider's
// own fallback may make another than the one asked), and whether it could be: a model without a price is recorded
// unpriced, never billed at zero, and logged.
func (s *Service) priced(ctx context.Context, r route, u Usage) (provider, model string, cost int64, ok bool) {
	model = u.Model
	if model == "" {
		model = r.model.ID
	}
	ref := models.Ref{Provider: r.model.Provider, ID: model}
	if found, known := s.models.registry.Lookup(ref); known {
		cost, ok = found.Cost(models.Tokens{Input: u.InputTokens, Output: u.OutputTokens,
			CacheRead: u.CacheReadTokens, CacheWrite: u.CacheWriteTokens})
	}
	if !ok {
		slog.WarnContext(ctx, "a model answered that has no price in the model registry: its usage is recorded "+
			"unpriced", "model", ref.String())
	}
	return ref.Provider, model, cost, ok
}

// roleOrModel is a workspace's choice, read: a role, a model's ref, or neither (its plan's default).
func roleOrModel(choice string) (models.Role, models.Ref, bool) {
	if role := models.Role(choice); role.Valid() {
		return role, models.Ref{}, true
	}
	ref, err := models.ParseRef(choice)
	return "", ref, err == nil
}

// offers says whether the installation offers ref for a workspace to choose.
func (m *Models) offers(ref models.Ref) (models.Model, bool) {
	i := slices.IndexFunc(m.Offered(), func(o models.Model) bool { return o.Ref() == ref })
	if i < 0 {
		return models.Model{}, false
	}
	return m.Offered()[i], true
}
