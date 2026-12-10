package tenants

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/tenants/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+tenantsclient.MembershipPath, s.membershipEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PlanPath, s.planEndpoint)
	mux.HandleFunc("POST "+tenantsclient.RosterPath, s.rosterEndpoint)
	mux.HandleFunc("POST "+tenantsclient.UserWorkspacesPath, s.userWorkspacesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.ClosurePlansPath, s.closurePlansEndpoint)
	mux.HandleFunc("POST "+tenantsclient.ClosuresPath, s.closuresEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PersonExportsPath, s.personExportsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.AuthenticatePath, s.authenticateEndpoint)
	mux.HandleFunc("POST "+tenantsclient.AccessTokenNamesPath, s.accessTokenNamesEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOAuthorizationsPath, s.ssoAuthorizationEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOExchangesPath, s.ssoExchangeEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSOTestsPath, s.ssoTestsEndpoint)
	mux.HandleFunc("POST "+tenantsclient.SSORecoveriesPath, s.ssoRecoveriesEndpoint)
	return mux
}

// rosterEndpoint names a workspace and its members: apps', to find the grants to every workspace of a member's that
// reach it, for its owners and admins to see.
func (s *Service) rosterEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.RosterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil ||
		in.Workspace == uuid.Nil() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := tenantsclient.Roster{Members: []uuid.UUID{}}
	err := database.InTenant(ctx, s.pool, in.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		ws, err := q.CurrentWorkspace(ctx)
		if err != nil {
			return err
		}
		out.Name = ws.Name
		rows, err := q.Members(ctx, store.MembersParams{RowLimit: math.MaxInt32})
		for _, m := range rows {
			out.Members = append(out.Members, m.UserID)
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
	_ = json.NewEncoder(w).Encode(out)
}

// userWorkspacesEndpoint lists the workspaces a person belongs to, by ID: apps', to keep the rest of a grant to every
// workspace when one of them is taken from it.
func (s *Service) userWorkspacesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.UserWorkspacesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil ||
		in.User == uuid.Nil() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := []uuid.UUID{}
	err := database.AsUser(ctx, s.pool, in.User, func(tx pgx.Tx) error {
		rows, err := store.New(tx).MemberWorkspaces(ctx, store.MemberWorkspacesParams{UserID: in.User,
			RowLimit: math.MaxInt32})
		for _, ws := range rows {
			out = append(out, ws.ID)
		}
		return err
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "listing a person's workspaces", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// authenticateEndpoint proves a workspace access token for the edge. The token is never logged, whatever happens.
func (s *Service) authenticateEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.AuthenticateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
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
	_ = json.NewEncoder(w).Encode(tenantsclient.Principal{Workspace: p.Workspace, CredentialID: p.CredentialID,
		Scopes: p.Scopes, Role: string(p.Role)})
}

// accessTokenNamesEndpoint names a workspace's access tokens, for the security log.
func (s *Service) accessTokenNamesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.AccessTokenNamesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil ||
		in.Workspace == uuid.Nil() || len(in.IDs) > 1000 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	names, err := s.AccessTokenNames(r.Context(), in.Workspace, in.IDs)
	if err != nil {
		slog.ErrorContext(r.Context(), "naming access tokens", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(tenantsclient.AccessTokenNames{Names: names})
}

// planEndpoint moves a workspace's plan: billing's, when a payment method goes on file or comes off. Idempotent: the
// same move twice leaves it where the first did.
func (s *Service) planEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.PlanMove
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil ||
		in.Workspace == uuid.Nil() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	after, err := s.MovePlan(r.Context(), in.Workspace, entitlements.PlanID(in.Plan), entitlements.Status(in.Status),
		in.OrPending, in.By)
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
	_ = json.NewEncoder(w).Encode(tenantsclient.Plan{Plan: after.Plan, Status: after.PlanStatus})
}

func (s *Service) membershipEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.MembershipRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m, err := s.Membership(r.Context(), in.User, in.Workspace)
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
	_ = json.NewEncoder(w).Encode(tenantsclient.Membership{Workspace: m.Workspace, Role: string(m.Role),
		SSORequired: m.SSORequired, Slug: m.Slug})
}
