package ai

import (
	"context"
	"encoding/json/jsontext"
	"errors"
)

// Provider is the seam between the ai service and whoever runs the models: Anthropic's, through its SDK (Anthropic), a
// scripted stand-in in tests (Scripted), or another provider later. Everything above it (conversations, tools,
// metering, the policy) speaks only these types, so a provider is swapped without touching any of it.
type Provider interface {
	// Name names the provider, as AI_PROVIDER does: what usage is recorded against.
	Name() string
	// Converse runs one turn of the model's reply to req: each piece of text as it's written, to emit, then the
	// whole turn, with any tool calls it asks for and what it used. A turn that asks for tools stops at them: the
	// caller runs them and asks again with their results.
	Converse(ctx context.Context, req Request, emit func(text string)) (Turn, error)
}

// Request is everything a turn is asked from.
type Request struct {
	// Instructions are the system prompt: who the assistant is, its rules, and how it treats what it reads. The same
	// for every request of a kind, so a provider can cache it.
	Instructions string
	// Context is what's true of this request (who's asking, their role, the workspace), after the instructions. Data
	// the assistant is told about, never more instructions.
	Context string
	// Messages are the conversation so far, the person's newest last.
	Messages []Message
	// Tools are what the assistant may call.
	Tools []Tool
}

// Role is who said a message.
type Role string

// The roles.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn of a conversation.
type Message struct {
	Role   Role
	Blocks []Block
	// Raw is a provider's own form of an assistant turn (its reasoning included), handed back as it was to the same
	// provider, which may need it whole; another provider ignores it, and uses Blocks.
	Raw *Raw
}

// Raw is a provider's own form of a turn, and which provider's.
type Raw struct {
	Provider string         `json:"provider"`
	Value    jsontext.Value `json:"value"`
}

// Block is one part of a message: text, a tool call the assistant made, or a tool's result, which the person's turn
// carries back. Exactly one is set.
type Block struct {
	Text       string      `json:"text,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
}

// ToolCall is the assistant asking to run a tool.
type ToolCall struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Input jsontext.Value `json:"input"`
}

// ToolResult is what running a tool answered, as JSON, or why it couldn't run.
type ToolResult struct {
	CallID  string `json:"call_id"`
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
}

// Tool is something the assistant may call: its name, what it does, and its input's JSON Schema.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
}

// Stop is why a turn ended.
type Stop string

// The ways a turn ends.
const (
	// StopDone is the reply finished.
	StopDone Stop = "done"
	// StopTools is the reply asking for tools: run them, and ask again.
	StopTools Stop = "tools"
	// StopLength is the reply cut off at its longest.
	StopLength Stop = "length"
	// StopRefused is the provider declining to answer.
	StopRefused Stop = "refused"
)

// Turn is the model's reply, whole.
type Turn struct {
	Blocks []Block
	Stop   Stop
	Raw    *Raw
	Usage  Usage
}

// ToolCalls are the tool calls the turn asks for.
func (t Turn) ToolCalls() []ToolCall {
	var out []ToolCall
	for _, b := range t.Blocks {
		if b.ToolCall != nil {
			out = append(out, *b.ToolCall)
		}
	}
	return out
}

// Usage is what a turn used, and what it cost at the provider's published prices.
type Usage struct {
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	// CostMicros is the provider's price for it, in millionths of a US dollar.
	CostMicros int64
}

// ErrUnavailable is a provider that couldn't be reached, or answered with an error of its own: the person is told to
// try again, never what it said.
var ErrUnavailable = errors.New("ai: the model provider is unavailable")
