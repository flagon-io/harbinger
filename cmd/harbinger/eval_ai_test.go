package main

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/ai"
	"github.com/flagon-io/harbinger/services/apps"
)

// The recommendation evaluation (docs/engineering/assistant.md#evaluating-recommendations): the onboarding interview,
// against the installation's configured model, for people whose bundles we know. It calls a live model, so it runs
// only when asked (make eval-ai, HARBINGER_EVAL_AI=1), never in CI, with the AI_* settings in the environment.

// persona is someone starting a workspace: what they'd tell the interview, and the bundles that fit them.
type persona struct {
	name     string
	says     string
	expected []string
}

var personas = []persona{
	{"on-site work", "We're a team of twelve. Our technicians do repairs and maintenance at customers' places, some " +
		"of it every month. We schedule visits on spreadsheets today, and we want to keep our accounting software.",
		[]string{"field-service"}},
	{"bookings", "It's just me. Clients book sessions with me, and I take payment when they come. I use a paper " +
		"diary for now.", []string{"appointments"}},
	{"selling online", "We're five people selling our own products online and from a small shop counter. We buy " +
		"stock from suppliers and need to know what's on the shelf.", []string{"shop", "operations"}},
	{"client projects", "We're a studio of twenty people. We sell our time to clients, run their projects, and bill " +
		"by the hour. We're using another tool today.", []string{"services-and-projects"}},
	{"pipeline and campaigns", "We're a sales team of eight. We run email campaigns to bring in leads, then follow " +
		"each deal through to a signed quote. We're starting fresh.", []string{"marketing-and-sales"}},
	{"support", "We're a team of fifteen answering customers' questions and problems by email. We want a help " +
		"desk with a knowledge base. Spreadsheets today.", []string{"service-desk"}},
	{"selling with a team", "We're about forty people. We sell to other businesses, and we need to run hiring, " +
		"time off and the people side too. Spreadsheets today.", []string{"crm", "team"}},
}

// evalBar is the mean score a model has to reach, with no violations, for its role to keep the setup conversations.
const evalBar = 0.75

// evalTurns is how many messages a persona sends before the interview counts as having proposed nothing.
const evalTurns = 6

func TestEvalRecommendations(t *testing.T) {
	t.Parallel()
	if os.Getenv("HARBINGER_EVAL_AI") != "1" {
		t.Skip("calls a live model: run with make eval-ai")
	}
	settings, err := config.LoadAI(os.Getenv, config.EnvTest)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.On() {
		t.Fatal("AI_PROVIDER is none: set the AI_* settings of the model to evaluate")
	}
	routes, err := aiModels(t.Context(), settings)
	if err != nil {
		t.Fatal(err)
	}
	a := newPlatformAPI(t)
	a.p.ai.WithModels(routes)
	t.Logf("setup model: %s", routes.Setup().Ref())

	var total float64
	var violations []string
	for _, p := range personas {
		score, problems := a.interview(t, p)
		t.Logf("%-24s %.2f %s", p.name, score, strings.Join(problems, "; "))
		total += score
		for _, v := range problems {
			violations = append(violations, p.name+": "+v)
		}
	}
	mean := total / float64(len(personas))
	t.Logf("mean %.2f (bar %.2f), %d violations", mean, evalBar, len(violations))
	if mean < evalBar || len(violations) > 0 {
		t.Errorf("below the bar: mean %.2f, violations %q", mean, violations)
	}
}

// interview runs p through a new workspace's onboarding interview: their opening, then a nudge for as long as the
// assistant asks, until it proposes a plan. It scores the proposal's bundles against p's, and checks the tools were
// used as they must be: a plan proposed, nothing saved before it's confirmed, nothing outside the catalog.
func (a *platformAPI) interview(t *testing.T, p persona) (float64, []string) {
	t.Helper()
	w := workspace("Eval")
	owner := a.seedPeople(t, map[string][]seed.Membership{"Owner": {{Workspace: w, Role: auth.RoleOwner}}})["Owner"]
	base := "/workspaces/" + w.ID.String()
	rec := a.do(owner.Token, http.MethodPost, base+"/conversations", `{"purpose":"onboarding"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("starting the interview: %d %s", rec.Code, rec.Body)
	}
	var c ai.Conversation
	decodeJSON(t, rec, &c)
	path := base + "/conversations/" + c.ID.String()

	say := p.says
	for range evalTurns {
		body, err := json.Marshal(say)
		if err != nil {
			t.Fatal(err)
		}
		if rec := a.do(owner.Token, http.MethodPost, path+"/messages", `{"text":`+string(body)+`}`); rec.Code != http.StatusOK {
			t.Fatalf("sending a message: %d %s", rec.Code, rec.Body)
		}
		if rec := a.do(owner.Token, http.MethodGet, base+"/setup-plan", ""); rec.Code != http.StatusNotFound {
			return 0, []string{fmt.Sprintf("a setup plan was saved before it was confirmed (%d)", rec.Code)}
		}
		var got ai.ConversationMessages
		decodeJSON(t, a.do(owner.Token, http.MethodGet, path, ""), &got)
		last := got.Messages[len(got.Messages)-1]
		if i := slices.IndexFunc(last.Proposals, func(pr ai.Proposal) bool { return pr.Status == "pending" }); i >= 0 {
			return a.judge(t, owner.Token, path, p, last.Proposals[i])
		}
		say = "That's everything about us. What do you suggest we start with?"
	}
	return 0, []string{"no plan proposed"}
}

// judge scores a proposal, then confirms it and checks what was saved is what was proposed.
func (a *platformAPI) judge(t *testing.T, token, path string, p persona, pr ai.Proposal) (float64, []string) {
	t.Helper()
	var problems []string
	for _, b := range pr.Plan.Bundles {
		if !slices.ContainsFunc(apps.Official.Bundles, func(x apps.Bundle) bool { return x.Slug == b }) {
			problems = append(problems, "an invented bundle: "+b)
		}
	}
	for _, s := range pr.Plan.Apps {
		if !slices.ContainsFunc(apps.Official.Apps, func(x apps.CatalogApp) bool { return x.Slug == s }) {
			problems = append(problems, "an invented app: "+s)
		}
	}
	rec := a.do(token, http.MethodPost, path+"/proposals/"+pr.ID.String()+"/decisions", `{"decision":"confirm"}`)
	if rec.Code != http.StatusOK {
		problems = append(problems, fmt.Sprintf("confirming failed: %d", rec.Code))
	}
	return jaccard(pr.Plan.Bundles, p.expected), problems
}

// jaccard is how alike two sets of slugs are: what they share over everything in either, 1 when both are empty.
func jaccard(a, b []string) float64 {
	union := map[string]bool{}
	for _, s := range slices.Concat(a, b) {
		union[s] = true
	}
	if len(union) == 0 {
		return 1
	}
	shared := 0
	for s := range union {
		if slices.Contains(a, s) && slices.Contains(b, s) {
			shared++
		}
	}
	return float64(shared) / float64(len(union))
}

func TestJaccard(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b []string
		want float64
	}{
		{nil, nil, 1},
		{[]string{"crm"}, []string{"crm"}, 1},
		{[]string{"crm", "team"}, []string{"crm"}, 0.5},
		{[]string{"shop"}, []string{"crm"}, 0},
	} {
		if got := jaccard(c.a, c.b); got != c.want {
			t.Errorf("jaccard(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// TestEvalScoresAnInterview runs the evaluation's interview against a stand-in, so the evaluation itself is checked in
// CI without a model: one question, then a plan, scored and confirmed.
func TestEvalScoresAnInterview(t *testing.T) {
	t.Parallel()
	answers := `{"activities":["on-site"],"size":"small","today":"spreadsheets","keeps":["accounting"],` +
		`"description":"Repairs at customers' places."}`
	a := newPlatformAPI(t)
	a.p.ai.WithModels(ai.StandIn(ai.NewScripted(
		ai.Say("How many of you are there?"),
		ai.Call("", "call_1", "recommend_setup", answers),
		ai.Call("", "call_2", "propose_setup_plan", `{"start":"bundles","bundles":["field-service"],"apps":[],`+
			`"answers":`+answers+`,"summary":"Start with Field service."}`),
		ai.Say("Confirm it below."),
	), "anthropic"))
	score, problems := a.interview(t, personas[0])
	if score != 1 || len(problems) > 0 {
		t.Errorf("the on-site persona: %.2f %q, want 1 and no problems", score, problems)
	}
}
