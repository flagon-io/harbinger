package apps

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Settings' authorized apps (docs/engineering/apps.md#settings-and-admin-surfaces): a person's grants, which they
// narrow and revoke, and a workspace's view of the grants its members gave that reach it, which its owners and admins
// take it from. An authorized app's ID is its grant's.
const authorizedApps = "/authorized-apps"

func (s *Service) registerAuthorizedApps(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Authorized apps",
		Description: "The apps a person has authorized to act as them, and, for a workspace's owners and admins, the " +
			"apps its members have let into it."})
	tags := []string{"Authorized apps"}
	huma.Register(api, huma.Operation{
		OperationID: "list-authorized-apps", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: authorizedApps, Tags: tags,
		Summary: "List your authorized apps",
		Description: "The apps you've authorized to act as you, each with what it may do (`scopes`) and where " +
			"(`workspace_mode`: every workspace of yours, now and later, or those in `workspaces`), when you first " +
			"authorized it and when it was last used. Sorted by `sort`: `granted`, newest first (the default); " +
			"`last_used`, most recently first, those never used last; or `name`, A to Z. A page at a time: `limit` " +
			"of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\"). Only a session can list them, never a token.",
	}, s.listAuthorizedApps)
	huma.Register(api, huma.Operation{
		OperationID: "get-authorized-app", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: authorizedApps + "/{authorizedAppId}", Tags: tags,
		Summary: "Get an authorized app",
		Description: "One of the apps you've authorized, by its ID. One you've revoked, or another person's, is 404, " +
			"whether or not it exists.",
	}, s.getAuthorizedApp)
	huma.Register(api, huma.Operation{
		OperationID: "update-authorized-app", Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: authorizedApps + "/{authorizedAppId}", Tags: tags,
		Summary: "Narrow an authorized app's access",
		Description: "Takes scopes or workspaces from an app you've authorized: `scopes` are those it keeps, some of " +
			"those it holds, and `workspaces` those it keeps reaching. For an app reaching every workspace of yours, " +
			"`workspaces` are some of yours, and it no longer reaches those you join later. It never widens: a " +
			"scope or a workspace it doesn't hold is 422, as is keeping none (revoke it instead). It applies at " +
			"once, to the tokens the app already holds too. Answers with the app as it is now. Only a session can " +
			"narrow one, never a token.",
	}, s.narrowAuthorizedApp)
	huma.Register(api, huma.Operation{
		OperationID: "delete-authorized-app", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: authorizedApps + "/{authorizedAppId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke an authorized app",
		Description: "Revokes an app's access: every token it holds stops working at once, and it has to ask you " +
			"again. It's idempotent: one already revoked, or never there, is 204 too, and another person's is left " +
			"alone, the answer the same. Only a session can revoke one, never a token.",
	}, s.revokeAuthorizedApp)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-authorized-apps", Security: auth.SessionOnly(),
		Extensions: httpapi.Permission("apps:manage"),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}" + authorizedApps, Tags: tags,
		Summary: "List the apps with access to a workspace",
		Description: "The apps the workspace's members have authorized to act as them in it, one entry per member " +
			"and app, by app name: who authorized it (`member`), what it may do (`scopes`), whether it reaches " +
			"every workspace of theirs or this one among those they picked (`workspace_mode`), and when it was " +
			"last used, and which servers it has signed in to (`resources`: `api`, the REST API; `mcp`, the MCP " +
			"server). `resource` lists only those that have signed in to one: `mcp` for the AI agents and other MCP " +
			"clients reaching the workspace. Never another workspace's. For owners and admins; anyone else is 403. " +
			"A page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next " +
			"page's URL in `Link` (rel=\"next\"). Only a session can list them, never a token.",
	}, s.listWorkspaceAuthorizedApps)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-authorized-app", Security: auth.SessionOnly(),
		Extensions: httpapi.Permission("apps:manage"),
		Method:     http.MethodDelete, Path: "/workspaces/{workspaceId}" + authorizedApps + "/{authorizedAppId}",
		Tags: tags, DefaultStatus: http.StatusNoContent,
		Summary: "Remove an app's access to a workspace",
		Description: "Takes the workspace from a member's authorization of an app: from the next request on, the " +
			"app can't reach it as them, and the member is emailed. The rest of what they authorized stays; an app " +
			"that reached every workspace of theirs keeps the others they're in now, and no longer reaches those " +
			"they join later. For owners and admins; anyone else is 403. One that doesn't reach the workspace is " +
			"404. Only a session can remove one, never a token.",
	}, s.removeWorkspaceAuthorizedApp)
}

// GrantedApp is the app an authorization is for, as Settings names it.
type GrantedApp struct {
	ID       typeid.AppID `json:"id" doc:"The app's ID."`
	Name     string       `json:"name" doc:"The app's name, as its manifest or metadata document says: its own claim, unless verified." example:"Acme Supply Assistant"`
	ClientID string       `json:"client_id" doc:"Its OAuth client's ID: a registered client's, or the URL of its metadata document." example:"https://agent.example.com/oauth/client-metadata.json"`
	Host     string       `json:"host" doc:"The client_id's hostname, when it's a URL, or empty: who publishes it." example:"agent.example.com"`
	Verified bool         `json:"verified" doc:"Whether we've verified who publishes it." example:"false"`
	Source   string       `json:"source" enum:"first_party,metadata_document,registered" doc:"How we know it: ours, from its metadata document, or registered by its developer." example:"metadata_document"`
}

// AuthorizedApp is an app a person has authorized to act as them, as they see it.
type AuthorizedApp struct {
	ID            typeid.AuthorizationID `json:"id" doc:"The authorization's ID."`
	App           GrantedApp             `json:"app" doc:"The app."`
	Scopes        []string               `json:"scopes" nullable:"false" doc:"What it may do as you (GET /scopes)." example:"[\"user:read\",\"workspaces:read\"]"`
	WorkspaceMode string                 `json:"workspace_mode" enum:"all,selected" doc:"Whether it reaches every workspace of yours, now and later (all), or those in workspaces (selected)." example:"selected"`
	Workspaces    []typeid.WorkspaceID   `json:"workspaces" nullable:"false" doc:"The workspaces it reaches, by ID, when selected; otherwise empty. Only while you're in each."`
	CreatedAt     time.Time              `json:"created_at" doc:"When you first authorized it, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt    *time.Time             `json:"last_used_at" nullable:"true" doc:"When it last acted as you, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

// AuthorizingMember is the member who authorized an app, as their workspace's other members see them.
type AuthorizingMember struct {
	ID        typeid.UserID `json:"id" doc:"The member's user ID."`
	Name      *string       `json:"name" nullable:"true" doc:"Their name, or null until they give one." example:"Ada Lovelace"`
	Email     string        `json:"email" doc:"Their primary address." example:"ada@example.com"`
	AvatarURL *string       `json:"avatar_url" nullable:"true" doc:"Their avatar's URL, or null." example:"https://api.useharbinger.com/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2my"`
}

// WorkspaceAuthorizedApp is a member's authorization of an app that reaches a workspace, as its owners and admins see
// it.
type WorkspaceAuthorizedApp struct {
	ID            typeid.AuthorizationID `json:"id" doc:"The authorization's ID."`
	App           GrantedApp             `json:"app" doc:"The app."`
	Member        AuthorizingMember      `json:"member" doc:"Who authorized it, to act as them."`
	Scopes        []string               `json:"scopes" nullable:"false" doc:"What it may do as them (GET /scopes)." example:"[\"user:read\",\"workspaces:read\"]"`
	WorkspaceMode string                 `json:"workspace_mode" enum:"all,selected" doc:"Whether it reaches every workspace of theirs, this one included (all), or this one among those they picked (selected)." example:"selected"`
	CreatedAt     time.Time              `json:"created_at" doc:"When they first authorized it, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt    *time.Time             `json:"last_used_at" nullable:"true" doc:"When it last acted as them, in any workspace, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
	Resources     []string               `json:"resources" nullable:"false" doc:"The servers it has signed in to as them, A to Z: api, the REST API; mcp, the MCP server. Empty until it first does." example:"[\"mcp\"]"`
}

type authorizedAppPath struct {
	ID typeid.AuthorizationID `path:"authorizedAppId" doc:"The authorization's ID."`
}

type listAuthorizedAppsInput struct {
	httpapi.Page
	Sort string `query:"sort" enum:"granted,last_used,name" default:"granted" doc:"The order: granted, newest first; last_used, most recently first; or name, A to Z." example:"last_used"`
}

type authorizedAppsOutput struct {
	Link string          `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []AuthorizedApp `nullable:"false"`
}

type authorizedAppOutput struct {
	Body AuthorizedApp
}

type narrowAuthorizedAppInput struct {
	ID   typeid.AuthorizationID `path:"authorizedAppId" doc:"The authorization's ID."`
	Body struct {
		Scopes     []string             `json:"scopes,omitempty" required:"false" minItems:"1" maxItems:"50" uniqueItems:"true" doc:"The scopes it keeps: some of those it holds. Leave it out to keep them all." example:"[\"user:read\"]"`
		Workspaces []typeid.WorkspaceID `json:"workspaces,omitempty" required:"false" minItems:"1" maxItems:"100" uniqueItems:"true" doc:"The workspaces it keeps reaching, by ID: some of those it reaches, or, when it reaches every workspace of yours, some of yours. Leave it out to keep them."`
	}
}

type workspaceAuthorizedAppsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Resource string `query:"resource" required:"false" enum:"api,mcp" doc:"Only the apps that have signed in to this server: api, the REST API; mcp, the MCP server. Leave it out for every app." example:"mcp"`
}

type workspaceAuthorizedAppsOutput struct {
	Link string                   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []WorkspaceAuthorizedApp `nullable:"false"`
}

type workspaceAuthorizedAppInput struct {
	httpapi.InWorkspace
	ID typeid.AuthorizationID `path:"authorizedAppId" doc:"The authorization's ID."`
}

var errNoAuthorizedApp = huma.Error404NotFound("There's no such authorized app.")

// authorizedKey is a page's place in a person's list: the last grant's sort key.
type authorizedKey struct {
	ID   uuid.UUID  `json:"i"`
	Name *string    `json:"n,omitzero"`
	Used *time.Time `json:"u,omitzero"`
}

func (s *Service) listAuthorizedApps(ctx context.Context, in *listAuthorizedAppsInput) (*authorizedAppsOutput,
	error) {
	p, _ := auth.PrincipalFrom(ctx)
	params := store.AuthorizedAppsParams{Sort: in.Sort, RowLimit: in.Fetch()}
	var after authorizedKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterID, params.AfterName, params.AfterUsed = &after.ID, after.Name, after.Used
	}
	var rows []store.AuthorizedAppsRow
	err := database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).AuthorizedApps(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.AuthorizedAppsRow) any {
		k := authorizedKey{ID: r.ID}
		switch in.Sort {
		case "name":
			k.Name = &r.SortName
		case "last_used":
			k.Used = &r.SortUsed
		}
		return k
	})
	if err != nil {
		return nil, err
	}
	out := make([]AuthorizedApp, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAuthorizedApp(store.AuthorizedAppRow{ID: r.ID, Scopes: r.Scopes,
			WorkspaceMode: r.WorkspaceMode, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, ClientID: r.ClientID,
			AppID: r.AppID, Name: r.Name, Verified: r.Verified, Source: r.Source, Workspaces: r.Workspaces}))
	}
	return &authorizedAppsOutput{Link: link, Body: out}, nil
}

func (s *Service) getAuthorizedApp(ctx context.Context, in *authorizedAppPath) (*authorizedAppOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	id := in.ID.UUID()
	var row store.AuthorizedAppRow
	err := database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).AuthorizedApp(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoAuthorizedApp
	}
	if err != nil {
		return nil, err
	}
	return &authorizedAppOutput{Body: toAuthorizedApp(row)}, nil
}

// narrowAuthorizedApp takes scopes or workspaces from one of the person's grants, never adding any, and narrows the
// tokens issued under it to match, in one transaction with its security log entries: the person's, and each removed
// workspace's.
func (s *Service) narrowAuthorizedApp(ctx context.Context, in *narrowAuthorizedAppInput) (*authorizedAppOutput,
	error) {
	p, _ := auth.PrincipalFrom(ctx)
	id := in.ID.UUID()
	b := in.Body
	if b.Scopes == nil && b.Workspaces == nil {
		return nil, invalid("body", "give the scopes or the workspaces it keeps, or both")
	}
	var kept, theirs []uuid.UUID
	for _, w := range b.Workspaces {
		ws := w.UUID()
		kept = append(kept, ws)
	}
	if b.Workspaces != nil {
		// What a grant to every workspace keeps must be the person's: asked before anything is recorded. And the rest
		// of theirs, which it stops reaching, are logged.
		if err := s.checkMemberships(ctx, p.User, kept); err != nil {
			return nil, err
		}
		var err error
		if theirs, err = s.members.UserWorkspaces(ctx, p.User); err != nil {
			return nil, err
		}
	}

	var out store.AuthorizedAppRow
	err := database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) error {
		q := store.New(tx)
		g, err := q.LockAuthorizationByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoAuthorizedApp
		} else if err != nil {
			return err
		}
		scopes := g.Scopes
		if b.Scopes != nil {
			for i, n := range b.Scopes {
				if !slices.Contains(g.Scopes, n) {
					return invalid("body.scopes["+strconv.Itoa(i)+"]", "isn't a scope it holds: narrowing never adds one")
				}
			}
			scopes = slices.Sorted(slices.Values(b.Scopes))
		}
		reached, err := q.AuthorizationWorkspaces(ctx, g.ID)
		if err != nil {
			return err
		}
		mode, removed := g.WorkspaceMode, []uuid.UUID{}
		if b.Workspaces != nil {
			if mode == "selected" {
				for i, w := range kept {
					if !slices.Contains(reached, w) {
						return invalid("body.workspaces["+strconv.Itoa(i)+"]",
							"isn't a workspace it reaches: narrowing never adds one")
					}
				}
				removed = without(reached, kept)
			} else {
				// Every workspace of theirs it stops reaching, and any row it kept from before it reached them all.
				mode, removed = "selected", without(append(without(theirs, reached), reached...), kept)
			}
		}
		if slices.Equal(scopes, g.Scopes) && mode == g.WorkspaceMode && len(removed) == 0 {
			out, err = q.AuthorizedApp(ctx, g.ID) // nothing to take: it stays as it is
			return err
		}
		if err := q.NarrowAuthorization(ctx, store.NarrowAuthorizationParams{ID: g.ID, Scopes: scopes,
			WorkspaceMode: mode}); err != nil {
			return err
		}
		if !slices.Equal(scopes, g.Scopes) {
			if err := q.NarrowAccessTokens(ctx, store.NarrowAccessTokensParams{AuthorizationID: g.ID,
				Scopes: scopes}); err != nil {
				return err
			}
			if err := q.NarrowRefreshTokens(ctx, store.NarrowRefreshTokensParams{AuthorizationID: g.ID,
				Scopes: scopes}); err != nil {
				return err
			}
		}
		if b.Workspaces != nil {
			for _, w := range removed {
				if _, err := q.DeleteAuthorizationWorkspace(ctx, store.DeleteAuthorizationWorkspaceParams{
					AuthorizationID: g.ID, TenantID: w}); err != nil {
					return err
				}
			}
			for _, w := range kept {
				if _, err := q.AddAuthorizationWorkspace(ctx, store.AddAuthorizationWorkspaceParams{TenantID: w,
					AuthorizationID: g.ID, UserID: p.User, ClientID: g.ClientID}); err != nil {
					return err
				}
			}
		}
		if out, err = q.AuthorizedApp(ctx, g.ID); err != nil {
			return err
		}
		e := securitylog.Event{Action: securitylog.AuthorizationNarrowed, User: p.User,
			Subjects: map[string]uuid.UUID{"authorization_id": g.ID, "client_id": g.ClientID}}
		if err := securitylog.ForUser(ctx, tx, p.User, e); err != nil {
			return err
		}
		for _, w := range removed { // last: each sets the transaction's tenant
			if err := securitylog.ForWorkspace(ctx, tx, w, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &authorizedAppOutput{Body: toAuthorizedApp(out)}, nil
}

// revokeAuthorizedApp revokes one of the person's grants and every token family under it, with its security log
// entries: the person's, and each workspace's it reached. Idempotent, as revoking a personal access token is.
func (s *Service) revokeAuthorizedApp(ctx context.Context, in *authorizedAppPath) (*struct{}, error) {
	p, _ := auth.PrincipalFrom(ctx)
	id := in.ID.UUID()
	return nil, database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) error {
		q := store.New(tx)
		g, err := q.LockAuthorizationByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		reached, err := q.AuthorizationWorkspaces(ctx, g.ID)
		if err != nil {
			return err
		}
		if err := q.RevokeAuthorization(ctx, g.ID); err != nil {
			return err
		}
		if err := q.RevokeTokenFamilies(ctx, g.ID); err != nil {
			return err
		}
		e := securitylog.Event{Action: securitylog.AuthorizationRevoked, User: p.User,
			Subjects: map[string]uuid.UUID{"authorization_id": g.ID, "client_id": g.ClientID}}
		if err := securitylog.ForUser(ctx, tx, p.User, e); err != nil {
			return err
		}
		for _, w := range reached { // last: each sets the transaction's tenant
			if err := securitylog.ForWorkspace(ctx, tx, w, e); err != nil {
				return err
			}
		}
		return nil
	})
}

// workspaceKey is a page's place in a workspace's list: the last grant's app name, app and ID.
type workspaceKey struct {
	Name string    `json:"n"`
	App  uuid.UUID `json:"a"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) listWorkspaceAuthorizedApps(ctx context.Context, in *workspaceAuthorizedAppsInput) (
	*workspaceAuthorizedAppsOutput, error) {
	m, err := manager(ctx, "see which apps have access to it")
	if err != nil {
		return nil, err
	}
	params := store.WorkspaceAuthorizedAppsParams{RowLimit: in.Fetch()}
	if in.Resource != "" {
		params.Resource = &in.Resource
	}
	var after workspaceKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterName, params.AfterAppID, params.AfterID = &after.Name, &after.App, &after.ID
	}
	var rows []store.WorkspaceAuthorizedAppsRow
	if _, err := s.inWorkspace(ctx, m.Workspace, func(q *store.Queries) (err error) {
		rows, err = q.WorkspaceAuthorizedApps(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.WorkspaceAuthorizedAppsRow) any {
		return workspaceKey{Name: r.SortName, App: r.AppID, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	people, err := s.people(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceAuthorizedApp, 0, len(rows))
	for _, r := range rows {
		who := people[r.UserID]
		out = append(out, WorkspaceAuthorizedApp{ID: typeid.AuthorizationID(r.ID),
			App: grantedApp(r.AppID, r.Name, r.ClientID, r.Verified, r.Source),
			Member: AuthorizingMember{ID: typeid.UserID(r.UserID), Name: who.Name, Email: who.Email,
				AvatarURL: who.AvatarURL},
			Scopes: r.Scopes, WorkspaceMode: r.WorkspaceMode, CreatedAt: r.CreatedAt.UTC(),
			LastUsedAt: utc(r.LastUsedAt), Resources: r.Resources})
	}
	return &workspaceAuthorizedAppsOutput{Link: link, Body: out}, nil
}

// removeWorkspaceAuthorizedApp takes the workspace from a member's grant that reaches it, found as the workspace sees
// it, then changed as the member, whose grant it is: a selected grant loses its row; a grant to every workspace becomes
// one to the others they're in now. A grant left reaching nothing has its token families revoked, as a departure's
// does. Logged to the member and the workspace, and the member is told.
func (s *Service) removeWorkspaceAuthorizedApp(ctx context.Context, in *workspaceAuthorizedAppInput) (*struct{},
	error) {
	m, err := manager(ctx, "remove an app's access to it")
	if err != nil {
		return nil, err
	}
	id := in.ID.UUID()
	var g store.WorkspaceAuthorizedAppRow
	name, err := s.inWorkspace(ctx, m.Workspace, func(q *store.Queries) (err error) {
		g, err = q.WorkspaceAuthorizedApp(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoAuthorizedApp
	}
	if err != nil {
		return nil, err
	}
	var theirs []uuid.UUID
	if g.WorkspaceMode == "all" {
		if theirs, err = s.members.UserWorkspaces(ctx, g.UserID); err != nil {
			return nil, err
		}
	}
	err = database.AsUser(ctx, s.pool, g.UserID, func(tx pgx.Tx) error {
		q := store.New(tx)
		grant, err := q.LockAuthorizationByID(ctx, g.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoAuthorizedApp // revoked since
		} else if err != nil {
			return err
		}
		var left []uuid.UUID
		if grant.WorkspaceMode == "all" {
			left = without(theirs, []uuid.UUID{m.Workspace})
			// A row it kept from before it reached every workspace goes too.
			if _, err := q.DeleteAuthorizationWorkspace(ctx, store.DeleteAuthorizationWorkspaceParams{
				AuthorizationID: grant.ID, TenantID: m.Workspace}); err != nil {
				return err
			}
			if err := q.NarrowAuthorization(ctx, store.NarrowAuthorizationParams{ID: grant.ID, Scopes: grant.Scopes,
				WorkspaceMode: "selected"}); err != nil {
				return err
			}
			for _, w := range left {
				if _, err := q.AddAuthorizationWorkspace(ctx, store.AddAuthorizationWorkspaceParams{TenantID: w,
					AuthorizationID: grant.ID, UserID: g.UserID, ClientID: grant.ClientID}); err != nil {
					return err
				}
			}
		} else {
			n, err := q.DeleteAuthorizationWorkspace(ctx, store.DeleteAuthorizationWorkspaceParams{
				AuthorizationID: grant.ID, TenantID: m.Workspace})
			if err != nil {
				return err
			} else if n == 0 {
				return errNoAuthorizedApp // taken since
			}
			if left, err = q.AuthorizationWorkspaces(ctx, grant.ID); err != nil {
				return err
			}
		}
		if len(left) == 0 {
			if err := q.RevokeTokenFamilies(ctx, grant.ID); err != nil {
				return err
			}
		}
		e := securitylog.Event{Action: securitylog.AuthorizationWorkspaceRemoved, User: m.By,
			Subjects: map[string]uuid.UUID{"authorization_id": grant.ID, "client_id": grant.ClientID,
				"workspace_id": m.Workspace}}
		if err := securitylog.ForUser(ctx, tx, g.UserID, e); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, e) // last: it sets the tenant
	})
	if err != nil {
		return nil, err
	}
	s.tellRemoved(ctx, g.UserID, g.ClientID, name)
	return nil, nil
}

// managerOf is who's asking of a workspace's apps: someone who manages them there.
type managerOf struct{ By, Workspace uuid.UUID }

// manager is the caller, managing the apps that reach the request's workspace (apps:manage, in the access the edge
// compiled from the membership it found), or 403 saying they can't do what.
func manager(ctx context.Context, what string) (managerOf, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return managerOf{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	if !access.Can(ctx, tenantsclient.ManageApps) {
		return managerOf{}, huma.Error403Forbidden("Your role in this workspace doesn't let you " + what + ".")
	}
	return managerOf{By: user, Workspace: m.Workspace}, nil
}

// inWorkspace runs fn in the workspace's tenant, with its members named for the grants to every workspace of theirs
// (apps.current_members), as tenants' roster has them, and returns the workspace's name.
func (s *Service) inWorkspace(ctx context.Context, workspace uuid.UUID, fn func(q *store.Queries) error) (string,
	error) {
	if s.members == nil {
		return "", errNoPeople
	}
	roster, err := s.members.Roster(ctx, workspace)
	if errors.Is(err, auth.ErrNoWorkspace) {
		return "", huma.Error404NotFound("There's no such workspace.")
	}
	if err != nil {
		return "", err
	}
	members := make([]string, 0, len(roster.Members))
	for _, u := range roster.Members {
		members = append(members, u.UUID().String())
	}
	return roster.Name, database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SetMembers(ctx, "{"+strings.Join(members, ",")+"}"); err != nil {
			return err
		}
		return fn(q)
	})
}

// people is who the members with these IDs are, as identity shows them to their workspace.
func (s *Service) people(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]Person{}, nil
	}
	if s.teller == nil {
		return nil, errors.New("apps: no identity client to name members (WithPeople)")
	}
	return s.teller.People(ctx, ids)
}

// tellRemoved emails a member that a workspace's owners or admins took it from an app's access. Sent once it's
// recorded, and the removal stands whether or not it goes: a miss is logged.
func (s *Service) tellRemoved(ctx context.Context, user, client uuid.UUID, workspace string) {
	if s.teller == nil {
		return
	}
	c, err := store.New(s.pool).ClientByID(ctx, client)
	if err == nil {
		err = s.teller.Tell(ctx, user, removedEmail(s.layout, c.Name, workspace, time.Now()))
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling of an app's access", "action", securitylog.AuthorizationWorkspaceRemoved,
			"error", err.Error())
	}
}

func toAuthorizedApp(r store.AuthorizedAppRow) AuthorizedApp {
	workspaces := make([]typeid.WorkspaceID, 0, len(r.Workspaces))
	for _, w := range r.Workspaces {
		if r.WorkspaceMode == "selected" { // a grant to every workspace may keep rows from before: they say nothing
			workspaces = append(workspaces, typeid.WorkspaceID(w))
		}
	}
	return AuthorizedApp{ID: typeid.AuthorizationID(r.ID), App: grantedApp(r.AppID, r.Name, r.ClientID, r.Verified, r.Source),
		Scopes: r.Scopes, WorkspaceMode: r.WorkspaceMode, Workspaces: workspaces, CreatedAt: r.CreatedAt.UTC(),
		LastUsedAt: utc(r.LastUsedAt)}
}

func grantedApp(id uuid.UUID, name, clientID string, verified bool, source string) GrantedApp {
	a := GrantedApp{ID: typeid.AppID(id), Name: name, ClientID: clientID, Verified: verified, Source: source}
	if u, err := url.Parse(clientID); err == nil && metadataURL(clientID) {
		a.Host = u.Hostname()
	}
	return a
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// without is a's IDs that aren't in b, in a's order.
func without(a, b []uuid.UUID) []uuid.UUID {
	out := []uuid.UUID{}
	for _, id := range a {
		if !slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	return out
}
