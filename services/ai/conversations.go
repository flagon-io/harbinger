package ai

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// conversationsPath is where a person's conversations in a workspace are.
const conversationsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/conversations"

// conversationPath is one of them.
const conversationPath = conversationsPath + "/{conversationId}"

// registerConversations registers the conversations' operations.
func (s *Service) registerConversations(api huma.API, tags []string) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-conversation", Method: http.MethodPost, Path: conversationsPath, Tags: tags,
		Security: auth.SessionOnly(), DefaultStatus: http.StatusCreated, Extensions: httpapi.AnyMember(),
		Summary: "Start a conversation",
		Description: "Starts a conversation with the assistant, the signed-in person's own: nobody else, the " +
			"workspace's owners included, can read it. Its purpose is `assistant`, or `onboarding` for the " +
			"interview a new workspace starts with, which only its owners and admins start. 403 when the workspace's owners turned the assistant off, " +
			"and 503 when the installation has no model provider. `Location` is its path. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createConversation)
	huma.Register(api, huma.Operation{
		OperationID: "list-conversations", Method: http.MethodGet, Path: conversationsPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "List your conversations",
		Description: "The signed-in person's conversations with the assistant in the workspace, newest first, a page " +
			"at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next " +
			"page's URL in `Link` (rel=\"next\"). Nobody else's are listed.",
	}, s.listConversations)
	huma.Register(api, huma.Operation{
		OperationID: "get-conversation", Method: http.MethodGet, Path: conversationPath, Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "Get a conversation",
		Description: "One of the signed-in person's conversations, with its messages, oldest first: what they " +
			"asked, and the assistant's replies with the links it gave. Another person's, or another workspace's, " +
			"is 404.",
	}, s.getConversation)
	huma.Register(api, huma.Operation{
		OperationID: "delete-conversation", Method: http.MethodDelete, Path: conversationPath, Tags: tags,
		Security: auth.SessionOnly(), DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(),
		Summary: "Delete a conversation",
		Description: "Forgets one of the signed-in person's conversations and its messages. It's idempotent: one " +
			"already gone, or never theirs, is 204 too, and another person's is left alone. What its replies " +
			"used is kept, as usage.",
	}, s.deleteConversation)
	huma.Register(api, huma.Operation{
		OperationID: "create-conversation-message", Method: http.MethodPost, Path: conversationPath + "/messages",
		Tags: tags, Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "Send a message",
		Description: "Sends the person's message and answers with the assistant's reply as it's written, a stream " +
			"of server-sent events (`text/event-stream`): `text`, a piece of the reply; `tool`, a tool it's " +
			"running; `link`, a page it points to; `proposal`, a change it proposes, for the person to confirm or " +
			"decline (create-proposal-decision); `done`, the reply finished, with the stored message's " +
			"ID; or `error`, it couldn't finish, with a message for the person. Everything is stored as it " +
			"happens. Each message counts against two limits, " + strconv.Itoa(MessagesPerPerson) + " an hour for the " +
			"person and " + strconv.Itoa(MessagesPerWorkspace) + " a day for the workspace: past either it's 429, with " +
			"`Retry-After`. 403 when the workspace's owners turned the assistant off; 503 without a model " +
			"provider. Setup and help aren't metered.",
		Responses: map[string]*huma.Response{
			"200": {
				Description: "The reply, as server-sent events.",
				Content: map[string]*huma.MediaType{"text/event-stream": {
					Schema:  &huma.Schema{Type: huma.TypeString, Description: "Server-sent events: event, then data, a JSON object."},
					Example: exampleStream,
				}},
			},
		},
	}, s.sendMessage)
}

// exampleStream is a reply as the stream carries it.
const exampleStream = "event: tool\ndata: {\"name\":\"get_setup\",\"title\":\"Reading what's set up\"}\n\n" +
	"event: text\ndata: {\"text\":\"Next, verify \"}\n\n" +
	"event: text\ndata: {\"text\":\"your domain.\"}\n\n" +
	"event: link\ndata: {\"title\":\"Verified domains\",\"scope\":\"workspace\",\"path\":\"settings/domains\"}\n\n" +
	"event: done\ndata: {\"message_id\":\"msg_01kc5506hbfgyrwkttddy8v7gf\"}\n\n"

// Conversation is one of a person's conversations with the assistant.
type Conversation struct {
	ID        typeid.ConversationID `json:"id" doc:"The conversation's ID."`
	Purpose   string                `json:"purpose" enum:"assistant,onboarding" doc:"What it's for: assistant, the panel and the overview's chat; onboarding, the interview a new workspace starts with." example:"assistant"`
	Title     string                `json:"title" doc:"Its title: the start of its first message, or empty before there is one." example:"How do I invite my team?"`
	CreatedAt time.Time             `json:"created_at" doc:"When it started, in UTC." example:"2026-12-09T10:00:00Z"`
	UpdatedAt time.Time             `json:"updated_at" doc:"When it was last used, in UTC." example:"2026-12-09T10:05:00Z"`
}

// ConversationMessages is a conversation with its messages.
type ConversationMessages struct {
	ID        typeid.ConversationID `json:"id" doc:"The conversation's ID."`
	Purpose   string                `json:"purpose" enum:"assistant,onboarding" doc:"What it's for." example:"assistant"`
	Title     string                `json:"title" doc:"Its title." example:"How do I invite my team?"`
	CreatedAt time.Time             `json:"created_at" doc:"When it started, in UTC." example:"2026-12-09T10:00:00Z"`
	UpdatedAt time.Time             `json:"updated_at" doc:"When it was last used, in UTC." example:"2026-12-09T10:05:00Z"`
	Messages  []ChatMessage         `json:"messages" nullable:"false" doc:"Its messages, oldest first."`
}

// ChatMessage is a message as the person sees it: what they asked, or the assistant's reply, with the links it gave.
type ChatMessage struct {
	ID        typeid.MessageID `json:"id" doc:"The message's ID: for a reply, its last part's."`
	Role      string           `json:"role" enum:"user,assistant" doc:"Who said it." example:"assistant"`
	Text      string           `json:"text" doc:"What was said." example:"Start by inviting your team."`
	Links     []Link           `json:"links" nullable:"false" doc:"The settings pages the reply points to."`
	Proposals []Proposal       `json:"proposals" nullable:"false" doc:"The changes the reply proposed, each with whether the person has decided."`
	CreatedAt time.Time        `json:"created_at" doc:"When it was said, in UTC." example:"2026-12-09T10:00:00Z"`
}

func toConversation(c store.AiConversation) Conversation {
	return Conversation{ID: typeid.ConversationID(c.ID), Purpose: c.Purpose, Title: c.Title,
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC()}
}

type createConversationInput struct {
	httpapi.InWorkspace
	Body struct {
		Purpose string `json:"purpose,omitempty" enum:"assistant,onboarding" default:"assistant" doc:"What it's for: assistant, the panel and the overview's chat; onboarding, the interview a new workspace starts with, for its owners and admins." example:"assistant"`
	}
}

type conversationOutput struct {
	Location string `header:"Location" doc:"The conversation's path."`
	Body     Conversation
}

type listConversationsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listConversationsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Conversation `nullable:"false"`
}

type conversationInput struct {
	httpapi.InWorkspace
	ConversationID typeid.ConversationID `path:"conversationId" doc:"The conversation's ID."`
}

type conversationMessagesOutput struct {
	Body ConversationMessages
}

type sendMessageInput struct {
	httpapi.InWorkspace
	ConversationID typeid.ConversationID `path:"conversationId" doc:"The conversation's ID."`
	Body           struct {
		Text string `json:"text" minLength:"1" maxLength:"4000" doc:"The person's message, 1 to 4000 characters." example:"What should I set up first?"`
		Page string `json:"page,omitempty" required:"false" maxLength:"300" pattern:"^[A-Za-z0-9_./-]*$" doc:"The app's page the person is looking at, after the workspace's slug, so \"this\" means what's on it; empty for none." example:"settings/webhooks/webhook_01kc54x3swfmn9p7jcbnq7z2mv"`
	}
}

// errNoConversation is the answer for a conversation that doesn't exist, another person's, and another workspace's,
// alike.
var errNoConversation = huma.Error404NotFound("There's no such conversation.")

// asking is who the request acts as, and refuses one the assistant isn't for: anyone not signed in as a person, a
// workspace whose owners turned it off (403), an installation without a model provider (503).
func (s *Service) asking(ctx context.Context) (asker, error) {
	m, ok := auth.MembershipFrom(ctx)
	user, signedIn := auth.UserFrom(ctx)
	if !ok || !signedIn {
		return asker{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	principal, _ := auth.PrincipalFrom(ctx)
	a := asker{user: user, workspace: m.Workspace, role: m.Role, manages: access.Can(ctx, tenantsclient.ManageApps),
		principal: principal}
	p, err := s.policy(ctx)
	switch {
	case err != nil:
		return asker{}, err
	case !p.ProviderConfigured:
		return asker{}, huma.Error503ServiceUnavailable("The assistant isn't available on this installation.")
	case !p.AssistantEnabled:
		return asker{}, huma.Error403Forbidden("The workspace's owners turned the assistant off.")
	}
	return a, nil
}

func (s *Service) createConversation(ctx context.Context, in *createConversationInput) (*conversationOutput, error) {
	a, err := s.asking(ctx)
	if err != nil {
		return nil, err
	}
	purpose := cmp.Or(in.Body.Purpose, purposeAssistant)
	if purpose == purposeOnboarding && !a.manages {
		return nil, huma.Error403Forbidden("The onboarding interview is for the workspace's owners and admins.")
	}
	// The model it keeps for its whole life (docs/engineering/assistant.md#models-for-setup-and-for-work), chosen as it
	// starts.
	model := s.startingRoute(ctx, a, purpose).model.Ref().String()
	var c store.AiConversation
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		c, err = store.New(tx).CreateConversation(ctx, store.CreateConversationParams{UserID: a.user,
			Purpose: purpose, Model: model})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &conversationOutput{Location: conversationLocation(a.workspace, c.ID), Body: toConversation(c)}, nil
}

// The conversations' purposes: the panel's and the overview's, and the onboarding interview.
const (
	purposeAssistant  = "assistant"
	purposeOnboarding = "onboarding"
)

func (s *Service) listConversations(ctx context.Context, in *listConversationsInput) (*listConversationsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	var after uuid.UUID
	has, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ConversationsParams{UserID: user, RowLimit: in.Fetch()}
	if has {
		params.After = &after
	}
	var rows []store.AiConversation
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Conversations(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(c store.AiConversation) any { return c.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Conversation, 0, len(rows))
	for _, c := range rows {
		out = append(out, toConversation(c))
	}
	return &listConversationsOutput{Link: link, Body: out}, nil
}

func (s *Service) getConversation(ctx context.Context, in *conversationInput) (*conversationMessagesOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	user, signedIn := auth.UserFrom(ctx)
	if !ok || !signedIn {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	a := asker{user: user, workspace: m.Workspace, role: m.Role, manages: access.Can(ctx, tenantsclient.ManageApps)}
	var c store.AiConversation
	var rows []store.AiMessage
	var proposals []store.AiProposal
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if c, err = q.Conversation(ctx, store.ConversationParams{ID: in.ConversationID.UUID(), UserID: user}); err != nil {
			return err
		}
		if rows, err = q.Messages(ctx, store.MessagesParams{ConversationID: c.ID, UserID: user,
			RowLimit: maxShown}); err != nil {
			return err
		}
		proposals, err = q.Proposals(ctx, store.ProposalsParams{ConversationID: c.ID, UserID: user})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoConversation
	}
	if err != nil {
		return nil, err
	}
	return &conversationMessagesOutput{Body: ConversationMessages{ID: typeid.ConversationID(c.ID),
		Purpose: c.Purpose, Title: c.Title, CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
		Messages: shown(rows, a, s.proposalsByCall(proposals))}}, nil
}

// maxShown is how many of a conversation's latest stored messages are read, to show it or to ask from.
const maxShown = 200

// shown is a conversation's messages as the person sees them: what they asked, and each reply whole, its parts (the
// text around the tools it ran) joined, with the links it gave. The tools' results, which the person's side of the
// conversation carries back to the model, aren't shown.
func shown(rows []store.AiMessage, a asker, proposals map[string]Proposal) []ChatMessage {
	out := []ChatMessage{}
	for _, row := range rows {
		m, err := fromRow(row)
		if err != nil {
			continue
		}
		var text strings.Builder
		links, proposed := []Link{}, []Proposal{}
		for _, b := range m.Blocks {
			text.WriteString(b.Text)
			if b.ToolCall != nil {
				if l := linkFor(*b.ToolCall, a); l != nil {
					links = append(links, *l)
				}
				if p, ok := proposals[b.ToolCall.ID]; ok {
					proposed = append(proposed, p)
				}
			}
		}
		if m.Role == RoleUser && text.Len() == 0 {
			// Tools' results: a read's link (call_action's) is shown with the reply that ran it.
			if n := len(out); n > 0 && out[n-1].Role == string(RoleAssistant) {
				out[n-1].Links = append(out[n-1].Links, resultLinks(m.Blocks)...)
			}
			continue
		}
		if n := len(out); m.Role == RoleAssistant && n > 0 && out[n-1].Role == string(RoleAssistant) {
			out[n-1].ID, out[n-1].Text = typeid.MessageID(row.ID), out[n-1].Text+text.String()
			out[n-1].Links = append(out[n-1].Links, links...)
			out[n-1].Proposals = append(out[n-1].Proposals, proposed...)
			continue
		}
		out = append(out, ChatMessage{ID: typeid.MessageID(row.ID), Role: string(m.Role), Text: text.String(),
			Links: links, Proposals: proposed, CreatedAt: row.CreatedAt.UTC()})
	}
	return out
}

// resultLinks are the links tools' results gave: a read's page, as call_action answered it.
func resultLinks(blocks []Block) []Link {
	var out []Link
	for _, b := range blocks {
		if b.ToolResult == nil || b.ToolResult.IsError {
			continue
		}
		var r struct {
			Link *Link `json:"link"`
		}
		if json.Unmarshal([]byte(b.ToolResult.Content), &r) == nil && r.Link != nil && r.Link.Scope == "workspace" &&
			r.Link.Path != "" {
			out = append(out, *r.Link)
		}
	}
	return out
}

func (s *Service) deleteConversation(ctx context.Context, in *conversationInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		_, err := store.New(tx).DeleteConversation(ctx, store.DeleteConversationParams{ID: in.ConversationID.UUID(),
			UserID: user})
		return err
	})
	return nil, err
}

// conversationLocation is a conversation's path, in its workspace.
func conversationLocation(workspace, conversation uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/conversations/" +
		typeid.ConversationID(conversation).String()
}

// titleFrom is a conversation's title from its first message: its first line, cut to 80 characters at a word.
func titleFrom(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) <= 80 {
		return line
	}
	r := []rune(line)[:80]
	if i := strings.LastIndexByte(string(r), ' '); i > 40 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}
