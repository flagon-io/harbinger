package config

import (
	"strings"
	"testing"
)

const anthropicKey = "sk-ant-s3cr3tk3y"

// Outside local, AI is a choice: unset, unknown, or anthropic without its key, the process doesn't start, and the
// error names the setting, never the key.
func TestLoadAIFailsClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		env   Env
		vars  map[string]string
		names string
	}{
		{"staging without AI_PROVIDER", EnvStaging, nil, "AI_PROVIDER"},
		{"production without AI_PROVIDER", EnvProduction, nil, "AI_PROVIDER"},
		{"tests without AI_PROVIDER", EnvTest, nil, "AI_PROVIDER"},
		{"an unknown provider", EnvStaging, map[string]string{"AI_PROVIDER": "on"}, "AI_PROVIDER"},
		{"anthropic without its key", EnvProduction, map[string]string{"AI_PROVIDER": "anthropic"},
			"ANTHROPIC_API_KEY"},
		{"locally, anthropic still needs its key", EnvLocal, map[string]string{"AI_PROVIDER": "anthropic"},
			"ANTHROPIC_API_KEY"},
		{"a base URL that isn't one", EnvStaging, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "ANTHROPIC_BASE_URL": "127.0.0.1:4010"}, "ANTHROPIC_BASE_URL"},
		{"openai-compatible without its server", EnvProduction, map[string]string{"AI_PROVIDER": "openai-compatible",
			"AI_API_KEY": anthropicKey}, "AI_BASE_URL"},
		{"openai-compatible without its key", EnvProduction, map[string]string{"AI_PROVIDER": "openai-compatible",
			"AI_BASE_URL": "https://models.example.com/v1"}, "AI_API_KEY"},
		{"a role's model without its provider", EnvStaging, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "AI_MODEL_STANDARD": "a-model"}, "AI_MODEL_STANDARD"},
		{"a role's model at an unknown provider", EnvStaging, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "AI_MODEL_DEEP": "elsewhere:a-model"}, "AI_MODEL_DEEP"},
		{"a fallback at a provider without its key", EnvStaging, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "AI_FALLBACK": "openai-compatible:a-model",
			"AI_BASE_URL": "https://models.example.com/v1"}, "AI_API_KEY"},
		{"a setup role that isn't one", EnvStaging, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "AI_SETUP_ROLE": "smart"}, "AI_SETUP_ROLE"},
	} {
		_, err := LoadAI(env(tc.vars), tc.env)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
			continue
		}
		if strings.Contains(err.Error(), "s3cr3t") {
			t.Errorf("%s: the error shows the key: %v", tc.name, err)
		}
	}
}

func TestLoadAI(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  Env
		vars map[string]string
		want AI
	}{
		{"local, unset: none", EnvLocal, nil, AI{Provider: AINone}},
		{"none, said outright, needs no key", EnvProduction, map[string]string{"AI_PROVIDER": "none"},
			AI{Provider: AINone}},
		{"none keeps no key", EnvStaging, map[string]string{"AI_PROVIDER": "none", "ANTHROPIC_API_KEY": anthropicKey},
			AI{Provider: AINone}},
		{"anthropic", EnvProduction, map[string]string{"AI_PROVIDER": "anthropic", "ANTHROPIC_API_KEY": anthropicKey},
			AI{Provider: AIAnthropic, AnthropicAPIKey: anthropicKey, SetupRole: "fast"}},
		{"anthropic at a stand-in", EnvTest, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "ANTHROPIC_BASE_URL": "http://127.0.0.1:4010"},
			AI{Provider: AIAnthropic, AnthropicAPIKey: anthropicKey, AnthropicBaseURL: "http://127.0.0.1:4010",
				SetupRole: "fast"}},
		{"openai-compatible, its roles mapped, setup moved up, a fallback at anthropic", EnvProduction,
			map[string]string{"AI_PROVIDER": "openai-compatible", "AI_BASE_URL": "https://models.example.com/v1",
				"AI_API_KEY": anthropicKey, "AI_MODEL_FAST": "openai-compatible:small",
				"AI_MODEL_STANDARD": "openai-compatible:org/medium:latest", "AI_SETUP_ROLE": "standard",
				"AI_FALLBACK": "anthropic:a-model", "ANTHROPIC_API_KEY": anthropicKey},
			AI{Provider: AIOpenAICompatible, BaseURL: "https://models.example.com/v1", APIKey: anthropicKey,
				ModelFast: "openai-compatible:small", ModelStandard: "openai-compatible:org/medium:latest",
				SetupRole: "standard", Fallback: "anthropic:a-model", AnthropicAPIKey: anthropicKey}},
	} {
		got, err := LoadAI(env(tc.vars), tc.env)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %v, want %+v", tc.name, got, err, tc.want)
		}
		if got.On() != (tc.want.Provider != AINone) {
			t.Errorf("%s: On() = %v", tc.name, got.On())
		}
	}
}
