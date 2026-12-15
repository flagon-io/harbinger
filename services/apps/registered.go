package apps

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Registering apps (docs/engineering/apps.md#the-registry): a workspace owns every app its team registers, and its
// owners and admins register it, change it as a draft version, and publish the draft to make it what new grants and installations accept.
// The draft is a manifest (internal/manifest) built from the fields its owner edits; a published one never changes.

// MaxRedirectURIs is the most redirect URIs an app may register.
const MaxRedirectURIs = 10

// ownerWorkspace is the owner_kind of every registered app: a workspace owns it, never a person.
const ownerWorkspace = "workspace"

// The answers for an app the caller may not manage, or that isn't there: one answer, so nobody learns which.
var errNoApp = huma.Error404NotFound("There's no such app.")

func (s *Service) registerApps(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Apps",
		Description: "Apps a workspace owns, which its owners and admins register and manage: what each asks for, " +
			"its versions and its client secrets."})
	tags := []string{"Apps"}
	noStore := httpapi.NoStore()
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-app", Method: http.MethodPost, Path: "/workspaces/{workspaceId}/apps",
		Tags: tags, Security: auth.User(scope.AppsWrite), DefaultStatus: http.StatusCreated,
		Summary: "Register an app",
		Description: "Registers an app the workspace owns, which its owners and admins manage: a member who's " +
			"neither is 403. It has a name, a slug (its handle, which never changes), and what it asks for. " +
			"`redirect_uris` with `oauth_scopes` let it ask people for access as them (OAuth); " +
			"`installation_scopes` let a workspace install it, acting as itself. It asks for at least one of the " +
			"two. Its fields are its first draft, version 1: publish it (`PATCH " +
			"/apps/{appId}/versions/{versionId}`) for anyone to use it. Its OAuth client's ID is `client_id`; " +
			"make a client secret for it with `POST /apps/{appId}/client-secrets`.",
		Extensions: httpapi.Permission("apps.app:create",
			httpapi.NotTool("changing an app reaches every workspace with it installed: its developers do it")),
	}), s.createWorkspaceApp)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-apps", Method: http.MethodGet, Path: "/workspaces/{workspaceId}/apps",
		Tags: tags, Security: auth.User(scope.AppsRead),
		Summary: "List a workspace's apps",
		Description: "The apps the workspace owns, the newest first, for its owners and admins: a member who's " +
			"neither is 403. A page at a time, as every list.",
		Extensions: httpapi.Permission("apps.app:read", httpapi.Tool()),
	}, s.listWorkspaceApps)
	huma.Register(api, huma.Operation{
		OperationID: "get-app", Method: http.MethodGet, Path: "/apps/{appId}", Tags: tags,
		Security: auth.User(scope.AppsRead),
		Summary:  "Get an app",
		Description: "An app of a workspace you own or administer, as its draft has it when it has one. " +
			"Any other, or one deleted, is 404.",
		Extensions: httpapi.Tool(),
	}, s.getApp)
	huma.Register(api, huma.Operation{
		OperationID: "update-app", Method: http.MethodPatch, Path: "/apps/{appId}", Tags: tags,
		Security: auth.User(scope.AppsWrite),
		Summary:  "Change an app",
		Description: "Changes what the app asks for, in its draft: a new draft, the next version, when it has " +
			"none. Nothing changes for anyone using it until the draft is published. `visibility` is the " +
			"exception: it applies at once. A field left out stays as it is; a list sent replaces the list.",
		Extensions: httpapi.NotTool("changing an app reaches every workspace with it installed: its developers do it"),
	}, s.updateApp)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-app", Method: http.MethodDelete, Path: "/apps/{appId}", Tags: tags,
		Security: auth.SessionOnly(), DefaultStatus: http.StatusNoContent, Middlewares: noStore,
		Summary: "Delete an app",
		Description: "Deletes the app for good: its client secrets are revoked, its tokens stop working, people " +
			"can no longer authorize it nor workspaces install it, and its slug is never taken again. Workspaces " +
			"it was installed on see it deleted, and can uninstall it.",
	}), s.deleteApp)
	huma.Register(api, huma.Operation{
		OperationID: "list-app-versions", Method: http.MethodGet, Path: "/apps/{appId}/versions", Tags: tags,
		Security: auth.User(scope.AppsRead),
		Summary:  "List an app's versions",
		Description: "The app's versions, the newest first: its draft, if it has one, and every version it has " +
			"published, which never change. A page at a time, as every list.",
		Extensions: httpapi.Tool(),
	}, s.listVersions)
	huma.Register(api, huma.Operation{
		OperationID: "update-app-version", Method: http.MethodPatch, Path: "/apps/{appId}/versions/{versionId}",
		Tags: tags, Security: auth.User(scope.AppsWrite),
		Summary: "Publish an app's draft",
		Description: "Publishes the app's draft (`state: published`): from then on it never changes, and it's " +
			"what new grants and installations accept. A workspace it's installed on gets it at once when it asks " +
			"for nothing more than the workspace accepted; when it asks for more, the workspace's owners and " +
			"admins are asked to accept it, and until then it keeps what it has. A version already published is " +
			"409.",
		Extensions: httpapi.NotTool("changing an app reaches every workspace with it installed: its developers do it"),
	}, s.publishVersion)
}

// ScopeReason is a scope an app asks for, and why.
type ScopeReason struct {
	Name   string `json:"name" minLength:"1" maxLength:"100" doc:"The scope, from the catalog (GET /scopes)." example:"members:read"`
	Reason string `json:"reason" minLength:"1" maxLength:"200" doc:"Why the app asks for it, 1 to 200 characters, which install and consent screens show." example:"Lists the workspace's members to assign visits to."`
}

// AppVersionRef names one of an app's versions.
type AppVersionRef struct {
	ID      typeid.AppVersionID `json:"id" doc:"The version's ID."`
	Version string              `json:"version" doc:"Its number." example:"2"`
}

// App is a registered app as its owner sees it: what it asks for as its draft has it, or, with none, as its current
// version does.
type App struct {
	ID                 typeid.AppID           `json:"id" doc:"The app's ID."`
	Slug               string                 `json:"slug" doc:"Its handle: 3 to 40 lowercase letters, digits and single hyphens, unique, and never changed." example:"field-scheduler"`
	Name               string                 `json:"name" doc:"What people see it called." example:"Field Scheduler"`
	Description        string                 `json:"description" doc:"What it does, for everyone who'd use it." example:"Plans visits from your open work."`
	HomepageURL        string                 `json:"homepage_url" doc:"Its homepage, or empty." example:"https://scheduler.example.com"`
	WorkspaceID        typeid.WorkspaceID     `json:"workspace_id" doc:"The workspace that owns it."`
	Visibility         string                 `json:"visibility" enum:"private,public" doc:"Where it may be installed: private, only on the workspace that owns it; public, on any workspace." example:"private"`
	Status             string                 `json:"status" enum:"active,suspended" doc:"active, or suspended by the operator: then nobody can use it." example:"active"`
	Verified           bool                   `json:"verified" doc:"Whether we've verified who's behind it." example:"false"`
	ClientID           string                 `json:"client_id" doc:"Its OAuth client's ID, which it sends as client_id." example:"client_01kc54x3swfmn9p7jcbnq7z2my"`
	RedirectURIs       []string               `json:"redirect_uris" nullable:"false" doc:"Where its OAuth client may be sent back to." example:"[\"https://scheduler.example.com/oauth/callback\"]"`
	OAuthScopes        []ScopeReason          `json:"oauth_scopes" nullable:"false" doc:"What it may ask a person for, acting as them."`
	InstallationScopes []ScopeReason          `json:"installation_scopes" nullable:"false" doc:"What it asks of a workspace it's installed on, acting as itself."`
	WebhookURL         string                 `json:"webhook_url" doc:"Where its installations' events go, or empty." example:"https://scheduler.example.com/harbinger/webhooks"`
	Requires           []Requirement          `json:"requires" nullable:"false" doc:"The apps it builds on, installed with it: Harbinger's own, by slug."`
	Tools              []ToolDefinition       `json:"tools" nullable:"false" doc:"The tools it adds to the MCP server where it's installed."`
	Permissions        []PermissionDefinition `json:"permissions" nullable:"false" doc:"Its own permissions, which a workspace it's installed on grants its members through roles and teams, and its installation holds."`
	Draft              *AppVersionRef         `json:"draft" doc:"Its draft, when it has changes not yet published; otherwise null."`
	CurrentVersion     *AppVersionRef         `json:"current_version" doc:"The version published last, what new grants and installations accept; null before the first."`
	CreatedAt          time.Time              `json:"created_at" doc:"When it was registered, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt          time.Time              `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:45:00Z"`
}

// AppVersion is one of an app's versions.
type AppVersion struct {
	ID                 typeid.AppVersionID    `json:"id" doc:"The version's ID."`
	Version            string                 `json:"version" doc:"Its number, one past the version before it." example:"2"`
	State              string                 `json:"state" enum:"draft,published,retired" doc:"draft, still changing; published, fixed for good." example:"published"`
	Name               string                 `json:"name" doc:"The app's name in it." example:"Field Scheduler"`
	RedirectURIs       []string               `json:"redirect_uris" nullable:"false" doc:"Its redirect URIs." example:"[\"https://scheduler.example.com/oauth/callback\"]"`
	OAuthScopes        []ScopeReason          `json:"oauth_scopes" nullable:"false" doc:"What it may ask a person for."`
	InstallationScopes []ScopeReason          `json:"installation_scopes" nullable:"false" doc:"What it asks of a workspace."`
	WebhookURL         string                 `json:"webhook_url" doc:"Where events go, or empty." example:"https://scheduler.example.com/harbinger/webhooks"`
	Requires           []Requirement          `json:"requires" nullable:"false" doc:"The apps it builds on."`
	Tools              []ToolDefinition       `json:"tools" nullable:"false" doc:"The tools it adds to the MCP server."`
	Permissions        []PermissionDefinition `json:"permissions" nullable:"false" doc:"Its own permissions."`
	CreatedAt          time.Time              `json:"created_at" doc:"When it was drafted, in UTC." example:"2026-12-08T09:30:00Z"`
	PublishedAt        *time.Time             `json:"published_at" doc:"When it was published, in UTC, or null for a draft." example:"2026-12-08T09:45:00Z"`
}

// appFields are what an owner edits of an app: everything its manifest says but its slug and version.
type appFields struct {
	Name               string
	Description        string
	HomepageURL        string
	RedirectURIs       []string
	OAuthScopes        []ScopeReason
	InstallationScopes []ScopeReason
	WebhookURL         string
	Requires           []Requirement
	Tools              []ToolDefinition
	Permissions        []PermissionDefinition
}

// PermissionDefinition is one of an app's own permissions (docs/engineering/permissions.md#declaring-permissions), as
// its manifest's permissions say it: an action of its own, which a workspace it's installed on grants its members
// through roles and teams, beside the platform's, and which its installation holds when its token holds the scope.
type PermissionDefinition struct {
	Name        string `json:"name" minLength:"3" maxLength:"100" doc:"Its name, under the app's slug: <slug>:<action> or <slug>.<resource>:<action>, lowercase. Never one the platform declares." example:"field-scheduler.visit:plan"`
	Description string `json:"description" minLength:"1" maxLength:"200" doc:"What it lets someone do, for a person choosing a role's permissions." example:"Plan visits for the workspace's crews."`
	Scope       string `json:"scope" minLength:"1" maxLength:"100" doc:"The scope a token needs for it: one of the app's installation_scopes." example:"routes:write"`
	Admins      bool   `json:"admins,omitempty" doc:"Whether the built-in admin role holds it. Owners hold every one." example:"true"`
	Members     bool   `json:"members,omitempty" doc:"Whether the built-in member role holds it." example:"false"`
}

// ToolDefinition is a tool an app adds to the MCP server, as its manifest's tools say it: Harbinger lists it in the
// workspaces that installed the app, to tokens holding its scopes, as <app slug>.<name>, and calls it by POSTing to its
// url (docs/engineering/apps.md#tools-apps-add).
type ToolDefinition struct {
	Name        string         `json:"name" minLength:"1" maxLength:"63" pattern:"^[a-z][a-z0-9-]*$" doc:"Its name, unique in the app: a lowercase letter, then lowercase letters, digits and hyphens." example:"plan-visit"`
	Description string         `json:"description" minLength:"1" maxLength:"1000" doc:"What it does and when to use it, for the agent choosing it and the people installing it." example:"Plans a visit for a deal and returns the proposed time."`
	URL         string         `json:"url" minLength:"1" maxLength:"2048" doc:"Where Harbinger POSTs a call to it: an https URL on a public host." example:"https://scheduler.example.com/harbinger/tools/plan-visit"`
	InputSchema map[string]any `json:"input_schema" doc:"Its arguments, as a JSON Schema of type object. It may not take workspace_id, which the MCP server adds." example:"{\"type\":\"object\",\"properties\":{\"deal_id\":{\"type\":\"string\"}},\"required\":[\"deal_id\"]}"`
	Scopes      []string       `json:"scopes" nullable:"false" maxItems:"50" doc:"The scopes a person's token needs to call it: each among the app's installation_scopes." example:"[\"deals:read\"]"`
}

// Requirement is an app another builds on, and the versions of it that do: the manifest's requires, as the API says
// it. Any app may require Harbinger's own apps, by slug; installing it installs those the workspace doesn't have.
type Requirement struct {
	App     string `json:"app" minLength:"1" maxLength:"40" doc:"The app it builds on: one of Harbinger's own, by slug." example:"contacts"`
	Version string `json:"version" minLength:"1" maxLength:"20" doc:"The versions of it that do, as >=N: N and every version after." example:">=1"`
}

type createAppBody struct {
	Slug               string                 `json:"slug" minLength:"3" maxLength:"40" doc:"Its handle: 3 to 40 lowercase letters, digits and single hyphens, unique, and never changed." example:"field-scheduler"`
	Name               string                 `json:"name" minLength:"1" maxLength:"100" doc:"What people see it called, 1 to 100 characters: something they'll recognize and trust." example:"Field Scheduler"`
	Description        string                 `json:"description,omitempty" maxLength:"500" doc:"What it does, up to 500 characters, shown to everyone who'd use it." example:"Plans visits from your open work."`
	HomepageURL        string                 `json:"homepage_url,omitempty" maxLength:"2048" doc:"Its homepage: an https URL." example:"https://scheduler.example.com"`
	RedirectURIs       []string               `json:"redirect_uris,omitempty" maxItems:"10" doc:"Where its OAuth client may be sent back to, up to 10, each matched exactly: https, or http on 127.0.0.1, [::1] or localhost (any port), with no wildcard or fragment." example:"[\"https://scheduler.example.com/oauth/callback\"]"`
	OAuthScopes        []ScopeReason          `json:"oauth_scopes,omitempty" maxItems:"50" doc:"What it may ask a person for, each with why: needed with redirect_uris."`
	InstallationScopes []ScopeReason          `json:"installation_scopes,omitempty" maxItems:"50" doc:"What it asks of a workspace it's installed on, each with why: workspace scopes alone."`
	WebhookURL         string                 `json:"webhook_url,omitempty" maxLength:"2048" doc:"Where its installations' events go: an https URL on a public host. Needs installation_scopes." example:"https://scheduler.example.com/harbinger/webhooks"`
	Requires           []Requirement          `json:"requires,omitempty" maxItems:"20" doc:"The apps it builds on, each once: Harbinger's own, by slug, with the versions that do. Installing it installs those a workspace doesn't have, and none can be removed while it's installed."`
	Tools              []ToolDefinition       `json:"tools,omitempty" maxItems:"50" doc:"The tools it adds to the MCP server where it's installed: needs installation_scopes. A workspace accepts each whole, so a later version that adds or changes one asks the workspace again."`
	Permissions        []PermissionDefinition `json:"permissions,omitempty" maxItems:"50" doc:"Its own permissions, which a workspace it's installed on may grant its members through roles and teams, and its installation holds: needs installation_scopes."`
	Visibility         string                 `json:"visibility,omitempty" enum:"private,public" default:"private" doc:"Where it may be installed: private (the default), only on the workspace that owns it; public, on any workspace." example:"private"`
}

func (b createAppBody) fields() appFields {
	return appFields{Name: b.Name, Description: b.Description, HomepageURL: b.HomepageURL,
		RedirectURIs: b.RedirectURIs, OAuthScopes: b.OAuthScopes, InstallationScopes: b.InstallationScopes,
		WebhookURL: b.WebhookURL, Requires: b.Requires, Tools: b.Tools, Permissions: b.Permissions}
}

type createWorkspaceAppInput struct {
	WorkspaceID typeid.WorkspaceID `path:"workspaceId" doc:"The workspace's ID."`
	Body        createAppBody
}

type appOutput struct {
	Location string `header:"Location" doc:"The app's path." example:"/apps/app_01kc54x3swfmn9p7jcbnq7z2mw"`
	Body     App
}

type appInput struct {
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
}

type listWorkspaceAppsInput struct {
	WorkspaceID typeid.WorkspaceID `path:"workspaceId" doc:"The workspace's ID."`
	httpapi.Page
}

type appsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []App  `nullable:"false"`
}

type updateAppInput struct {
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
	Body  struct {
		Name               httpapi.Patch[string]                 `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"What people see it called, 1 to 100 characters." example:"Field Scheduler"`
		Description        httpapi.Patch[string]                 `json:"description" required:"false" maxLength:"500" doc:"What it does, up to 500 characters; null or empty for none." example:"Plans visits from your open work."`
		HomepageURL        httpapi.Patch[string]                 `json:"homepage_url" required:"false" maxLength:"2048" doc:"Its homepage, an https URL; null or empty for none." example:"https://scheduler.example.com"`
		RedirectURIs       httpapi.Patch[[]string]               `json:"redirect_uris" required:"false" maxItems:"10" doc:"Its redirect URIs, up to 10, replacing those it has; null or [] for none." example:"[\"https://scheduler.example.com/oauth/callback\"]"`
		OAuthScopes        httpapi.Patch[[]ScopeReason]          `json:"oauth_scopes" required:"false" maxItems:"50" doc:"What it may ask a person for, replacing what it asks; null or [] for nothing."`
		InstallationScopes httpapi.Patch[[]ScopeReason]          `json:"installation_scopes" required:"false" maxItems:"50" doc:"What it asks of a workspace, replacing what it asks; null or [] for nothing."`
		WebhookURL         httpapi.Patch[string]                 `json:"webhook_url" required:"false" maxLength:"2048" doc:"Where its installations' events go; null or empty for nowhere." example:"https://scheduler.example.com/harbinger/webhooks"`
		Requires           httpapi.Patch[[]Requirement]          `json:"requires" required:"false" maxItems:"20" doc:"The apps it builds on, replacing those it requires; null or [] for none."`
		Tools              httpapi.Patch[[]ToolDefinition]       `json:"tools" required:"false" maxItems:"50" doc:"The tools it adds to the MCP server, replacing those it has; null or [] for none."`
		Permissions        httpapi.Patch[[]PermissionDefinition] `json:"permissions" required:"false" maxItems:"50" doc:"Its own permissions, replacing those it declares; null or [] for none."`
		Visibility         httpapi.Patch[string]                 `json:"visibility" required:"false" enum:"private,public" doc:"Where it may be installed, at once: private or public." example:"public"`
	} `contentType:"application/merge-patch+json"`
}

type appBodyOutput struct {
	Body App
}

type listVersionsInput struct {
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
	httpapi.Page
}

type versionsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []AppVersion `nullable:"false"`
}

type publishInput struct {
	AppID     typeid.AppID        `path:"appId" doc:"The app's ID."`
	VersionID typeid.AppVersionID `path:"versionId" doc:"The draft's ID."`
	Body      struct {
		State string `json:"state" enum:"published" doc:"published: the one change a version takes." example:"published"`
	} `contentType:"application/merge-patch+json"`
}

type versionOutput struct {
	Body AppVersion
}

// registered is a registered app's row, however it was read.
type registered struct {
	ID, ClientRowID              uuid.UUID
	Slug, Name, OwnerKind        string
	Visibility, Status, ClientID string
	OwnerID, CurrentVersionID    *uuid.UUID
	Verified                     bool
	CreatedAt, UpdatedAt         time.Time
}

// workspace is the workspace that owns the app.
func (r registered) workspace() uuid.UUID { return deref(r.OwnerID) }

func fromRegistered(r store.RegisteredAppRow) registered {
	return registered{ID: r.ID, ClientRowID: r.ClientRowID, Slug: r.Slug, Name: r.Name, OwnerKind: r.OwnerKind,
		Visibility: r.Visibility, Status: r.Status, ClientID: r.ClientID, OwnerID: r.OwnerID,
		CurrentVersionID: r.CurrentVersionID, Verified: r.Verified, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func fromOwnerApps(r store.OwnerAppsRow) registered { return fromRegistered(store.RegisteredAppRow(r)) }

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil()
	}
	return *id
}

// log records e in the security log of the workspace that owns the app, in tx.
func (r registered) log(ctx context.Context, tx pgx.Tx, e securitylog.Event) error {
	return securitylog.ForWorkspace(ctx, tx, r.workspace(), e)
}

// errNotAdmin is a member asking for what only owners and admins may do: 403, since they know the workspace exists.
func errNotAdmin(what string) error {
	return huma.Error403Forbidden("Only the workspace's owners and admins may " + what + ".")
}

// workspaceAdmin returns the workspace the request acts in, when its caller holds permission there.
func workspaceAdmin(ctx context.Context, permission, what string) (uuid.UUID, error) {
	_, ok := auth.MembershipFrom(ctx)
	t, inTenant := tenancy.FromContext(ctx)
	if !ok || !inTenant {
		return uuid.Nil(), errNoWorkspace
	}
	if !access.Can(ctx, permission) {
		return uuid.Nil(), errNotAdmin(what)
	}
	return t, nil
}

var errNoWorkspace = huma.Error404NotFound("There's no such workspace.")

// manage returns the app with this ID, if the caller holds permission in the workspace that owns it. Anyone else, an
// ID that isn't one, or an app deleted, is errNoApp.
func (s *Service) manage(ctx context.Context, appID typeid.AppID, permission string) (registered, error) {
	p, _ := auth.PrincipalFrom(ctx)
	id := appID.UUID()
	row, err := store.New(s.pool).RegisteredApp(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return registered{}, errNoApp
	} else if err != nil {
		return registered{}, err
	}
	app := fromRegistered(row)
	if ok, err := s.administers(ctx, p, app.workspace(), permission); err != nil || !ok {
		if err == nil {
			err = errNoApp
		}
		return registered{}, err
	}
	return app, nil
}

// administers reports whether p holds permission in the workspace, which their credential reaches.
func (s *Service) administers(ctx context.Context, p auth.Principal, workspace uuid.UUID, permission string) (bool,
	error) {
	if m, ok := auth.MembershipFrom(ctx); ok && m.Workspace == workspace {
		return access.Can(ctx, permission), nil
	}
	if s.members == nil {
		return false, errNoPeople
	}
	if !p.InWorkspace(workspace) {
		return false, nil
	}
	m, err := s.members.Membership(ctx, p.User, workspace)
	if errors.Is(err, auth.ErrNoWorkspace) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	// The request names no workspace (its path is the app's), so the edge compiled no access for this one: compile
	// the membership's here, as the edge would for a request in it.
	return access.Compile(m).Holds(permission), nil
}

func (s *Service) createWorkspaceApp(ctx context.Context, in *createWorkspaceAppInput) (*appOutput, error) {
	ws, err := workspaceAdmin(ctx, appsclient.CreateApps, "register its apps")
	if err != nil {
		return nil, err
	}
	p, _ := auth.PrincipalFrom(ctx)
	b := in.Body
	f := b.fields()
	m, problems := draftManifest(b.Slug, "1", f)
	problems = append(problems, checkSlug(b.Slug)...)
	if len(problems) > 0 {
		return nil, invalidFields(problems)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	visibility := b.Visibility
	if visibility == "" {
		visibility = "private"
	}
	var id uuid.UUID
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		id, err = q.CreateRegisteredApp(ctx, store.CreateRegisteredAppParams{Slug: b.Slug, Name: m.Name,
			OwnerKind: ownerWorkspace, OwnerID: &ws, Visibility: visibility, CreatedBy: &p.User})
		if isUnique(err) {
			return invalid("body.slug", "is taken: choose another")
		} else if err != nil {
			return err
		}
		client := uuid.NewV7()
		if err := q.CreateRegisteredClient(ctx, store.CreateRegisteredClientParams{ID: client, AppID: id,
			ClientID: typeid.ClientID(client).String()}); err != nil {
			return err
		}
		if _, err := q.CreateDraft(ctx, store.CreateDraftParams{AppID: id, Version: "1", Manifest: raw}); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: securitylog.AppRegistered, User: p.User,
			Subjects: map[string]uuid.UUID{"app_id": id}})
	})
	if err != nil {
		return nil, err
	}
	app, err := s.view(ctx, id)
	if err != nil {
		return nil, err
	}
	return &appOutput{Location: "/apps/" + app.ID.String(), Body: app}, nil
}

func (s *Service) listWorkspaceApps(ctx context.Context, in *listWorkspaceAppsInput) (*appsOutput, error) {
	ws, err := workspaceAdmin(ctx, appsclient.ReadApps, "see its apps")
	if err != nil {
		return nil, err
	}
	page := in.Page
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := page.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	q := store.New(s.pool)
	rows, err := q.OwnerApps(ctx, store.OwnerAppsParams{OwnerKind: ownerWorkspace, OwnerID: &ws, After: after,
		Lim: page.Fetch()})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, page, rows, func(r store.OwnerAppsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	apps := make([]registered, 0, len(rows))
	for _, r := range rows {
		apps = append(apps, fromOwnerApps(r))
	}
	out, err := s.views(ctx, apps)
	if err != nil {
		return nil, err
	}
	return &appsOutput{Link: link, Body: out}, nil
}

func (s *Service) getApp(ctx context.Context, in *appInput) (*appBodyOutput, error) {
	app, err := s.manage(ctx, in.AppID, appsclient.ReadApps)
	if err != nil {
		return nil, err
	}
	out, err := s.views(ctx, []registered{app})
	if err != nil {
		return nil, err
	}
	return &appBodyOutput{Body: out[0]}, nil
}

// view is the app with this ID as its owner sees it.
func (s *Service) view(ctx context.Context, id uuid.UUID) (App, error) {
	row, err := store.New(s.pool).RegisteredApp(ctx, id)
	if err != nil {
		return App{}, err
	}
	out, err := s.views(ctx, []registered{fromRegistered(row)})
	if err != nil {
		return App{}, err
	}
	return out[0], nil
}

// views are apps as their owners see them, each as its draft has it, or its current version.
func (s *Service) views(ctx context.Context, apps []registered) ([]App, error) {
	ids := make([]uuid.UUID, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	versions, err := store.New(s.pool).WorkingVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]App, 0, len(apps))
	for _, a := range apps {
		v := App{ID: typeid.AppID(a.ID), Slug: a.Slug, Name: a.Name, WorkspaceID: typeid.WorkspaceID(a.workspace()), Visibility: a.Visibility, Status: a.Status, Verified: a.Verified,
			ClientID: a.ClientID, RedirectURIs: []string{}, OAuthScopes: []ScopeReason{},
			InstallationScopes: []ScopeReason{}, Requires: []Requirement{}, Tools: []ToolDefinition{},
			Permissions: []PermissionDefinition{}, CreatedAt: a.CreatedAt.UTC(),
			UpdatedAt: a.UpdatedAt.UTC()}
		var working *store.AppsAppVersion
		for i, ver := range versions {
			if ver.AppID != a.ID {
				continue
			}
			ref := &AppVersionRef{ID: typeid.AppVersionID(ver.ID), Version: ver.Version}
			if ver.State == "draft" {
				v.Draft, working = ref, &versions[i]
			} else if a.CurrentVersionID != nil && ver.ID == *a.CurrentVersionID {
				v.CurrentVersion = ref
				if working == nil {
					working = &versions[i]
				}
			}
		}
		if working != nil {
			f, err := fieldsOf(working.Manifest)
			if err != nil {
				return nil, err
			}
			v.Name, v.Description, v.HomepageURL, v.WebhookURL = f.Name, f.Description, f.HomepageURL, f.WebhookURL
			v.RedirectURIs, v.OAuthScopes, v.InstallationScopes = f.RedirectURIs, f.OAuthScopes, f.InstallationScopes
			v.Requires, v.Tools, v.Permissions = f.Requires, f.Tools, f.Permissions
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) updateApp(ctx context.Context, in *updateAppInput) (*appBodyOutput, error) {
	app, err := s.manage(ctx, in.AppID, appsclient.CreateApps)
	if err != nil {
		return nil, err
	}
	b := in.Body
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		locked, err := q.LockRegisteredApp(ctx, app.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoApp
		} else if err != nil {
			return err
		}
		if b.Visibility.Set() && b.Visibility.Value != app.Visibility {
			if err := q.SetVisibility(ctx, store.SetVisibilityParams{ID: app.ID,
				Visibility: b.Visibility.Value}); err != nil {
				return err
			}
		}
		draft, err := q.LockDraft(ctx, app.ID)
		hasDraft := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		base := draft
		if !hasDraft && locked.CurrentVersionID != nil {
			base, err = q.AppVersion(ctx, store.AppVersionParams{ID: *locked.CurrentVersionID, AppID: app.ID})
			if err != nil {
				return err
			}
		}
		f, err := fieldsOf(base.Manifest)
		if err != nil {
			return err
		}
		changed := false
		text := func(p httpapi.Patch[string], to *string) {
			if p.Sent {
				changed = changed || p.Value != *to
				*to = p.Value
			}
		}
		text(b.Name, &f.Name)
		text(b.Description, &f.Description)
		text(b.HomepageURL, &f.HomepageURL)
		text(b.WebhookURL, &f.WebhookURL)
		if b.RedirectURIs.Sent {
			changed = changed || !slices.Equal(b.RedirectURIs.Value, f.RedirectURIs)
			f.RedirectURIs = b.RedirectURIs.Value
		}
		if b.OAuthScopes.Sent {
			changed = changed || !slices.Equal(b.OAuthScopes.Value, f.OAuthScopes)
			f.OAuthScopes = b.OAuthScopes.Value
		}
		if b.InstallationScopes.Sent {
			changed = changed || !slices.Equal(b.InstallationScopes.Value, f.InstallationScopes)
			f.InstallationScopes = b.InstallationScopes.Value
		}
		if b.Requires.Sent {
			changed = changed || !slices.Equal(b.Requires.Value, f.Requires)
			f.Requires = b.Requires.Value
		}
		if b.Tools.Sent {
			changed = changed || !sameDefinitions(b.Tools.Value, f.Tools)
			f.Tools = b.Tools.Value
		}
		if b.Permissions.Sent {
			changed = changed || !slices.Equal(b.Permissions.Value, f.Permissions)
			f.Permissions = b.Permissions.Value
		}
		if !changed {
			return nil
		}
		version := base.Version
		if !hasDraft {
			next, err := q.NextVersion(ctx, app.ID)
			if err != nil {
				return err
			}
			version = strconv.FormatInt(next, 10)
		}
		m, problems := draftManifest(app.Slug, version, f)
		if len(problems) > 0 {
			return invalidFields(problems)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if hasDraft {
			_, err = q.UpdateDraft(ctx, store.UpdateDraftParams{ID: draft.ID, Manifest: raw})
		} else {
			_, err = q.CreateDraft(ctx, store.CreateDraftParams{AppID: app.ID, Version: version, Manifest: raw})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := s.view(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	return &appBodyOutput{Body: out}, nil
}

func (s *Service) deleteApp(ctx context.Context, in *appInput) (*struct{}, error) {
	p, _ := auth.PrincipalFrom(ctx)
	app, err := s.manage(ctx, in.AppID, appsclient.CreateApps)
	if errors.Is(err, errNoApp) {
		return nil, nil // as if it never were: idempotent, and telling nobody whose it is
	} else if err != nil {
		return nil, err
	}
	return nil, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockRegisteredApp(ctx, app.ID); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if err := q.DeleteApp(ctx, app.ID); err != nil {
			return err
		}
		if err := q.RevokeClientSecrets(ctx, app.ClientRowID); err != nil {
			return err
		}
		return app.log(ctx, tx, securitylog.Event{Action: securitylog.AppDeleted, User: p.User,
			Subjects: map[string]uuid.UUID{"app_id": app.ID}})
	})
}

func (s *Service) listVersions(ctx context.Context, in *listVersionsInput) (*versionsOutput, error) {
	app, err := s.manage(ctx, in.AppID, appsclient.ReadApps)
	if err != nil {
		return nil, err
	}
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := in.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	rows, err := store.New(s.pool).AppVersions(ctx, store.AppVersionsParams{AppID: app.ID, After: after,
		Lim: in.Fetch()})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(v store.AppsAppVersion) any { return v.ID })
	if err != nil {
		return nil, err
	}
	out := make([]AppVersion, 0, len(rows))
	for _, v := range rows {
		av, err := toVersion(v)
		if err != nil {
			return nil, err
		}
		out = append(out, av)
	}
	return &versionsOutput{Link: link, Body: out}, nil
}

func toVersion(v store.AppsAppVersion) (AppVersion, error) {
	f, err := fieldsOf(v.Manifest)
	if err != nil {
		return AppVersion{}, err
	}
	var published *time.Time
	if v.PublishedAt != nil {
		t := v.PublishedAt.UTC()
		published = &t
	}
	return AppVersion{ID: typeid.AppVersionID(v.ID), Version: v.Version, State: v.State, Name: f.Name,
		RedirectURIs: f.RedirectURIs, OAuthScopes: f.OAuthScopes, InstallationScopes: f.InstallationScopes,
		WebhookURL: f.WebhookURL, Requires: f.Requires, Tools: f.Tools, Permissions: f.Permissions,
		CreatedAt:   v.CreatedAt.UTC(),
		PublishedAt: published}, nil
}

func (s *Service) publishVersion(ctx context.Context, in *publishInput) (*versionOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	app, err := s.manage(ctx, in.AppID, appsclient.CreateApps)
	if err != nil {
		return nil, err
	}
	versionID := in.VersionID.UUID()
	var (
		out    AppVersion
		asked  []uuid.UUID
		name   string
		scopes []string
	)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockRegisteredApp(ctx, app.ID); errors.Is(err, pgx.ErrNoRows) {
			return errNoApp
		} else if err != nil {
			return err
		}
		v, err := q.AppVersion(ctx, store.AppVersionParams{ID: versionID, AppID: app.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVersion
		} else if err != nil {
			return err
		}
		if v.State != "draft" {
			return huma.Error409Conflict("This version is published already: it never changes. Change the app " +
				"for a new draft.")
		}
		v, err = q.PublishDraft(ctx, store.PublishDraftParams{ID: v.ID, AppID: app.ID})
		if err != nil {
			return err
		}
		m, err := manifest.Parse(v.Manifest)
		if err != nil {
			return err
		}
		if err := q.MakeCurrent(ctx, store.MakeCurrentParams{ID: app.ID, VersionID: &v.ID,
			Name: m.Name}); err != nil {
			return err
		}
		if err := q.DeleteRedirectURIs(ctx, app.ClientRowID); err != nil {
			return err
		}
		if m.OAuth != nil {
			for _, u := range m.OAuth.RedirectURIs {
				if err := q.AddRedirectURI(ctx, store.AddRedirectURIParams{ClientID: app.ClientRowID,
					Uri: u}); err != nil {
					return err
				}
			}
		}
		if out, err = toVersion(v); err != nil {
			return err
		}
		if err := app.log(ctx, tx, securitylog.Event{Action: securitylog.AppVersionPublished, User: p.User,
			Subjects: map[string]uuid.UUID{"app_id": app.ID, "app_version_id": v.ID}}); err != nil {
			return err
		}
		asked, err = s.reachInstallations(ctx, tx, app.ID, v.ID, m, false) // last: it sets the tenant, one at a time
		name = m.Name
		scopes, _ = asks(m)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, ws := range asked { // the app asks, not whoever published it
		s.tellManagers(ctx, ws, uuid.Nil(), managerNote{Kind: noteUpgrade, App: name, Scopes: scopes})
	}
	return &versionOutput{Body: out}, nil
}

var errNoVersion = huma.Error404NotFound("There's no such version of this app.")

// draftManifest is the manifest an app's fields make, at version, and what's wrong with them, by the request's
// fields: the manifest's own rules (internal/manifest), against the registries every app's is (registries), and the
// registry's for an app registered by its team.
func draftManifest(slug, version string, f appFields) (manifest.Manifest, []*huma.ErrorDetail) {
	m := manifest.Manifest{ManifestVersion: manifest.Version, Slug: slug, Version: version,
		Name: strings.TrimSpace(f.Name), Description: strings.TrimSpace(f.Description), HomepageURL: f.HomepageURL}
	var problems []*huma.ErrorDetail
	add := func(location, msg string) {
		problems = append(problems, &huma.ErrorDetail{Location: location, Message: msg})
	}
	if len(f.RedirectURIs) > 0 || len(f.OAuthScopes) > 0 {
		m.OAuth = &manifest.OAuth{RedirectURIs: f.RedirectURIs, TokenEndpointAuthMethod: "client_secret_basic"}
		for _, sc := range f.OAuthScopes {
			m.OAuth.Scopes = append(m.OAuth.Scopes, manifest.ScopeRequest{Name: sc.Name,
				Reason: strings.TrimSpace(sc.Reason)})
		}
		if len(f.OAuthScopes) == 0 {
			add("body.oauth_scopes", "must list at least one with redirect_uris: what the app may ask a person for")
		}
	}
	if len(f.InstallationScopes) > 0 || f.WebhookURL != "" {
		m.Installation = &manifest.Installation{Scopes: []manifest.ScopeRequest{}, WebhookURL: f.WebhookURL}
		for _, sc := range f.InstallationScopes {
			m.Installation.Scopes = append(m.Installation.Scopes, manifest.ScopeRequest{Name: sc.Name,
				Reason: strings.TrimSpace(sc.Reason)})
		}
		if len(f.InstallationScopes) == 0 {
			add("body.installation_scopes", "must list at least one with webhook_url: events come from an installation")
		}
	}
	for _, r := range f.Requires {
		m.Requires = append(m.Requires, manifest.Requirement(r))
	}
	if len(f.Requires) > 0 && m.Installation == nil {
		add("body.requires", "needs installation_scopes: what an app requires is installed with it")
	}
	for i, t := range f.Tools {
		schema, err := json.Marshal(t.InputSchema)
		if err != nil || t.InputSchema == nil {
			schema = []byte("null")
		}
		m.Tools = append(m.Tools, manifest.Tool{Name: t.Name, Description: strings.TrimSpace(t.Description), URL: t.URL,
			InputSchema: schema, Scopes: append([]string{}, t.Scopes...)})
		if t.URL != "" && !publicHost(t.URL) {
			add(fmt.Sprintf("body.tools[%d].url", i), "must be on a public host, not an address or localhost")
		}
	}
	if len(f.Tools) > 0 && m.Installation == nil {
		add("body.tools", "needs installation_scopes: a tool acts within an installation")
	}
	for _, p := range f.Permissions {
		m.Permissions = append(m.Permissions, manifest.Permission{Name: p.Name,
			Description: strings.TrimSpace(p.Description), Scope: p.Scope, Admins: p.Admins, Members: p.Members})
	}
	if len(f.RedirectURIs) > MaxRedirectURIs {
		add("body.redirect_uris", fmt.Sprintf("may list at most %d", MaxRedirectURIs))
	}
	if m.OAuth == nil && m.Installation == nil {
		add("body", "asks for nothing: give redirect_uris with oauth_scopes, installation_scopes, or both")
	}
	if impersonates(m.Name) {
		add("body.name", "mustn't say Harbinger: only our own apps do")
	}
	if f.WebhookURL != "" && !publicHost(f.WebhookURL) {
		add("body.webhook_url", "must be on a public host, not an address or localhost")
	}
	if err := m.Validate(registries()); err != nil {
		if me, ok := errors.AsType[*manifest.Error](err); !ok {
			add("body", err.Error())
		} else {
			for field, msgs := range me.Fields {
				if field == "oauth" || field == "slug" || field == "version" || field == "manifest_version" {
					continue // said above, or checked on its own (checkSlug), or ours to set
				}
				for _, msg := range msgs {
					add(bodyField(field), msg)
				}
			}
		}
	}
	slices.SortStableFunc(problems, func(a, b *huma.ErrorDetail) int { return strings.Compare(a.Location, b.Location) })
	return m, problems
}

// bodyField is a manifest's field (oauth.scopes.0.name) as the request named it (body.oauth_scopes[0].name).
func bodyField(field string) string {
	for from, to := range map[string]string{"oauth.redirect_uris": "redirect_uris", "oauth.scopes": "oauth_scopes",
		"installation.scopes": "installation_scopes", "installation.webhook_url": "webhook_url",
		"oauth.token_endpoint_auth_method": "redirect_uris"} {
		if rest, ok := strings.CutPrefix(field, from); ok {
			field = to + rest
			break
		}
	}
	return "body." + indexes.ReplaceAllString(field, "[$1]")
}

var indexes = regexp.MustCompile(`\.(\d+)`)

// fieldsOf reads back what an owner edits from a manifest.
func fieldsOf(raw []byte) (appFields, error) {
	m, err := manifest.Parse(raw)
	if err != nil {
		return appFields{}, err
	}
	f := appFields{Name: m.Name, Description: m.Description, HomepageURL: m.HomepageURL, RedirectURIs: []string{},
		OAuthScopes: []ScopeReason{}, InstallationScopes: []ScopeReason{}, Requires: []Requirement{},
		Tools: []ToolDefinition{}, Permissions: []PermissionDefinition{}}
	for _, p := range m.Permissions {
		f.Permissions = append(f.Permissions, PermissionDefinition(p))
	}
	for _, r := range m.Requires {
		f.Requires = append(f.Requires, Requirement(r))
	}
	for _, t := range m.Tools {
		var schema map[string]any
		if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
			return appFields{}, err
		}
		f.Tools = append(f.Tools, ToolDefinition{Name: t.Name, Description: t.Description, URL: t.URL,
			InputSchema: schema, Scopes: append([]string{}, t.Scopes...)})
	}
	if m.OAuth != nil {
		f.RedirectURIs = append(f.RedirectURIs, m.OAuth.RedirectURIs...)
		for _, sc := range m.OAuth.Scopes {
			f.OAuthScopes = append(f.OAuthScopes, ScopeReason(sc))
		}
	}
	if m.Installation != nil {
		f.WebhookURL = m.Installation.WebhookURL
		for _, sc := range m.Installation.Scopes {
			f.InstallationScopes = append(f.InstallationScopes, ScopeReason(sc))
		}
	}
	return f, nil
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

// checkSlug checks a new app's slug: the shape the registry takes, and not ours.
func checkSlug(slug string) []*huma.ErrorDetail {
	switch {
	case !slugPattern.MatchString(slug) || strings.Contains(slug, "--"):
		return []*huma.ErrorDetail{{Location: "body.slug",
			Message: "must be 3 to 40 lowercase letters, digits and single hyphens"}}
	case impersonates(slug):
		return []*huma.ErrorDetail{{Location: "body.slug", Message: "mustn't say Harbinger: only our own apps do"}}
	case held(slug):
		return []*huma.ErrorDetail{{Location: "body.slug", Message: "is held for one of Harbinger's own apps"}}
	}
	return nil
}

// held reports whether slug is held for the first-party registry: an app's or a bundle's, the core's in the catalog
// included, so no registered app takes one before Harbinger's ships.
func held(slug string) bool {
	if _, ok := firstPartyApp(slug); ok {
		return true
	}
	return slices.ContainsFunc(Official.Apps, func(a CatalogApp) bool { return a.Slug == slug })
}

// impersonates reports whether a name or slug would pass for one of ours: consent and install screens name an app,
// and someone else's mustn't look like the platform's own.
func impersonates(s string) bool { return strings.Contains(strings.ToLower(s), "harbinger") }

// publicHost reports whether an https URL names a host by name, never an address or localhost: delivery goes
// through the guarded fetcher, which refuses private addresses anyway, but an address is refused here, where its
// owner can fix it.
func publicHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return net.ParseIP(host) == nil && host != "localhost" && !strings.HasSuffix(host, ".localhost") &&
		strings.Contains(host, ".")
}

// scopeDescription is a scope's description from the catalog, or empty.
func scopeDescription(name string) string {
	s, _ := scope.Lookup(name)
	return s.Description
}

func invalidFields(problems []*huma.ErrorDetail) error {
	errs := make([]error, 0, len(problems))
	for _, p := range problems {
		errs = append(errs, p)
	}
	return httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.", errs...)
}

// sameDefinitions reports whether a and b are the same tools, in the same order.
func sameDefinitions(a, b []ToolDefinition) bool {
	x, errA := json.Marshal(a, json.Deterministic(true))
	y, errB := json.Marshal(b, json.Deterministic(true))
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
