package config

import (
	"errors"
	"fmt"
	"net/url"
)

// AIProvider is who runs the models the ai service calls, or no one.
type AIProvider string

// The providers, every one there is.
const (
	// AINone runs with no models at all: no assistant, and the onboarding's interview is a short form. What a
	// self-hosted installation gets unless it brings a key.
	AINone AIProvider = "none"
	// AIAnthropic calls Anthropic's models, through its official SDK, with the installation's own key.
	AIAnthropic AIProvider = "anthropic"
)

// AI is how the installation reaches a model, if it does.
type AI struct {
	Provider AIProvider
	// AnthropicAPIKey is the key the provider calls Anthropic with (ANTHROPIC_API_KEY). Never printed.
	AnthropicAPIKey string
	// AnthropicBaseURL is where Anthropic's API is called (ANTHROPIC_BASE_URL), unset for Anthropic's own: a stand-in,
	// in tests, so no request leaves the machine.
	AnthropicBaseURL string
}

// On says whether the installation has a model to call at all.
func (a AI) On() bool { return a.Provider != AINone && a.Provider != "" }

// LoadAI reads AI_PROVIDER, ANTHROPIC_API_KEY and ANTHROPIC_BASE_URL. It fails closed: outside local, AI_PROVIDER must
// say which, none included, so the assistant is never on or off because nobody set it; with anthropic, the key is
// required, checked only for being set, never printed. Locally, unset is none.
func LoadAI(getenv func(string) string, env Env) (AI, error) {
	value, err := LocalDefault(getenv, env, "AI_PROVIDER", string(AINone))
	if err != nil {
		return AI{}, err
	}
	switch AIProvider(value) {
	case AINone:
		return AI{Provider: AINone}, nil
	case AIAnthropic:
	default:
		return AI{}, fmt.Errorf("AI_PROVIDER %q is not one of %s or %s", value, AINone, AIAnthropic)
	}
	a := AI{Provider: AIAnthropic, AnthropicAPIKey: getenv("ANTHROPIC_API_KEY"),
		AnthropicBaseURL: getenv("ANTHROPIC_BASE_URL")}
	if a.AnthropicBaseURL != "" {
		if u, err := url.Parse(a.AnthropicBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
			u.Host == "" {
			return AI{}, errors.New("ANTHROPIC_BASE_URL is not an http(s) origin: unset it for Anthropic's own API")
		}
	}
	// Its name, never its value.
	if a.AnthropicAPIKey == "" {
		return AI{}, errors.New("ANTHROPIC_API_KEY is not set: AI_PROVIDER anthropic needs it")
	}
	return a, nil
}
