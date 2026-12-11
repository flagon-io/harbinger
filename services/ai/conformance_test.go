package ai_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// The conformance suite (docs/engineering/assistant.md#providers): every provider runs the same scripted
// conversations, tool calls and confirmations, each against a stand-in server speaking its protocol, so a provider is
// held to what the service needs of all of them, whichever protocol it speaks.

// houseModels are an installation's own models, as AI_MODELS_FILE gives them: a model server it runs itself, behind
// the OpenAI-compatible protocol. One has no price.
const houseModels = `{"provider": "openai-compatible", "models": [
  {"id": "house-small", "name": "House Small", "roles": ["fast"], "default_for": ["fast"],
   "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none", "effort": false,
                    "prompt_caching": false, "server_fallback": false},
   "context_tokens": 128000, "max_output_tokens": 16000,
   "price": {"input": "0.20", "output": "0.80", "cache_read": "0.05", "cache_write": "0.20"}, "status": "available"},
  {"id": "house-medium", "name": "House Medium", "roles": ["standard"], "default_for": ["standard"],
   "capabilities": {"streaming": false, "strict_tools": false, "thinking": "none", "effort": false,
                    "prompt_caching": false, "server_fallback": false},
   "context_tokens": 128000, "max_output_tokens": 16000,
   "price": {"input": "1", "output": "4", "cache_read": "0.25", "cache_write": "1"}, "status": "available"},
  {"id": "house-large", "name": "House Large", "roles": ["deep"], "default_for": ["deep"],
   "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none", "effort": false,
                    "prompt_caching": false, "server_fallback": false},
   "context_tokens": 128000, "max_output_tokens": 16000,
   "price": {"input": "3", "output": "12", "cache_read": "0.75", "cache_write": "3"}, "status": "available"},
  {"id": "house-unpriced", "name": "House Unpriced", "roles": ["fast", "standard"],
   "capabilities": {"streaming": true, "strict_tools": true, "thinking": "none", "effort": false,
                    "prompt_caching": false, "server_fallback": false},
   "context_tokens": 128000, "max_output_tokens": 16000, "status": "available"}
]}`

// wire is a provider's protocol as a stand-in server speaks it: it plays scripted turns, the same for every
// provider, as that provider would stream them, and keeps each request's body.
type wire struct {
	encode func(w io.Writer, turn ai.Turn, model string)
	mu     sync.Mutex
	turns  []ai.Turn
	bodies []map[string]any
	paths  []string
	status int
}

func (s *wire) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.bodies, s.paths = append(s.bodies, body), append(s.paths, r.URL.Path)
	if s.status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, `{"error":{"type":"authentication_error","message":"invalid key for account 42"}}`)
		return
	}
	turn := ai.Say("Done.")
	if len(s.turns) > 0 {
		turn, s.turns = s.turns[0], s.turns[1:]
	}
	model, _ := body["model"].(string)
	if stream, _ := body["stream"].(bool); !stream && body["messages"] != nil && !strings.Contains(r.URL.Path,
		"/v1/messages") {
		// A model that doesn't stream answers whole.
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, openAIWhole(turn, model))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	s.encode(w, turn, model)
}

func (s *wire) requests() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bodies)
}

func (s *wire) play(turns ...ai.Turn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turns = append(s.turns, turns...)
}

func sse(w io.Writer, event string, data any) {
	raw, _ := json.Marshal(data)
	if event != "" {
		_, _ = fmt.Fprintf(w, "event: %s\n", event)
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
}

// anthropicStream is turn as Anthropic's Messages API streams it.
func anthropicStream(w io.Writer, turn ai.Turn, model string) {
	stop := map[ai.Stop]string{ai.StopDone: "end_turn", ai.StopTools: "tool_use", ai.StopLength: "max_tokens",
		ai.StopRefused: "refusal"}[turn.Stop]
	sse(w, "message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "usage": map[string]any{"input_tokens": turn.Usage.InputTokens, "output_tokens": 1,
			"cache_read_input_tokens": turn.Usage.CacheReadTokens}}})
	for i, b := range turn.Blocks {
		switch {
		case b.ToolCall != nil:
			sse(w, "content_block_start", map[string]any{"type": "content_block_start", "index": i,
				"content_block": map[string]any{"type": "tool_use", "id": b.ToolCall.ID, "name": b.ToolCall.Name,
					"input": map[string]any{}}})
			sse(w, "content_block_delta", map[string]any{"type": "content_block_delta", "index": i,
				"delta": map[string]any{"type": "input_json_delta", "partial_json": string(b.ToolCall.Input)}})
		default:
			sse(w, "content_block_start", map[string]any{"type": "content_block_start", "index": i,
				"content_block": map[string]any{"type": "text", "text": ""}})
			for word := range strings.SplitAfterSeq(b.Text, " ") {
				sse(w, "content_block_delta", map[string]any{"type": "content_block_delta", "index": i,
					"delta": map[string]any{"type": "text_delta", "text": word}})
			}
		}
		sse(w, "content_block_stop", map[string]any{"type": "content_block_stop", "index": i})
	}
	sse(w, "message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop},
		"usage": map[string]any{"output_tokens": turn.Usage.OutputTokens}})
	sse(w, "message_stop", map[string]any{"type": "message_stop"})
}

// openAIFinish is why a turn stopped, as the OpenAI-compatible protocol says it.
func openAIFinish(s ai.Stop) string {
	return map[ai.Stop]string{ai.StopDone: "stop", ai.StopTools: "tool_calls", ai.StopLength: "length",
		ai.StopRefused: "content_filter"}[s]
}

// openAIStream is turn as an OpenAI-compatible server streams it.
func openAIStream(w io.Writer, turn ai.Turn, model string) {
	chunk := func(delta map[string]any, finish any) {
		sse(w, "", map[string]any{"model": model, "choices": []any{map[string]any{"index": 0, "delta": delta,
			"finish_reason": finish}}})
	}
	calls := 0
	for _, b := range turn.Blocks {
		switch {
		case b.ToolCall != nil:
			half := len(b.ToolCall.Input) / 2
			chunk(map[string]any{"tool_calls": []any{map[string]any{"index": calls, "id": b.ToolCall.ID,
				"type": "function", "function": map[string]any{"name": b.ToolCall.Name,
					"arguments": string(b.ToolCall.Input[:half])}}}}, nil)
			chunk(map[string]any{"tool_calls": []any{map[string]any{"index": calls,
				"function": map[string]any{"arguments": string(b.ToolCall.Input[half:])}}}}, nil)
			calls++
		default:
			for word := range strings.SplitAfterSeq(b.Text, " ") {
				chunk(map[string]any{"content": word}, nil)
			}
		}
	}
	chunk(map[string]any{}, openAIFinish(turn.Stop))
	sse(w, "", map[string]any{"model": model, "choices": []any{}, "usage": map[string]any{
		"prompt_tokens":         turn.Usage.InputTokens + turn.Usage.CacheReadTokens,
		"completion_tokens":     turn.Usage.OutputTokens,
		"prompt_tokens_details": map[string]any{"cached_tokens": turn.Usage.CacheReadTokens}}})
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

// openAIWhole is turn as an OpenAI-compatible server answers it unstreamed.
func openAIWhole(turn ai.Turn, model string) map[string]any {
	msg := map[string]any{"role": "assistant", "content": nil}
	var calls []any
	for _, b := range turn.Blocks {
		if b.ToolCall != nil {
			calls = append(calls, map[string]any{"id": b.ToolCall.ID, "type": "function",
				"function": map[string]any{"name": b.ToolCall.Name, "arguments": string(b.ToolCall.Input)}})
		} else {
			msg["content"] = b.Text
		}
	}
	if calls != nil {
		msg["tool_calls"] = calls
	}
	return map[string]any{"model": model, "choices": []any{map[string]any{"index": 0, "message": msg,
		"finish_reason": openAIFinish(turn.Stop)}}, "usage": map[string]any{
		"prompt_tokens": turn.Usage.InputTokens, "completion_tokens": turn.Usage.OutputTokens}}
}

// conformant is one provider under the suite: its stand-in, and the installation's models through it.
type conformant struct {
	name     string
	wire     *wire
	provider ai.Provider
	models   *ai.Models
	registry *models.Registry
}

// providers are every provider there is, each against its stand-in, its roles at their defaults.
func providers(t *testing.T) []*conformant {
	t.Helper()
	anthropic := &wire{encode: anthropicStream}
	asrv := httptest.NewServer(anthropic)
	t.Cleanup(asrv.Close)
	compatible := &wire{encode: openAIStream}
	osrv := httptest.NewServer(compatible)
	t.Cleanup(osrv.Close)

	house, err := models.Load([]byte(houseModels))
	if err != nil {
		t.Fatal(err)
	}
	var out []*conformant
	for _, c := range []struct {
		name     string
		wire     *wire
		provider ai.Provider
		cfg      config.AI
		registry *models.Registry
	}{
		{"anthropic", anthropic, ai.NewAnthropic("sk-ant-test", asrv.URL),
			config.AI{Provider: config.AIAnthropic, SetupRole: "fast"}, models.Official()},
		{"openai-compatible", compatible, ai.NewOpenAICompatible(osrv.URL+"/v1", "sk-test"),
			config.AI{Provider: config.AIOpenAICompatible, SetupRole: "fast"}, house},
	} {
		m, err := ai.NewModels(t.Context(), c.cfg, c.registry, map[string]ai.Provider{c.name: c.provider})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		out = append(out, &conformant{name: c.name, wire: c.wire, provider: c.provider, models: m,
			registry: c.registry})
	}
	return out
}

// Every provider gives back the same turns from the same script: the text, streamed as it's written; the tool calls,
// whole; why it stopped; and what it used.
func TestConformanceTurns(t *testing.T) {
	t.Parallel()
	for _, c := range providers(t) {
		for _, tc := range []struct {
			name string
			turn ai.Turn
		}{
			{"an answer", ai.Say("You're all set.")},
			{"a tool call", ai.Call("Let me look at your workspace.", "call_1", "get_setup", `{"detail":"all"}`)},
			{"two tool calls", ai.Turn{Stop: ai.StopTools, Usage: ai.Usage{InputTokens: 5, OutputTokens: 5},
				Blocks: []ai.Block{
					{ToolCall: &ai.ToolCall{ID: "call_1", Name: "list_catalog", Input: []byte(`{}`)}},
					{ToolCall: &ai.ToolCall{ID: "call_2", Name: "get_setup", Input: []byte(`{"detail":"all"}`)}}}}},
			{"cut off", ai.Turn{Stop: ai.StopLength, Blocks: []ai.Block{{Text: "And then"}},
				Usage: ai.Usage{InputTokens: 9, OutputTokens: 64}}},
			{"refused", ai.Turn{Stop: ai.StopRefused, Usage: ai.Usage{InputTokens: 9}}},
		} {
			c.wire.play(tc.turn)
			var streamed strings.Builder
			got, err := c.provider.Converse(t.Context(), ai.Request{Model: c.models.Setup().ID,
				Capabilities: c.models.Setup().Capabilities.Intersect(c.provider.Supports()),
				Instructions: "Help.",
				Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Where do I start?"},
					{Context: "They're its owner."}}}}},
				func(text string) { streamed.WriteString(text) })
			if err != nil {
				t.Errorf("%s, %s: %v", c.name, tc.name, err)
				continue
			}
			var whole strings.Builder
			for _, b := range tc.turn.Blocks {
				whole.WriteString(b.Text)
			}
			text := whole.String()
			if streamed.String() != text || got.Stop != tc.turn.Stop {
				t.Errorf("%s, %s: streamed %q, stopped %q; want %q, %q", c.name, tc.name, streamed.String(), got.Stop,
					text, tc.turn.Stop)
			}
			if !slices.EqualFunc(got.ToolCalls(), tc.turn.ToolCalls(), func(a, b ai.ToolCall) bool {
				return a.ID == b.ID && a.Name == b.Name && string(a.Input) == string(b.Input)
			}) {
				t.Errorf("%s, %s: tool calls %+v, want %+v", c.name, tc.name, got.ToolCalls(), tc.turn.ToolCalls())
			}
			if got.Usage.Model != c.models.Setup().ID || got.Usage.InputTokens != tc.turn.Usage.InputTokens ||
				got.Usage.OutputTokens != tc.turn.Usage.OutputTokens {
				t.Errorf("%s, %s: usage %+v, want %+v", c.name, tc.name, got.Usage, tc.turn.Usage)
			}
		}
	}
}

// A provider that can't be reached, or answers with an error, is ErrUnavailable, never what it said.
func TestConformanceUnavailable(t *testing.T) {
	t.Parallel()
	for _, c := range providers(t) {
		c.wire.status = http.StatusUnauthorized
		_, err := c.provider.Converse(t.Context(), ai.Request{Model: c.models.Setup().ID, Instructions: "Help.",
			Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Hi"}}}}}, func(string) {})
		if !errors.Is(err, ai.ErrUnavailable) || strings.Contains(err.Error(), "account 42") {
			t.Errorf("%s: %v, want ErrUnavailable, without what the server said", c.name, err)
		}
	}
}

// Through the service, on every provider, the onboarding interview runs the same: the model reads the catalog,
// recommends, and proposes a plan, which saves nothing until the person confirms it; its replies stream; each call's
// usage is recorded, priced from the registry, on the setup role's model. Two workspaces, and neither sees the
// other's.
func TestConformanceConversation(t *testing.T) {
	t.Parallel()
	for _, p := range providers(t) {
		p.wire.play(
			ai.Call("", "call_1", "list_catalog", `{}`),
			ai.Call("", "call_2", "recommend_setup", interviewAnswers),
			ai.Say("Field service fits: you work at your customers' places."),
			ai.Call("", "call_3", "propose_setup_plan", fieldServicePlan),
			ai.Say("Confirm it below."),
		)
		c := newChatOn(t, nil, p.models)
		acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
		owner, outsider := c.member(acme, auth.RoleOwner), c.member(globex, auth.RoleOwner)
		interview := c.startFor(owner, "onboarding")
		if _, events := c.send(owner, interview, "We install heat pumps."); !strings.Contains(mustText(events),
			"Field service fits") {
			t.Fatalf("%s: the recommendation: %v", p.name, events)
		}
		_, events := c.send(owner, interview, "Field service, please.")
		proposal := proposed(t, events)
		if proposal.Status != "pending" || c.plans.plan(acme) != nil {
			t.Fatalf("%s: proposed %+v, saved %s: nothing is saved before it's confirmed", p.name, proposal,
				c.plans.plan(acme))
		}
		if code, _ := c.decide(outsider, interview, proposal, "confirm"); code != http.StatusNotFound {
			t.Errorf("%s: another workspace's owner deciding it: %d, want 404", p.name, code)
		}
		if code, decided := c.decide(owner, interview, proposal, "confirm"); code != http.StatusOK ||
			decided.Status != "confirmed" || c.plans.plan(acme) == nil {
			t.Errorf("%s: confirming: %d %+v", p.name, code, decided)
		}
		// Every request named the setup role's model; the tools went with each.
		for _, body := range p.wire.requests() {
			if body["model"] != p.models.Setup().ID || body["tools"] == nil {
				t.Errorf("%s: a request for %v, tools %v", p.name, body["model"], body["tools"] != nil)
			}
		}
		used := c.usage(acme)
		setup := p.models.Setup()
		cost, _ := setup.Cost(models.Tokens{Input: 100, Output: 20})
		if len(used) != 5 || used[0].Provider != p.name || used[0].Model != setup.ID || !used[0].Priced ||
			used[0].CostMicros != cost {
			t.Errorf("%s: usage %+v, want 5 calls on %s at %d millionths each", p.name, used, setup.ID, cost)
		}
		if len(c.usage(globex)) != 0 {
			t.Errorf("%s: the other workspace has usage", p.name)
		}
	}
}

// usage is what the workspace's calls used, oldest first.
func (a *api) usage(workspace uuid.UUID) []store.AiUsage {
	a.t.Helper()
	var rows []store.AiUsage
	err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		r, err := tx.Query(a.t.Context(), `SELECT * FROM ai.usage ORDER BY id`)
		if err != nil {
			return err
		}
		rows, err = pgx.CollectRows(r, pgx.RowToStructByPos[store.AiUsage])
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return rows
}
