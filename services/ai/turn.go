package ai

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// MaxSteps is how many times a turn asks the model: each step it may answer, or run tools and be asked again.
const MaxSteps = 8

// turnTimeout bounds a whole turn, every step's model call and tool included.
const turnTimeout = 5 * time.Minute

// sendMessage stores the person's message, then streams the reply. Everything that can refuse the message (who's
// asking, the policy, the conversation being theirs, the limits) answers before the stream starts, as an ordinary
// error; once it starts it's 200, and a failure is the stream's error event.
func (s *Service) sendMessage(ctx context.Context, in *sendMessageInput) (*huma.StreamResponse, error) {
	a, err := s.asking(ctx)
	if err != nil {
		return nil, err
	}
	conversation := in.ConversationID.UUID()
	a.page = in.Body.Page
	var purpose string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		c, err := q.Conversation(ctx, store.ConversationParams{ID: conversation, UserID: a.user})
		if err != nil {
			return err
		}
		purpose = c.Purpose
		last, err := q.LastUsed(ctx, store.LastUsedParams{UserID: a.user, ConversationID: conversation})
		if last.After(time.Unix(0, 0)) {
			a.lastSeen = last
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoConversation
	}
	if err != nil {
		return nil, err
	}
	if err := s.admit(ctx, a); err != nil {
		return nil, err
	}
	// What's true as they send it goes with their message, kept: what the model is told of an earlier message never
	// changes, so the conversation it's handed only grows at its end.
	message := Message{Role: RoleUser, Blocks: []Block{{Text: in.Body.Text},
		{Context: s.turnContext(ctx, a, conversation, time.Now())}}}
	if _, err := s.store(ctx, a, conversation, message, titleFrom(in.Body.Text)); err != nil {
		return nil, err
	}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		hctx.SetHeader("Content-Type", "text/event-stream; charset=utf-8")
		hctx.SetHeader("Cache-Control", "no-store")
		hctx.SetHeader("X-Accel-Buffering", "no")
		hctx.SetStatus(http.StatusOK)
		out := events{w: hctx.BodyWriter()}
		// The turn runs to its end even if the person goes, so what it says is stored for them to read when they
		// come back: only the stream stops.
		turnCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnTimeout)
		defer cancel()
		s.turn(turnCtx, a, conversation, purpose, out.send)
	}}, nil
}

// events writes server-sent events, each flushed as it's written.
type events struct{ w io.Writer }

func (e events) send(event string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", event, raw); err != nil {
		return // the person went: the turn goes on, stored, without them
	}
	switch w := e.w.(type) {
	case http.Flusher:
		w.Flush()
	case http.ResponseWriter:
		_ = http.NewResponseController(w).Flush()
	}
}

// The stream's events' data.
type (
	textEvent struct {
		Text string `json:"text"`
	}
	toolEvent struct {
		Name  string `json:"name"`
		Title string `json:"title"`
	}
	doneEvent struct {
		MessageID typeid.MessageID `json:"message_id"`
	}
	errorEvent struct {
		Message string `json:"message"`
	}
)

// turn is the loop (docs/engineering/assistant.md#a-turn): ask the model with the conversation so far, store its
// reply, run the tools it asks for and store their results, and ask again, until it answers or MaxSteps runs out.
//
// Setup and help run on the installation's setup role, whatever the workspace's plan or its owners' choice: the
// installation pays for them, and they aren't metered. Once a turn acts in the workspace (an action's tool), the rest
// of it is the workspace's own work, on the model its owners chose, metered.
func (s *Service) turn(ctx context.Context, a asker, conversation uuid.UUID, purpose string, send func(string, any)) {
	fail := func(msg string) { send("error", errorEvent{Message: msg}) }
	withActions := s.actions != nil && purpose != purposeOnboarding
	acting := false
	for range MaxSteps {
		history, err := s.history(ctx, a, conversation)
		if err != nil {
			slog.ErrorContext(ctx, "reading a conversation", "error", err.Error())
			fail("Something went wrong on our side. Try again in a moment.")
			return
		}
		r := s.models.roles[s.models.setup]
		if acting {
			r = s.workspaceRoute(ctx, a)
		}
		reply, answered, err := s.converse(ctx, r, Request{Instructions: instructionsFor(purpose, withActions),
			Messages: history, Tools: providerTools(withActions)},
			func(text string) { send("text", textEvent{Text: text}) })
		switch {
		case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
			slog.WarnContext(ctx, "a turn ran out of time", "outcome", "timed_out", "timeout", turnTimeout.String())
			fail("That took longer than one reply may. Ask again to carry on.")
			return
		case err != nil:
			if !errors.Is(err, ErrUnavailable) {
				slog.ErrorContext(ctx, "asking the model", "error", err.Error())
			}
			fail("The assistant can't be reached just now. Try again in a moment.")
			return
		}
		s.recordUsage(ctx, a, conversation, answered, reply.Usage, acting)
		if len(reply.Blocks) == 0 { // never asked from again: a refusal, or a turn that ended saying nothing
			if reply.Stop == StopRefused {
				fail("The assistant can't help with that. Try asking another way.")
				return
			}
			slog.WarnContext(ctx, "the model ended its turn with nothing to show", "outcome", "empty_reply",
				"stop", string(reply.Stop))
			fail("The assistant didn't answer that time. Try again.")
			return
		}
		stored, err := s.store(ctx, a, conversation, Message{Role: RoleAssistant, Blocks: reply.Blocks,
			Raw: reply.Raw}, "")
		if err != nil {
			slog.ErrorContext(ctx, "storing a reply", "error", err.Error())
			fail("Something went wrong on our side. Try again in a moment.")
			return
		}
		calls := reply.ToolCalls()
		switch reply.Stop {
		case StopRefused:
			fail("The assistant can't help with that. Try asking another way.")
			return
		case StopLength:
			// Cut off at its longest: said, not passed off as a whole reply. A tool call it was writing never runs,
			// and is answered so, so the conversation stays one the model can be asked from again.
			slog.WarnContext(ctx, "a reply was cut off at its longest", "outcome", "truncated")
			if len(calls) > 0 {
				if _, err := s.store(ctx, a, conversation, Message{Role: RoleUser, Blocks: cutOff(calls)},
					""); err != nil {
					slog.ErrorContext(ctx, "storing tools' results", "error", err.Error())
				}
			}
			fail("That reply was cut short. Ask the assistant to carry on.")
			return
		case StopDone, StopTools:
		}
		if len(calls) == 0 {
			send("done", doneEvent{MessageID: typeid.MessageID(stored)})
			return
		}
		results := make([]Block, 0, len(calls))
		for _, call := range calls {
			if t, ok := findTool(call.Name); ok && t.actions {
				acting = true
			}
			results = append(results, Block{ToolResult: s.runTool(ctx, a, conversation, call, send)})
		}
		if _, err := s.store(ctx, a, conversation, Message{Role: RoleUser, Blocks: results}, ""); err != nil {
			slog.ErrorContext(ctx, "storing tools' results", "error", err.Error())
			fail("Something went wrong on our side. Try again in a moment.")
			return
		}
	}
	slog.WarnContext(ctx, "a turn used every step it may", "outcome", "capped", "steps", MaxSteps)
	fail("That took more steps than one reply may. Ask again to carry on.")
}

// cutOff answers the tool calls of a reply cut off at its longest: none of them ran.
func cutOff(calls []ToolCall) []Block {
	out := make([]Block, 0, len(calls))
	for _, c := range calls {
		raw, _ := json.Marshal(map[string]string{"error": "Your reply was cut off before this call was whole, so " +
			"it didn't run."})
		out = append(out, Block{ToolResult: &ToolResult{CallID: c.ID, Content: string(raw), IsError: true}})
	}
	return out
}

// toolTitle says what the assistant is doing while a tool runs, for the person: an action by its own summary
// ("Reading: List a workspace's teams"), any other tool by its title.
func (s *Service) toolTitle(t tool, input []byte) string {
	if t.name != "call_action" {
		return t.title
	}
	var in struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(input, &in) != nil {
		return t.title
	}
	action, ok := s.action(in.Name)
	if !ok {
		return t.title
	}
	if action.Method() == http.MethodGet {
		return "Reading: " + action.Title
	}
	return "Preparing: " + action.Title
}

// runTool runs one tool call as the person: its input checked against its schema first, and their role by the tool.
// Whatever goes wrong goes back to the model as an error result, which it can tell the person about or try again.
func (s *Service) runTool(ctx context.Context, a asker, conversation uuid.UUID, tc ToolCall,
	send func(string, any)) *ToolResult {
	result := func(v any, isErr bool) *ToolResult {
		raw, _ := json.Marshal(v)
		return &ToolResult{CallID: tc.ID, Content: string(raw), IsError: isErr}
	}
	t, ok := findTool(tc.Name)
	if !ok || (t.actions && s.actions == nil) {
		return result(map[string]string{"error": "There's no tool called " + tc.Name + "."}, true)
	}
	send("tool", toolEvent{Name: t.name, Title: s.toolTitle(t, tc.Input)})
	input, err := t.decode(tc.Input)
	if err != nil {
		return result(map[string]string{"error": err.Error()}, true)
	}
	out, show, err := t.run(ctx, s, call{asker: a, conversation: conversation, id: tc.ID}, input)
	switch {
	case errors.Is(err, errToolInput), errors.Is(err, errToolRole):
		return result(map[string]string{"error": err.Error()}, true)
	case err != nil:
		slog.ErrorContext(ctx, "running the assistant's tool", "tool", t.name, "error", err.Error())
		return result(map[string]string{"error": "It failed on Harbinger's side, not because of the input. Try " +
			"once more, or tell the person it isn't working just now."}, true)
	}
	switch show := show.(type) {
	case *Link:
		send("link", show)
	case *Proposal:
		send("proposal", show)
	}
	return result(out, false)
}

// history is the conversation so far, for the model: its latest maxShown messages, starting at one of the person's
// own (never a tool's result, whose call would be cut off), with the person's consecutive messages joined.
//
// A conversation longer than that is cut from its start, and where it's cut moves as it grows: a model that binds its
// reasoning to everything before it would refuse that reasoning back, so a cut conversation's replies are handed back
// without it (their Blocks, not their Raw).
func (s *Service) history(ctx context.Context, a asker, conversation uuid.UUID) ([]Message, error) {
	var rows []store.AiMessage
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Messages(ctx, store.MessagesParams{ConversationID: conversation, UserID: a.user,
			RowLimit: maxShown})
		return err
	})
	if err != nil {
		return nil, err
	}
	cut := len(rows) >= maxShown
	var out []Message
	for _, row := range rows {
		m, err := fromRow(row)
		if err != nil {
			return nil, err
		}
		if cut {
			m.Raw = nil
		}
		if len(out) == 0 && (m.Role != RoleUser || !hasText(m)) {
			continue
		}
		if n := len(out); n > 0 && m.Role == RoleUser && out[n-1].Role == RoleUser {
			out[n-1].Blocks = append(out[n-1].Blocks, m.Blocks...)
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func hasText(m Message) bool {
	for _, b := range m.Blocks {
		if b.Text != "" {
			return true
		}
	}
	return false
}

// store keeps a message in the conversation, and marks it used, titling it from the person's first message.
func (s *Service) store(ctx context.Context, a asker, conversation uuid.UUID, m Message, title string) (uuid.UUID, error) {
	blocks, err := json.Marshal(m.Blocks)
	if err != nil {
		return uuid.UUID{}, err
	}
	var raw []byte
	if m.Raw != nil {
		if raw, err = json.Marshal(m.Raw); err != nil {
			return uuid.UUID{}, err
		}
	}
	var row store.AiMessage
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if row, err = q.AddMessage(ctx, store.AddMessageParams{Role: string(m.Role), Blocks: blocks, Raw: raw,
			ConversationID: conversation, UserID: a.user}); err != nil {
			return err
		}
		return q.TouchConversation(ctx, store.TouchConversationParams{ID: conversation, UserID: a.user, Title: title})
	})
	return row.ID, err
}

// fromRow is a stored message, as the provider seam speaks it.
func fromRow(row store.AiMessage) (Message, error) {
	m := Message{Role: Role(row.Role)}
	if err := json.Unmarshal(row.Blocks, &m.Blocks); err != nil {
		return Message{}, err
	}
	if len(row.Raw) > 0 {
		m.Raw = &Raw{}
		if err := json.Unmarshal(row.Raw, m.Raw); err != nil {
			return Message{}, err
		}
	}
	return m, nil
}

// recordUsage keeps what a model call on r used, costed from the model registry's prices: unpriced, flagged, where the
// model that answered has none. Setup and help aren't metered (docs/product/pricing.md): recorded, never charged; the
// workspace's own work (metered: acting in it) is. A failure to record is logged, never the person's problem.
func (s *Service) recordUsage(ctx context.Context, a asker, conversation uuid.UUID, r route, u Usage, metered bool) {
	provider, model, cost, priced := s.priced(ctx, r, u)
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		return store.New(tx).AddUsage(ctx, store.AddUsageParams{UserID: a.user, ConversationID: &conversation,
			Provider: provider, Model: model, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
			CacheReadTokens: u.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens, CostMicros: cost,
			Priced: priced, Metered: metered})
	})
	if err != nil {
		slog.ErrorContext(ctx, "recording the assistant's usage", "error", err.Error())
	}
}

// workspaceRoute is the model the workspace's own work runs on: its owners' choice, or its plan's default. Where that
// can't be read, the setup role's, logged: the person still gets an answer.
func (s *Service) workspaceRoute(ctx context.Context, a asker) route {
	setup := s.models.roles[s.models.setup]
	var choice string
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		row, err := store.New(tx).GetPolicy(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		choice = row.ModelChoice
		return err
	})
	var role models.Role
	if err == nil {
		role, err = s.defaultRole(ctx, a.workspace)
	}
	var r route
	if err == nil {
		r, err = s.models.route("the workspace's model", s.models.metered(choice, role))
	}
	if err != nil {
		slog.ErrorContext(ctx, "reading the workspace's model", "error", err.Error())
		return setup
	}
	return r
}

// maxDecisions is how many of a conversation's latest proposals the model is told the fate of.
const maxDecisions = 10

// turnContext is the request's context (askerContext), with the conversation's latest proposals and what came of
// them, so the model knows what the person confirmed.
func (s *Service) turnContext(ctx context.Context, a asker, conversation uuid.UUID, now time.Time) string {
	var rows []store.AiProposal
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Proposals(ctx, store.ProposalsParams{ConversationID: conversation, UserID: a.user})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "reading a conversation's proposals", "error", err.Error())
	}
	if len(rows) > maxDecisions {
		rows = rows[len(rows)-maxDecisions:]
	}
	var decisions []decision
	for _, row := range rows {
		p, err := s.toProposal(row)
		if err != nil {
			continue
		}
		d := decision{Summary: p.Summary, Status: p.Status}
		if p.Outcome != nil {
			d.Did = p.Outcome.Message
			if p.Outcome.Link != nil {
				d.Page = p.Outcome.Link.Path
			}
		}
		decisions = append(decisions, d)
	}
	return askerContext(a, now, decisions)
}
