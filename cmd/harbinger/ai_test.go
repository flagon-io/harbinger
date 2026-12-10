package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// houseModel is one model of an installation's own, as AI_MODELS_FILE holds it, at a point in its life.
func houseModel(t *testing.T, status, retiresOn string) string {
	t.Helper()
	date := ""
	if retiresOn != "" {
		date = `, "retires_on": "` + retiresOn + `"`
	}
	path := filepath.Join(t.TempDir(), "models.json")
	file := `{"provider": "openai-compatible", "models": [{"id": "house", "name": "House", "roles": ["fast", "standard",
		"deep"], "default_for": [], "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none",
		"effort": false, "prompt_caching": false, "server_fallback": false}, "context_tokens": 100000,
		"max_output_tokens": 10000, "status": "` + status + `"` + date + `}]}`
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The API doesn't start on a model it can't call: one that isn't in the registry, is retired, doesn't suit its role,
// a role with nothing to map to, or a file of the installation's own models it can't read. Each names its setting. A
// deprecated model starts, and an installation without AI has no models at all.
func TestAIModelsFailClosed(t *testing.T) {
	t.Parallel()
	anthropic := config.AI{Provider: config.AIAnthropic, AnthropicAPIKey: "set", SetupRole: "fast"}
	compatible := config.AI{Provider: config.AIOpenAICompatible, BaseURL: "https://models.example.test/v1",
		APIKey: "set", SetupRole: "fast"}
	fast, _ := models.Official().Default("anthropic", models.Fast)
	for _, tc := range []struct {
		name, names string
		cfg         func() config.AI
	}{
		{"a model not in the registry", "AI_MODEL_STANDARD", func() config.AI {
			c := anthropic
			c.ModelStandard = "anthropic:nowhere"
			return c
		}},
		{"a model unsuited to its role", "AI_MODEL_DEEP", func() config.AI {
			c := anthropic
			c.ModelDeep = fast.Ref().String()
			return c
		}},
		{"a fallback not in the registry", "AI_FALLBACK", func() config.AI {
			c := anthropic
			c.Fallback = "anthropic:nowhere"
			return c
		}},
		{"a provider with no defaults, its roles unset", "AI_MODEL_FAST", func() config.AI { return compatible }},
		{"a retired model", "AI_MODEL_FAST", func() config.AI {
			c := compatible
			c.ModelsFile = houseModel(t, "retired", "2026-01-31")
			c.ModelFast, c.ModelStandard, c.ModelDeep = "openai-compatible:house", "openai-compatible:house",
				"openai-compatible:house"
			return c
		}},
		{"a file that isn't there", "AI_MODELS_FILE", func() config.AI {
			c := compatible
			c.ModelsFile = filepath.Join(t.TempDir(), "missing.json")
			return c
		}},
	} {
		_, err := aiModels(t.Context(), tc.cfg())
		if err == nil || !strings.HasPrefix(err.Error(), tc.names) {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
		}
	}

	m, err := aiModels(t.Context(), anthropic)
	if err != nil || m.Setup().Ref() != fast.Ref() {
		t.Errorf("the defaults: %v, setup on %v", err, m)
	}
	c := compatible
	c.ModelsFile = houseModel(t, "deprecated", "2027-06-30")
	c.ModelFast, c.ModelStandard, c.ModelDeep = "openai-compatible:house", "openai-compatible:house",
		"openai-compatible:house"
	if _, err := aiModels(t.Context(), c); err != nil {
		t.Errorf("a deprecated model: %v, want it to start", err)
	}
	if m, err := aiModels(t.Context(), config.AI{Provider: config.AINone}); m != nil || err != nil {
		t.Errorf("no AI: %v %v", m, err)
	}
}
