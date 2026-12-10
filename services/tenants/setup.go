package tenants

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// setupEndpoint says what a member has set up in a workspace, for the assistant: their role, and, for its owners and
// admins alone, the workspace's own setup. The role is found here, from the membership, never taken from the caller.
func (s *Service) setupEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SetupRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.User.IsZero() || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	m, err := s.Membership(ctx, in.User.UUID(), in.Workspace.UUID())
	var row store.SetupRow
	if err == nil {
		err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
			row, err = store.New(tx).Setup(ctx)
			return err
		})
	}
	switch {
	case errors.Is(err, auth.ErrNoWorkspace), errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(ctx, "reading a workspace's setup", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := tenantsclient.Setup{Role: string(m.Role), Name: row.Name}
	if m.Role == auth.RoleOwner || m.Role == auth.RoleAdmin {
		out.Workspace = &tenantsclient.WorkspaceSetup{Plan: row.Plan, Members: row.Members,
			OpenInvitations: row.OpenInvitations, Domains: row.Domains, VerifiedDomains: row.VerifiedDomains,
			SSOConfigured: row.SsoConfigured, SSORequired: row.SsoRequired}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// entitlementsEndpoint says what a workspace's entitlements give another service (the ai service's default model
// role), decided where they always are, so no service checks which plan a workspace is on.
func (s *Service) entitlementsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.EntitlementsRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var ws store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
		ws, err = store.New(tx).CurrentWorkspace(ctx)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(ctx, "reading a workspace's entitlements", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.Entitlements{AIDefaultModelRole: s.entitlementsOf(ws).AIDefaultModelRole})
}
