package main

import (
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/ai"
)

// modelProvider is who runs the ai service's models, nil where the installation has none.
func modelProvider(a config.AI) ai.Provider {
	if a.Provider != config.AIAnthropic {
		return nil
	}
	return ai.NewAnthropic(a.AnthropicAPIKey, a.AnthropicBaseURL)
}
