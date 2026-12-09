package tenants

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/flagon-io/harbinger/internal/auth"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/tenants/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+tenantsclient.MembershipPath, s.membershipEndpoint)
	return mux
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
