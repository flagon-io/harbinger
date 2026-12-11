package ai_test

import (
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// A conversation keeps one model for its whole life (docs/engineering/assistant.md#models-for-setup-and-for-work):
// the onboarding interview on the installation's setup model, the assistant's on the workspace's, every step of every
// turn, even after the owners choose another; a new conversation starts on the new choice. Each workspace's are its own.
func TestAConversationKeepsItsModel(t *testing.T) {
	t.Parallel()
	c := newChat(t,
		// The interview: a tool, then an answer; then a second turn.
		ai.Call("", "call_1", "list_catalog", `{}`), ai.Say("What does the business do?"), ai.Say("Thanks."),
		// The assistant's conversation: a tool, then an answer; then a second turn, after the owners chose deep.
		ai.Call("", "call_2", "get_setup", `{}`), ai.Say("Invite your team next."), ai.Say("Still here."),
		// A new conversation, on deep; then Globex's, on its own plan's default.
		ai.Say("Hello on deep."), ai.Say("Hello from Globex."),
	)
	setup, fast, standard, deep := c.models.Setup(), c.models.For(models.Fast), c.models.For(models.Standard),
		c.models.For(models.Deep)
	if setup.ID != fast.ID || fast.ID == standard.ID || standard.ID == deep.ID {
		t.Fatalf("the stand-in's roles: setup %s, fast %s, standard %s, deep %s", setup.ID, fast.ID, standard.ID,
			deep.ID)
	}
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	owner, other := c.member(acme, auth.RoleOwner), c.member(globex, auth.RoleOwner)
	c.workspaces.plan(acme, "standard")
	c.workspaces.plan(globex, "fast")

	interview := c.startFor(owner, "onboarding")
	c.send(owner, interview, "We install heat pumps.")
	c.send(owner, interview, "Eight of us.")
	if got := modelsAsked(c.model.Requests()); len(got) != 3 || !allAre(got, setup.ID) {
		t.Fatalf("the interview asked %v, want only the setup model %s", got, setup.ID)
	}

	conv := c.start(owner)
	c.send(owner, conv, "What's next?")
	if rec := c.do(owner, http.MethodPut, `{"model_choice":"deep"}`); rec.Code != http.StatusOK {
		t.Fatalf("choosing deep: %d %s", rec.Code, rec.Body)
	}
	c.send(owner, conv, "Are you there?")
	if got := modelsAsked(c.model.Requests()[3:]); len(got) != 3 || !allAre(got, standard.ID) {
		t.Errorf("the assistant's conversation asked %v, want only the workspace's model %s", got, standard.ID)
	}

	next := c.start(owner)
	c.send(owner, next, "Hi")
	if got := modelsAsked(c.model.Requests()[6:7]); !allAre(got, deep.ID) {
		t.Errorf("a new conversation after choosing deep asked %v, want %s", got, deep.ID)
	}
	theirs := c.start(other)
	c.send(other, theirs, "Hi")
	if got := modelsAsked(c.model.Requests()[7:8]); !allAre(got, fast.ID) {
		t.Errorf("Globex's conversation asked %v, want its plan's default %s", got, fast.ID)
	}

	// What each call used names the model the conversation keeps.
	for _, u := range c.usage(acme) {
		if conversation := *u.ConversationID; conversation == interview.ID.UUID() && u.Model != setup.ID ||
			conversation == conv.ID.UUID() && u.Model != standard.ID {
			t.Errorf("usage %+v", u)
		}
	}
	if used := c.usage(globex); len(used) != 1 || used[0].Model != fast.ID {
		t.Errorf("Globex's usage %+v", used)
	}
}

// A conversation started before conversations kept their model takes the one it would start on, at its next message,
// and keeps it. One whose model can no longer be called answers on the one it would start on now, handing back none of
// the reasoning another model wrote.
func TestAConversationsModelGone(t *testing.T) {
	t.Parallel()
	thinking := ai.Say("I thought about it.")
	thinking.Raw = &ai.Raw{Provider: "anthropic", Value: jsontext.Value(`{"role":"assistant","content":[]}`)}
	c := newChat(t, thinking, ai.Say("Again."), thinking, ai.Say("Again."))
	acme := databasetest.NewTenant()
	owner := c.member(acme, auth.RoleOwner)
	c.workspaces.plan(acme, "standard")
	standard := c.models.For(models.Standard)

	legacy, gone := c.start(owner), c.start(owner)
	c.setModel(acme, legacy.ID.UUID(), "")
	c.setModel(acme, gone.ID.UUID(), "anthropic:claude-retired-long-ago")

	c.send(owner, legacy, "Hi")
	c.send(owner, legacy, "Hi again")
	if got := c.modelOf(acme, legacy.ID.UUID()); got != standard.Ref().String() {
		t.Errorf("the legacy conversation keeps %q, want %q", got, standard.Ref())
	}
	reqs := c.model.Requests()
	if reqs[1].Messages[1].Raw == nil {
		t.Error("the reasoning of the conversation's own model wasn't handed back")
	}

	c.send(owner, gone, "Hi")
	c.send(owner, gone, "Hi again")
	reqs = c.model.Requests()
	if got := modelsAsked(reqs[2:]); !allAre(got, standard.ID) {
		t.Errorf("a conversation whose model is gone asked %v, want %s", got, standard.ID)
	}
	if reqs[3].Messages[1].Raw != nil {
		t.Error("reasoning was handed back to a model other than the conversation's own")
	}
	if got := c.modelOf(acme, gone.ID.UUID()); got != "anthropic:claude-retired-long-ago" {
		t.Errorf("the conversation's model was changed to %q", got)
	}
}

// Setup is a conversation of its own; the assistant's conversations start fresh, their first message carrying what
// setup decided, in short: the plan and the business as the person told it, never the interview's transcript. Only the
// first message carries it, only the assistant's conversations do, and only the workspace's own plan.
func TestTheAssistantStartsFromWhatSetupDecided(t *testing.T) {
	t.Parallel()
	c := newChat(t,
		ai.Call("", "call_1", "propose_setup_plan", fieldServicePlan), ai.Say("Confirm it below."),
		ai.Say("Welcome."), ai.Say("Sure."), ai.Say("Hello, Globex."),
	)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	owner, other := c.member(acme, auth.RoleOwner), c.member(globex, auth.RoleOwner)

	interview := c.startFor(owner, "onboarding")
	_, events := c.send(owner, interview, "Field service, and connect our accounting.")
	if code, _ := c.decide(owner, interview, proposed(t, events), "confirm"); code != http.StatusOK {
		t.Fatalf("confirming the plan: %d", code)
	}
	if strings.Contains(contextOf(c.model.Requests()[0]), "setup_decided") {
		t.Error("the interview was told what setup decided")
	}

	conv := c.start(owner)
	c.send(owner, conv, "What now?")
	c.send(owner, conv, "And then?")
	reqs := c.model.Requests()
	first := reqs[2]
	if len(first.Messages) != 1 {
		t.Fatalf("the conversation didn't start fresh: %d messages", len(first.Messages))
	}
	said := contextOf(first)
	_, raw, ok := strings.Cut(said, "Who's asking, as data: ")
	var ctx struct {
		Setup *struct {
			Start    string   `json:"start"`
			Bundles  []string `json:"bundles"`
			Apps     []string `json:"apps"`
			Through  string   `json:"through"`
			Business struct {
				Description string   `json:"description"`
				Activities  []string `json:"activities"`
			} `json:"business"`
		} `json:"setup_decided"`
	}
	if !ok || json.Unmarshal([]byte(raw), &ctx) != nil || ctx.Setup == nil {
		t.Fatalf("the first message's context: %s", said)
	}
	if s := ctx.Setup; s.Start != "bundles" || strings.Join(s.Bundles, ",") != "field-service" ||
		strings.Join(s.Apps, ",") != "connectors" || s.Through != "assistant" ||
		s.Business.Description != "We install heat pumps." || strings.Join(s.Business.Activities, ",") != "on-site" {
		t.Errorf("what setup decided: %+v", s)
	}
	if strings.Contains(said, "Field service, and connect our accounting.") {
		t.Error("the interview's transcript was carried over")
	}
	second := reqs[3]
	if n := strings.Count(contextOf(second), "setup_decided"); n != 1 {
		t.Errorf("what setup decided was said %d times by the second turn, want once", n)
	}

	theirs := c.start(other)
	c.send(other, theirs, "Hi")
	if said := contextOf(c.model.Requests()[4]); strings.Contains(said, "setup_decided") {
		t.Errorf("Globex, without a plan, was told one: %s", said)
	}
}

// Every result records the version of the prompt it was asked with: a hash of the instructions and the tools, the same
// for every call of a kind of conversation, another for another kind.
func TestUsageRecordsThePromptVersion(t *testing.T) {
	t.Parallel()
	c := newChat(t, ai.Call("", "call_1", "list_catalog", `{}`), ai.Say("Tell me more."), ai.Say("Hello."))
	acme := databasetest.NewTenant()
	owner := c.member(acme, auth.RoleOwner)
	c.send(owner, c.startFor(owner, "onboarding"), "We install heat pumps.")
	c.send(owner, c.start(owner), "Hi")

	used := c.usage(acme)
	if len(used) != 3 {
		t.Fatalf("usage %+v", used)
	}
	interview, assistant := used[0].PromptVersion, used[2].PromptVersion
	if _, err := hex.DecodeString(interview); err != nil || len(interview) != 24 {
		t.Errorf("the interview's prompt version %q isn't 12 bytes of hex", interview)
	}
	if used[1].PromptVersion != interview {
		t.Errorf("one conversation's calls have versions %q and %q", interview, used[1].PromptVersion)
	}
	if assistant == "" || assistant == interview {
		t.Errorf("the assistant's prompt version %q, the interview's %q: want two versions", assistant, interview)
	}
	again := newChat(t, ai.Say("Hello."))
	someone := again.member(databasetest.NewTenant(), auth.RoleOwner)
	again.send(someone, again.start(someone), "Hi")
	if v := again.usage(someone.workspace)[0].PromptVersion; v != assistant {
		t.Errorf("the same prompt's version changed between services: %q, %q", assistant, v)
	}
}

// The prompt's version is made from its text, so no change to the instructions or a tool goes unversioned, and the
// same text is always the same version, whatever order a schema's keys were built in.
func TestThePromptVersionFollowsTheText(t *testing.T) {
	t.Parallel()
	tool := func(description string, schema map[string]any) []ai.Tool {
		return []ai.Tool{{Name: "get_setup", Description: description, Schema: schema}}
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"a": 1, "b": 2, "c": 3}}
	base := ai.PromptVersion("Help.", tool("What's set up.", schema))
	for _, same := range []string{
		ai.PromptVersion("Help.", tool("What's set up.", schema)),
		ai.PromptVersion("Help.", tool("What's set up.",
			map[string]any{"properties": map[string]any{"c": 3, "b": 2, "a": 1}, "type": "object"})),
	} {
		if same != base {
			t.Errorf("the same prompt: %q, then %q", base, same)
		}
	}
	for name, changed := range map[string]string{
		"the instructions":     ai.PromptVersion("Help, briefly.", tool("What's set up.", schema)),
		"a tool's description": ai.PromptVersion("Help.", tool("What's set up, by role.", schema)),
		"a tool's schema":      ai.PromptVersion("Help.", tool("What's set up.", map[string]any{"type": "object"})),
		"the tools":            ai.PromptVersion("Help.", nil),
		"the tools' name":      ai.PromptVersion("Help.", []ai.Tool{{Name: "get_plan", Description: "What's set up.", Schema: schema}}),
	} {
		if changed == base {
			t.Errorf("changing %s kept the version %q", name, base)
		}
	}
}

// modelsAsked are the models reqs asked, in order.
func modelsAsked(reqs []ai.Request) []string {
	out := make([]string, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, r.Model)
	}
	return out
}

func allAre(got []string, want string) bool {
	for _, g := range got {
		if g != want {
			return false
		}
	}
	return len(got) > 0
}

// contextOf is the context every message of req carried, joined.
func contextOf(req ai.Request) string {
	var b strings.Builder
	for _, m := range req.Messages {
		for _, block := range m.Blocks {
			b.WriteString(block.Context)
		}
	}
	return b.String()
}

// setModel sets the model conversation keeps, as a conversation started before they kept one ("") would have it, or
// one the installation no longer calls.
func (a *api) setModel(workspace, conversation uuid.UUID, model string) {
	a.t.Helper()
	err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		_, err := tx.Exec(a.t.Context(), `UPDATE ai.conversations SET model = $1 WHERE id = $2`, model, conversation)
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
}

// modelOf is the model conversation keeps.
func (a *api) modelOf(workspace, conversation uuid.UUID) string {
	a.t.Helper()
	var model string
	err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(a.t.Context(), `SELECT model FROM ai.conversations WHERE id = $1`, conversation).
			Scan(&model)
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return model
}
