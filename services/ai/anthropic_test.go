package ai_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// anthropicBody is what the Anthropic provider's requests are checked for.
type anthropicBody struct {
	Model     string `json:"model"`
	Stream    bool   `json:"stream"`
	Fallbacks any    `json:"fallbacks"`
	Thinking  *struct {
		Type string `json:"type"`
	} `json:"thinking"`
	OutputConfig *struct {
		Effort string `json:"effort"`
	} `json:"output_config"`
	CacheControl any `json:"cache_control"`
	System       []struct {
		Text         string `json:"text"`
		CacheControl any    `json:"cache_control"`
	} `json:"system"`
	Tools []struct {
		Strict      bool `json:"strict"`
		InputSchema struct {
			AdditionalProperties *bool `json:"additionalProperties"`
		} `json:"input_schema"`
	} `json:"tools"`
	Messages []any `json:"messages"`
}

func decodeBody[T any](t *testing.T, body map[string]any) T {
	t.Helper()
	var out T
	raw, _ := json.Marshal(body)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The Anthropic provider asks for what its model supports, and nothing it doesn't: each role's default carries
// adaptive thinking at medium effort, its instructions cached, strict tools; the API's own fallback where the model
// has one, and none where it doesn't. Its own reply, thinking and all, goes back whole on the next turn.
func TestAnthropicFollowsTheModel(t *testing.T) {
	t.Parallel()
	c := providers(t)[0]
	for _, role := range models.Roles {
		model := c.models.For(role)
		c.wire.play(ai.Call("Let me look.", "toolu_1", "get_setup", `{"detail":"all"}`), ai.Say("All set."))
		before := len(c.wire.requests())
		req := ai.Request{Model: model.ID, Capabilities: model.Capabilities.Intersect(c.provider.Supports()),
			MaxOutputTokens: model.MaxOutputTokens, Instructions: "Help.", Context: "They're its owner.",
			Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Where do I start?"}}}},
			Tools: []ai.Tool{{Name: "get_setup", Description: "What's set up.", Schema: map[string]any{
				"type": "object", "properties": map[string]any{"detail": map[string]any{"type": "string"}},
				"required": []string{"detail"}}}}}
		turn, err := c.provider.Converse(t.Context(), req, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		body := decodeBody[anthropicBody](t, c.wire.requests()[before])
		if body.Model != model.ID || !body.Stream || body.Thinking == nil || body.Thinking.Type != "adaptive" ||
			body.OutputConfig == nil || body.OutputConfig.Effort != "medium" {
			t.Errorf("%s: %+v", role, body)
		}
		if (body.Fallbacks == "default") != model.Capabilities.ServerFallback {
			t.Errorf("%s: fallbacks %v, the model's server fallback %v", role, body.Fallbacks,
				model.Capabilities.ServerFallback)
		}
		if len(body.System) != 2 || body.System[0].CacheControl == nil || body.System[1].Text != "They're its owner." ||
			body.CacheControl == nil {
			t.Errorf("%s: system %+v: the instructions cached, then the request's context", role, body.System)
		}
		if len(body.Tools) != 1 || !body.Tools[0].Strict || body.Tools[0].InputSchema.AdditionalProperties == nil ||
			*body.Tools[0].InputSchema.AdditionalProperties {
			t.Errorf("%s: tools %+v", role, body.Tools)
		}

		next := req
		next.Messages = append(next.Messages, ai.Message{Role: ai.RoleAssistant, Blocks: turn.Blocks, Raw: turn.Raw},
			ai.Message{Role: ai.RoleUser, Blocks: []ai.Block{{ToolResult: &ai.ToolResult{CallID: "toolu_1",
				Content: `{"role":"owner"}`}}}})
		if _, err := c.provider.Converse(t.Context(), next, func(string) {}); err != nil {
			t.Fatal(err)
		}
		second := decodeBody[anthropicBody](t, c.wire.requests()[before+1])
		replayed, _ := json.Marshal(second.Messages)
		if len(second.Messages) != 3 || !strings.Contains(string(replayed), `"toolu_1"`) ||
			!strings.Contains(string(replayed), `"tool_result"`) {
			t.Errorf("%s: the second turn's messages %s", role, replayed)
		}
	}
}

// A model without a feature is asked without it: no thinking, no effort, no caching, no fallback, no strict tools,
// and the service still works.
func TestAnthropicDegrades(t *testing.T) {
	t.Parallel()
	c := providers(t)[0]
	c.wire.play(ai.Say("Hello."))
	_, err := c.provider.Converse(t.Context(), ai.Request{Model: c.models.Setup().ID,
		Capabilities: models.Capabilities{Streaming: true, Thinking: models.NoThinking}, Instructions: "Help.",
		Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Hi"}}}},
		Tools: []ai.Tool{{Name: "list_catalog", Description: "The catalog.", Schema: map[string]any{
			"type": "object", "properties": map[string]any{}}}}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	body := decodeBody[anthropicBody](t, c.wire.requests()[0])
	if body.Thinking != nil || body.OutputConfig != nil || body.Fallbacks != nil || body.CacheControl != nil ||
		body.System[0].CacheControl != nil || body.Tools[0].Strict {
		t.Errorf("asked for what the model doesn't support: %+v", body)
	}
}

// openAIBody is what the OpenAI-compatible provider's requests are checked for.
type openAIBody struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role       string `json:"role"`
		Content    any    `json:"content"`
		ToolCallID string `json:"tool_call_id"`
		ToolCalls  []any  `json:"tool_calls"`
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Strict     bool           `json:"strict"`
			Parameters map[string]any `json:"parameters"`
		} `json:"function"`
	} `json:"tools"`
}

// The OpenAI-compatible provider speaks the protocol at its server's path: the instructions and the request's context
// as system messages, strict tools where the model has them, a tool's result as the tool's message; and a model that
// doesn't stream is asked unstreamed, its reply still reaching the person whole.
func TestOpenAICompatible(t *testing.T) {
	t.Parallel()
	c := providers(t)[1]
	c.wire.play(ai.Call("Let me look.", "call_1", "get_setup", `{"detail":"all"}`), ai.Say("All set."))
	small := c.models.For(models.Fast)
	req := ai.Request{Model: small.ID, Capabilities: small.Capabilities.Intersect(c.provider.Supports()),
		MaxOutputTokens: small.MaxOutputTokens, Instructions: "Help.", Context: "They're its owner.",
		Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Where do I start?"}}}},
		Tools: []ai.Tool{{Name: "get_setup", Description: "What's set up.", Schema: map[string]any{
			"type": "object", "properties": map[string]any{"detail": map[string]any{"type": "string"}}}}}}
	turn, err := c.provider.Converse(t.Context(), req, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
			"type": "object", "properties": map[string]any{"detail": map[string]any{"type": "string"}},
			// As the tools' schemas reach the provider: read back from JSON, so their lists are []any.
			"required": []any{"detail"}}}}}

	var streamed strings.Builder
	turn, err := p.Converse(t.Context(), req, func(text string) { streamed.WriteString(text) })
	if err != nil {
		t.Fatal(err)
	}
	if streamed.String() != "Let me look at your workspace." {
		t.Errorf("streamed %q", streamed.String())
	}
	calls := turn.ToolCalls()
	if turn.Stop != ai.StopTools || len(calls) != 1 || calls[0].Name != "get_setup" || calls[0].ID != "toolu_1" ||
		string(calls[0].Input) != `{"detail":"all"}` {
		t.Errorf("turn %+v, calls %+v", turn, calls)
	}
	// 1200 input at $4, 50 output at $20, 800 cache reads at $0.20 a million: 4,800 + 1,000 + 160 millionths.
	if u := turn.Usage; u.Model != ai.AnthropicModel || u.InputTokens != 1200 || u.OutputTokens != 50 ||
		u.CostMicros != 5960 {
		t.Errorf("usage %+v", u)
	}

	var body struct {
		Model    string `json:"model"`
		Stream   bool   `json:"stream"`
		Fallback string `json:"fallbacks"`
		Thinking struct {
			Type string `json:"type"`
		} `json:"thinking"`
		OutputConfig struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
		System []struct {
			Text         string         `json:"text"`
			CacheControl map[string]any `json:"cache_control"`
		} `json:"system"`
		Tools []struct {
			Strict      bool `json:"strict"`
			InputSchema struct {
				AdditionalProperties *bool    `json:"additionalProperties"`
				Required             []string `json:"required"`
			} `json:"input_schema"`
		} `json:"tools"`
	}
	raw, _ := json.Marshal(s.bodies[0])
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.Model != ai.AnthropicModel || body.Fallback != "default" || body.Thinking.Type != "adaptive" ||
		body.OutputConfig.Effort != "medium" || !body.Stream {
		t.Errorf("request %s", raw)
	}
	if beta := s.headers[0].Get("Anthropic-Beta"); !strings.Contains(beta, "server-side-fallback-2026-07-01") {
		t.Errorf("anthropic-beta %q", beta)
	}
	if len(body.System) != 2 || body.System[0].CacheControl == nil || body.System[1].Text != "They're its owner." {
		t.Errorf("system %+v: the instructions cached, then the request's context", body.System)
	}
	if len(body.Tools) != 1 || !body.Tools[0].Strict || body.Tools[0].InputSchema.AdditionalProperties == nil ||
		*body.Tools[0].InputSchema.AdditionalProperties || !slices.Equal(body.Tools[0].InputSchema.Required,
		[]string{"detail"}) {
		t.Errorf("tools %+v: strict, closed, and their required arguments kept", body.Tools)
	}

	// The next turn carries the reply back as the API gave it, its thinking's signature included, then the result.
	next := req
	next.Messages = append(next.Messages, ai.Message{Role: ai.RoleAssistant, Blocks: turn.Blocks},
		ai.Message{Role: ai.RoleUser, Blocks: []ai.Block{{ToolResult: &ai.ToolResult{CallID: "call_1",
			Content: `{"role":"owner"}`}}}})
	if _, err := c.provider.Converse(t.Context(), next, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if c.wire.paths[0] != "/v1/chat/completions" {
		t.Errorf("called %s", c.wire.paths[0])
	}
	first := decodeBody[openAIBody](t, c.wire.requests()[0])
	closed := func(params map[string]any) bool {
		open, ok := params["additionalProperties"].(bool)
		return ok && !open
	}
	if first.Model != small.ID || !first.Stream || len(first.Messages) != 3 || first.Messages[0].Role != "system" ||
		first.Messages[1].Content != "They're its owner." || len(first.Tools) != 1 || !first.Tools[0].Function.Strict ||
		!closed(first.Tools[0].Function.Parameters) {
		t.Errorf("the first request: %+v", first)
	}
	second := decodeBody[openAIBody](t, c.wire.requests()[1])
	if n := len(second.Messages); n != 5 || len(second.Messages[3].ToolCalls) != 1 || second.Messages[4].Role != "tool" ||
		second.Messages[4].ToolCallID != "call_1" {
		t.Errorf("the second request's messages: %+v", second.Messages)
	}

	// The standard role's model neither streams nor has strict tools: asked so, and its reply still shown.
	medium := c.models.For(models.Standard)
	c.wire.play(ai.Say("A whole reply."))
	var shown strings.Builder
	chat := newChatOn(t, nil, c.models.WithSetupRole(models.Standard))
	owner := chat.member(databasetest.NewTenant(), auth.RoleOwner)
	_, events := chat.send(owner, chat.start(owner), "Hi")
	shown.WriteString(mustText(events))
	last := decodeBody[openAIBody](t, c.wire.requests()[2])
	if last.Model != medium.ID || last.Stream || shown.String() != "A whole reply." {
		t.Errorf("unstreamed: asked %+v, shown %q", last, shown.String())
	}
	for _, tool := range last.Tools {
		if tool.Function.Strict {
			t.Error("strict tools asked of a model without them")
		}
	}
}

// When a role's model is unavailable, the fallback answers, on whichever provider it's at; the usage is the
// fallback's, priced as its own.
func TestFallback(t *testing.T) {
	t.Parallel()
	ps := providers(t)
	primary, fallback := ps[1], ps[0]
	primary.wire.status = http.StatusServiceUnavailable
	fallback.wire.play(ai.Say("Answered by the fallback."))
	ref := fallback.models.For(models.Fast).Ref()
	m, err := ai.NewModels(t.Context(), config.AI{Provider: config.AIOpenAICompatible, SetupRole: "fast",
		Fallback: ref.String()}, mustLoad(t), map[string]ai.Provider{primary.name: primary.provider,
		fallback.name: fallback.provider})
	if err != nil {
		t.Fatal(err)
	}
	c := newChatOn(t, nil, m)
	acme := databasetest.NewTenant()
	owner := c.member(acme, auth.RoleOwner)
	_, events := c.send(owner, c.start(owner), "Hi")
	if mustText(events) != "Answered by the fallback." {
		t.Fatalf("events %v", events)
	}
	used := c.usage(acme)
	if len(used) != 1 || used[0].Provider != fallback.name || used[0].Model != ref.ID || !used[0].Priced {
		t.Errorf("usage %+v, want the fallback's", used)
	}
}

// A model without a price is used, and its usage recorded, flagged unpriced at zero, never billed as free.
func TestUnpricedUsage(t *testing.T) {
	t.Parallel()
	c := providers(t)[1]
	c.wire.play(ai.Say("Hello."))
	m, err := ai.NewModels(t.Context(), config.AI{Provider: config.AIOpenAICompatible, SetupRole: "fast",
		ModelFast: "openai-compatible:house-unpriced"}, mustLoad(t),
		map[string]ai.Provider{c.name: c.provider})
	if err != nil {
		t.Fatal(err)
	}
	chat := newChatOn(t, nil, m)
	acme := databasetest.NewTenant()
	owner := chat.member(acme, auth.RoleOwner)
	chat.send(owner, chat.start(owner), "Hi")
	used := chat.usage(acme)
	if len(used) != 1 || used[0].Priced || used[0].CostMicros != 0 || used[0].Model != "house-unpriced" {
		t.Errorf("usage %+v, want it recorded unpriced", used)
	}
}

func mustLoad(t *testing.T) *models.Registry {
	t.Helper()
	r, err := models.Load([]byte(houseModels))
	if err != nil {
		t.Fatal(err)
	}
	return r
}
