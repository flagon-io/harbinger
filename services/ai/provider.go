package ai

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"

	"github.com/flagon-io/harbinger/services/ai/models"
)

// Provider is the seam between the ai service and whoever runs the models: Anthropic's protocol, through its SDK
// (Anthropic); the OpenAI-compatible chat completions protocol, which self-hosted model servers and AI gateways speak
// (OpenAICompatible); a scripted stand-in in tests (Scripted). Everything above it (conversations, tools, metering,
// the policy) speaks only these types and asks for a model role, never a model, so a provider is swapped, or another
// added, without touching any of it.
type Provider interface {
	// Name names the provider, as AI_PROVIDER and the model registry do: what usage is recorded against.
	Name() string
	// Supports is what the provider's protocol can carry. What a request uses is what both it and the model support
	// (models.Capabilities.Intersect), and the service degrades cleanly where either doesn't.
	Supports() models.Capabilities
	// Converse runs one turn of the model's reply to req: each piece of text as it's written, to emit, then the
	// whole turn, with any tool calls it asks for and what it used. A turn that asks for tools stops at them: the
	// caller runs them and asks again with their results.
	Converse(ctx context.Context, req Request, emit func(text string)) (Turn, error)
}

// Request is everything a turn is asked from.
type Request struct {
	// Model is the model's ID at the provider, as the registry has it: the service resolved it from a role.
	Model string
	// Capabilities are what the request may use: what the model and the provider both support.
	Capabilities models.Capabilities
	// MaxOutputTokens is the model's longest reply, from the registry.
	MaxOutputTokens int64
	// Instructions are the system prompt: who the assistant is, its rules, and how it treats what it reads. The same
	// for every request of a conversation, so a provider can cache it, and a model that binds its reasoning to what
	// came before it can be handed that reasoning back.
	Instructions string
	// Messages are the conversation so far, the person's newest last. What was true when the person sent each of
	// theirs (who's asking, their role, the page, the day) is a Context block kept with it, so the conversation only
	// ever grows at its end.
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

// Block is one part of a message: text, a tool call the assistant made, a tool's result, which the person's turn
// carries back, or the context the service sent with the person's message. Exactly one is set.
type Block struct {
	Text       string      `json:"text,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
	// Context is what was true when the person sent the message (askerContext): the service's, never the person's
	// words, never shown to them, and data the assistant is told, never more instructions. A provider gives it to
	// the model as its own (a system message where the model takes one), after the person's message.
	Context string `json:"context,omitempty"`
}

// contextOf is the context blocks of a message, joined, and the rest of its blocks.
func contextOf(blocks []Block) (string, []Block) {
	var said []string
	rest := make([]Block, 0, len(blocks))
	for _, b := range blocks {
		if b.Context != "" {
			said = append(said, b.Context)
			continue
		}
		rest = append(rest, b)
	}
	return strings.Join(said, "\n"), rest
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

// Usage is what a turn used, as the provider reported it. The service costs it from the model registry's prices,
// never the provider.
type Usage struct {
	// Model is the model that answered, which may not be the one asked (a provider's own fallback).
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
}

// ErrUnavailable is a provider that couldn't be reached, or answered with an error of its own: the person is told to
// try again, never what it said.
var ErrUnavailable = errors.New("ai: the model provider is unavailable")
