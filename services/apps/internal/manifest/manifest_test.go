package manifest

import (
	"errors"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

// registries stand in for the registries phases 2 and 3 fill: the catalog, plus an app's workspace scopes, events
// and extension points, so every section can be exercised now.
var registries = Registries{
	Scope: func(name string) (scope.Scope, bool) {
		if s, ok := scope.Lookup(name); ok {
			return s, true
		}
		workspace := scope.Scope{Name: name, Level: scope.LevelWorkspace,
			Kinds: []credential.Kind{credential.Session, credential.PersonalAccessToken}}
		return workspace, name == "crm.deals:read" || name == "crm.deals:write"
	},
	Event: func(name string) (string, bool) {
		return "crm.deals:read", name == "crm.deal.created" || name == "crm.deal.closed"
	},
	ExtensionPoint: func(name string) bool { return name == "workspace.sidebar.page" || name == "crm.deal.panel" },
}

// full is docs/engineering/apps.md's example: every section.
const full = `{
  "manifest_version": 1,
  "slug": "field-scheduler",
  "name": "Field Scheduler",
  "description": "Plans visits from your open deals.",
  "version": "1.4.0",
  "homepage_url": "https://scheduler.example.com",
  "privacy_policy_url": "https://scheduler.example.com/privacy",
  "terms_url": "https://scheduler.example.com/terms",
  "oauth": {
    "redirect_uris": ["https://scheduler.example.com/oauth/callback", "http://127.0.0.1/callback"],
    "token_endpoint_auth_method": "private_key_jwt",
    "scopes": [{ "name": "user:read", "reason": "Shows your name on plans you make." }]
  },
  "installation": {
    "scopes": [
      { "name": "crm.deals:read", "reason": "Reads open deals to plan visits." },
      { "name": "crm.deals:write", "reason": "Notes the planned visit on the deal." }
    ],
    "events": ["crm.deal.created", "crm.deal.closed"],
    "webhook_url": "https://scheduler.example.com/harbinger/webhooks"
  },
  "permissions": [
    { "name": "field-scheduler.visit:plan", "description": "Plan visits for the workspace's crews.",
      "scope": "crm.deals:write", "admins": true },
    { "name": "field-scheduler:see-schedule", "description": "See every crew's schedule.", "scope": "crm.deals:read",
      "admins": true, "members": true }
  ],
  "tools": [{
    "name": "plan-visit",
    "description": "Plans a visit for a deal and returns the proposed time.",
    "url": "https://scheduler.example.com/harbinger/tools/plan-visit",
    "input_schema": { "type": "object", "properties": { "deal_id": { "type": "string" } }, "required": ["deal_id"] },
    "scopes": ["crm.deals:read"]
  }],
  "extensions": [
    { "id": "schedule", "point": "workspace.sidebar.page", "title": "Schedule", "bundle": "dist/schedule/index.html",
      "scopes": ["crm.deals:read"] },
    { "id": "deal-panel", "point": "crm.deal.panel", "title": "Visits", "url": "https://scheduler.example.com/panel",
      "scopes": ["crm.deals:read"] }
  ],
  "connect_origins": ["https://api.scheduler.example.com"]
}`

// A metadata-document client's manifest: oauth alone, no scope list, a loopback redirect on any port.
const minimal = `{"manifest_version": 1, "slug": "agent", "name": "An agent", "version": "3f2a9c",
  "oauth": {"redirect_uris": ["http://localhost:53682/callback", "http://[::1]/cb"]}}`

func TestValidManifests(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		json string
		r    Registries
	}{"every section": {full, registries}, "oauth alone": {minimal, Default()}} {
		m, err := Parse([]byte(tc.json))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := m.Validate(tc.r); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	m, _ := Parse([]byte(full))
	if m.OAuth.Scopes[0].Name != "user:read" || len(m.Tools) != 1 || len(m.Extensions) != 2 ||
		m.Installation.WebhookURL == "" || m.ConnectOrigins[0] != "https://api.scheduler.example.com" {
		t.Errorf("parsed: %+v", m)
	}
	if ps := m.AccessPermissions(); len(ps) != 2 || ps[0].Name != "field-scheduler.visit:plan" ||
		ps[0].Admins != access.All || ps[0].Members != access.None || ps[1].Members != access.All ||
		ps[0].Action != access.Custom || ps[0].Object != "" {
		t.Errorf("its own permissions: %+v", ps)
	}
	// The platform has no events or extension points yet: the full manifest names some, and is refused for them.
	err := m.Validate(Default())
	var e *Error
	if !errors.As(err, &e) || e.Fields["installation.events.0"] == nil || e.Fields["extensions.0.point"] == nil {
		t.Errorf("with the platform's registries: %v", err)
	}
}

// Parse refuses what isn't a version 1 manifest's shape, naming the field.
func TestParseRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, json, field string }{
		{"not JSON", `{"manifest_version":`, "manifest"},
		{"an array", `[1]`, "manifest"},
		{"no version", `{"slug": "a"}`, "manifest_version"},
		{"version 2", `{"manifest_version": 2}`, "manifest_version"},
		{"a section 1 doesn't define", `{"manifest_version": 1, "webhooks": {}}`, "webhooks"},
		{"a field 1 doesn't define, inside one", `{"manifest_version": 1, "oauth": {"grant_types": []}}`,
			"grant_types"},
		{"the wrong type", `{"manifest_version": 1, "tools": {}}`, "tools"},
		{"more after it", `{"manifest_version": 1} {}`, "manifest"},
		{"too large", `{"manifest_version": 1, "description": "` + strings.Repeat("a", MaxSize) + `"}`, "manifest"},
	} {
		_, err := Parse([]byte(tc.json))
		var e *Error
		if !errors.As(err, &e) || e.Fields[tc.field] == nil {
			t.Errorf("%s: %v, want %s refused", tc.name, err, tc.field)
		}
	}
}

// Validate refuses each rule broken, naming the field: every section is checked, whichever phase reads it.
func TestValidateRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, from, to, field string }{
		{"a slug with capitals", `"field-scheduler"`, `"Field"`, "slug"},
		{"a double hyphen", `"field-scheduler"`, `"field--scheduler"`, "slug"},
		{"no name", `"Field Scheduler"`, `" "`, "name"},
		{"a version with a space", `"1.4.0"`, `"1.4 beta"`, "version"},
		{"an http link", `"https://scheduler.example.com/privacy"`, `"http://x.example/privacy"`,
			"privacy_policy_url"},
		{"an http redirect", `"https://scheduler.example.com/oauth/callback"`, `"http://scheduler.example.com/cb"`,
			"oauth.redirect_uris.0"},
		{"a wildcard redirect", `"https://scheduler.example.com/oauth/callback"`, `"https://*.example.com/cb"`,
			"oauth.redirect_uris.0"},
		{"a fragment", `"https://scheduler.example.com/oauth/callback"`, `"https://scheduler.example.com/cb#x"`,
			"oauth.redirect_uris.0"},
		{"a custom scheme", `"https://scheduler.example.com/oauth/callback"`, `"com.example.app:/cb"`,
			"oauth.redirect_uris.0"},
		{"a redirect twice", `"http://127.0.0.1/callback"`, `"https://scheduler.example.com/oauth/callback"`,
			"oauth.redirect_uris.1"},
		{"a shared secret's cousin", `"private_key_jwt"`, `"client_secret_post"`, "oauth.token_endpoint_auth_method"},
		{"an unknown scope", `"name": "user:read"`, `"name": "users:delete"`, "oauth.scopes.0.name"},
		{"no reason", `"Shows your name on plans you make."`, `""`, "oauth.scopes.0.reason"},
		{"a user scope installed", `"name": "crm.deals:write"`, `"name": "user:write"`, "installation.scopes.1.name"},
		{"an unknown event", `"crm.deal.closed"`, `"crm.deal.deleted"`, "installation.events.1"},
		{"events, no webhook", `"https://scheduler.example.com/harbinger/webhooks"`, `""`, "installation.webhook_url"},
		{"a tool name with a dot", `"plan-visit"`, `"plan.visit"`, "tools.0.name"},
		{"a tool's schema not an object", `{ "type": "object", "properties"`, `{ "type": "array", "properties"`,
			"tools.0.input_schema"},
		{"a tool taking the workspace", `"deal_id": { "type": "string" }`, `"workspace_id": { "type": "string" }`,
			"tools.0.input_schema"},
		{"a tool scope beyond the installation's", `"scopes": ["crm.deals:read"]
  }]`, `"scopes": ["user:read"]
  }]`, "tools.0.scopes.0"},
		{"an unknown point", `"crm.deal.panel"`, `"crm.deal.drawer"`, "extensions.1.point"},
		{"an id twice", `"deal-panel"`, `"schedule"`, "extensions.1.id"},
		{"a bundle outside", `"dist/schedule/index.html"`, `"../secrets.html"`, "extensions.0.bundle"},
		{"a bundle and a url", `"bundle": "dist/schedule/index.html",`,
			`"bundle": "dist/schedule/index.html", "url": "https://x.example",`, "extensions.0"},
		{"an origin with a path", `"https://api.scheduler.example.com"`, `"https://api.scheduler.example.com/v1"`,
			"connect_origins.0"},
		{"a permission under another app's key", `"field-scheduler.visit:plan"`, `"routing.visit:plan"`,
			"permissions.0.name"},
		{"a permission that isn't one", `"field-scheduler.visit:plan"`, `"field-scheduler.visit"`,
			"permissions.0.name"},
		{"a permission twice", `"field-scheduler:see-schedule"`, `"field-scheduler.visit:plan"`,
			"permissions.1.name"},
		{"a permission's scope beyond the installation's", `"scope": "crm.deals:write"`, `"scope": "members:read"`,
			"permissions.0.scope"},
		{"a permission with no description", `"Plan visits for the workspace's crews."`, `""`,
			"permissions.0.description"},
	} {
		doc := strings.Replace(full, tc.from, tc.to, 1)
		if doc == full {
			t.Fatalf("%s: %q isn't in the manifest", tc.name, tc.from)
		}
		m, err := Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		err = m.Validate(registries)
		var e *Error
		if !errors.As(err, &e) || e.Fields[tc.field] == nil {
			t.Errorf("%s: %v, want %s refused", tc.name, err, tc.field)
		}
	}
}

// An app asks for something; tools and extensions act within an installation.
func TestValidateNeedsSections(t *testing.T) {
	t.Parallel()
	for doc, field := range map[string]string{
		`{"manifest_version": 1, "slug": "nothing", "name": "Nothing", "version": "1"}`: "oauth",
		`{"manifest_version": 1, "slug": "tooled", "name": "Tooled", "version": "1",
		  "oauth": {"redirect_uris": ["https://a.example/cb"]},
		  "tools": [{"name": "t", "description": "d", "url": "https://a.example/t",
		             "input_schema": {"type": "object"}, "scopes": []}]}`: "installation",
		`{"manifest_version": 1, "slug": "noredirect", "name": "No redirect", "version": "1", "oauth": {}}`: "oauth.redirect_uris",
		`{"manifest_version": 1, "slug": "permitted", "name": "Permitted", "version": "1",
		  "oauth": {"redirect_uris": ["https://a.example/cb"]},
		  "permissions": [{"name": "permitted:do", "description": "Do.", "scope": "members:read"}]}`: "installation",
	} {
		m, err := Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		var e *Error
		if err := m.Validate(registries); !errors.As(err, &e) || e.Fields[field] == nil {
			t.Errorf("%s: %v, want %s refused", doc, err, field)
		}
	}
}
