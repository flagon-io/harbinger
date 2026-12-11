package main

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/ai"
)

// The assistant's actions (docs/engineering/assistant.md#actions), through the whole API: found among every
// operation, a read run as the person, a change proposed and made only on their confirmation, as them, with their role,
// in their workspace alone, and recorded in the security log as through the assistant.

// actionsWorld is Acme, with Alice its owner and Carol a member, and Globex, with Bob its owner, on one API whose
// assistant plays script.
type actionsWorld struct {
	a            *platformAPI
	acme, globex seed.Workspace
	alice, carol person
	bob          person
	script       *ai.Scripted
}

func newActionsWorld(t *testing.T, turns ...ai.Turn) *actionsWorld {
	t.Helper()
	w := &actionsWorld{a: newPlatformAPIWith(t, nil), acme: workspace("Acme"), globex: workspace("Globex"),
		script: ai.NewScripted(turns...)}
	w.a.p.ai.WithModels(ai.StandIn(w.script, "anthropic"))
	ps := w.a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: w.acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: w.acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: w.globex, Role: auth.RoleOwner}},
	})
	w.alice, w.carol, w.bob = ps["Alice"], ps["Carol"], ps["Bob"]
	return w
}

// ask starts a conversation in ws as p, says text, and answers its path and the reply's stream.
func (w *actionsWorld) ask(t *testing.T, p person, ws seed.Workspace, text string) (path, stream string) {
	t.Helper()
	base := "/workspaces/" + ws.ID.String()
	rec := w.a.do(p.Token, http.MethodPost, base+"/conversations", `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("starting a conversation: %d %s", rec.Code, rec.Body)
	}
	var c ai.Conversation
	decodeJSON(t, rec, &c)
	path = base + "/conversations/" + c.ID.String()
	body, err := json.Marshal(map[string]string{"text": text, "page": "teams"})
	if err != nil {
		t.Fatal(err)
	}
	rec = w.a.do(p.Token, http.MethodPost, path+"/messages", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("sending a message: %d %s", rec.Code, rec.Body)
	}
	return path, rec.Body.String()
}

// pending is the conversation's one pending proposal.
func (w *actionsWorld) pending(t *testing.T, p person, path string) ai.Proposal {
	t.Helper()
	var got ai.ConversationMessages
	decodeJSON(t, w.a.do(p.Token, http.MethodGet, path, ""), &got)
	for _, m := range got.Messages {
		for _, pr := range m.Proposals {
			if pr.Status == "pending" {
				return pr
			}
		}
	}
	t.Fatalf("no pending proposal in %+v", got.Messages)
	return ai.Proposal{}
}

// teams are the names of ws's teams, as p sees them.
func (w *actionsWorld) teams(t *testing.T, p person, ws seed.Workspace) []string {
	t.Helper()
	var list []struct {
		Name string `json:"name"`
	}
	decodeJSON(t, w.a.do(p.Token, http.MethodGet, "/workspaces/"+ws.ID.String()+"/teams", ""), &list)
	var names []string
	for _, team := range list {
		names = append(names, team.Name)
	}
	return names
}

// toolResult is the content of the tool result the request at i carried back last.
func toolResult(t *testing.T, reqs []ai.Request, i int) ai.ToolResult {
	t.Helper()
	if i >= len(reqs) {
		t.Fatalf("only %d requests", len(reqs))
	}
	msgs := reqs[i].Messages
	last := msgs[len(msgs)-1]
	for _, b := range slices.Backward(last.Blocks) {
		if b.ToolResult != nil {
			return *b.ToolResult
		}
	}
	t.Fatalf("request %d carried no tool result: %+v", i, last)
	return ai.ToolResult{}
}

func TestAssistantFindsReadsAndProposes(t *testing.T) {
	t.Parallel()
	w := newActionsWorld(t,
		ai.Call("", "call_1", "find_actions", `{"query":"create a team"}`),
		ai.Call("", "call_2", "call_action", `{"name":"list-workspace-teams","arguments":"{}","summary":""}`),
		ai.Call("", "call_3", "call_action", `{"name":"create-workspace-team",`+
			`"arguments":"{\"body\":{\"name\":\"Design\"}}","summary":"Create the Design team."}`),
		ai.Say("Confirm it below."),
	)
	path, stream := w.ask(t, w.alice, w.acme, "Make a Design team.")

	reqs := w.script.Requests()
	if !slices.ContainsFunc(reqs[0].Tools, func(tool ai.Tool) bool { return tool.Name == "call_action" }) {
		t.Fatalf("the assistant's conversation has no actions: %+v", reqs[0].Tools)
	}
	var said strings.Builder // the context sent with the person's message
	for _, b := range reqs[0].Messages[len(reqs[0].Messages)-1].Blocks {
		said.WriteString(b.Context)
	}
	if !strings.Contains(said.String(), `"page":"teams"`) {
		t.Errorf("the context doesn't say the page: %s", said.String())
	}
	found := toolResult(t, reqs, 1)
	if found.IsError || !strings.Contains(found.Content, `"name":"create-workspace-team"`) ||
		strings.Contains(found.Content, `"workspace_id"`) {
		t.Errorf("find_actions: %+v, want create-workspace-team, without the workspace's argument", found)
	}
	read := toolResult(t, reqs, 2)
	if read.IsError || !strings.Contains(read.Content, `"status":200`) {
		t.Errorf("the read: %+v", read)
	}
	if !strings.Contains(stream, "event: link\ndata: {\"title\":\"List a workspace's teams\",\"scope\":\"workspace\","+
		"\"path\":\"teams\"}") {
		t.Errorf("the read's link wasn't shown: %s", stream)
	}
	if !strings.Contains(stream, "event: proposal") {
		t.Fatalf("the change wasn't proposed: %s", stream)
	}
	if got := w.teams(t, w.alice, w.acme); slices.Contains(got, "Design") {
		t.Fatalf("a team was made before it was confirmed: %q", got)
	}

	p := w.pending(t, w.alice, path)
	if p.Kind != "action" || p.Action == nil || p.Action.Name != "create-workspace-team" || p.Plan != nil ||
		p.Summary != "Create the Design team." || p.Action.Caution != "" {
		t.Fatalf("the proposal: %+v %+v", p, p.Action)
	}
	// Globex's owner can't decide it, in either workspace.
	for _, ws := range []seed.Workspace{w.globex, w.acme} {
		decision := strings.Replace(path, w.acme.ID.String(), ws.ID.String(), 1) + "/proposals/" + p.ID.String() +
			"/decisions"
		if rec := w.a.do(w.bob.Token, http.MethodPost, decision, `{"decision":"confirm"}`); rec.Code != 404 {
			t.Errorf("Bob confirming Alice's proposal in %s: %d %s, want 404", ws.Name, rec.Code, rec.Body)
		}
	}
	if got := w.teams(t, w.bob, w.globex); len(got) != 0 {
		t.Errorf("Globex has teams: %q", got)
	}

	rec := w.a.do(w.alice.Token, http.MethodPost, path+"/proposals/"+p.ID.String()+"/decisions",
		`{"decision":"confirm"}`)
	var decided ai.Proposal
	decodeJSON(t, rec, &decided)
	if rec.Code != http.StatusOK || decided.Status != "confirmed" || decided.Outcome == nil ||
		decided.Outcome.Message != "Done: Create a team." {
		t.Fatalf("confirming: %d %s", rec.Code, rec.Body)
	}
	if got := w.teams(t, w.alice, w.acme); !slices.Contains(got, "Design") {
		t.Fatalf("Acme's teams after confirming: %q, want Design", got)
	}

	var events []securitylog.EventBody
	decodeJSON(t, w.a.do(w.alice.Token, http.MethodGet, "/workspaces/"+w.acme.ID.String()+"/security-events", ""),
		&events)
	via := func(action string) *securitylog.EventBody {
		i := slices.IndexFunc(events, func(e securitylog.EventBody) bool { return e.Action == action })
		if i < 0 {
			t.Fatalf("no %s in Acme's log: %+v", action, events)
		}
		return &events[i]
	}
	created, taken := via(securitylog.TeamCreated), via(securitylog.AssistantActionTaken)
	for _, e := range []*securitylog.EventBody{created, taken} {
		if e.Actor.Via == nil || *e.Actor.Via != "assistant" || e.Actor.UserID == nil ||
			*e.Actor.UserID != w.alice.ID {
			t.Errorf("%s: actor %+v, want Alice through the assistant", e.Action, e.Actor)
		}
	}
	if taken.Operation != "create-workspace-team" {
		t.Errorf("the action's entry names %q, want create-workspace-team", taken.Operation)
	}
	// The workspace's export holds the same: through what, and which operation.
	rows, _, err := securitylog.WorkspaceExport(w.a.db).Read(t.Context(), w.acme.ID.UUID(), "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rows, func(r any) bool {
		e, ok := r.(securitylog.WorkspaceEntry)
		return ok && e.Action == securitylog.AssistantActionTaken && e.ActorVia == "assistant" &&
			e.Operation == "create-workspace-team"
	}) {
		t.Errorf("the export's log has no action taken through the assistant: %+v", rows)
	}
	if rec := w.a.do(w.alice.Token, http.MethodPost, path+"/proposals/"+p.ID.String()+"/decisions",
		`{"decision":"confirm"}`); rec.Code != http.StatusConflict {
		t.Errorf("confirming again: %d, want 409", rec.Code)
	}
}

// A member's change is held to a member's role when they confirm it: refused, and left undecided.
func TestAssistantActsWithThePersonsRole(t *testing.T) {
	t.Parallel()
	w := newActionsWorld(t,
		ai.Call("", "call_1", "call_action", `{"name":"create-workspace-team",`+
			`"arguments":"{\"body\":{\"name\":\"Ops\"}}","summary":"Create the Ops team."}`),
		ai.Say("Confirm it below."),
	)
	path, _ := w.ask(t, w.carol, w.acme, "Make an Ops team.")
	p := w.pending(t, w.carol, path)
	rec := w.a.do(w.carol.Token, http.MethodPost, path+"/proposals/"+p.ID.String()+"/decisions",
		`{"decision":"confirm"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a member confirming a team: %d %s, want 403", rec.Code, rec.Body)
	}
	if got := w.pending(t, w.carol, path); got.ID != p.ID {
		t.Errorf("the refused proposal was decided: %+v", got)
	}
	if got := w.teams(t, w.alice, w.acme); slices.Contains(got, "Ops") {
		t.Errorf("a member's refused change was made: %q", got)
	}
}

// The model never chooses the workspace: another's is refused before anything is asked of it, and an operation the
// assistant may not call isn't one of its actions.
func TestAssistantActsOnlyInItsWorkspace(t *testing.T) {
	t.Parallel()
	w := newActionsWorld(t)
	globex := `{\"workspace_id\":\"` + w.globex.ID.String() + `\"}`
	w.script = ai.NewScripted(
		ai.Call("", "call_1", "call_action", `{"name":"list-workspace-teams","arguments":"`+globex+`","summary":""}`),
		ai.Call("", "call_2", "call_action", `{"name":"create-conversation","arguments":"{}","summary":"x"}`),
		ai.Say("I can't."),
	)
	w.a.p.ai.WithModels(ai.StandIn(w.script, "anthropic"))
	w.ask(t, w.alice, w.acme, "Show me Globex's teams.")
	reqs := w.script.Requests()
	if r := toolResult(t, reqs, 1); !r.IsError || !strings.Contains(r.Content, "only in this workspace") {
		t.Errorf("another workspace's ID: %+v, want refused", r)
	}
	if r := toolResult(t, reqs, 2); !r.IsError || !strings.Contains(r.Content, "no action called") {
		t.Errorf("a session-only operation: %+v, want no such action", r)
	}

	// Through the edge itself: an operation the assistant may not call is 404, even as the person, and one it may is
	// theirs to call.
	h, ok := w.a.h.(*server.Handler)
	if !ok {
		t.Fatalf("the API's handler is a %T", w.a.h)
	}
	if slices.ContainsFunc(h.Actions(), func(tool mcp.Tool) bool { return tool.Name == "create-conversation" }) {
		t.Fatal("create-conversation is one of the assistant's actions")
	}
	alice, err := w.a.p.identityClient.Authenticate(t.Context(), w.alice.Token)
	if err != nil || alice.Kind != credential.Session {
		t.Fatalf("Alice's session: %+v %v", alice, err)
	}
	for _, tc := range []struct {
		op   string
		want int
	}{{"list-conversations", http.StatusNotFound}, {"list-workspace-teams", http.StatusOK},
		{"list-installation-requests", http.StatusOK}} {
		tools := mcp.OperationsFrom(h.OpenAPI(), func(op *huma.Operation) bool { return op.OperationID == tc.op })
		if len(tools) != 1 {
			t.Fatalf("%s: %d tools", tc.op, len(tools))
		}
		if httpapi.ForAssistant(tools[0].Operation()) != (tc.want == http.StatusOK) {
			t.Errorf("ForAssistant(%s) = %t", tc.op, tc.want != http.StatusOK)
		}
		for _, ws := range []seed.Workspace{w.acme, w.globex} {
			r, err := tools[0].Request(t.Context(), map[string]any{"workspace_id": ws.ID.String()})
			if err != nil {
				t.Fatal(err)
			}
			want := tc.want
			if ws.ID == w.globex.ID {
				want = http.StatusNotFound // not Alice's
			}
			if res := h.Act(t.Context(), alice, tools[0], r); res.Status != want {
				t.Errorf("Alice acting on %s in %s: %d %s, want %d", tc.op, ws.Name, res.Status, res.Body, want)
			}
		}
	}
}

// The briefing reads what each person's role may see, and nothing else.
func TestAssistantBriefs(t *testing.T) {
	t.Parallel()
	w := newActionsWorld(t,
		ai.Call("", "call_1", "brief", `{}`), ai.Say("Here's what's up."),
		ai.Call("", "call_2", "brief", `{}`), ai.Say("Here's what's up."),
	)
	if rec := w.a.do(w.alice.Token, http.MethodPost, "/workspaces/"+w.acme.ID.String()+"/invitations",
		`{"email":"dana@example.com","role":"member"}`); rec.Code != http.StatusCreated {
		t.Fatalf("inviting Dana: %d %s", rec.Code, rec.Body)
	}
	w.ask(t, w.alice, w.acme, "What's up?")
	w.ask(t, w.carol, w.acme, "What's up?")
	reqs := w.script.Requests()
	owner, member := toolResult(t, reqs, 1), toolResult(t, reqs, 3)
	for _, want := range []string{"list-workspace-invitations", "dana@example.com", "list-installation-requests",
		"list-workspace-security-events"} {
		if !strings.Contains(owner.Content, want) {
			t.Errorf("the owner's briefing lacks %s: %s", want, owner.Content)
		}
	}
	for _, unwanted := range []string{"dana@example.com", "list-workspace-security-events"} {
		if strings.Contains(member.Content, unwanted) {
			t.Errorf("the member's briefing has %s, which their role can't see: %s", unwanted, member.Content)
		}
	}
	if !strings.Contains(member.Content, "list-installation-requests") {
		t.Errorf("the member's briefing lacks the requests every member sees: %s", member.Content)
	}
}

// A conversation keeps one model through every step of a turn, the action's and after it
// (docs/engineering/assistant.md#models-for-setup-and-for-work): the workspace's own, which each workspace's owners
// choose for theirs alone.
func TestAssistantActsOnItsConversationsModel(t *testing.T) {
	t.Parallel()
	w := newActionsWorld(t,
		ai.Call("", "call_1", "find_actions", `{"query":"list the teams"}`),
		ai.Call("", "call_2", "call_action", `{"name":"list-workspace-teams","arguments":"{}","summary":""}`),
		ai.Say("You have no teams yet."),
		ai.Say("Hello, Globex."),
	)
	globexPolicy := "/workspaces/" + w.globex.ID.String() + "/ai-policy"
	if rec := w.a.do(w.bob.Token, http.MethodPut, globexPolicy, `{"model_choice":"deep"}`); rec.Code != http.StatusOK {
		t.Fatalf("Globex choosing deep: %d %s", rec.Code, rec.Body)
	}
	effective := func(p person, ws seed.Workspace) string {
		var policy ai.Policy
		decodeJSON(t, w.a.do(p.Token, http.MethodGet, "/workspaces/"+ws.ID.String()+"/ai-policy", ""), &policy)
		_, id, _ := strings.Cut(policy.Model.Effective.ID, ":")
		return id
	}
	acmeModel, globexModel := effective(w.alice, w.acme), effective(w.bob, w.globex)
	if acmeModel == globexModel {
		t.Fatalf("both workspaces on %s", acmeModel)
	}

	w.ask(t, w.alice, w.acme, "What teams do we have?")
	w.ask(t, w.bob, w.globex, "Hi")
	reqs := w.script.Requests()
	if len(reqs) != 4 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i, r := range reqs[:3] {
		if r.Model != acmeModel {
			t.Errorf("Acme's step %d asked %s, want the workspace's %s", i, r.Model, acmeModel)
		}
	}
	if reqs[3].Model != globexModel {
		t.Errorf("Globex's conversation asked %s, want its owners' choice %s", reqs[3].Model, globexModel)
	}
}
