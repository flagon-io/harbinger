package apps

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/apps/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+appsclient.AuthenticatePath, s.authenticateEndpoint)
	return mux
}

func (s *Service) authenticateEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.AuthenticateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p, err := s.authenticate(r.Context(), in.Token)
	switch {
	case errors.Is(err, auth.ErrNoCredential):
		w.WriteHeader(http.StatusUnauthorized)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "authenticating an access token", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(appsclient.FromPrincipal(p))
}

// authenticate proves an OAuth access token: live, its family and grant too. It acts with the scopes it was issued
// that its grant still holds, in the workspaces the grant reaches now, for the one resource it was issued for.
func (s *Service) authenticate(ctx context.Context, token string) (auth.Principal, error) {
	if !credential.Valid(credential.AccessTokenPrefix, token) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	var p auth.Principal
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		t, err := q.LiveAccessToken(ctx, hash(token))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, t.UserID.String()); err != nil {
			return err
		}
		g, workspaces, err := grantByID(ctx, q, t.AuthorizationID)
		if err != nil {
			return err
		}
		scopes := slices.DeleteFunc(t.Scopes, func(n string) bool { return !slices.Contains(g.Scopes, n) })
		p = auth.Principal{User: t.UserID, Kind: credential.OAuthAccessToken, CredentialID: t.ID, Scopes: scopes,
			App: t.AppID, Authorization: g.ID, Resource: auth.Resource(t.Resource),
			AllWorkspaces: g.WorkspaceMode == "all", Workspaces: workspaces}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	return p, err
}

// grantByID is a live grant, read as its person, with its workspaces.
func grantByID(ctx context.Context, q *store.Queries, id uuid.UUID) (store.AppsAuthorization, []uuid.UUID, error) {
	g, err := q.LiveAuthorizationByID(ctx, id)
	if err != nil {
		return g, nil, err
	}
	workspaces, err := q.AuthorizationWorkspaces(ctx, id)
	if workspaces == nil {
		workspaces = []uuid.UUID{}
	}
	return g, workspaces, err
}
