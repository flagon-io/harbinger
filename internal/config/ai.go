package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// AIProvider is who runs the models the ai service calls, or no one.
type AIProvider string

// The providers, every one there is.
const (
	// AINone runs with no models at all: no assistant, and the onboarding's interview is a short form. What a
	// self-hosted installation gets unless it brings a key.
	AINone AIProvider = "none"
	// AIAnthropic calls Anthropic's models through its official SDK, with the installation's own key, at Anthropic's
	// API or a gateway that speaks its protocol (ANTHROPIC_BASE_URL).
	AIAnthropic AIProvider = "anthropic"
	// AIOpenAICompatible calls any server that speaks the OpenAI-compatible chat completions protocol, at AI_BASE_URL
	// with AI_API_KEY: a model server the installation runs itself, or an AI gateway.
	AIOpenAICompatible AIProvider = "openai-compatible"
)

// aiProviders are the providers that call models: every one but none.
var aiProviders = []AIProvider{AIAnthropic, AIOpenAICompatible}

// AIModelSettings are the settings mapping each model role to a provider and model, as <provider>:<model>, by role.
var AIModelSettings = map[string]string{"fast": "AI_MODEL_FAST", "standard": "AI_MODEL_STANDARD", "deep": "AI_MODEL_DEEP"}

// AI is how the installation reaches its models, if it does. Which models it calls is checked against the model
// registry (services/ai/models) when the API starts, since settings can't know the registry: here, only that each
// setting is well formed and every provider named has what it needs.
type AI struct {
	// Provider is the installation's provider: whose defaults the roles take where no AI_MODEL_* says otherwise. None
	// is no AI at all, whatever else is set.
	Provider AIProvider
	// AnthropicAPIKey is the key Anthropic is called with (ANTHROPIC_API_KEY). Never printed.
	AnthropicAPIKey string
	// AnthropicBaseURL is where Anthropic's protocol is spoken (ANTHROPIC_BASE_URL): unset for Anthropic's own API, a
	// gateway that speaks it, or a stand-in in tests.
	AnthropicBaseURL string
	// BaseURL is the OpenAI-compatible server (AI_BASE_URL), its path included where it serves under one (…/v1).
	BaseURL string
	// APIKey is the key the OpenAI-compatible server is called with (AI_API_KEY). Never printed.
	APIKey string
	// ModelFast, ModelStandard and ModelDeep map each role to a model as <provider>:<model> (AI_MODEL_FAST,
	// AI_MODEL_STANDARD, AI_MODEL_DEEP); empty takes the provider's default from the registry.
	ModelFast, ModelStandard, ModelDeep string
	// SetupRole is the role setup and help conversations run on (AI_SETUP_ROLE), fast unless it says otherwise: the
	// same for every workspace, since the installation pays for them.
	SetupRole string
	// Fallback is the model tried when the one a role maps to is unavailable (AI_FALLBACK), as <provider>:<model>, or
	// empty for none.
	Fallback string
	// ModelsFile is a file of models the installation adds to the registry (AI_MODELS_FILE): those it serves itself,
	// in the registry's own form.
	ModelsFile string
}

// On says whether the installation has a model to call at all.
func (a AI) On() bool { return a.Provider != AINone && a.Provider != "" }

// Model is the setting for role, and its name.
func (a AI) Model(role string) (value, setting string) {
	switch role {
	case "fast":
		return a.ModelFast, AIModelSettings[role]
	case "standard":
		return a.ModelStandard, AIModelSettings[role]
	case "deep":
		return a.ModelDeep, AIModelSettings[role]
	}
	return "", ""
}

// LoadAI reads the AI settings. It fails closed: outside local, AI_PROVIDER must say which, none included, so AI is
// never on or off because nobody set it; every provider any setting names needs its key, checked only for being set,
// never printed; and every model setting must be <provider>:<model> with a provider there is. Locally, unset is none.
func LoadAI(getenv func(string) string, env Env) (AI, error) {
	value, err := LocalDefault(getenv, env, "AI_PROVIDER", string(AINone))
	if err != nil {
		return AI{}, err
	}
	provider := AIProvider(value)
	if provider == AINone {
		return AI{Provider: AINone}, nil
	}
	if !slices.Contains(aiProviders, provider) {
		return AI{}, fmt.Errorf("AI_PROVIDER %q is not one of %s, %s or %s", value, AINone, AIAnthropic,
			AIOpenAICompatible)
	}
	a := AI{Provider: provider, AnthropicAPIKey: getenv("ANTHROPIC_API_KEY"),
		AnthropicBaseURL: getenv("ANTHROPIC_BASE_URL"), BaseURL: getenv("AI_BASE_URL"), APIKey: getenv("AI_API_KEY"),
		ModelFast: getenv("AI_MODEL_FAST"), ModelStandard: getenv("AI_MODEL_STANDARD"),
		ModelDeep: getenv("AI_MODEL_DEEP"), SetupRole: getenv("AI_SETUP_ROLE"), Fallback: getenv("AI_FALLBACK"),
		ModelsFile: getenv("AI_MODELS_FILE")}
	if a.SetupRole == "" {
		a.SetupRole = "fast"
	}
	if _, ok := AIModelSettings[a.SetupRole]; !ok {
		return AI{}, fmt.Errorf("AI_SETUP_ROLE %q is not one of fast, standard or deep", a.SetupRole)
	}
	// Every provider a setting names, the installation's first.
	used := []AIProvider{provider}
	refs := map[string]string{"AI_MODEL_FAST": a.ModelFast, "AI_MODEL_STANDARD": a.ModelStandard,
		"AI_MODEL_DEEP": a.ModelDeep, "AI_FALLBACK": a.Fallback}
	for _, setting := range []string{"AI_MODEL_FAST", "AI_MODEL_STANDARD", "AI_MODEL_DEEP", "AI_FALLBACK"} {
		ref := refs[setting]
		if ref == "" {
			continue
		}
		p, model, ok := strings.Cut(ref, ":")
		if !ok || model == "" || !slices.Contains(aiProviders, AIProvider(p)) {
			return AI{}, fmt.Errorf("%s %q is not <provider>:<model>, the provider one of %s or %s", setting, ref,
				AIAnthropic, AIOpenAICompatible)
		}
		if !slices.Contains(used, AIProvider(p)) {
			used = append(used, AIProvider(p))
		}
	}
	for _, p := range used {
		if err := a.check(p); err != nil {
			return AI{}, err
		}
	}
	return a, nil
}

// check is a provider having what it needs: its key, set, never printed, and its address, if any, an http(s) origin.
func (a AI) check(p AIProvider) error {
	switch p {
	case AINone: // nothing to call
	case AIAnthropic:
		if a.AnthropicBaseURL != "" && !httpURL(a.AnthropicBaseURL) {
			return errors.New("ANTHROPIC_BASE_URL is not an http(s) URL: unset it for Anthropic's own API")
		}
		if a.AnthropicAPIKey == "" {
			return errors.New("ANTHROPIC_API_KEY is not set: the anthropic provider needs it")
		}
	case AIOpenAICompatible:
		if !httpURL(a.BaseURL) {
			return errors.New("AI_BASE_URL is not an http(s) URL: the openai-compatible provider needs its server's")
		}
		if a.APIKey == "" {
			return errors.New("AI_API_KEY is not set: the openai-compatible provider needs it")
		}
	}
	return nil
}

func httpURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
