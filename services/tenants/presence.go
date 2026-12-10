package tenants

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// presenceEndpoint says which of some people and teams aren't a workspace's: for a service checking a field that
// names a member or a team before it keeps the value (internal/fields). Another workspace's member or team is
// missing, as one that never was.
func (s *Service) presenceEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.PresenceRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 128<<10), &in); err != nil ||
		in.Workspace.IsZero() || len(in.Users) > tenantsclient.MaxPresence || len(in.Teams) > tenantsclient.MaxPresence {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	users := make([]uuid.UUID, 0, len(in.Users))
	for _, u := range in.Users {
		users = append(users, u.UUID())
	}
	teams := make([]uuid.UUID, 0, len(in.Teams))
	for _, t := range in.Teams {
		teams = append(teams, t.UUID())
	}
	out := tenantsclient.Presence{MissingUsers: []typeid.UserID{}, MissingTeams: []typeid.TeamID{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		members, err := q.PresentMembers(ctx, users)
		if err != nil {
			return err
		}
		found, err := q.PresentTeams(ctx, teams)
		if err != nil {
			return err
		}
		for _, u := range users {
			if !slices.Contains(members, u) {
				out.MissingUsers = append(out.MissingUsers, typeid.UserID(u))
			}
		}
		for _, t := range teams {
			if !slices.Contains(found, t) {
				out.MissingTeams = append(out.MissingTeams, typeid.TeamID(t))
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(ctx, "checking a workspace's members and teams", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
