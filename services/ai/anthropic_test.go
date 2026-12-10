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

	"github.com/flagon-io/harbinger/services/ai"
)

// standIn is Anthropic's Messages API as far as the provider uses it: it keeps each request's body and answers with
// the next scripted stream of events.
type standIn struct {
	mu      sync.Mutex
	bodies  []map[string]any
	headers []http.Header
	streams [][]string
	status  int
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.bodies, s.headers = append(s.bodies, body), append(s.headers, r.Header.Clone())
	if s.status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	events := s.streams[0]
	s.streams = s.streams[1:]
	for _, e := range events {
		var probe struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(e), &probe)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", probe.Type, e)
	}
}

// aToolCall is a reply that says a few words, thinks, and asks for a tool, as the API streams one.
var aToolCall = []string{
	`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":1200,"output_tokens":1,"cache_read_input_tokens":800,"cache_creation_input_tokens":0}}}`,
	`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig-1"}}`,
	`{"type":"content_block_stop","index":0}`,
	`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Let me look "}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"at your workspace."}}`,
	`{"type":"content_block_stop","index":1}`,
	`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_setup","input":{}}}`,
	`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"detail\":"}}`,
	`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"all\"}"}}`,
	`{"type":"content_block_stop","index":2}`,
	`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":50}}`,
	`{"type":"message_stop"}`,
}

// anAnswer is a reply that finishes.
var anAnswer = []string{
	`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":10,"output_tokens":1}}}`,
	`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
	`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"You're all set."}}`,
	`{"type":"content_block_stop","index":0}`,
	`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`,
	`{"type":"message_stop"}`,
}

// The provider asks Anthropic's API as the design says (the model, adaptive thinking, the fallback, its instructions
// cached, strict tools), streams the reply's text as it comes, and hands its own reply back whole, thinking and all,
// on the next turn.
func TestAnthropic(t *testing.T) {
	t.Parallel()
	s := &standIn{streams: [][]string{aToolCall, anAnswer}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	p := ai.NewAnthropic("sk-ant-test", srv.URL)
	req := ai.Request{Instructions: "You help people set up their workspace.", Context: "They're its owner.",
		Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Where do I start?"}}}},
		Tools: []ai.Tool{{Name: "get_setup", Description: "What's set up.", Schema: map[string]any{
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
	next.Messages = append(next.Messages, ai.Message{Role: ai.RoleAssistant, Blocks: turn.Blocks, Raw: turn.Raw},
		ai.Message{Role: ai.RoleUser, Blocks: []ai.Block{{ToolResult: &ai.ToolResult{CallID: "toolu_1",
			Content: `{"role":"owner"}`}}}})
	turn, err = p.Converse(t.Context(), next, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if turn.Stop != ai.StopDone || len(turn.Blocks) != 1 || turn.Blocks[0].Text != "You're all set." {
		t.Errorf("second turn %+v", turn)
	}
	messages, _ := s.bodies[1]["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("messages %v", messages)
	}
	replayed, _ := json.Marshal(messages[1])
	if !strings.Contains(string(replayed), `"signature":"sig-1"`) || !strings.Contains(string(replayed), `"toolu_1"`) {
		t.Errorf("the reply handed back %s, want it whole", replayed)
	}
	result, _ := json.Marshal(messages[2])
	if !strings.Contains(string(result), `"tool_result"`) {
		t.Errorf("the tool's result %s", result)
	}
}

// An error from the API is ErrUnavailable, and never repeats what the API said.
func TestAnthropicUnavailable(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(&standIn{status: http.StatusUnauthorized})
	t.Cleanup(srv.Close)
	_, err := ai.NewAnthropic("sk-ant-test", srv.URL).Converse(t.Context(), ai.Request{Instructions: "Help.",
		Messages: []ai.Message{{Role: ai.RoleUser, Blocks: []ai.Block{{Text: "Hi"}}}}}, func(string) {})
	if !errors.Is(err, ai.ErrUnavailable) {
		t.Errorf("err %v, want ErrUnavailable", err)
	}
}
