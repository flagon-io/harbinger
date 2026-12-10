package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// aiModels is the installation's models, checked against the model registry, or nil where it has none (AI_PROVIDER
// none). It fails closed, naming the setting: a model not in the registry, retired, or unsuited to its role, or a
// file of the installation's own models that's malformed, stops the API from starting. A deprecated model only warns.
func aiModels(ctx context.Context, a config.AI) (*ai.Models, error) {
	if !a.On() {
		return nil, nil
	}
	var extra []byte
	if a.ModelsFile != "" {
		raw, err := os.ReadFile(a.ModelsFile)
		if err != nil {
			return nil, fmt.Errorf("AI_MODELS_FILE can't be read: %w", err)
		}
		extra = raw
	}
	registry, err := models.Load(extra)
	if err != nil {
		return nil, fmt.Errorf("AI_MODELS_FILE: %w", err)
	}
	return ai.NewModels(ctx, a, registry, modelProviders(a))
}

// modelProviders are the providers the settings name, each with its own address and key.
func modelProviders(a config.AI) map[string]ai.Provider {
	used := map[config.AIProvider]bool{a.Provider: true}
	for _, ref := range []string{a.ModelFast, a.ModelStandard, a.ModelDeep, a.Fallback} {
		if p, _, ok := strings.Cut(ref, ":"); ok {
			used[config.AIProvider(p)] = true
		}
	}
	out := map[string]ai.Provider{}
	if used[config.AIAnthropic] {
		out[string(config.AIAnthropic)] = ai.NewAnthropic(a.AnthropicAPIKey, a.AnthropicBaseURL)
	}
	if used[config.AIOpenAICompatible] {
		out[string(config.AIOpenAICompatible)] = ai.NewOpenAICompatible(a.BaseURL, a.APIKey)
	}
	return out
}
