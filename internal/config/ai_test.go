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
			AI{Provider: AIAnthropic, AnthropicAPIKey: anthropicKey}},
		{"anthropic at a stand-in", EnvTest, map[string]string{"AI_PROVIDER": "anthropic",
			"ANTHROPIC_API_KEY": anthropicKey, "ANTHROPIC_BASE_URL": "http://127.0.0.1:4010"},
			AI{Provider: AIAnthropic, AnthropicAPIKey: anthropicKey, AnthropicBaseURL: "http://127.0.0.1:4010"}},
	} {
		got, err := LoadAI(env(tc.vars), tc.env)
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %v, want %+v", tc.name, got, err, tc.want)
		}
		if got.On() != (tc.want.Provider == AIAnthropic) {
			t.Errorf("%s: On() = %v", tc.name, got.On())
		}
	}
}
