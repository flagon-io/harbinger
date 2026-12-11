package ai

import (
	"context"
	"strings"
	"sync"

	"github.com/flagon-io/harbinger/services/ai/models"
)

// Scripted is a provider that answers from a script rather than a model: the tests' stand-in, since the model is
// someone else's. Each call to Converse plays the next turn and keeps the request it was asked with, for a test to
// read. With the script played out, it answers "Done." and stops.
type Scripted struct {
	mu       sync.Mutex
	turns    []Turn
	requests []Request
	// Fail, when set, is what every call answers instead.
	Fail error
}

// NewScripted returns a provider playing turns in order.
func NewScripted(turns ...Turn) *Scripted { return &Scripted{turns: turns} }

// Say is a turn that says text and finishes.
func Say(text string) Turn {
	return Turn{Blocks: []Block{{Text: text}}, Stop: StopDone, Usage: scriptedUsage}
}

// Call is a turn that says text, if any, then asks for one tool, its input given as JSON.
func Call(text, id, name, input string) Turn {
	var blocks []Block
	if text != "" {
		blocks = append(blocks, Block{Text: text})
	}
	blocks = append(blocks, Block{ToolCall: &ToolCall{ID: id, Name: name, Input: []byte(input)}})
	return Turn{Blocks: blocks, Stop: StopTools, Usage: scriptedUsage}
}

// scriptedUsage is what every scripted turn says it used: a little, so metering has something to count. It names no
// model, so it's costed as the model it was asked for.
var scriptedUsage = Usage{InputTokens: 100, OutputTokens: 20}

// Name implements Provider.
func (*Scripted) Name() string { return "scripted" }

// Supports implements Provider: everything, so a request carries all its model supports.
func (*Scripted) Supports() models.Capabilities {
	return models.Capabilities{Streaming: true, StrictTools: true, Thinking: models.Adaptive, Effort: true,
		PromptCaching: true, ServerFallback: true, SystemMessages: true}
}

// Converse implements Provider: the next turn, its text emitted a word at a time, as a model's would be.
func (s *Scripted) Converse(ctx context.Context, req Request, emit func(string)) (Turn, error) {
	s.mu.Lock()
	s.requests = append(s.requests, req)
	if s.Fail != nil {
		s.mu.Unlock()
		return Turn{}, s.Fail
	}
	turn := Say("Done.")
	if len(s.turns) > 0 {
		turn, s.turns = s.turns[0], s.turns[1:]
	}
	s.mu.Unlock()
	for _, b := range turn.Blocks {
		for word := range strings.SplitAfterSeq(b.Text, " ") {
			if err := ctx.Err(); err != nil {
				return Turn{}, err
			}
			if word != "" {
				emit(word)
			}
		}
	}
	return turn, nil
}

// Requests are the requests it was asked, in order.
func (s *Scripted) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}
