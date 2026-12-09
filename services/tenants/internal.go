package tenants

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/entitlements"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/tenants/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+tenantsclient.MembershipPath, s.membershipEndpoint)
	mux.HandleFunc("POST "+tenantsclient.PlanPath, s.planEndpoint)
	return mux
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
	_ = json.NewEncoder(w).Encode(tenantsclient.Membership{Workspace: m.Workspace, Role: string(m.Role)})
}
