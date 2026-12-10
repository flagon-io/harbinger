package ai

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"
)

// AnthropicModel is the model the assistant runs on: Anthropic's current Opus, the most capable of its widely
// released models at a price a conversation per person can carry.
const AnthropicModel = "claude-opus-5-5"

// anthropicPrices are the model's published prices, in millionths of a dollar per million tokens, which usage is
// costed at: input, output, cache reads and cache writes (five-minute writes cost 1.25 times input).
var anthropicPrices = map[string]struct{ input, output, cacheRead, cacheWrite int64 }{
	AnthropicModel: {input: 4_000_000, output: 20_000_000, cacheRead: 200_000, cacheWrite: 5_000_000},
}

// anthropicMaxTokens is the longest a reply may be. Streamed, so a long one never meets a timeout; a setup or help
// reply is a few hundred tokens, and the ceiling only stops a runaway.
const anthropicMaxTokens = 64000

// Anthropic calls Anthropic's models through its official SDK, with the installation's own key: Claude Opus, with
// adaptive thinking at medium effort, streamed, its stable instructions cached, and, should the model decline a
// request, the API's own fallback to another model in the same call.
type Anthropic struct {
	client anthropic.Client
}

// NewAnthropic returns the provider, calling with key, at baseURL when it's set (a stand-in, in tests).
func NewAnthropic(key, baseURL string) *Anthropic {
	opts := []option.RequestOption{option.WithAPIKey(key)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &Anthropic{client: anthropic.NewClient(opts...)}
}

// Name implements Provider.
func (*Anthropic) Name() string { return "anthropic" }

// Converse implements Provider.
func (a *Anthropic) Converse(ctx context.Context, req Request, emit func(string)) (Turn, error) {
	params, err := anthropicParams(req)
	if err != nil {
		return Turn{}, err
	}
	stream := a.client.Beta.Messages.NewStreaming(ctx, params)
	defer func() { _ = stream.Close() }()
	var msg anthropic.BetaMessage
	for stream.Next() {
		event := stream.Current()
		if err := msg.Accumulate(event); err != nil {
			return Turn{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if delta, ok := event.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if text, ok := delta.Delta.AsAny().(anthropic.BetaTextDelta); ok && text.Text != "" {
				emit(text.Text)
			}
		}
	}
	if err := stream.Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			return Turn{}, err
		}
		// What the provider said stays in the log, never with the person: it may name the key's account. Its kind and
		// message are what tell a bad request from a spent balance, and neither carries the key.
		if apiErr, ok := errors.AsType[*anthropic.Error](err); ok {
			var said struct {
				Error struct {
					Type    string `json:"type"`
					Message string `json:"message"`
				} `json:"error"`
				RequestID string `json:"request_id"`
			}
			_ = json.Unmarshal([]byte(apiErr.RawJSON()), &said) // what it said, if it said it as JSON
			slog.WarnContext(ctx, "the model provider answered with an error", "provider", "anthropic",
				"status", apiErr.StatusCode, "error_type", said.Error.Type, "error_message", said.Error.Message,
				"provider_request_id", said.RequestID)
		} else {
			slog.WarnContext(ctx, "the model provider couldn't be reached", "provider", "anthropic")
		}
		return Turn{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return anthropicTurn(msg)
}

// anthropicParams is req as Anthropic's Messages API takes it.
func anthropicParams(req Request) (anthropic.BetaMessageNewParams, error) {
	adaptive := anthropic.BetaThinkingConfigAdaptiveParam{}
	params := anthropic.BetaMessageNewParams{
		Model:     AnthropicModel,
		MaxTokens: anthropicMaxTokens,
		Thinking:  anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &adaptive},
		// Setup and help are conversation, not hard reasoning: medium holds their quality at a fraction of high's cost.
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium},
		// Should the model decline, the API runs the request again on the model it chooses for that kind of decline.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		// The instructions and tools, the same for every request of a kind, are cached; what's true of this request
		// comes after them, so it never breaks the cache.
		System: []anthropic.BetaTextBlockParam{{Text: req.Instructions,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
		// The conversation's own prefix is cached too, at its last block, so each turn reads the turns before it.
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}
	if req.Context != "" {
		params.System = append(params.System, anthropic.BetaTextBlockParam{Text: req.Context})
	}
	for _, t := range req.Tools {
		props := t.Schema["properties"]
		if props == nil {
			props = map[string]any{}
		}
		required := schemaRequired(t.Schema["required"])
		tool := anthropic.BetaToolParam{
			Name:        t.Name,
			Description: param.NewOpt(t.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: props, Required: required,
				ExtraFields: map[string]any{"additionalProperties": false}},
			Strict: param.NewOpt(true),
			// Streamed as written; every input is checked against its tool's schema before it runs anyway.
			EagerInputStreaming: param.NewOpt(true),
		}
		params.Tools = append(params.Tools, anthropic.BetaToolUnionParam{OfTool: &tool})
	}
	for _, m := range req.Messages {
		p, err := anthropicMessage(m)
		if err != nil {
			return params, err
		}
		params.Messages = append(params.Messages, p)
	}
	return params, nil
}

// anthropicMessage is one message as the API takes it: an assistant turn of its own as it was (its thinking included,
// which the model needs back whole), anything else built from its blocks.
func anthropicMessage(m Message) (anthropic.BetaMessageParam, error) {
	if m.Role == RoleAssistant && m.Raw != nil && m.Raw.Provider == "anthropic" {
		var p anthropic.BetaAssistantMessageParam
		param.SetJSON(m.Raw.Value, &p)
		return anthropic.BetaMessageParam{OfAssistant: &p}, nil
	}
	var blocks []anthropic.BetaContentBlockParamUnion
	for _, b := range m.Blocks {
		switch {
		case b.ToolCall != nil:
			var input any
			if err := json.Unmarshal(b.ToolCall.Input, &input); err != nil {
				return anthropic.BetaMessageParam{}, fmt.Errorf("ai: a stored tool call's input: %w", err)
			}
			blocks = append(blocks, anthropic.NewBetaToolUseBlock(b.ToolCall.ID, input, b.ToolCall.Name))
		case b.ToolResult != nil:
			blocks = append(blocks, anthropic.NewBetaToolResultBlock(b.ToolResult.CallID, b.ToolResult.Content,
				b.ToolResult.IsError))
		case b.Text != "":
			blocks = append(blocks, anthropic.NewBetaTextBlock(b.Text))
		}
	}
	if m.Role == RoleAssistant {
		return anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}}, nil
	}
	return anthropic.NewBetaUserMessage(blocks...), nil
}

// anthropicTurn is the API's reply as a Turn: its text and tool calls, why it stopped, what it used, and the reply as
// the API gave it, to hand back next time.
func anthropicTurn(msg anthropic.BetaMessage) (Turn, error) {
	turn := Turn{Stop: StopDone}
	switch msg.StopReason {
	case anthropic.BetaStopReasonToolUse:
		turn.Stop = StopTools
	case anthropic.BetaStopReasonMaxTokens, anthropic.BetaStopReasonModelContextWindowExceeded:
		turn.Stop = StopLength
	case anthropic.BetaStopReasonRefusal:
		turn.Stop = StopRefused
	default: // end_turn, and anything else that ends a reply: it's done
	}
	for _, block := range msg.Content {
		switch b := block.AsAny().(type) {
		case anthropic.BetaTextBlock:
			if b.Text != "" {
				turn.Blocks = append(turn.Blocks, Block{Text: b.Text})
			}
		case anthropic.BetaToolUseBlock:
			input := jsontext.Value(b.JSON.Input.Raw())
			if !input.IsValid() {
				// A streamed input cut short: the tool gets "{}", which its schema check refuses, and says so.
				input = jsontext.Value("{}")
			}
			turn.Blocks = append(turn.Blocks, Block{ToolCall: &ToolCall{ID: b.ID, Name: b.Name, Input: input}})
		}
	}
	raw, err := msg.ToParam().OfAssistant.MarshalJSON()
	if err != nil {
		return Turn{}, fmt.Errorf("ai: keeping the reply: %w", err)
	}
	turn.Raw = &Raw{Provider: "anthropic", Value: raw}
	turn.Usage = anthropicUsage(msg)
	return turn, nil
}

// anthropicUsage is what a reply used, costed at the model's published prices.
func anthropicUsage(msg anthropic.BetaMessage) Usage {
	u := Usage{Model: msg.Model, InputTokens: msg.Usage.InputTokens, OutputTokens: msg.Usage.OutputTokens,
		CacheReadTokens: msg.Usage.CacheReadInputTokens, CacheWriteTokens: msg.Usage.CacheCreationInputTokens}
	price, ok := anthropicPrices[u.Model]
	if !ok {
		// A fallback model answered: costed at the assistant's own model's prices until it has its own line.
		price = anthropicPrices[AnthropicModel]
	}
	u.CostMicros = (u.InputTokens*price.input + u.OutputTokens*price.output + u.CacheReadTokens*price.cacheRead +
		u.CacheWriteTokens*price.cacheWrite) / 1_000_000
	return u
}

// schemaRequired is a schema's required names, built in Go ([]string) or read from JSON ([]any): a strict tool without
// them would have every argument optional.
func schemaRequired(v any) []string {
	switch names := v.(type) {
	case []string:
		return names
	case []any:
		out := make([]string, 0, len(names))
		for _, n := range names {
			if s, ok := n.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
