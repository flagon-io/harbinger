package tenants

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/tenants/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+tenantsclient.MembershipPath, s.membershipEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	mux.HandleFunc("POST "+tenantsclient.WorkspacePurgesPath, s.confirmPurgeEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PlanPath, s.planEndpoint)
	mux.HandleFunc("POST "+tenantsclient.StandingsPath, s.standingEndpoint)
	mux.HandleFunc("POST "+tenantsclient.RosterPath, s.rosterEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PresencePath, s.presenceEndpoint)
	mux.HandleFunc("POST "+tenantsclient.UserWorkspacesPath, s.userWorkspacesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.ClosurePlansPath, s.closurePlansEndpoint)
	mux.HandleFunc("POST "+tenantsclient.ClosuresPath, s.closuresEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PersonExportsPath, s.personExportsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.AuthenticatePath, s.authenticateEndpoint)
	mux.HandleFunc("POST "+tenantsclient.AccessTokenNamesPath, s.accessTokenNamesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.WorkspaceNamesPath, s.workspaceNamesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOAuthorizationsPath, s.ssoAuthorizationEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOExchangesPath, s.ssoExchangeEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOTestsPath, s.ssoTestsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSORecoveriesPath, s.ssoRecoveriesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SignUpChecksPath, s.signUpChecksEndpoint)
	mux.HandleFunc("POST "+tenantsclient.DomainJoinsPath, s.domainJoinsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOProvisionsPath, s.ssoProvisionsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SetupPath, s.setupEndpoint)
	mux.HandleFunc("POST "+tenantsclient.EntitlementsPath, s.entitlementsEndpoint)
	// Its part of a workspace's export, by the contract every part keeps (export.go).
	kinds := s.withImports(s.exportKinds())
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	mux.HandleFunc("POST "+tenantsclient.LegalHoldsPath, s.legalHoldsEndpoint)
	return mux
}

// rosterEndpoint names a workspace and its members, and those of them who manage its apps: apps', to find the grants
// to every workspace of a member's that reach it, for its owners and admins to see, to name the workspace in what it
// tells people, and to tell its owners and admins what's installed on it.
func (s *Service) rosterEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.RosterRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := tenantsclient.Roster{Members: []typeid.UserID{}, Managers: []typeid.UserID{}, Owners: []typeid.UserID{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		ws, err := q.CurrentWorkspace(ctx)
		if err != nil {
			return err
		}
		out.Name, out.Slug = ws.Name, ws.Slug
		published, err := q.PublishedRoles(ctx)
		if err != nil {
			return err
		}
		grants := map[string]map[string]string{}
		for _, r := range published {
			if grants[r.Key], err = decodeGrants(r.Grants); err != nil {
				return err
			}
		}
		teamGrants := map[uuid.UUID]map[string]string{}
		through, err := q.MembersTeamGrants(ctx)
		if err != nil {
			return err
		}
		for _, g := range through {
			if teamGrants[g.UserID] == nil {
				teamGrants[g.UserID] = map[string]string{}
			}
			teamGrants[g.UserID][g.Permission] = wider(teamGrants[g.UserID][g.Permission], g.Reach)
		}
		rows, err := q.Members(ctx, store.MembersParams{RowLimit: math.MaxInt32})
		for _, m := range rows {
			out.Members = append(out.Members, typeid.UserID(m.UserID))
			held := auth.Membership{Role: auth.Role(m.Role), Grants: grants[m.Role], TeamGrants: teamGrants[m.UserID]}
			if !isBuiltin(held.Role) && held.Grants == nil {
				held.Grants = map[string]string{} // a role not yet published holds nothing
			}
			if can(held, manageApps) {
				out.Managers = append(out.Managers, typeid.UserID(m.UserID))
			}
			if auth.Role(m.Role) == auth.RoleOwner {
				out.Owners = append(out.Owners, typeid.UserID(m.UserID))
			}
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "naming a workspace's members", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// userWorkspacesEndpoint lists the workspaces a person belongs to, by ID: apps', to keep the rest of a grant to every
// workspace when one of them is taken from it.
func (s *Service) userWorkspacesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.UserWorkspacesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.User.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := []typeid.WorkspaceID{}
	err := database.AsUser(ctx, s.pool, in.User.UUID(), func(tx pgx.Tx) error {
		rows, err := store.New(tx).MemberWorkspaces(ctx, store.MemberWorkspacesParams{UserID: in.User.UUID(),
			RowLimit: math.MaxInt32})
		for _, ws := range rows {
			out = append(out, typeid.WorkspaceID(ws.ID))
		}
		return err
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "listing a person's workspaces", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// authenticateEndpoint proves a workspace access token for the edge. The token is never logged, whatever happens.
func (s *Service) authenticateEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.AuthenticateRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p, err := s.AuthenticateAccessToken(r.Context(), in.Token)
	switch {
	case errors.Is(err, auth.ErrNoCredential):
		w.WriteHeader(http.StatusUnauthorized)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "authenticating a workspace access token", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.Principal{Workspace: typeid.WorkspaceID(p.Workspace), CredentialID: typeid.WorkspaceAccessTokenID(p.CredentialID),
		Scopes: p.Scopes, Role: string(p.Role), CreatedAt: p.CredentialCreatedAt, ExpiresAt: p.CredentialExpiresAt,
		MaxTokenLifetimeDays: auth.LifetimeDays(p.MaxTokenLifetime)})
}

// accessTokenNamesEndpoint names a workspace's access tokens, for the security log.
func (s *Service) accessTokenNamesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.AccessTokenNamesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		in.Workspace.IsZero() || len(in.IDs) > 1000 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	names, err := s.AccessTokenNames(r.Context(), in.Workspace.UUID(), typeid.UUIDs(in.IDs))
	if err != nil {
		slog.ErrorContext(r.Context(), "naming access tokens", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	out := make(map[typeid.WorkspaceAccessTokenID]string, len(names))
	for id, name := range names {
		out[typeid.WorkspaceAccessTokenID(id)] = name
	}
	_ = json.MarshalWrite(w, tenantsclient.AccessTokenNames{Names: out})
}

// workspaceNamesEndpoint names workspaces by ID: apps', to show the workspace that owns an app on its install screen.
// A name alone, never who's in it. One that isn't there is left out.
func (s *Service) workspaceNamesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.WorkspaceNamesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || len(in.IDs) > 100 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := tenantsclient.WorkspaceNames{Names: make(map[typeid.WorkspaceID]string, len(in.IDs)),
		Slugs: make(map[typeid.WorkspaceID]string, len(in.IDs))}
	for _, id := range in.IDs {
		err := database.InTenant(ctx, s.pool, id.UUID(), func(tx pgx.Tx) error {
			ws, err := store.New(tx).CurrentWorkspace(ctx)
			if err == nil {
				out.Names[id], out.Slugs[id] = ws.Name, ws.Slug
			}
			return err
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.ErrorContext(ctx, "naming workspaces", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// planEndpoint moves a workspace's plan: billing's, when a payment method goes on file or comes off. Idempotent: the
// same move twice leaves it where the first did.
func (s *Service) planEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.PlanMove
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	after, err := s.MovePlan(r.Context(), in.Workspace.UUID(), entitlements.PlanID(in.Plan), entitlements.Status(in.Status),
		in.OrPending, in.By.UUID())
	switch {
	case errors.Is(err, errFreeTaken):
		w.WriteHeader(http.StatusConflict)
		return
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "moving a plan", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.Plan{Plan: after.Plan, Status: after.PlanStatus})
}

// standingEndpoint says where a workspace stands for billing: billing's, to work out its month. Its plan as stored,
// its standing complimentary grant, with why and until when, and each limit's use, counted as the limit's check counts it (limitsUsed).
func (s *Service) standingEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.StandingRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var out tenantsclient.Standing
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		ws, err := q.CurrentWorkspace(ctx)
		if err != nil {
			return err
		}
		n, err := q.Headcount(ctx)
		if err != nil {
			return err
		}
		out = tenantsclient.Standing{Plan: ws.Plan, Status: ws.PlanStatus, Used: limitsUsed(n)}
		g, err := q.StandingGrant(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Complimentary, out.ComplimentaryReason, out.ComplimentaryEndsAt = g.Kind, g.Reason, utc(g.EndsAt)
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, auth.ErrNoWorkspace):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(ctx, "finding a workspace's standing", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

func (s *Service) membershipEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.MembershipRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m, err := s.Membership(r.Context(), in.User.UUID(), in.Workspace.UUID())
	switch {
	case errors.Is(err, auth.ErrNoWorkspace):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "finding a membership", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.Membership{Workspace: typeid.WorkspaceID(m.Workspace), Role: string(m.Role),
		SSORequired: m.SSORequired, Slug: m.Slug, MaxTokenLifetimeDays: auth.LifetimeDays(m.MaxTokenLifetime),
		Grants: m.Grants, TeamGrants: m.TeamGrants, Teams: teamIDs(m.Teams)})
}

// teamIDs is teams as the API names them.
func teamIDs(teams []uuid.UUID) []typeid.TeamID {
	var out []typeid.TeamID
	for _, t := range teams {
		out = append(out, typeid.TeamID(t))
	}
	return out
}
