package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/services/ai/models"
)

// OpenAICompatible calls models through the OpenAI-compatible chat completions protocol (POST …/chat/completions),
// which self-hosted model servers and AI gateways speak: one adapter for all of them, at AI_BASE_URL with AI_API_KEY.
// The protocol carries streaming and strict tools; thinking, effort, prompt caching and a server-side fallback it
// can't ask for, so a request through it goes without them (a server that caches on its own still reports what it
// read from its cache, and that's metered as such).
type OpenAICompatible struct {
	baseURL string
	key     string
	client  *http.Client
}

// NewOpenAICompatible returns the provider, calling baseURL (its path included, …/v1) with key.
func NewOpenAICompatible(baseURL, key string) *OpenAICompatible {
	return &OpenAICompatible{baseURL: strings.TrimRight(baseURL, "/"), key: key,
		// A reply streams for as long as it takes; the turn's own deadline bounds it. Only connecting is bounded here.
		client: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 2 * time.Minute, TLSHandshakeTimeout: 10 * time.Second}}}
}

// Name implements Provider.
func (*OpenAICompatible) Name() string { return "openai-compatible" }

// Supports implements Provider.
func (*OpenAICompatible) Supports() models.Capabilities {
	return models.Capabilities{Streaming: true, StrictTools: true, Thinking: models.NoThinking}
}

// The protocol's shapes, as far as the provider uses them.
type (
	oaiRequest struct {
		Model         string            `json:"model"`
		Messages      []oaiMessage      `json:"messages"`
		Tools         []oaiTool         `json:"tools,omitempty"`
		MaxTokens     int64             `json:"max_tokens,omitzero"`
		Stream        bool              `json:"stream"`
		StreamOptions *oaiStreamOptions `json:"stream_options,omitempty"`
	}
	oaiStreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	}
	oaiMessage struct {
		Role       string        `json:"role"`
		Content    *string       `json:"content"`
		ToolCalls  []oaiToolCall `json:"tool_calls,omitempty"`
		ToolCallID string        `json:"tool_call_id,omitempty"`
		Refusal    *string       `json:"refusal,omitempty"`
	}
	oaiToolCall struct {
		Index    *int        `json:"index,omitempty"`
		ID       string      `json:"id,omitempty"`
		Type     string      `json:"type,omitempty"`
		Function oaiFunction `json:"function"`
	}
	oaiFunction struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments"`
	}
	oaiTool struct {
		Type     string          `json:"type"`
		Function oaiToolFunction `json:"function"`
	}
	oaiToolFunction struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
		Strict      bool           `json:"strict,omitzero"`
	}
	oaiChoice struct {
		Message      *oaiMessage `json:"message,omitempty"`
		Delta        *oaiMessage `json:"delta,omitempty"`
		FinishReason *string     `json:"finish_reason"`
	}
	oaiUsage struct {
		PromptTokens        int64 `json:"prompt_tokens"`
		CompletionTokens    int64 `json:"completion_tokens"`
		PromptTokensDetails *struct {
			CachedTokens int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details,omitempty"`
	}
	oaiResponse struct {
		Model   string      `json:"model"`
		Choices []oaiChoice `json:"choices"`
		Usage   *oaiUsage   `json:"usage,omitempty"`
	}
)

// Converse implements Provider.
func (o *OpenAICompatible) Converse(ctx context.Context, req Request, emit func(string)) (Turn, error) {
	raw, err := json.Marshal(oaiBody(req))
	if err != nil {
		return Turn{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return Turn{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+o.key)
	res, err := o.client.Do(hreq)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Turn{}, err
		}
		slog.WarnContext(ctx, "the model provider couldn't be reached", "provider", o.Name(), "model", req.Model)
		return Turn{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		// What the server said stays unread: it may name the key's account. Only its status is logged.
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		slog.WarnContext(ctx, "the model provider answered with an error", "provider", o.Name(), "model", req.Model,
			"status", res.StatusCode)
		return Turn{}, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}
	acc := oaiAccumulator{model: req.Model}
	if req.Capabilities.Streaming {
		err = acc.stream(res.Body, emit)
	} else {
		var r oaiResponse
		if err = json.UnmarshalRead(io.LimitReader(res.Body, 16<<20), &r); err == nil {
			acc.add(r, emit)
		}
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Turn{}, err
		}
		slog.WarnContext(ctx, "the model provider's reply couldn't be read", "provider", o.Name(), "model", req.Model)
		return Turn{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return acc.turn(), nil
}

// oaiBody is req as the protocol takes it.
func oaiBody(req Request) oaiRequest {
	caps := req.Capabilities
	body := oaiRequest{Model: req.Model, Stream: caps.Streaming, MaxTokens: req.MaxOutputTokens}
	if caps.Streaming {
		body.StreamOptions = &oaiStreamOptions{IncludeUsage: true}
	}
	body.Messages = append(body.Messages, oaiMessage{Role: "system", Content: new(req.Instructions)})
	// The context of the person's newest message, after the instructions: a model behind this protocol keeps no
	// reasoning between requests that an earlier context's change could undo.
	if said := newestContext(req.Messages); said != "" {
		body.Messages = append(body.Messages, oaiMessage{Role: "system", Content: new(said)})
	}
	for _, t := range req.Tools {
		params := maps.Clone(t.Schema)
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		params["additionalProperties"] = false
		body.Tools = append(body.Tools, oaiTool{Type: "function", Function: oaiToolFunction{Name: t.Name,
			Description: t.Description, Parameters: params, Strict: caps.StrictTools}})
	}
	for _, m := range req.Messages {
		body.Messages = append(body.Messages, oaiMessages(m)...)
	}
	return body
}

// newestContext is the context the service sent with the person's newest message that has one, or "".
func newestContext(messages []Message) string {
	for _, message := range slices.Backward(messages) {
		var newest string
		for _, b := range message.Blocks {
			if b.Context != "" {
				newest = b.Context
			}
		}
		if newest != "" {
			return newest
		}
	}
	return ""
}

// oaiMessages is one message as the protocol takes it: an assistant's text and tool calls as one message; a person's
// tools' results each a message of their own, then their text.
func oaiMessages(m Message) []oaiMessage {
	var text []string
	if m.Role == RoleAssistant {
		out := oaiMessage{Role: "assistant"}
		for _, b := range m.Blocks {
			switch {
			case b.ToolCall != nil:
				out.ToolCalls = append(out.ToolCalls, oaiToolCall{ID: b.ToolCall.ID, Type: "function",
					Function: oaiFunction{Name: b.ToolCall.Name, Arguments: string(b.ToolCall.Input)}})
			case b.Text != "":
				text = append(text, b.Text)
			}
		}
		if len(text) > 0 {
			out.Content = new(strings.Join(text, "\n\n"))
		}
		return []oaiMessage{out}
	}
	var out []oaiMessage
	for _, b := range m.Blocks {
		switch {
		case b.ToolResult != nil:
			content := b.ToolResult.Content
			if b.ToolResult.IsError {
				content = "Error: " + content
			}
			out = append(out, oaiMessage{Role: "tool", ToolCallID: b.ToolResult.CallID, Content: new(content)})
		case b.Text != "":
			text = append(text, b.Text)
		}
	}
	if len(text) > 0 {
		out = append(out, oaiMessage{Role: "user", Content: new(strings.Join(text, "\n\n"))})
	}
	return out
}

// oaiAccumulator builds a turn from a reply, whole or streamed a piece at a time.
type oaiAccumulator struct {
	model  string
	text   strings.Builder
	calls  []*oaiToolCall
	finish string
	usage  oaiUsage
}

// stream reads a streamed reply's events, emitting its text as it comes.
func (a *oaiAccumulator) stream(r io.Reader, emit func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			return nil
		}
		var chunk oaiResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return err
		}
		a.add(chunk, emit)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if a.finish == "" {
		return io.ErrUnexpectedEOF // cut off before it said why it stopped
	}
	return nil
}

// add takes in one reply, or one piece of a streamed one.
func (a *oaiAccumulator) add(r oaiResponse, emit func(string)) {
	if r.Model != "" {
		a.model = r.Model
	}
	if r.Usage != nil {
		a.usage = *r.Usage
	}
	for _, c := range r.Choices {
		m := c.Delta
		if m == nil {
			m = c.Message
		}
		if c.FinishReason != nil && *c.FinishReason != "" {
			a.finish = *c.FinishReason
		}
		if m == nil {
			continue
		}
		if m.Refusal != nil && *m.Refusal != "" {
			a.finish = "content_filter"
		}
		if m.Content != nil && *m.Content != "" {
			a.text.WriteString(*m.Content)
			emit(*m.Content)
		}
		for _, tc := range m.ToolCalls {
			i := len(a.calls)
			if tc.Index != nil {
				i = *tc.Index
			}
			for len(a.calls) <= i {
				a.calls = append(a.calls, &oaiToolCall{})
			}
			call := a.calls[i]
			if tc.ID != "" {
				call.ID = tc.ID
			}
			call.Function.Name += tc.Function.Name
			call.Function.Arguments += tc.Function.Arguments
		}
	}
}

// turn is the reply as a Turn.
func (a *oaiAccumulator) turn() Turn {
	turn := Turn{Stop: StopDone}
	switch a.finish {
	case "tool_calls", "function_call":
		turn.Stop = StopTools
	case "length":
		turn.Stop = StopLength
	case "content_filter":
		turn.Stop = StopRefused
	}
	if a.text.Len() > 0 {
		turn.Blocks = append(turn.Blocks, Block{Text: a.text.String()})
	}
	for i, c := range slices.DeleteFunc(a.calls, func(c *oaiToolCall) bool { return c.Function.Name == "" }) {
		input := jsontext.Value(c.Function.Arguments)
		if !input.IsValid() {
			input = jsontext.Value("{}") // cut short: its schema check refuses it, and says so
		}
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i)
		}
		turn.Blocks = append(turn.Blocks, Block{ToolCall: &ToolCall{ID: id, Name: c.Function.Name, Input: input}})
	}
	if turn.Stop == StopDone && len(turn.ToolCalls()) > 0 {
		turn.Stop = StopTools // a server that says "stop" with tool calls in hand
	}
	cached := int64(0)
	if d := a.usage.PromptTokensDetails; d != nil {
		cached = min(d.CachedTokens, a.usage.PromptTokens)
	}
	turn.Usage = Usage{Model: a.model, InputTokens: a.usage.PromptTokens - cached,
		OutputTokens: a.usage.CompletionTokens, CacheReadTokens: cached}
	return turn
}
