package ai

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Setups is what the assistant reads of what's set up in a workspace: the tenants service's, through its client.
type Setups interface {
	Setup(ctx context.Context, user, workspace uuid.UUID) (tenantsclient.Setup, error)
}

// SetupPlans is the official catalog, its recommendation, and a workspace's setup plan, read and saved as a person:
// the apps service's, through its client. The catalog, answers, recommendations and plans travel as that service
// writes them, and are handed to the model as they are.
type SetupPlans interface {
	Catalog(ctx context.Context) (jsontext.Value, error)
	Recommend(ctx context.Context, answers jsontext.Value) (jsontext.Value, error)
	SetupPlan(ctx context.Context, workspace uuid.UUID) (jsontext.Value, error)
	SaveSetupPlan(ctx context.Context, user, workspace uuid.UUID, plan jsontext.Value) (jsontext.Value, error)
}

// asker is who a turn acts as: the person, their workspace, and their role in it. Every tool acts as them, and
// answers by their role, whatever the model asks.
type asker struct {
	user      uuid.UUID
	workspace uuid.UUID
	role      auth.Role
	// principal is who the person's own request proved them to be, by their session: what the assistant's actions
	// act as (actions.go), with nothing added.
	principal auth.Principal
	// page is the app's page the person is looking at, as they sent it, after the workspace's slug: what "this"
	// means. Empty where they didn't say.
	page string
	// lastSeen is when they last used the assistant in the workspace before this message, for "what changed since";
	// zero for never.
	lastSeen time.Time
}

// manages is the person being one of the workspace's owners or admins: who sets the workspace up.
func (a asker) manages() bool { return a.role == auth.RoleOwner || a.role == auth.RoleAdmin }

// call is one tool call in a turn: who it acts as, the conversation it's in, and the provider's ID for it.
type call struct {
	asker
	conversation uuid.UUID
	id           string
}

// tool is one of the assistant's tools: what the model is told of it, its input's type, from which its schema is
// made and against which a call's input is checked before it runs, and what running it does.
type tool struct {
	name        string
	description string
	// title says what the assistant is doing while it runs, for the person: "Reading what's set up".
	title string
	input reflect.Type
	// run runs it: its result, for the model, and what it shows the person, a *Link or a *Proposal, or nil.
	run func(ctx context.Context, s *Service, c call, input any) (result any, show any, err error)
	// schema is input's JSON Schema, made once (schemas).
	schema *huma.Schema
	// actions marks the tools that act through the API's operations (actions.go): the assistant has them only where
	// it can call those, and the onboarding interview never does.
	actions bool
}

// Link is a settings page the assistant points the person to. A workspace's page is under its address, so its path is
// the part after the workspace's slug; a person's own settings are their own, at the root.
type Link struct {
	Title string `json:"title" doc:"The page's name." example:"Verified domains"`
	Scope string `json:"scope" enum:"workspace,account" doc:"Whose page it is: the workspace's, under its address, or the person's own." example:"workspace"`
	Path  string `json:"path" doc:"Where it is: for the workspace's, the path after its slug; for the person's own, from the root." example:"settings/domains"`
}

// errToolInput is a call whose input didn't match its tool's schema: the model is told, and may try again.
var errToolInput = errors.New("ai: the tool's input doesn't match its schema")

// errToolRole is a call the person's role doesn't allow: the model is told, and says so.
var errToolRole = errors.New("ai: not for the person's role")

type getSetupInput struct{}

type listCatalogInput struct{}

// interviewAnswers are the interview's answers, as the model gives them to recommend_setup and propose_setup_plan:
// the catalog's slugs (list_catalog's questions), and the person's own words.
type interviewAnswers struct {
	Activities  []string `json:"activities" maxItems:"9" doc:"What the business does: slugs of the catalog's activities."`
	Size        string   `json:"size" doc:"Its size: a slug of the catalog's sizes, or empty if the person didn't say."`
	Today       string   `json:"today" doc:"How it works today: a slug of the catalog's choices, or empty if the person didn't say."`
	Keeps       []string `json:"keeps" maxItems:"6" doc:"The kinds of tool it keeps: slugs of the catalog's."`
	Description string   `json:"description" maxLength:"500" doc:"What the business does, in a sentence of the person's own words."`
}

type proposeSetupPlanInput struct {
	Start   string           `json:"start" enum:"bundles,core" doc:"bundles, with the bundles and apps the person picked; or core, to start from the core alone."`
	Bundles []string         `json:"bundles" maxItems:"20" doc:"The bundles the person picked, by slug: none for core."`
	Apps    []string         `json:"apps" maxItems:"50" doc:"Apps the person picked beside them, by slug: none for core."`
	Answers interviewAnswers `json:"answers" doc:"The interview's answers the plan came from."`
	Summary string           `json:"summary" minLength:"1" maxLength:"300" doc:"What confirming saves, in a sentence the person reads above Confirm and Decline."`
}

type openSettingsPageInput struct {
	Page string `json:"page" enum:"invite_people,members,verify_domain,single_sign_on,workspace_profile,installed_apps,assistant_settings,your_profile,two_factor,notifications" doc:"The page to open."`
}

// page is a settings page the assistant may point to, and who may open it.
type page struct {
	link      Link
	workspace bool // only the workspace's owners and admins
}

// pages are the settings pages open_settings_page points to, by the name the model gives.
var pages = map[string]page{
	"invite_people":      {Link{"Invitations", "workspace", "members/invitations"}, true},
	"members":            {Link{"Members", "workspace", "members"}, false},
	"verify_domain":      {Link{"Verified domains", "workspace", "settings/domains"}, true},
	"single_sign_on":     {Link{"Authentication security", "workspace", "settings/security"}, true},
	"workspace_profile":  {Link{"General", "workspace", "settings/profile"}, true},
	"installed_apps":     {Link{"Installed apps", "workspace", "settings/installed-apps"}, true},
	"assistant_settings": {Link{"AI", "workspace", "settings/ai"}, true},
	"your_profile":       {Link{"Profile", "account", "/settings/profile"}, false},
	"two_factor":         {Link{"Password and authentication", "account", "/settings/security"}, false},
	"notifications":      {Link{"Notifications", "account", "/settings/notifications"}, false},
}

// tools are the assistant's tools. None changes anything: what would is proposed, for the person to confirm.
var tools = schemas([]tool{
	{
		name: "get_setup",
		description: "Reads who's asking and what's set up. Always the person's role and the workspace's name; for " +
			"the workspace's owners and admins, the workspace's own setup too: its plan, how many members and open " +
			"invitations it has, its domains and how many are verified, and whether single sign-on is configured " +
			"and required. Call it before suggesting what to set up next.",
		title: "Reading what's set up",
		input: reflect.TypeFor[getSetupInput](),
		run:   getSetup,
	},
	{
		name: "list_catalog",
		description: "Reads Harbinger's official catalog: its apps by area of a business, each with what it does and " +
			"how far along it is; its bundles, each a set of apps for a kind of business; and the onboarding " +
			"interview's questions with the answers each offers, by slug. Read it before the interview, and to answer " +
			"what Harbinger has.",
		title: "Reading the catalog",
		input: reflect.TypeFor[listCatalogInput](),
		run:   listCatalog,
	},
	{
		name: "recommend_setup",
		description: "Recommends bundles and apps for the interview's answers, from the catalog's own data: the same " +
			"answers always get the same recommendation, the one the form without the assistant gives. Each comes " +
			"with a one-line reason. Starting from the core alone is always an equal choice, and isn't listed. An " +
			"answer the catalog doesn't offer is an error.",
		title: "Finding what fits",
		input: reflect.TypeFor[interviewAnswers](),
		run:   recommendSetup,
	},
	{
		name: "propose_setup_plan",
		description: "Proposes saving the workspace's setup plan: the bundles and apps the person picked, or the core " +
			"alone. It saves nothing: the person sees the proposal with Confirm and Decline, and only their " +
			"confirming saves it. Propose only what the person picked; never pick for them. For the workspace's " +
			"owners and admins only. Saving a plan installs nothing.",
		title: "Proposing the plan",
		input: reflect.TypeFor[proposeSetupPlanInput](),
		run:   proposeSetupPlan,
	},
	{
		name: "open_settings_page",
		description: "Gives the person a link to a settings page, shown below your reply. Use it rather than " +
			"writing an address. invite_people, verify_domain, single_sign_on, workspace_profile, installed_apps " +
			"and assistant_settings are the workspace's, for its owners and admins only; members, your_profile, " +
			"two_factor and notifications are anyone's. two_factor is where the person's password and sign-in " +
			"methods are.",
		title: "Finding the page",
		input: reflect.TypeFor[openSettingsPageInput](),
		run:   openSettingsPage,
	},
	{
		name: "find_actions",
		description: "Finds what you can do in Harbinger for the person: the API's own operations, every one they may " +
			"use in this workspace, from every app installed. Give a few words of what they want to see or do; it " +
			"answers the best matches with each one's name, what it does, whether it reads, changes or deletes, and " +
			"its input, then the names of other matches. Call it before call_action, and again with other words if " +
			"nothing fits.",
		title:   "Looking for how",
		input:   reflect.TypeFor[findActionsInput](),
		run:     findActions,
		actions: true,
	},
	{
		name: "call_action",
		description: "Calls one of the actions find_actions found, as the person, with exactly what they may do. A " +
			"read runs now and answers what the API answered, with a link to the page showing it where there is " +
			"one. A change or a delete runs nothing: it's shown to the person with your summary, and Confirm and " +
			"Decline, and only their confirming makes it. Give the arguments as a JSON object, by the action's input; " +
			"the workspace is filled in. An error says what's wrong: fix it, or tell the person.",
		title:   "Working on it",
		input:   reflect.TypeFor[callActionInput](),
		run:     callAction,
		actions: true,
	},
	{
		name: "brief",
		description: "Reads what needs the person in the workspace, and what changed since they last used the " +
			"assistant: every read in the workspace that tells a member what needs them (invitations waiting, " +
			"requests to approve, what happened, and whatever the installed apps add), only those their role may " +
			"see. Call it when they ask what's up, what's new or what needs them, or what's on today.",
		title:   "Catching up",
		input:   reflect.TypeFor[briefInput](),
		run:     brief,
		actions: true,
	},
})

// registry holds the tools' input schemas, and those of the objects inside them, which they refer to.
var registry = httpapi.NewRegistry()

// schemas makes each tool's input schema from its type: an object of exactly its fields, nothing else allowed, and
// so is each object inside it.
func schemas(ts []tool) []tool {
	for i := range ts {
		ts[i].schema = registry.Schema(ts[i].input, false, ts[i].name)
	}
	for _, s := range registry.Map() {
		if s.Type == huma.TypeObject {
			s.AdditionalProperties = false
		}
	}
	return ts
}

// unenforced are the schema keywords a strict tool's schema can't carry: the provider is given the schema without
// them, and decode holds each call to them.
var unenforced = map[string]bool{"$schema": true, "minLength": true, "maxLength": true, "minimum": true,
	"maximum": true, "multipleOf": true, "minItems": true, "maxItems": true, "uniqueItems": true, "pattern": true}

// inline is a schema, as JSON, with each reference to another in the registry replaced by that one, and without what
// a strict tool can't carry (unenforced): the provider is given each tool's schema whole.
func inline(schema, defs map[string]any) map[string]any {
	if ref, ok := schema["$ref"].(string); ok {
		if def, ok := defs[strings.TrimPrefix(ref, httpapi.SchemaPrefix)].(map[string]any); ok {
			return inline(def, defs)
		}
	}
	out := make(map[string]any, len(schema))
	for k, v := range schema {
		switch {
		case unenforced[k]:
		case k == "properties":
			props, _ := v.(map[string]any)
			inlined := make(map[string]any, len(props))
			for name, p := range props {
				if p, ok := p.(map[string]any); ok {
					inlined[name] = inline(p, defs)
				}
			}
			out[k] = inlined
		case k == "items":
			if items, ok := v.(map[string]any); ok {
				out[k] = inline(items, defs)
			}
		default:
			out[k] = v
		}
	}
	return out
}

// providerTools are the tools as the provider is told of them: those acting through the API (actions) only when
// withActions.
func providerTools(withActions bool) []Tool {
	var defs map[string]any
	raw, err := json.Marshal(registry.Map())
	if err == nil {
		err = json.Unmarshal(raw, &defs)
	}
	if err != nil {
		panic(fmt.Sprintf("ai: the tools' schemas: %v", err)) // made from Go types above: they marshal
	}
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		if t.actions && !withActions {
			continue
		}
		raw, err := json.Marshal(t.schema)
		var schema map[string]any
		if err == nil {
			err = json.Unmarshal(raw, &schema)
		}
		if err != nil {
			panic(fmt.Sprintf("ai: the %s tool's schema: %v", t.name, err)) // made from a Go type above: it marshals
		}
		schema = inline(schema, defs)
		if _, ok := schema["properties"]; !ok {
			schema["properties"] = map[string]any{}
		}
		out = append(out, Tool{Name: t.name, Description: t.description, Schema: schema})
	}
	return out
}

// findTool is the tool by its name.
func findTool(name string) (tool, bool) {
	for _, t := range tools {
		if t.name == name {
			return t, true
		}
	}
	return tool{}, false
}

// decode checks a call's input against the tool's schema, then reads it into the tool's input type. Input that
// doesn't match is errToolInput, with what's wrong.
func (t tool) decode(input jsontext.Value) (any, error) {
	if len(input) == 0 {
		input = jsontext.Value("{}")
	}
	var loose any
	if err := json.Unmarshal(input, &loose); err != nil {
		return nil, fmt.Errorf("%w: it isn't JSON", errToolInput)
	}
	res := &huma.ValidateResult{}
	huma.Validate(registry, t.schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, loose, res)
	if len(res.Errors) > 0 {
		msgs := make([]string, 0, len(res.Errors))
		for _, e := range res.Errors {
			msgs = append(msgs, e.Error())
		}
		return nil, fmt.Errorf("%w: %s", errToolInput, strings.Join(msgs, "; "))
	}
	v := reflect.New(t.input)
	if err := json.Unmarshal(input, v.Interface()); err != nil {
		return nil, fmt.Errorf("%w: %s", errToolInput, err.Error())
	}
	return v.Elem().Interface(), nil
}

// setupResult is what get_setup answers: the person's role and the workspace's setup (tenants'), and its setup plan
// (apps'), or null before one is saved.
type setupResult struct {
	tenantsclient.Setup
	Plan jsontext.Value `json:"setup_plan"`
}

func getSetup(ctx context.Context, s *Service, c call, _ any) (result, show any, err error) {
	if s.setups == nil || s.plans == nil {
		return nil, nil, errors.New("ai: no setups or setup plans client")
	}
	setup, err := s.setups.Setup(ctx, c.user, c.workspace)
	if err != nil {
		return nil, nil, err
	}
	plan, err := s.plans.SetupPlan(ctx, c.workspace)
	if errors.Is(err, appsclient.ErrNoPlan) {
		plan, err = jsontext.Value("null"), nil
	}
	if err != nil {
		return nil, nil, err
	}
	return setupResult{Setup: setup, Plan: plan}, nil, nil
}

func listCatalog(ctx context.Context, s *Service, _ call, _ any) (result, show any, err error) {
	if s.plans == nil {
		return nil, nil, errors.New("ai: no setup plans client")
	}
	catalog, err := s.plans.Catalog(ctx)
	return catalog, nil, err
}

func recommendSetup(ctx context.Context, s *Service, _ call, input any) (result, show any, err error) {
	if s.plans == nil {
		return nil, nil, errors.New("ai: no setup plans client")
	}
	in, _ := input.(interviewAnswers)
	answers, err := json.Marshal(in)
	if err != nil {
		return nil, nil, err
	}
	rec, err := s.plans.Recommend(ctx, answers)
	if refused := (*appsclient.RefusedError)(nil); errors.As(err, &refused) {
		return nil, nil, fmt.Errorf("%w: an answer isn't one the catalog offers: read list_catalog's questions",
			errToolInput)
	}
	return rec, nil, err
}

func openSettingsPage(_ context.Context, _ *Service, c call, input any) (result, show any, err error) {
	in, _ := input.(openSettingsPageInput)
	p, ok := pages[in.Page]
	if !ok {
		return nil, nil, fmt.Errorf("%w: no such page", errToolInput)
	}
	if p.workspace && !c.manages() {
		return nil, nil, fmt.Errorf("%w: that page is for the workspace's owners and admins", errToolRole)
	}
	return map[string]string{"shown": p.link.Title}, &p.link, nil
}

// linkFor is the link an open_settings_page call gave the person, read back from its input as it's shown again, or
// nil for any other call, or one the person's role didn't allow.
func linkFor(call ToolCall, a asker) *Link {
	if call.Name != "open_settings_page" {
		return nil
	}
	var in openSettingsPageInput
	if json.Unmarshal(call.Input, &in) != nil {
		return nil
	}
	p, ok := pages[in.Page]
	if !ok || (p.workspace && !a.manages()) {
		return nil
	}
	return &p.link
}
