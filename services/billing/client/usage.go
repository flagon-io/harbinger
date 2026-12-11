package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// UsageEventsPath records usage in a workspace's ledger: UsageEvent in; 204 once it's recorded, the same identifier
// again included, which counts once; 422 for a meter billing doesn't take, a quantity that isn't one, or dimensions
// that aren't the meter's.
const UsageEventsPath = "/usage-events"

// The meters AI is recorded under: tokens, a meter a kind, each event's model in DimensionModel. Billing rates them
// into the catalog's `ai` meter, in US dollars of model cost, at the providers' published prices when it works a
// month out; `ai` itself is never recorded.
const (
	// MeterAIInputTokens are the tokens a model call sent, past the provider's cache.
	MeterAIInputTokens = "ai_input_tokens"
	// MeterAIOutputTokens are the tokens the model wrote.
	MeterAIOutputTokens = "ai_output_tokens"
	// MeterAICacheReadTokens are the tokens read from the provider's cache.
	MeterAICacheReadTokens = "ai_cache_read_tokens"
	// MeterAICacheWriteTokens are the tokens written to the provider's cache.
	MeterAICacheWriteTokens = "ai_cache_write_tokens"
)

// The dimensions of the AI meters.
const (
	// DimensionModel is the model that used the tokens, as the model registry names it: provider:id. Required.
	DimensionModel = "model"
	// DimensionContext is ContextLong where the call's prompt was past its model's long-context threshold, which some
	// models price higher; absent otherwise.
	DimensionContext = "context"
	// ContextLong is a long prompt's DimensionContext.
	ContextLong = "long"
)

// UsageEvent is usage of one meter in one workspace: what a service, the edge or a future app counted.
type UsageEvent struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	// Meter is the catalog's meter (internal/entitlements), requests, email, and the rest, or a meter billing rates
	// into one: the AI meters' tokens.
	Meter string `json:"meter"`
	// Quantity is how much, in the meter's raw measure, as an exact decimal: "1", "250", "0.0123". A measurement,
	// never money.
	Quantity string `json:"quantity"`
	// Dimensions are what the meter's price may vary on, such as the model (DimensionModel): at most 8, each key
	// lowercase letters, digits and underscores, each value at most 200 characters. Nil for none.
	Dimensions map[string]string `json:"dimensions,omitempty"`
	// Key is the recorder's identifier for the event, at most 200 characters: the same one again, in the same
	// workspace and meter, is the same event, counted once. Something the recorder already has for it (a request's
	// ID, an email's message ID) or one it made and kept for retrying.
	Key string `json:"key"`
	// At is when it happened: the month it counts in.
	At time.Time `json:"at"`
}

// Record records usage in a workspace's ledger. Retrying with the same Key is always safe.
func (c *Client) Record(ctx context.Context, e UsageEvent) error {
	status, err := c.rpc.Post(ctx, UsageEventsPath, e, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("billing: recording usage: %d", status)
	}
	return nil
}
