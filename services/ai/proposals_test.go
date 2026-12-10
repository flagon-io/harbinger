package ai_test

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/ai"
)

// The answers the interview's scripted model gives, and the plan it proposes from them.
const (
	interviewAnswers = `{"activities":["on-site"],"size":"small","today":"spreadsheets","keeps":[],` +
		`"description":"We install heat pumps."}`
	fieldServicePlan = `{"start":"bundles","bundles":["field-service"],"apps":["connectors"],"answers":` +
		interviewAnswers + `,"summary":"Start with Field service, and Connectors."}`
)

// decide answers a proposal in conversation c as m.
func (a *api) decide(m member, c ai.Conversation, p ai.Proposal, decision string) (int, ai.Proposal) {
	a.t.Helper()
	rec := a.call(m, http.MethodPost, "/conversations/"+c.ID.String()+"/proposals/"+p.ID.String()+"/decisions",
		`{"decision":"`+decision+`"}`)
	var out ai.Proposal
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec.Code, out
}

// proposed is the proposal a reply's events carried.
func proposed(t *testing.T, events []event) ai.Proposal {
	t.Helper()
	for _, e := range events {
		if e.name == "proposal" {
			var p ai.Proposal
			if err := json.Unmarshal(e.data, &p); err != nil {
				t.Fatal(err)
			}
			return p
		}
	}
	t.Fatalf("no proposal in %v", events)
	return ai.Proposal{}
}

// The onboarding interview: the model reads the catalog, recommends from the answers, and proposes the plan the
// person picked, which saves nothing until they confirm it, from their own session, once. Nobody else, in the
// workspace or out of it, can decide it.
func TestTheInterviewProposesAPlan(t *testing.T) {
	t.Parallel()
	c := newChat(t,
		ai.Call("", "call_1", "list_catalog", `{}`),
		ai.Call("", "call_2", "recommend_setup", interviewAnswers),
		ai.Say("Field service fits: you work at your customers' places. Or start from the core."),
		ai.Call("", "call_3", "propose_setup_plan", fieldServicePlan),
		ai.Say("Confirm it below."),
	)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	owner, admin := c.member(acme, auth.RoleOwner), c.member(acme, auth.RoleAdmin)
	outsider := c.member(globex, auth.RoleOwner)

	interview := c.startFor(owner, "onboarding")
	if interview.Purpose != "onboarding" {
		t.Fatalf("an interview: %+v", interview)
	}
	if _, events := c.send(owner, interview, "We install heat pumps, eight of us, spreadsheets."); !strings.Contains(
		mustText(events), "Field service fits") {
		t.Fatalf("the recommendation: %v", events)
	}
	reqs := c.model.Requests()
	if !strings.Contains(reqs[0].Instructions, "onboarding interview") {
		t.Error("the interview's instructions weren't given")
	}
	// The tools' schemas are whole and strict: no references, nothing a strict tool can't carry, every object closed.
	tools, _ := json.Marshal(reqs[0].Tools)
	for _, banned := range []string{`"$ref"`, `"maxLength"`, `"maxItems"`, `"minLength"`, `"additionalProperties":true`} {
		if strings.Contains(string(tools), banned) {
			t.Errorf("the tools carry %s: %s", banned, tools)
		}
	}
	if n := strings.Count(string(tools), `"type":"object"`); n != strings.Count(string(tools), `"additionalProperties":false`) {
		t.Errorf("%d objects, not all closed: %s", n, tools)
	}
	_, events := c.send(owner, interview, "Field service, and connect our accounting.")
	p := proposed(t, events)
	if p.Status != "pending" || p.Kind != "setup_plan" || !slices.Equal(p.Plan.Bundles, []string{"field-service"}) ||
		c.plans.plan(acme) != nil {
		t.Fatalf("the proposal: %+v; saved: %s", p, c.plans.plan(acme))
	}
	_, shown := c.conversation(owner, interview.ID)
	if last := shown.Messages[len(shown.Messages)-1]; len(last.Proposals) != 1 || last.Proposals[0].ID != p.ID {
		t.Errorf("the conversation shows: %+v", last)
	}

	if code, _ := c.decide(admin, interview, p, "confirm"); code != http.StatusNotFound {
		t.Errorf("another admin in the workspace deciding it: %d, want 404", code)
	}
	if code, _ := c.decide(outsider, interview, p, "confirm"); code != http.StatusNotFound {
		t.Errorf("another workspace's owner deciding it: %d, want 404", code)
	}
	code, decided := c.decide(owner, interview, p, "confirm")
	if code != http.StatusOK || decided.Status != "confirmed" {
		t.Fatalf("confirming: %d %+v", code, decided)
	}
	var saved struct {
		Bundles []string `json:"bundles"`
		Source  string   `json:"source"`
	}
	if err := json.Unmarshal(c.plans.plan(acme), &saved); err != nil || saved.Source != "assistant" ||
		!slices.Equal(saved.Bundles, []string{"field-service"}) {
		t.Errorf("the plan saved: %s, %v", c.plans.plan(acme), err)
	}
	if c.plans.plan(globex) != nil {
		t.Error("globex has a plan")
	}
	if code, _ := c.decide(owner, interview, p, "decline"); code != http.StatusConflict {
		t.Errorf("deciding it again: %d, want 409", code)
	}
	if _, shown = c.conversation(owner, interview.ID); shown.Messages[len(shown.Messages)-1].Proposals[0].Status !=
		"confirmed" {
		t.Errorf("the conversation shows it %+v", shown.Messages[len(shown.Messages)-1].Proposals)
	}
}

// Declining saves nothing.
func TestDecliningAProposal(t *testing.T) {
	t.Parallel()
	c := newChat(t, ai.Call("", "call_1", "propose_setup_plan",
		`{"start":"core","bundles":[],"apps":[],"answers":{"activities":[],"size":"","today":"","keeps":[],`+
			`"description":""},"summary":"Start from the core."}`), ai.Say("Your call."))
	owner := c.member(databasetest.NewTenant(), auth.RoleOwner)
	conv := c.startFor(owner, "onboarding")
	_, events := c.send(owner, conv, "Just the core, please.")
	p := proposed(t, events)
	if code, decided := c.decide(owner, conv, p, "decline"); code != http.StatusOK || decided.Status != "declined" ||
		c.plans.plan(owner.workspace) != nil {
		t.Errorf("declining: %d %+v; saved %s", code, decided, c.plans.plan(owner.workspace))
	}
}

// A member can't start the interview, and the model can't propose a plan for them: a tool error, and nothing shown.
// A proposal the catalog can't have, or that contradicts itself, is the model's mistake, told to it.
func TestProposalsAreForTheirRole(t *testing.T) {
	t.Parallel()
	c := newChat(t,
		ai.Call("", "call_1", "propose_setup_plan", fieldServicePlan),
		ai.Say("I can't do that for you."),
	)
	plain := c.member(databasetest.NewTenant(), auth.RoleMember)
	if rec := c.call(plain, http.MethodPost, "/conversations", `{"purpose":"onboarding"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a member starting the interview: %d, want 403", rec.Code)
	}
	conv := c.start(plain)
	_, events := c.send(plain, conv, "Set us up with field service")
	for _, e := range events {
		if e.name == "proposal" {
			t.Errorf("a member was shown a proposal: %s", e.data)
		}
	}
	if r := lastResult(c.model.Requests()[1]); r == nil || !r.IsError {
		t.Errorf("the tool's result: %+v, want an error", r)
	}

	wrong := newChat(t,
		ai.Call("", "call_1", "propose_setup_plan", strings.Replace(fieldServicePlan, "field-service", "mining", 1)),
		ai.Call("", "call_2", "propose_setup_plan", strings.Replace(fieldServicePlan, `"start":"bundles"`,
			`"start":"core"`, 1)),
		ai.Call("", "call_3", "recommend_setup", strings.Replace(interviewAnswers, "on-site", "mining", 1)),
		ai.Say("Let me try again."),
	)
	owner := wrong.member(databasetest.NewTenant(), auth.RoleOwner)
	conv = wrong.startFor(owner, "onboarding")
	_, events = wrong.send(owner, conv, "Go on")
	for _, e := range events {
		if e.name == "proposal" {
			t.Errorf("a proposal the catalog can't have was shown: %s", e.data)
		}
	}
	for i, req := range wrong.model.Requests()[1:4] {
		if r := lastResult(req); r == nil || !r.IsError {
			t.Errorf("call %d's result: %+v, want an error", i+1, r)
		}
	}
}

// get_setup says whether the workspace has a plan, and what it is.
func TestSetupIncludesThePlan(t *testing.T) {
	t.Parallel()
	c := newChat(t, ai.Call("", "call_1", "get_setup", `{}`), ai.Say("Here's where you are."))
	owner := c.member(databasetest.NewTenant(), auth.RoleOwner)
	conv := c.start(owner)
	c.send(owner, conv, "Where am I?")
	if r := lastResult(c.model.Requests()[1]); r == nil || r.IsError || !strings.Contains(r.Content, `"setup_plan":null`) {
		t.Errorf("before a plan: %+v", r)
	}
}

func lastResult(req ai.Request) *ai.ToolResult {
	last := req.Messages[len(req.Messages)-1]
	for _, b := range last.Blocks {
		if b.ToolResult != nil {
			return b.ToolResult
		}
	}
	return nil
}

func mustText(events []event) string {
	text, _, _ := reply(events)
	return text
}
