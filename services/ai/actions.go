package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
)

// Actions (docs/engineering/assistant.md#actions): the assistant runs the workspace through the API's own operations,
// every one it may call (httpapi.ForAssistant), found by what they do and called as the person asking, through the
// same edge as any request of theirs, with exactly their permissions. Nothing here names an operation: a service's new
// operation is the assistant's the moment it's registered. Reads run as they're asked for; a change is proposed, and
// made only when the person confirms it, and recorded in the workspace's security log as theirs, through the assistant.

// Actions are the API's operations as the assistant calls them: internal/server's handler, in the API's process.
type Actions interface {
	// Actions are the operations the assistant may call, as tools.
	Actions() []mcp.Tool
	// Act serves an operation's request as p, through the API's edge, marked as through the assistant.
	Act(ctx context.Context, p auth.Principal, t mcp.Tool, r *http.Request) mcp.Response
}

// WithActions sets the operations the assistant calls: the API's handler. Without it (a process without the API) the
// assistant answers and sets up, and says it can't act.
func (s *Service) WithActions(a Actions) *Service {
	s.actions = a
	return s
}

// action is the tool called name, or false.
func (s *Service) action(name string) (mcp.Tool, bool) {
	if s.actions == nil {
		return mcp.Tool{}, false
	}
	all := s.actions.Actions()
	i := slices.IndexFunc(all, func(t mcp.Tool) bool { return t.Name == name })
	if i < 0 {
		return mcp.Tool{}, false
	}
	return all[i], true
}

var errNoActions = errors.New("ai: no actions (WithActions)")

type findActionsInput struct {
	Query string `json:"query" minLength:"1" maxLength:"200" doc:"What the person wants to see or do, in a few words: \"overdue invoices\", \"invite someone\", \"webhooks\"."`
}

type callActionInput struct {
	Name      string `json:"name" minLength:"1" maxLength:"100" doc:"The action, by its name from find_actions."`
	Arguments string `json:"arguments" maxLength:"20000" doc:"Its arguments as a JSON object, by the input find_actions gave for it: \"{}\" for none. workspace_id is filled in for you."`
	Summary   string `json:"summary" maxLength:"300" doc:"For a change: what confirming does, in a sentence the person reads above Confirm and Decline (\"Invite ana@example.com as a member.\"). Empty for a read."`
}

type briefInput struct{}

// foundAction is one action as find_actions describes it to the model.
type foundAction struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Kind        string         `json:"kind"`
	Description string         `json:"description"`
	Input       map[string]any `json:"input"`
}

// maxFound is how many actions find_actions describes whole; the rest it names.
const maxFound = 8

// findActions finds the actions for what the person wants, by the words of their names, summaries, descriptions and
// tags: the best maxFound with their input, and the names of the rest that matched at all.
func findActions(_ context.Context, s *Service, _ call, input any) (result, show any, err error) {
	if s.actions == nil {
		return nil, nil, errNoActions
	}
	in, _ := input.(findActionsInput)
	words := terms(in.Query)
	type scored struct {
		t     mcp.Tool
		score int
	}
	var hits []scored
	for _, t := range s.actions.Actions() {
		if score := match(t, words); score > 0 {
			hits = append(hits, scored{t, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	out := struct {
		Actions []foundAction `json:"actions"`
		More    []string      `json:"more,omitempty"`
		Note    string        `json:"note,omitempty"`
	}{Actions: []foundAction{}}
	for i, h := range hits {
		if i >= maxFound {
			out.More = append(out.More, h.t.Name+": "+h.t.Title)
			continue
		}
		out.Actions = append(out.Actions, describe(h.t))
	}
	if len(hits) == 0 {
		out.Note = "Nothing matched. Try other words, or tell the person Harbinger can't do that here yet."
	}
	return out, nil, nil
}

// describe is an action as the model is told of it: its input without the workspace, which is always the person's.
func describe(t mcp.Tool) foundAction {
	input := map[string]any{}
	for k, v := range t.InputSchema {
		input[k] = v
	}
	if props, ok := t.InputSchema["properties"].(map[string]any); ok {
		trimmed := map[string]any{}
		for k, v := range props {
			if k != "workspace_id" {
				trimmed[k] = v
			}
		}
		input["properties"] = trimmed
	}
	if req, ok := t.InputSchema["required"].([]string); ok {
		input["required"] = slices.DeleteFunc(slices.Clone(req), func(r string) bool { return r == "workspace_id" })
	}
	desc := t.Description
	if utf8.RuneCountInString(desc) > 600 {
		desc = string([]rune(desc)[:600]) + "…"
	}
	return foundAction{Name: t.Name, Title: t.Title, Kind: kindOf(t), Description: desc, Input: input}
}

// kindOf is what an action does: read, change, or delete.
func kindOf(t mcp.Tool) string {
	switch t.Method() {
	case http.MethodGet:
		return "read"
	case http.MethodDelete:
		return "delete"
	}
	return "change"
}

var word = regexp.MustCompile(`[a-z0-9]+`)

// terms are a query's words, lowercased, each without a plural's s, and without the words that match everything.
func terms(q string) []string {
	var out []string
	for _, w := range word.FindAllString(strings.ToLower(q), -1) {
		if len(w) < 2 || stop[w] {
			continue
		}
		out = append(out, strings.TrimSuffix(w, "s"))
	}
	return out
}

var stop = map[string]bool{"the": true, "a": true, "an": true, "my": true, "our": true, "to": true, "of": true,
	"for": true, "in": true, "on": true, "and": true, "or": true, "me": true, "what": true, "who": true, "is": true,
	"are": true, "workspace": true, "please": true, "with": true, "all": true, "this": true, "that": true}

// match scores an action against the words: each found in its name or summary counts three, in its tags two, in its
// description one.
func match(t mcp.Tool, words []string) int {
	name := strings.ReplaceAll(t.Name, "-", " ")
	title := strings.ToLower(t.Title)
	desc := strings.ToLower(t.Description)
	tags := ""
	if op := t.Operation(); op != nil {
		tags = strings.ToLower(strings.Join(op.Tags, " "))
	}
	score := 0
	for _, w := range words {
		switch {
		case strings.Contains(name, w) || strings.Contains(title, w):
			score += 3
		case strings.Contains(tags, w):
			score += 2
		case strings.Contains(desc, w):
			score++
		}
	}
	return score
}

// actionArguments are a call's arguments, read, with the person's workspace in them: the model never chooses it.
func actionArguments(c call, t mcp.Tool, raw string) (map[string]any, error) {
	args := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			return nil, fmt.Errorf("%w: arguments must be a JSON object", errToolInput)
		}
	}
	ws := typeid.WorkspaceID(c.workspace).String()
	if given, ok := args["workspace_id"]; ok && given != ws {
		return nil, fmt.Errorf("%w: the assistant acts only in this workspace: leave workspace_id out", errToolInput)
	}
	if props, ok := t.InputSchema["properties"].(map[string]any); ok {
		if _, takes := props["workspace_id"]; takes {
			args["workspace_id"] = ws
		}
	}
	return args, nil
}

// callAction runs a read as the person, or proposes a change for them to confirm.
func callAction(ctx context.Context, s *Service, c call, input any) (result, show any, err error) {
	if s.actions == nil {
		return nil, nil, errNoActions
	}
	in, _ := input.(callActionInput)
	t, ok := s.action(in.Name)
	if !ok {
		return nil, nil, fmt.Errorf("%w: there's no action called %s: find one with find_actions", errToolInput,
			in.Name)
	}
	args, err := actionArguments(c, t, in.Arguments)
	if err != nil {
		return nil, nil, err
	}
	if _, err := t.Request(ctx, args); err != nil {
		return nil, nil, fmt.Errorf("%w: %s", errToolInput, err.Error())
	}
	if t.Method() == http.MethodGet {
		res := s.act(ctx, c.asker, t, args)
		out, link := readResult(t, args, res)
		if link != nil {
			return out, link, nil
		}
		return out, nil, nil
	}
	if strings.TrimSpace(in.Summary) == "" {
		return nil, nil, fmt.Errorf("%w: a change needs a summary saying what confirming does", errToolInput)
	}
	return s.proposeAction(ctx, c, t, args, in.Summary)
}

// act calls t as the person asking, through the API's edge.
func (s *Service) act(ctx context.Context, a asker, t mcp.Tool, args map[string]any) mcp.Response {
	r, err := t.Request(ctx, args)
	if err != nil {
		return mcp.Response{Status: http.StatusUnprocessableEntity, Body: errorBody(err.Error())}
	}
	return s.actions.Act(ctx, a.principal, t, r)
}

func errorBody(msg string) []byte {
	raw, _ := json.Marshal(map[string]string{"message": msg})
	return raw
}

// maxRead is the most of a read's answer the model is given.
const maxRead = 16 << 10

// readResult is a read's answer for the model, and the page showing it, when the operation has one: a 4xx as what the
// API said, a 5xx only that it didn't work.
func readResult(t mcp.Tool, args map[string]any, res mcp.Response) (any, *Link) {
	switch {
	case res.Status >= http.StatusInternalServerError:
		return map[string]any{"status": res.Status, "error": "It didn't work just now."}, nil
	case res.Status == http.StatusNotFound:
		return map[string]any{"status": res.Status, "error": "Not found: it isn't there, or isn't installed in " +
			"this workspace.", "detail": jsontext.Value(compact(res.Body))}, nil
	case res.Status >= http.StatusBadRequest:
		return map[string]any{"status": res.Status, "error": jsontext.Value(compact(res.Body))}, nil
	}
	body := compact(res.Body)
	out := map[string]any{"status": res.Status}
	if len(body) > maxRead {
		out["truncated"] = "The answer was too long and is cut short: ask for fewer (limit) or narrow it."
		out["body"] = string(body[:maxRead])
	} else {
		out["body"] = jsontext.Value(body)
	}
	if next := nextCursor(res.Header); next != "" {
		out["more"] = "There are more: call again with the same arguments and cursor " + next + "."
	}
	link := linkTo(t, args, body)
	if link != nil {
		out["link"] = link
	}
	return out, link
}

var nextLink = regexp.MustCompile(`[?&]cursor=([^&>]+)[^>]*>;\s*rel="next"`)

func nextCursor(h http.Header) string {
	if m := nextLink.FindStringSubmatch(h.Get("Link")); m != nil {
		return m[1]
	}
	return ""
}

// compact is a JSON body without its spaces, or "null" for none; a body that isn't JSON, as a JSON string.
func compact(body []byte) []byte {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return []byte("null")
	}
	v := jsontext.Value(bytes.Clone(body))
	if err := v.Compact(); err != nil {
		raw, _ := json.Marshal(string(body))
		return raw
	}
	return v
}

var pagePart = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// linkTo is the app's page for what an operation answered (httpapi.AppPage), its path's parameters from the call's
// arguments and {id} from the answer; nil when it has none, or one can't be filled.
func linkTo(t mcp.Tool, args map[string]any, body []byte) *Link {
	op := t.Operation()
	if op == nil {
		return nil
	}
	page := httpapi.AppPageOf(op)
	if page == "" {
		return nil
	}
	var answered map[string]any
	_ = json.Unmarshal(body, &answered)
	filled := true
	path := pagePart.ReplaceAllStringFunc(page, func(m string) string {
		name := m[1 : len(m)-1]
		var v any
		if name == "id" {
			v = answered["id"]
		} else {
			v = args[snake(name)]
		}
		s, ok := v.(string)
		if !ok || s == "" || strings.ContainsAny(s, "/?#") {
			filled = false
		}
		return s
	})
	if !filled {
		return nil
	}
	title := t.Title
	for _, key := range []string{"name", "title", "url", "email"} {
		if s, ok := answered[key].(string); ok && s != "" {
			title = s
			break
		}
	}
	return &Link{Title: title, Scope: "workspace", Path: path}
}

var upper = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// snake is a path parameter's name as its argument's: webhookId is webhook_id.
func snake(name string) string { return strings.ToLower(upper.ReplaceAllString(name, "${1}_${2}")) }

// The proposed action.

// ProposedAction is a change through one of the API's operations a proposal would make.
type ProposedAction struct {
	Name    string `json:"name" doc:"The operation, by its ID." example:"create-workspace-invitation"`
	Title   string `json:"title" doc:"The operation's summary." example:"Invite someone"`
	Kind    string `json:"kind" enum:"change,delete" doc:"What it does: change, making or changing something; delete, removing something." example:"change"`
	Caution string `json:"caution" doc:"What to know before confirming, where it can't be taken back or reaches beyond the workspace; empty otherwise." example:"This emails someone outside the workspace."`
}

// Outcome is what a confirmed proposal did.
type Outcome struct {
	Message string `json:"message" doc:"What it did, in a sentence." example:"Done: Invite someone."`
	Link    *Link  `json:"link" doc:"The page showing what it made or changed, or null for none."`
}

// actionPayload is an action proposal's payload: the operation, and its arguments, the person's workspace in them.
type actionPayload struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

const kindAction = "action"

// outward are the words of an operation's ID that mark it as reaching beyond the workspace, or not taken back.
var outward = []struct{ word, caution string }{
	{"delete", "This removes it, and can't be undone from here."},
	{"remove", "This removes it, and can't be undone from here."},
	{"revoke", "This revokes it at once, and can't be undone."},
	{"send", "This sends it outside Harbinger."},
	{"invitation", "This emails someone, inviting them in."},
	{"charge", "This charges money."},
	{"payment", "This touches payments."},
	{"install", "This changes what's installed in the workspace."},
	{"rotate", "Whatever uses the old secret stops working."},
	{"cancel", "This cancels it."},
}

// caution is what to know before confirming t, from its method and the words of its ID; empty for an ordinary change.
func caution(t mcp.Tool) string {
	parts := strings.Split(t.Name, "-")
	for _, o := range outward {
		for _, p := range parts {
			if strings.TrimSuffix(p, "s") == o.word {
				return o.caution
			}
		}
	}
	if t.Method() == http.MethodDelete {
		return "This removes it, and can't be undone from here."
	}
	return ""
}

func proposedAction(t mcp.Tool) ProposedAction {
	kind := "change"
	if t.Method() == http.MethodDelete {
		kind = "delete"
	}
	return ProposedAction{Name: t.Name, Title: t.Title, Kind: kind, Caution: caution(t)}
}

// proposeAction records a change as a proposal, for the person to confirm. It changes nothing.
func (s *Service) proposeAction(ctx context.Context, c call, t mcp.Tool, args map[string]any,
	summary string) (result, show any, err error) {
	payload, err := json.Marshal(actionPayload{Name: t.Name, Arguments: args})
	if err != nil {
		return nil, nil, err
	}
	row, err := s.addProposal(ctx, c, kindAction, payload, summary)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.toProposal(row)
	if err != nil {
		return nil, nil, err
	}
	return map[string]string{"proposal_id": p.ID.String(), "status": "shown to the person, waiting for them to " +
		"confirm or decline; nothing has changed until they confirm"}, &p, nil
}

// carryOutAction makes the change a person confirmed, as them, through the API's edge, and records it in the
// workspace's security log as theirs, through the assistant. What the API refuses is the decision's answer, and the
// proposal stays undecided.
func (s *Service) carryOutAction(ctx context.Context, a asker, row store.AiProposal) (*Outcome, error) {
	var p actionPayload
	if err := json.Unmarshal(row.Payload, &p); err != nil {
		return nil, err
	}
	t, ok := s.action(p.Name)
	if !ok {
		return nil, huma.Error422UnprocessableEntity("That action isn't available any more. Ask again.")
	}
	if ws, _ := p.Arguments["workspace_id"].(string); ws != "" && ws != typeid.WorkspaceID(a.workspace).String() {
		return nil, huma.Error404NotFound("There's no such proposal.")
	}
	res := s.act(ctx, a, t, p.Arguments)
	switch {
	case res.Status >= http.StatusInternalServerError:
		return nil, huma.Error503ServiceUnavailable("That didn't go through just now. Try again in a moment.")
	case res.Status >= http.StatusBadRequest:
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(res.Body, &e)
		msg := cmp.Or(e.Message, http.StatusText(res.Status))
		return nil, httpapi.NewError(cmp.Or(refusedStatus[res.Status], http.StatusUnprocessableEntity), msg)
	}
	if err := securitylog.ForWorkspace(ctx, s.pool, a.workspace, securitylog.Event{
		Action: securitylog.AssistantActionTaken, Operation: t.Name}.By(viaAssistant(a.principal))); err != nil {
		slog.ErrorContext(ctx, "recording the assistant's action", "error", err.Error())
	}
	return &Outcome{Message: "Done: " + t.Title + ".", Link: linkTo(t, p.Arguments, compact(res.Body))}, nil
}

// refusedStatus is the decision's answer for what the API refused: the same for what's the person's to know.
var refusedStatus = map[int]int{http.StatusForbidden: http.StatusForbidden, http.StatusNotFound: http.StatusNotFound,
	http.StatusConflict: http.StatusConflict, http.StatusTooManyRequests: http.StatusTooManyRequests}

func viaAssistant(p auth.Principal) auth.Principal {
	p.Via = auth.ViaAssistant
	return p
}

// The briefing.

// maxBriefed is the most of each briefing read's answer the model is given.
const maxBriefed = 6 << 10

// brief reads every briefing read the person may (httpapi.Briefing), at once, as them: what needs them, and what
// changed since they were last here, where a read takes since. A read their role doesn't allow, or an app the workspace
// doesn't have, is left out.
func brief(ctx context.Context, s *Service, c call, _ any) (result, show any, err error) {
	if s.actions == nil {
		return nil, nil, errNoActions
	}
	type section struct {
		Name  string         `json:"name"`
		Title string         `json:"title"`
		Body  jsontext.Value `json:"body"`
		More  bool           `json:"more,omitempty"`
		Link  *Link          `json:"link,omitempty"`
	}
	var reads []mcp.Tool
	for _, t := range s.actions.Actions() {
		if op := t.Operation(); op != nil && httpapi.IsBriefing(op) {
			reads = append(reads, t)
		}
	}
	sections := make([]*section, len(reads))
	var wg sync.WaitGroup
	for i, t := range reads {
		wg.Go(func() {
			args := map[string]any{"workspace_id": typeid.WorkspaceID(c.workspace).String()}
			if props, ok := t.InputSchema["properties"].(map[string]any); ok {
				if _, takes := props["since"]; takes && !c.lastSeen.IsZero() {
					args["since"] = c.lastSeen.UTC().Format(time.RFC3339)
				}
			}
			res := s.act(ctx, c.asker, t, args)
			if res.Status >= http.StatusBadRequest {
				return
			}
			body := compact(res.Body)
			sec := &section{Name: t.Name, Title: t.Title, Link: linkTo(t, args, body)}
			if len(body) > maxBriefed {
				sec.Body, sec.More = jsontext.Value(mustString(body[:maxBriefed])), true
			} else {
				sec.Body = jsontext.Value(body)
			}
			sections[i] = sec
		})
	}
	wg.Wait()
	out := struct {
		Since    *time.Time `json:"since"`
		Sections []section  `json:"sections"`
	}{Sections: []section{}}
	if !c.lastSeen.IsZero() {
		since := c.lastSeen.UTC()
		out.Since = &since
	}
	for _, sec := range sections {
		if sec != nil {
			out.Sections = append(out.Sections, *sec)
		}
	}
	return out, nil, nil
}

func mustString(b []byte) []byte {
	raw, _ := json.Marshal(string(b))
	return raw
}
