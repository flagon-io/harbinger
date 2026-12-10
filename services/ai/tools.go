package ai

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Setups is what the assistant reads of what's set up in a workspace: the tenants service's, through its client.
type Setups interface {
	Setup(ctx context.Context, user, workspace uuid.UUID) (tenantsclient.Setup, error)
}

// asker is who a turn acts as: the person, their workspace, and their role in it. Every tool acts as them, and
// answers by their role, whatever the model asks.
type asker struct {
	user      uuid.UUID
	workspace uuid.UUID
	role      auth.Role
}

// manages is the person being one of the workspace's owners or admins: who sets the workspace up.
func (a asker) manages() bool { return a.role == auth.RoleOwner || a.role == auth.RoleAdmin }

// tool is one of the assistant's tools: what the model is told of it, its input's type, from which its schema is
// made and against which a call's input is checked before it runs, and what running it does.
type tool struct {
	name        string
	description string
	// title says what the assistant is doing while it runs, for the person: "Reading what's set up".
	title string
	input reflect.Type
	run   func(ctx context.Context, s *Service, a asker, input any) (result any, link *Link, err error)
	// schema is input's JSON Schema, made once (schemas).
	schema *huma.Schema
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
	"assistant_settings": {Link{"General", "workspace", "settings/profile"}, true},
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
})

// schemas makes each tool's input schema from its type: an object of exactly its fields, nothing else allowed.
func schemas(ts []tool) []tool {
	registry := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	for i := range ts {
		ts[i].schema = registry.Schema(ts[i].input, false, ts[i].name)
		ts[i].schema.AdditionalProperties = false
	}
	return ts
}

// providerTools are the tools as the provider is told of them.
func providerTools() []Tool {
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		raw, err := json.Marshal(t.schema)
		var schema map[string]any
		if err == nil {
			err = json.Unmarshal(raw, &schema)
		}
		if err != nil {
			panic(fmt.Sprintf("ai: the %s tool's schema: %v", t.name, err)) // made from a Go type above: it marshals
		}
		if _, ok := schema["properties"]; !ok {
			schema["properties"] = map[string]any{}
		}
		delete(schema, "$schema")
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
	huma.Validate(nil, t.schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, loose, res)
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

func getSetup(ctx context.Context, s *Service, a asker, _ any) (any, *Link, error) {
	if s.setups == nil {
		return nil, nil, errors.New("ai: no setups client")
	}
	setup, err := s.setups.Setup(ctx, a.user, a.workspace)
	if err != nil {
		return nil, nil, err
	}
	return setup, nil, nil
}

func openSettingsPage(_ context.Context, _ *Service, a asker, input any) (any, *Link, error) {
	in, _ := input.(openSettingsPageInput)
	p, ok := pages[in.Page]
	if !ok {
		return nil, nil, fmt.Errorf("%w: no such page", errToolInput)
	}
	if p.workspace && !a.manages() {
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
