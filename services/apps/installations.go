package apps

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Installations (docs/engineering/apps.md#installable-apps): an owner or admin installs an app on their workspace,
// after a screen listing what its current version asks for, each with its reason. The installation keeps the version
// accepted. A newer version that asks for more waits for an owner or admin to accept it; one asking no more applies
// at once. A member may ask for an app to be installed.

func (s *Service) registerInstallations(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Installations",
		Description: "Apps installed on a workspace, acting as themselves within what an owner or admin accepted, " +
			"and the requests waiting for one."})
	tags := []string{"Installations"}
	huma.Register(api, huma.Operation{
		OperationID: "list-installable-apps", Method: http.MethodGet, Path: "/installable-apps", Tags: tags,
		Security: auth.User(scope.InstallationsRead),
		Summary:  "List installable apps",
		Description: "Apps a workspace may install, with what each asks of it. With `slug`, the one app with that " +
			"slug, if you may see it: any public app, and a private one of a workspace you belong to; " +
			"none otherwise. Without, every public app, the newest first. A page at a time, as every list.",
	}, s.listInstallableApps)
	huma.Register(api, huma.Operation{
		OperationID: "list-installations", Method: http.MethodGet, Path: "/workspaces/{workspaceId}/installations",
		Tags: tags, Security: auth.User(scope.InstallationsRead),
		Summary: "List a workspace's installed apps",
		Description: "The apps installed on the workspace, the newest first, each with the version accepted and " +
			"what it may do. Every member may see them. A page at a time, as every list.",
	}, s.listInstallations)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-installation", Method: http.MethodPost, Path: "/workspaces/{workspaceId}/installations",
		Tags: tags, Security: auth.User(scope.InstallationsWrite), DefaultStatus: http.StatusCreated,
		Summary: "Install an app",
		Description: "Installs an app on the workspace, accepting `app_version_id`: the version reviewed, which " +
			"must be its current one (409 when it has moved on: review it again). For the workspace's owners and " +
			"admins: a member is 403, and asks instead (`POST " +
			"/workspaces/{workspaceId}/installation-requests`). An app installed already is 409; one that asks " +
			"nothing of a workspace, 422; one the workspace may not install, or that isn't there, 404.",
	}), s.createInstallation)
	huma.Register(api, huma.Operation{
		OperationID: "get-installation", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/installations/{installationId}", Tags: tags, Security: auth.User(scope.InstallationsRead),
		Summary:     "Get an installed app",
		Description: "One of the workspace's installations. Another workspace's is 404.",
	}, s.getInstallation)
	huma.Register(api, huma.Operation{
		OperationID: "update-installation", Method: http.MethodPatch,
		Path: "/workspaces/{workspaceId}/installations/{installationId}", Tags: tags, Security: auth.User(scope.InstallationsWrite),
		Summary: "Suspend or resume an installed app",
		Description: "Suspends an installation (`status: suspended`), which stops the app acting in the " +
			"workspace while keeping what it was granted, or resumes it (`active`). For owners and admins.",
	}, s.updateInstallation)
	huma.Register(api, huma.Operation{
		OperationID: "delete-installation", Method: http.MethodDelete,
		Path: "/workspaces/{workspaceId}/installations/{installationId}", Tags: tags, Security: auth.User(scope.InstallationsWrite),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Uninstall an app",
		Description: "Uninstalls the app from the workspace: it can no longer act there. For owners and admins. " +
			"Idempotent: one uninstalled already, or never there, is 204 too.",
	}, s.deleteInstallation)
	huma.Register(api, huma.Operation{
		OperationID: "list-installation-requests", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/installation-requests", Tags: tags, Security: auth.User(scope.InstallationsRead),
		Summary: "List requests waiting for an owner or admin",
		Description: "The workspace's pending requests, the newest first: members asking for an app, and newer " +
			"versions of installed apps asking for more than was accepted. Every member may see them. A page at " +
			"a time, as every list.",
	}, s.listInstallationRequests)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-installation-request", Method: http.MethodPost,
		Path: "/workspaces/{workspaceId}/installation-requests", Tags: tags, Security: auth.User(scope.InstallationsWrite),
		DefaultStatus: http.StatusCreated,
		Summary:       "Ask for an app to be installed",
		Description: "Asks the workspace's owners and admins to install an app, at its current version. Asking " +
			"again for an app already asked for answers with the request pending. An app installed already is " +
			"409; one the workspace may not install, or that isn't there, 404.",
	}), s.createInstallationRequest)
	huma.Register(api, huma.Operation{
		OperationID: "update-installation-request", Method: http.MethodPatch,
		Path: "/workspaces/{workspaceId}/installation-requests/{installationRequestId}", Tags: tags,
		Security: auth.User(scope.InstallationsWrite),
		Summary:  "Answer a request",
		Description: "Approves a pending request (`status: approved`), installing the app or upgrading its " +
			"installation to the version asked for, or declines it (`declined`). For owners and admins. One " +
			"answered already, or another workspace's, is 404.",
	}, s.decideInstallationRequest)
}

// InstallScope is a scope an app asks of a workspace: why, and what it allows.
type InstallScope struct {
	Name        string `json:"name" doc:"The scope." example:"members:read"`
	Reason      string `json:"reason" doc:"Why the app asks for it, in its words." example:"Lists the workspace's members to assign visits to."`
	Description string `json:"description" doc:"What it allows, from the catalog (GET /scopes)." example:"List a workspace's members, with their names, addresses and roles."`
}

// InstallableApp is an app as someone deciding whether to install it sees it.
type InstallableApp struct {
	ID            typeid.AppID       `json:"id" doc:"The app's ID."`
	Slug          string             `json:"slug" doc:"Its handle." example:"field-scheduler"`
	Name          string             `json:"name" doc:"Its name: its owner's claim." example:"Field Scheduler"`
	Description   string             `json:"description" doc:"What it does, as its owner says." example:"Plans visits from your open work."`
	HomepageURL   string             `json:"homepage_url" doc:"Its homepage, or empty." example:"https://scheduler.example.com"`
	WorkspaceID   typeid.WorkspaceID `json:"workspace_id" doc:"The workspace that owns it."`
	WorkspaceName string             `json:"workspace_name" doc:"That workspace's name, as the install screen shows who's behind the app." example:"Acme Supply"`
	Visibility    string             `json:"visibility" enum:"private,public" doc:"private: only on the workspace that owns it; public: on any workspace." example:"public"`
	Verified      bool               `json:"verified" doc:"Whether we've verified who's behind it." example:"false"`
	Version       AppVersionRef      `json:"version" doc:"Its current version: what installing it accepts."`
	Scopes        []InstallScope     `json:"scopes" nullable:"false" doc:"What it asks of a workspace; empty when it asks nothing, and can't be installed."`
	Events        []string           `json:"events" nullable:"false" doc:"The events it would receive." example:"[]"`
	WebhookURL    string             `json:"webhook_url" doc:"Where its events would go, or empty." example:"https://scheduler.example.com/harbinger/webhooks"`
}

// InstalledApp is the app an installation is of.
type InstalledApp struct {
	ID       typeid.AppID `json:"id" doc:"The app's ID."`
	Slug     string       `json:"slug" doc:"Its handle." example:"field-scheduler"`
	Name     string       `json:"name" doc:"Its name." example:"Field Scheduler"`
	Verified bool         `json:"verified" doc:"Whether we've verified who's behind it." example:"false"`
	Status   string       `json:"status" enum:"active,suspended,deleted" doc:"active; suspended by the operator; or deleted by its owner: then it can't act anywhere, and only uninstalling it is left." example:"active"`
}

// Installation is an app installed on a workspace.
type Installation struct {
	ID          typeid.InstallationID `json:"id" doc:"The installation's ID."`
	App         InstalledApp          `json:"app" doc:"The app."`
	Version     AppVersionRef         `json:"version" doc:"The version accepted."`
	Scopes      []InstallScope        `json:"scopes" nullable:"false" doc:"What it may do in the workspace."`
	Events      []string              `json:"events" nullable:"false" doc:"The events it receives." example:"[]"`
	WebhookURL  string                `json:"webhook_url" doc:"Where its events go, or empty." example:"https://scheduler.example.com/harbinger/webhooks"`
	Status      string                `json:"status" enum:"active,suspended" doc:"active, or suspended by an owner or admin." example:"active"`
	InstalledBy typeid.UserID         `json:"installed_by" doc:"The member who installed it, by their user ID."`
	CreatedAt   time.Time             `json:"created_at" doc:"When it was installed, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt   time.Time             `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:45:00Z"`
	SuspendedAt *time.Time            `json:"suspended_at" doc:"When it was suspended, in UTC, or null." example:"2026-12-08T10:00:00Z"`
}

// InstallationRequest is a request waiting for an owner or admin.
type InstallationRequest struct {
	ID             typeid.InstallationRequestID `json:"id" doc:"The request's ID."`
	Kind           string                       `json:"kind" enum:"install,upgrade" doc:"install: a member asks for the app; upgrade: a newer version asks for more." example:"upgrade"`
	App            InstalledApp                 `json:"app" doc:"The app."`
	Version        AppVersionRef                `json:"version" doc:"The version to accept."`
	Scopes         []InstallScope               `json:"scopes" nullable:"false" doc:"Everything that version asks of the workspace."`
	AddedScopes    []string                     `json:"added_scopes" nullable:"false" doc:"What it asks beyond what's accepted now: for an upgrade, beyond its installation; to install, all of it." example:"[\"members:write\"]"`
	InstallationID *typeid.InstallationID       `json:"installation_id" doc:"An upgrade's installation; null to install."`
	RequestedBy    *typeid.UserID               `json:"requested_by" doc:"The member who asked, by their user ID; null for an upgrade, which the app asks."`
	Status         string                       `json:"status" enum:"pending,approved,declined" doc:"Where it stands." example:"pending"`
	CreatedAt      time.Time                    `json:"created_at" doc:"When it was asked, in UTC." example:"2026-12-08T09:30:00Z"`
}

type installableAppsInput struct {
	Slug string `query:"slug" maxLength:"40" doc:"An app's slug: the one app with it, if you may see it." example:"field-scheduler"`
	httpapi.Page
}

type installableAppsOutput struct {
	Link string           `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []InstallableApp `nullable:"false"`
}

type workspaceInput struct {
	WorkspaceID typeid.WorkspaceID `path:"workspaceId" doc:"The workspace's ID."`
}

type listInstallationsInput struct {
	workspaceInput
	httpapi.Page
}

type installationsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Installation `nullable:"false"`
}

type createInstallationInput struct {
	workspaceInput
	Body struct {
		AppID        typeid.AppID        `json:"app_id" doc:"The app to install."`
		AppVersionID typeid.AppVersionID `json:"app_version_id" doc:"The version reviewed: the app's current one."`
	}
}

type installationOutput struct {
	Location string `header:"Location" doc:"The installation's path." example:"/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv/installations/install_01kc54x3swfmn9p7jcbnq7z2n1"`
	Body     Installation
}

type installationInput struct {
	workspaceInput
	InstallationID typeid.InstallationID `path:"installationId" doc:"The installation's ID."`
}

type installationBodyOutput struct {
	Body Installation
}

// Huma reads parameters from one level of embedding only, so this repeats installationInput's.
type updateInstallationInput struct {
	workspaceInput
	InstallationID typeid.InstallationID `path:"installationId" doc:"The installation's ID."`
	Body           struct {
		Status string `json:"status" enum:"active,suspended" doc:"suspended stops the app acting in the workspace; active resumes it." example:"suspended"`
	} `contentType:"application/merge-patch+json"`
}

type listRequestsInput struct {
	workspaceInput
	httpapi.Page
}

type requestsOutput struct {
	Link string                `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []InstallationRequest `nullable:"false"`
}

type createRequestInput struct {
	workspaceInput
	Body struct {
		AppID typeid.AppID `json:"app_id" doc:"The app to ask for."`
	}
}

type requestOutput struct {
	Location string `header:"Location" doc:"The request's path." example:"/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv/installation-requests/installreq_01kc54x3swfmn9p7jcbnq7z2n2"`
	Body     InstallationRequest
}

type decideRequestInput struct {
	workspaceInput
	InstallationRequestID typeid.InstallationRequestID `path:"installationRequestId" doc:"The request's ID."`
	Body                  struct {
		Status string `json:"status" enum:"approved,declined" doc:"approved installs the app, or upgrades it; declined turns the request down." example:"approved"`
	} `contentType:"application/merge-patch+json"`
}

type requestBodyOutput struct {
	Body InstallationRequest
}

var (
	errNoInstallation = huma.Error404NotFound("There's no such installed app.")
	errNoRequest      = huma.Error404NotFound("There's no such request waiting.")
)

// installable is an app with a published version, as an install reads it.
type installable struct {
	store.InstallableAppRow
	m *manifest.Manifest
}

// workspace is the workspace that owns the app.
func (a installable) workspace() uuid.UUID { return deref(a.OwnerID) }

// installableOn reports whether workspace may install a: a public app anywhere, a private one only on the workspace
// that owns it.
func (a installable) installableOn(workspace uuid.UUID) bool {
	return a.Visibility == "public" || (a.OwnerKind == ownerWorkspace && a.workspace() == workspace)
}

// seenBy reports whether p may see a, to install it or ask for it: a public app, or a private one of a workspace
// they belong to.
func (s *Service) seenBy(ctx context.Context, p auth.Principal, a installable) (bool, error) {
	switch {
	case a.Visibility == "public":
		return true, nil
	case a.OwnerKind == ownerWorkspace && s.members != nil && p.InWorkspace(a.workspace()):
		_, err := s.members.Membership(ctx, p.User, a.workspace())
		if errors.Is(err, auth.ErrNoWorkspace) {
			return false, nil
		}
		return err == nil, err
	}
	return false, nil
}

func readInstallable(row store.InstallableAppRow) (installable, error) {
	m, err := manifest.Parse(row.Manifest)
	return installable{InstallableAppRow: row, m: m}, err
}

// installableByID is the app with this ID, if it's active with a published version, or errNoApp.
func (s *Service) installableByID(ctx context.Context, q *store.Queries, id uuid.UUID) (installable, error) {
	row, err := q.InstallableAppByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return installable{}, errNoApp
	} else if err != nil {
		return installable{}, err
	}
	return readInstallable(store.InstallableAppRow(row))
}

func toInstallable(a installable, owners map[uuid.UUID]string) InstallableApp {
	out := InstallableApp{ID: typeid.AppID(a.ID), Slug: a.Slug, Name: a.Name, Description: a.m.Description,
		HomepageURL: a.m.HomepageURL, WorkspaceID: typeid.WorkspaceID(a.workspace()), WorkspaceName: owners[a.workspace()],
		Visibility: a.Visibility, Verified: a.Verified, Version: AppVersionRef{ID: typeid.AppVersionID(a.VersionID),
			Version: a.Version}, Scopes: []InstallScope{}, Events: []string{}}
	if in := a.m.Installation; in != nil {
		out.Scopes, out.WebhookURL = installScopes(in.Scopes), in.WebhookURL
		out.Events = append(out.Events, in.Events...)
	}
	return out
}

func installScopes(requests []manifest.ScopeRequest) []InstallScope {
	out := make([]InstallScope, 0, len(requests))
	for _, r := range requests {
		out = append(out, InstallScope{Name: r.Name, Reason: r.Reason, Description: scopeDescription(r.Name)})
	}
	return out
}

// asks is what a manifest asks of a workspace: its installation scopes and events, by name.
func asks(m *manifest.Manifest) (scopes, events []string) {
	scopes, events = []string{}, []string{}
	if m.Installation != nil {
		for _, sc := range m.Installation.Scopes {
			scopes = append(scopes, sc.Name)
		}
		events = append(events, m.Installation.Events...)
	}
	return scopes, events
}

func (s *Service) listInstallableApps(ctx context.Context, in *installableAppsInput) (*installableAppsOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	q := store.New(s.pool)
	if in.Slug != "" {
		row, err := q.InstallableApp(ctx, in.Slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return &installableAppsOutput{Body: []InstallableApp{}}, nil
		} else if err != nil {
			return nil, err
		}
		a, err := readInstallable(row)
		if err != nil {
			return nil, err
		}
		if seen, err := s.seenBy(ctx, p, a); err != nil {
			return nil, err
		} else if !seen {
			return &installableAppsOutput{Body: []InstallableApp{}}, nil
		}
		return s.installables(ctx, "", a)
	}
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := in.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	rows, err := q.PublicApps(ctx, store.PublicAppsParams{After: after, Lim: in.Fetch()})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.PublicAppsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	found := make([]installable, 0, len(rows))
	for _, r := range rows {
		a, err := readInstallable(store.InstallableAppRow(r))
		if err != nil {
			return nil, err
		}
		found = append(found, a)
	}
	return s.installables(ctx, link, found...)
}

// installables is the apps as the install screen shows them, each with the name of the workspace that owns it, as
// tenants has it.
func (s *Service) installables(ctx context.Context, link string, found ...installable) (*installableAppsOutput,
	error) {
	if s.members == nil {
		return nil, errNoPeople
	}
	ids := make([]uuid.UUID, 0, len(found))
	for _, a := range found {
		if !slices.Contains(ids, a.workspace()) {
			ids = append(ids, a.workspace())
		}
	}
	owners, err := s.members.WorkspaceNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]InstallableApp, 0, len(found))
	for _, a := range found {
		out = append(out, toInstallable(a, owners))
	}
	return &installableAppsOutput{Link: link, Body: out}, nil
}

// inWorkspace is the workspace the request acts in: the edge made it the tenant, from the caller's membership.
func inWorkspace(ctx context.Context) (uuid.UUID, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return uuid.Nil(), errNoWorkspace
	}
	return t, nil
}

func (s *Service) listInstallations(ctx context.Context, in *listInstallationsInput) (*installationsOutput, error) {
	ws, err := inWorkspace(ctx)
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
	var rows []store.InstallationsRow
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		rows, err = store.New(tx).Installations(ctx, store.InstallationsParams{After: after, Lim: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.InstallationsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Installation, 0, len(rows))
	for _, r := range rows {
		i, err := toInstallation(store.InstallationRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return &installationsOutput{Link: link, Body: out}, nil
}

func toInstallation(r store.InstallationRow) (Installation, error) {
	m, err := manifest.Parse(r.Manifest)
	if err != nil {
		return Installation{}, err
	}
	out := Installation{ID: typeid.InstallationID(r.ID), App: InstalledApp{ID: typeid.AppID(r.AppID), Slug: r.Slug, Name: r.Name,
		Verified: r.Verified, Status: r.AppStatus}, Version: AppVersionRef{ID: typeid.AppVersionID(r.AppVersionID),
		Version: r.Version}, Scopes: []InstallScope{}, Events: append([]string{}, r.Events...), Status: r.Status,
		InstalledBy: typeid.UserID(r.InstalledBy), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
		SuspendedAt: utc(r.SuspendedAt)}
	if in := m.Installation; in != nil {
		out.WebhookURL = in.WebhookURL
		for _, sc := range installScopes(in.Scopes) {
			if slices.Contains(r.Scopes, sc.Name) {
				out.Scopes = append(out.Scopes, sc)
			}
		}
	}
	return out, nil
}

// installation reads one of the workspace's installations, in tx.
func installation(ctx context.Context, q *store.Queries, id uuid.UUID) (Installation, error) {
	row, err := q.Installation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Installation{}, errNoInstallation
	} else if err != nil {
		return Installation{}, err
	}
	return toInstallation(row)
}

func (s *Service) createInstallation(ctx context.Context, in *createInstallationInput) (*installationOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := workspaceAdmin(ctx, "install apps: ask them instead")
	if err != nil {
		return nil, err
	}
	a, err := s.installableByID(ctx, store.New(s.pool), in.Body.AppID.UUID())
	if err != nil {
		return nil, err
	}
	if !a.installableOn(ws) {
		return nil, errNoApp
	}
	if a.m.Installation == nil {
		return nil, invalid("body.app_id", "asks nothing of a workspace: there's nothing to install")
	}
	if a.VersionID != in.Body.AppVersionID.UUID() {
		return nil, huma.Error409Conflict("The app has a newer version than the one you reviewed. Review what it " +
			"asks for again.")
	}
	scopes, events := asks(a.m)
	var out Installation
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		id, err := q.CreateInstallation(ctx, store.CreateInstallationParams{AppID: a.ID, AppVersionID: a.VersionID,
			Scopes: scopes, Events: events, InstalledBy: p.User})
		if isUnique(err) {
			return huma.Error409Conflict("The app is installed on this workspace already.")
		} else if err != nil {
			return err
		}
		if err := q.SettleInstallRequests(ctx, store.SettleInstallRequestsParams{AppID: a.ID,
			DecidedBy: &p.User}); err != nil {
			return err
		}
		if out, err = installation(ctx, q, id); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: securitylog.InstallationCreated,
			User: p.User, Subjects: map[string]uuid.UUID{"installation_id": id, "app_id": a.ID,
				"app_version_id": a.VersionID}})
	})
	if err != nil {
		return nil, err
	}
	s.tellManagers(ctx, ws, p.User, managerNote{Kind: noteInstalled, App: a.Name, Scopes: scopes})
	return &installationOutput{Location: "/workspaces/" + typeid.WorkspaceID(ws).String() + "/installations/" + out.ID.String(), Body: out}, nil
}

func (s *Service) getInstallation(ctx context.Context, in *installationInput) (*installationBodyOutput, error) {
	ws, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.InstallationID.UUID()
	var out Installation
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		out, err = installation(ctx, store.New(tx), id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &installationBodyOutput{Body: out}, nil
}

func (s *Service) updateInstallation(ctx context.Context, in *updateInstallationInput) (*installationBodyOutput,
	error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := workspaceAdmin(ctx, "suspend or resume installed apps")
	if err != nil {
		return nil, err
	}
	id := in.InstallationID.UUID()
	var out Installation
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		i, err := q.LockInstallation(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoInstallation
		} else if err != nil {
			return err
		}
		if i.Status != in.Body.Status {
			if err := q.SetInstallationStatus(ctx, store.SetInstallationStatusParams{ID: id,
				Status: in.Body.Status}); err != nil {
				return err
			}
			action := securitylog.InstallationResumed
			if in.Body.Status == "suspended" {
				action = securitylog.InstallationSuspended
			}
			if err := securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: action, User: p.User,
				Subjects: map[string]uuid.UUID{"installation_id": id, "app_id": i.AppID}}); err != nil {
				return err
			}
		}
		out, err = installation(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &installationBodyOutput{Body: out}, nil
}

func (s *Service) deleteInstallation(ctx context.Context, in *installationInput) (*struct{}, error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := workspaceAdmin(ctx, "uninstall apps")
	if err != nil {
		return nil, err
	}
	id := in.InstallationID.UUID()
	return nil, database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		i, err := q.LockInstallation(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := q.DeleteInstallation(ctx, id); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: securitylog.InstallationRemoved,
			User: p.User, Subjects: map[string]uuid.UUID{"installation_id": id, "app_id": i.AppID}})
	})
}

func (s *Service) listInstallationRequests(ctx context.Context, in *listRequestsInput) (*requestsOutput, error) {
	ws, err := inWorkspace(ctx)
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
	var rows []store.PendingRequestsRow
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		rows, err = store.New(tx).PendingRequests(ctx, store.PendingRequestsParams{After: after, Lim: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.PendingRequestsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]InstallationRequest, 0, len(rows))
	for _, r := range rows {
		ir, err := toRequest(store.InstallationRequestRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, ir)
	}
	return &requestsOutput{Link: link, Body: out}, nil
}

func toRequest(r store.InstallationRequestRow) (InstallationRequest, error) {
	m, err := manifest.Parse(r.Manifest)
	if err != nil {
		return InstallationRequest{}, err
	}
	out := InstallationRequest{ID: typeid.InstallationRequestID(r.ID), Kind: r.Kind, App: InstalledApp{ID: typeid.AppID(r.AppID),
		Slug: r.Slug, Name: r.Name, Verified: r.Verified, Status: "active"}, Version: AppVersionRef{
		ID: typeid.AppVersionID(r.AppVersionID), Version: r.Version}, Scopes: []InstallScope{}, AddedScopes: []string{},
		Status: r.Status, CreatedAt: r.CreatedAt.UTC()}
	if r.InstallationID != nil {
		out.InstallationID = (*typeid.InstallationID)(r.InstallationID)
	}
	if r.RequestedBy != nil {
		out.RequestedBy = (*typeid.UserID)(r.RequestedBy)
	}
	if in := m.Installation; in != nil {
		out.Scopes = installScopes(in.Scopes)
		for _, sc := range in.Scopes {
			if !slices.Contains(r.InstalledScopes, sc.Name) {
				out.AddedScopes = append(out.AddedScopes, sc.Name)
			}
		}
	}
	return out, nil
}

func request(ctx context.Context, q *store.Queries, id uuid.UUID) (InstallationRequest, error) {
	row, err := q.InstallationRequest(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return InstallationRequest{}, errNoRequest
	} else if err != nil {
		return InstallationRequest{}, err
	}
	return toRequest(row)
}

func (s *Service) createInstallationRequest(ctx context.Context, in *createRequestInput) (*requestOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.installableByID(ctx, store.New(s.pool), in.Body.AppID.UUID())
	if err != nil {
		return nil, err
	}
	if !a.installableOn(ws) {
		return nil, errNoApp
	}
	if a.m.Installation == nil {
		return nil, invalid("body.app_id", "asks nothing of a workspace: there's nothing to install")
	}
	var out InstallationRequest
	fresh := false
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if installed, err := q.Installed(ctx, a.ID); err != nil {
			return err
		} else if installed {
			return huma.Error409Conflict("The app is installed on this workspace already.")
		}
		r, err := q.RequestInstall(ctx, store.RequestInstallParams{AppID: a.ID, AppVersionID: a.VersionID,
			RequestedBy: &p.User})
		if err != nil {
			return err
		}
		fresh = r.Fresh
		if out, err = request(ctx, q, r.ID); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, ws, securitylog.Event{Action: securitylog.InstallationRequested,
			User: p.User, Subjects: map[string]uuid.UUID{"installation_request_id": r.ID, "app_id": a.ID}})
	})
	if err != nil {
		return nil, err
	}
	if fresh { // asking again for one pending tells nobody twice
		scopes, _ := asks(a.m)
		s.tellManagers(ctx, ws, p.User, managerNote{Kind: noteRequested, App: a.Name, Scopes: scopes})
	}
	return &requestOutput{Location: "/workspaces/" + typeid.WorkspaceID(ws).String() + "/installation-requests/" + out.ID.String(),
		Body: out}, nil
}

func (s *Service) decideInstallationRequest(ctx context.Context, in *decideRequestInput) (*requestBodyOutput,
	error) {
	p, _ := auth.PrincipalFrom(ctx)
	ws, err := workspaceAdmin(ctx, "answer requests for apps")
	if err != nil {
		return nil, err
	}
	id := in.InstallationRequestID.UUID()
	approve := in.Body.Status == "approved"
	var out InstallationRequest
	installed := false
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		r, err := q.LockInstallationRequest(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRequest
		} else if err != nil {
			return err
		}
		if err := q.DecideInstallationRequest(ctx, store.DecideInstallationRequestParams{ID: id,
			Status: in.Body.Status, DecidedBy: &p.User}); err != nil {
			return err
		}
		e := securitylog.Event{Action: securitylog.InstallationRequestDeclined, User: p.User,
			Subjects: map[string]uuid.UUID{"installation_request_id": id, "app_id": r.AppID}}
		if approve {
			if e, err = s.approveRequest(ctx, q, p, ws, r); err != nil {
				return err
			}
		}
		if out, err = request(ctx, q, id); err != nil {
			return err
		}
		installed = e.Action == securitylog.InstallationCreated
		return securitylog.ForWorkspace(ctx, tx, ws, e)
	})
	if err != nil {
		return nil, err
	}
	if installed {
		scopes := make([]string, 0, len(out.Scopes))
		for _, sc := range out.Scopes {
			scopes = append(scopes, sc.Name)
		}
		s.tellManagers(ctx, ws, p.User, managerNote{Kind: noteInstalled, App: out.App.Name, Scopes: scopes})
	}
	return &requestBodyOutput{Body: out}, nil
}

// approveRequest does what r asks, in its workspace's transaction: installs the app, or upgrades its installation to
// the version asked for. It returns the security log entry saying so.
func (s *Service) approveRequest(ctx context.Context, q *store.Queries, p auth.Principal, ws uuid.UUID,
	r store.AppsInstallationRequest) (securitylog.Event, error) {
	v, err := q.AppVersion(ctx, store.AppVersionParams{ID: r.AppVersionID, AppID: r.AppID})
	if err != nil {
		return securitylog.Event{}, err
	}
	m, err := manifest.Parse(v.Manifest)
	if err != nil {
		return securitylog.Event{}, err
	}
	scopes, events := asks(m)
	if r.Kind == "upgrade" {
		i, err := q.LockInstallation(ctx, deref(r.InstallationID))
		if err != nil {
			return securitylog.Event{}, err
		}
		if err := q.UpgradeInstallation(ctx, store.UpgradeInstallationParams{ID: i.ID, AppVersionID: v.ID,
			Scopes: scopes, Events: events}); err != nil {
			return securitylog.Event{}, err
		}
		return securitylog.Event{Action: securitylog.InstallationUpgraded, User: p.User,
			Subjects: map[string]uuid.UUID{"installation_id": i.ID, "app_id": r.AppID, "app_version_id": v.ID,
				"installation_request_id": r.ID}}, nil
	}
	a, err := s.installableByID(ctx, q, r.AppID)
	if err != nil {
		return securitylog.Event{}, err
	}
	if !a.installableOn(ws) {
		return securitylog.Event{}, errNoApp
	}
	id, err := q.CreateInstallation(ctx, store.CreateInstallationParams{AppID: r.AppID, AppVersionID: v.ID,
		Scopes: scopes, Events: events, InstalledBy: p.User})
	if isUnique(err) {
		return securitylog.Event{}, huma.Error409Conflict("The app is installed on this workspace already.")
	} else if err != nil {
		return securitylog.Event{}, err
	}
	return securitylog.Event{Action: securitylog.InstallationCreated, User: p.User,
		Subjects: map[string]uuid.UUID{"installation_id": id, "app_id": r.AppID, "app_version_id": v.ID,
			"installation_request_id": r.ID}}, nil
}

// reachInstallations brings a newly published version to every workspace the app is installed on, in tx, acting as
// the app: an installation whose accepted version asked for at least as much takes it at once; one it asks more of
// gets a request, for an owner or admin to accept, replacing any older version's. Each is written to its workspace's
// security log. It returns the workspaces asked to accept more, for their owners and admins to be told once it
// commits.
func (s *Service) reachInstallations(ctx context.Context, tx pgx.Tx, app, version uuid.UUID,
	m *manifest.Manifest) ([]uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.app_id', $1, true)`, app.String()); err != nil {
		return nil, err
	}
	installs, err := store.New(tx).AppInstallations(ctx)
	if err != nil {
		return nil, err
	}
	asked := []uuid.UUID{}
	scopes, events := asks(m)
	for _, i := range installs {
		more := slices.ContainsFunc(scopes, func(n string) bool { return !slices.Contains(i.Scopes, n) }) ||
			slices.ContainsFunc(events, func(n string) bool { return !slices.Contains(i.Events, n) })
		e := securitylog.Event{Action: securitylog.InstallationUpgraded, App: app,
			Subjects: map[string]uuid.UUID{"installation_id": i.ID, "app_id": app, "app_version_id": version}}
		err := database.InTenant(ctx, tx, i.TenantID, func(tx pgx.Tx) error {
			q := store.New(tx)
			installation := i.ID
			if more {
				e.Action = securitylog.InstallationUpgradeRequested
				if err := q.RequestUpgrade(ctx, store.RequestUpgradeParams{AppID: app, AppVersionID: version,
					InstallationID: &installation}); err != nil {
					return err
				}
			} else {
				if err := q.UpgradeInstallation(ctx, store.UpgradeInstallationParams{ID: i.ID, AppVersionID: version,
					Scopes: scopes, Events: events}); err != nil {
					return err
				}
				if err := q.DropPendingUpgrade(ctx, &installation); err != nil {
					return err
				}
			}
			return securitylog.ForWorkspace(ctx, tx, i.TenantID, e)
		})
		if err != nil {
			return nil, err
		}
		if more {
			asked = append(asked, i.TenantID)
		}
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.app_id', '', true)`)
	return asked, err
}
