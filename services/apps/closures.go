package apps

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// A person's grants when they delete their account, or export it: identity asks, through apps' client (ClosuresPath,
// PersonExportsPath), and never reads apps' tables.

func (s *Service) closuresEndpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := personRequest(w, r)
	if !ok {
		return
	}
	if err := s.closeGrants(r.Context(), user); err != nil {
		slog.ErrorContext(r.Context(), "ending a person's grants", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) personExportsEndpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := personRequest(w, r)
	if !ok {
		return
	}
	grants, err := s.exportGrants(r.Context(), user)
	if err != nil {
		slog.ErrorContext(r.Context(), "exporting a person's grants", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(grants)
}

// personRequest reads the person an endpoint is about, answering 400 for none.
func personRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	var in appsclient.Person
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil ||
		in.User.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return uuid.Nil(), false
	}
	return in.User.UUID(), true
}

// closeGrants ends every grant of user's, in one transaction as them: each live one revoked, with its token families,
// none reaching a workspace any more, and no request left waiting for their decision. The grants' rows stay, revoked,
// as a revoked grant's always do.
func (s *Service) closeGrants(ctx context.Context, user uuid.UUID) error {
	return database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) error {
		q := store.New(tx)
		revoked, err := q.RevokePersonGrants(ctx)
		if err != nil {
			return err
		}
		for _, id := range revoked {
			if err := q.RevokeTokenFamilies(ctx, id); err != nil {
				return err
			}
		}
		if err := q.DeletePersonGrantWorkspaces(ctx); err != nil {
			return err
		}
		return q.DeletePersonAuthorizationRequests(ctx)
	})
}

// exportGrants is every grant user has made, revoked ones included.
func (s *Service) exportGrants(ctx context.Context, user uuid.UUID) ([]appsclient.ExportedGrant, error) {
	var rows []store.PersonGrantsRow
	err := database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).PersonGrants(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]appsclient.ExportedGrant, 0, len(rows))
	for _, g := range rows {
		out = append(out, appsclient.ExportedGrant{ID: typeid.AuthorizationID(g.ID), App: g.AppName, Scopes: g.Scopes,
			WorkspaceMode: g.WorkspaceMode, Workspaces: typeid.IDs[typeid.WorkspaceID](g.Workspaces), CreatedAt: g.CreatedAt.UTC(),
			UpdatedAt: g.UpdatedAt.UTC(), LastUsedAt: inUTC(g.LastUsedAt), RevokedAt: inUTC(g.RevokedAt)})
	}
	return out, nil
}

// inUTC is t in UTC, or nil.
func inUTC(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}
